package queueservice_test

// e2e plan-consistency tests for samsungcloudplatformv2_queueservice_queue.
//
// terraform binary + resource.UnitTest + httptest fake backend (fake_backend_test.go).
// After every step terraform-plugin-testing runs refresh and plan again and fails if the plan is not empty --
// this catches post-apply mismatches, permanent diffs and missing import coverage.
//
// Skipped when terraform is not available. A skip is not a pass.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	queueType = "samsungcloudplatformv2_queueservice_queue"
	aclCount  = "allow_ip_access.#"
)

func addr(label string) string { return queueType + "." + label }

func requireTerraform(t *testing.T) {
	t.Helper()
	if p := os.Getenv("TF_ACC_TERRAFORM_PATH"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return
		}
	}
	if _, err := exec.LookPath("terraform"); err != nil {
		t.Skip("terraform binary not found, e2e tests are not run -- a skip is not a pass")
	}
}

func factories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"samsungcloudplatformv2": providerserver.NewProtocol6WithError(samsungcloudplatform.New("test")()),
	}
}

// newE2E: one server per test, no global state.
func newE2E(t *testing.T) *fakeBackend {
	t.Helper()
	requireTerraform(t)
	t.Parallel()
	return newFakeBackend(t)
}

func (fb *fakeBackend) testCase(steps ...resource.TestStep) resource.TestCase {
	return resource.TestCase{
		ProtoV6ProviderFactories: factories(),
		CheckDestroy:             fb.checkNoQueues,
		Steps:                    steps,
	}
}

func (fb *fakeBackend) cfg(body string) string { return fb.providerBlock() + body }

func expectAction(label string, a plancheck.ResourceActionType) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr(label), a)}}
}

func eq[T comparable](what string, got, want T) error {
	if got != want {
		return fmt.Errorf("%s = %v, want %v", what, got, want)
	}
	return nil
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func sortedACL(q fakeQueue) string {
	s := append([]string(nil), q.acl...)
	sort.Strings(s)
	return strings.Join(s, ",")
}

func firstErr(errs ...error) error {
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	return nil
}

// The tags stored in the fake RM must equal want (tags in state match reality)
func (fb *fakeBackend) checkTags(name string, want map[string]string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		q, ok := fb.queueByName(name)
		if !ok {
			return fmt.Errorf("fake: queue %q not found", name)
		}
		got := fb.tagsOf(q.id)
		if len(got) != len(want) {
			return fmt.Errorf("fake RM tags = %v, want %v", got, want)
		}
		for k, v := range want {
			if got[k] != v {
				return fmt.Errorf("fake RM tags = %v, want %v", got, want)
			}
		}
		return nil
	}
}

// union of ip_address (from the call records)
func ipsOf(calls []fakeCall) string {
	var all []string
	for _, c := range calls {
		ips, _ := c.body.strList("ip_address")
		all = append(all, ips...)
	}
	sort.Strings(all)
	return strings.Join(all, ",")
}

// planCheckFunc: a PlanCheck built from a single function.
type planCheckFunc func(ctx context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse)

func (f planCheckFunc) CheckPlan(ctx context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	f(ctx, req, resp)
}

// expectPriorID: the prior state id of the planned change must be want() -- evidence that the failed create is tracked in state.
func expectPriorID(address string, want func() string) plancheck.PlanCheck {
	return planCheckFunc(func(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
		for _, rc := range req.Plan.ResourceChanges {
			if rc.Address != address || rc.Change == nil {
				continue
			}
			before, _ := rc.Change.Before.(map[string]any)
			if got, _ := before["id"].(string); got != want() {
				resp.Error = fmt.Errorf("%s: prior state id in plan = %q, queue id left in backend = %q", address, got, want())
			}
			return
		}
		resp.Error = fmt.Errorf("%s: plan has no resource change", address)
	})
}

// importSteps: terraform import followed by ImportStateVerify, then a plan with an import block together with the config that must be a no-op.
// The second one is the "first plan right after import" that users actually see.
func importSteps(address string) []resource.TestStep {
	return []resource.TestStep{
		{ResourceName: address, ImportState: true, ImportStateVerify: true},
		{ResourceName: address, ImportState: true, ImportStateKind: resource.ImportBlockWithID},
	}
}

func steps(groups ...[]resource.TestStep) []resource.TestStep {
	var out []resource.TestStep
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

const standardMinimal = `
resource "samsungcloudplatformv2_queueservice_queue" "min" {
  name                          = %q
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
}
`

// ---------------------------------------------------------------------------
// Scenario 1 -- minimal create (Standard) + import + name change is a replace
//
//	backend defaults (VT 30s, delay 0, wait 0), description unset: read null -> "" normalisation,
//	unset redrive {"",0} / allow {denyAll,[]} become null, periods round-trip in the stored unit
//
// ---------------------------------------------------------------------------
func TestE2E_StandardMinimal(t *testing.T) {
	fb := newE2E(t)
	a := addr("min")
	resource.UnitTest(t, fb.testCase(steps(
		[]resource.TestStep{{
			Config: fb.cfg(fmt.Sprintf(standardMinimal, "e2e-min")),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestMatchResourceAttr(a, "id", regexp.MustCompile(`^[0-9a-f]{32}$`)),
				resource.TestCheckResourceAttr(a, "name", "e2e-min"),
				resource.TestCheckResourceAttr(a, "type", "Basic"),
				resource.TestCheckResourceAttr(a, "state", "ACTIVE"),
				resource.TestCheckResourceAttr(a, "account_id", fakeAccountID),
				resource.TestCheckResourceAttr(a, "description", ""), // read of an unset value is null
				resource.TestCheckResourceAttr(a, "message_size", "256"),
				resource.TestCheckResourceAttr(a, "message_retention_period", "4"), // seconds // stored unit seconds
				resource.TestCheckResourceAttr(a, "message_retention_period_unit", "day"),
				resource.TestCheckResourceAttr(a, "visibility_timeout", "30"), // backend default 30s
				resource.TestCheckResourceAttr(a, "visibility_timeout_unit", "second"),
				resource.TestCheckResourceAttr(a, "delivery_delay", "0"), // backend default 0
				resource.TestCheckResourceAttr(a, "delivery_delay_unit", "second"),
				resource.TestCheckResourceAttr(a, "receive_message_wait_time_seconds", "0"),
				resource.TestCheckResourceAttr(a, "content_based_deduplication", "false"),
				resource.TestCheckNoResourceAttr(a, "deduplication_scope"),
				resource.TestCheckNoResourceAttr(a, "encryption.id"),
				resource.TestCheckNoResourceAttr(a, "data_key_reuse_period"), // without encryption, read 0 -> null
				resource.TestCheckNoResourceAttr(a, "data_key_reuse_period_unit"),
				resource.TestCheckNoResourceAttr(a, "redrive_policy.dead_letter_target_srn"),   // read {"",0} → null
				resource.TestCheckNoResourceAttr(a, "redrive_allow_policy.redrive_permission"), // read {denyAll,[]} → null
				resource.TestCheckNoResourceAttr(a, aclCount),                                  // read is [] but unset is null
				resource.TestCheckResourceAttr(a, "queue_url", queueURL("e2e-min")),
				resource.TestMatchResourceAttr(a, "queue_srn", regexp.MustCompile(`^srn:e2e::`+fakeAccountID+`:kr-west1::queueservice:queue/[0-9a-f]{32}$`)),
				resource.TestCheckResourceAttr(a, "privatelink_service_id", fakePrivatelinkID),
				resource.TestCheckResourceAttrSet(a, "created_at"),
				resource.TestCheckResourceAttrSet(a, "modified_at"),
				fb.checkQueue("e2e-min", func(q fakeQueue) error {
					return firstErr(
						eq("visibilitySec", q.visibilitySec, int64(30)),
						eq("kms", deref(q.kmsID), any(nil)),
						eq("redrive", q.redrive == nil, true),
						eq("retentionSec", q.retentionSec, int64(4*86400)),
					)
				}),
			),
		}},
		importSteps(a),
		// name is immutable (no rename API) -> replace
		[]resource.TestStep{{
			Config:           fb.cfg(fmt.Sprintf(standardMinimal, "e2e-min-renamed")),
			ConfigPlanChecks: expectAction("min", plancheck.ResourceActionReplace),
			Check: func(*terraform.State) error {
				if _, ok := fb.queueByName("e2e-min"); ok {
					return fmt.Errorf("the old queue remains after replace")
				}
				if _, ok := fb.queueByName("e2e-min-renamed"); !ok {
					return fmt.Errorf("no queue with the new name")
				}
				return nil
			},
		}},
	)...))
}

// ---------------------------------------------------------------------------
// Scenario 2 -- full FIFO create + import + dedup group update + config update
//
//	delivery_delay on a FIFO read is 0/second (the backend always fills it -- see showQueue in fake_backend_test.go).
//	However, sending delivery_delay to a FIFO queue is a 400 from the backend even when it is 0.
//	The config update step goes through this path.
//
// ---------------------------------------------------------------------------
const fifoFull = `
resource "samsungcloudplatformv2_queueservice_queue" "full" {
  name                              = "e2e-full.fifo"
  description                       = "full create"
  message_size                      = 128
  message_retention_period          = 36
  message_retention_period_unit     = "hour"
  encryption = {
    id   = %q
    name = %q
  }
  data_key_reuse_period             = 2
  data_key_reuse_period_unit        = "hour"
  content_based_deduplication       = %t
  deduplication_scope               = %q
  visibility_timeout                = %d
  visibility_timeout_unit           = "minute"
  receive_message_wait_time_seconds = 10
  allow_ip_access                   = ["10.0.0.0/24", "192.168.10.10"]
  tags = {
    env   = "e2e"
    owner = "qa"
  }
}
`

func TestE2E_FifoFullCreateAndImport(t *testing.T) {
	fb := newE2E(t)
	a := addr("full")
	name := "e2e-full.fifo"
	var mark int
	keepsOthers := func(vtSec int64) func(q fakeQueue) error {
		return func(q fakeQueue) error {
			return firstErr(
				eq("kmsID", deref(q.kmsID), any(fakeKmsKeyID)),
				eq("dataKeySec", q.dataKeySec, int64(7200)),
				eq("visibilitySec", q.visibilitySec, vtSec),
				eq("delaySec", q.delaySec, int64(0)),
				eq("waitSec", q.waitSec, int64(10)),
				eq("retentionSec", q.retentionSec, int64(36*3600)),
				eq("messageSizeKB", q.messageSizeKB, int64(128)),
				eq("acl", sortedACL(q), "10.0.0.0/24,192.168.10.10"),
			)
		}
	}
	fifoDelayZero := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(a, "delivery_delay", "0"),
		resource.TestCheckResourceAttr(a, "delivery_delay_unit", "second"),
	)
	resource.UnitTest(t, fb.testCase(steps(
		[]resource.TestStep{{
			Config: fb.cfg(fmt.Sprintf(fifoFull, fakeKmsKeyID, fakeKmsKeyName, true, "MessageGroup", 2)),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(a, "type", "FIFO"),
				resource.TestCheckResourceAttr(a, "description", "full create"),
				resource.TestCheckResourceAttr(a, "message_retention_period", "36"),
				resource.TestCheckResourceAttr(a, "message_retention_period_unit", "hour"),
				resource.TestCheckResourceAttr(a, "encryption.id", fakeKmsKeyID),
				resource.TestCheckResourceAttr(a, "encryption.name", fakeKmsKeyName),
				resource.TestCheckResourceAttr(a, "data_key_reuse_period", "2"),
				resource.TestCheckResourceAttr(a, "data_key_reuse_period_unit", "hour"),
				resource.TestCheckResourceAttr(a, "content_based_deduplication", "true"),
				resource.TestCheckResourceAttr(a, "deduplication_scope", "MessageGroup"),
				resource.TestCheckResourceAttr(a, "visibility_timeout", "2"),
				resource.TestCheckResourceAttr(a, "visibility_timeout_unit", "minute"),
				resource.TestCheckResourceAttr(a, "receive_message_wait_time_seconds", "10"),
				fifoDelayZero,
				resource.TestCheckResourceAttr(a, aclCount, "2"),
				resource.TestCheckTypeSetElemAttr(a, "allow_ip_access.*", "10.0.0.0/24"),
				resource.TestCheckTypeSetElemAttr(a, "allow_ip_access.*", "192.168.10.10"),
				resource.TestCheckResourceAttr(a, "tags.%", "2"),
				resource.TestCheckResourceAttr(a, "tags.env", "e2e"),
				resource.TestCheckResourceAttr(a, "tags.owner", "qa"),
				fb.checkQueue(name, func(q fakeQueue) error {
					return firstErr(keepsOthers(120)(q),
						eq("contentDedup", q.contentDedup, true),
						eq("dedupScope", deref(q.dedupScope), any("MessageGroup")))
				}),
				fb.checkTags(name, map[string]string{"env": "e2e", "owner": "qa"}),
			),
		}},
		importSteps(a),
		[]resource.TestStep{
			// dedup group update: PUT /deduplication, /deduplication-scope. Other settings are kept
			//
			{
				PreConfig:        func() { mark = fb.mark() },
				Config:           fb.cfg(fmt.Sprintf(fifoFull, fakeKmsKeyID, fakeKmsKeyName, false, "Queue", 2)),
				ConfigPlanChecks: expectAction("full", plancheck.ResourceActionUpdate),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(a, "content_based_deduplication", "false"),
					resource.TestCheckResourceAttr(a, "deduplication_scope", "Queue"),
					fb.checkQueue(name, func(q fakeQueue) error {
						return firstErr(keepsOthers(120)(q),
							eq("contentDedup", q.contentDedup, false),
							eq("dedupScope", deref(q.dedupScope), any("Queue")))
					}),
					func(*terraform.State) error {
						if n := len(fb.callsSince(mark, "PUT", `/deduplication$`)); n == 0 {
							return fmt.Errorf("PUT /deduplication was not called")
						}
						if n := len(fb.callsSince(mark, "PUT", `/deduplication-scope$`)); n == 0 {
							return fmt.Errorf("PUT /deduplication-scope was not called")
						}
						return nil
					},
				),
			},
			// config update (VT): PUT /config must not carry delivery_delay. Sending the 0/second from state as is
			// gets a 400 from the backend. Other settings and dedup are kept
			{
				PreConfig:        func() { mark = fb.mark() },
				Config:           fb.cfg(fmt.Sprintf(fifoFull, fakeKmsKeyID, fakeKmsKeyName, false, "Queue", 3)),
				ConfigPlanChecks: expectAction("full", plancheck.ResourceActionUpdate),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(a, "visibility_timeout", "3"),
					fifoDelayZero,
					fb.checkQueue(name, func(q fakeQueue) error {
						return firstErr(keepsOthers(180)(q),
							eq("contentDedup", q.contentDedup, false),
							eq("dedupScope", deref(q.dedupScope), any("Queue")))
					}),
					func(*terraform.State) error {
						calls := fb.callsSince(mark, "PUT", `/config$`)
						if len(calls) == 0 {
							return fmt.Errorf("PUT /config was not called")
						}
						for _, c := range calls {
							if c.body.nonNull("delivery_delay") || c.body.nonNull("delivery_delay_unit") {
								return fmt.Errorf("delivery_delay was sent in FIFO PUT /config")
							}
						}
						return nil
					},
				),
			},
		},
	)...))
}

// ---------------------------------------------------------------------------
// Scenario 3 -- updating an unrelated attribute does not change encryption/DLQ/VT + full Standard import
//
//	encryption omitted in PUT /config = cleared,
//	VT/delay/wait/redrive omitted = kept, description has its own API (same file :440-457)
//
// ---------------------------------------------------------------------------
const rf1Config = `
resource "samsungcloudplatformv2_queueservice_queue" "dlq" {
  name                          = "e2e-rf1-dlq"
  message_size                  = 256
  message_retention_period      = 14
  message_retention_period_unit = "day"
  redrive_allow_policy = {
    redrive_permission = "allowAll"
  }
}

resource "samsungcloudplatformv2_queueservice_queue" "main" {
  name                              = "e2e-rf1-main"
  description                       = %q
  message_size                      = %d
  message_retention_period          = 4
  message_retention_period_unit     = "day"
  %s
  visibility_timeout                = %d
  visibility_timeout_unit           = %q
  delivery_delay                    = 5
  delivery_delay_unit               = "second"
  receive_message_wait_time_seconds = 5
  redrive_policy = {
    dead_letter_target_srn = samsungcloudplatformv2_queueservice_queue.dlq.queue_srn
    max_receive_count      = 4
  }
}
`

func TestE2E_UnrelatedUpdateKeepsEncryptionAndRedrive(t *testing.T) {
	fb := newE2E(t)
	a := addr("main")
	enc := fmt.Sprintf(`encryption = {
    id   = %q
    name = %q
  }
  data_key_reuse_period      = 10
  data_key_reuse_period_unit = "minute"`, fakeKmsKeyID, fakeKmsKeyName)
	cfg := func(desc string, size int, encBlock string, vt int, vtUnit string) string {
		return fb.cfg(fmt.Sprintf(rf1Config, desc, size, encBlock, vt, vtUnit))
	}
	dlqSRN := func() string {
		q, _ := fb.queueByName("e2e-rf1-dlq")
		return fb.srnOf(q.id)
	}
	intact := func(wantKms bool, vtSec int64) func(q fakeQueue) error {
		return func(q fakeQueue) error {
			var kmsErr error
			if wantKms {
				kmsErr = firstErr(eq("kmsID", deref(q.kmsID), any(fakeKmsKeyID)), eq("dataKeySec", q.dataKeySec, int64(600)))
			} else {
				kmsErr = eq("kmsID", deref(q.kmsID), any(nil))
			}
			redriveErr := fmt.Errorf("redrive was cleared")
			if q.redrive != nil {
				redriveErr = firstErr(eq("redrive.srn", q.redrive.targetSRN, dlqSRN()), eq("redrive.max", q.redrive.maxReceiveCount, int64(4)))
			}
			return firstErr(kmsErr, redriveErr,
				eq("visibilitySec", q.visibilitySec, vtSec),
				eq("delaySec", q.delaySec, int64(5)),
				eq("waitSec", q.waitSec, int64(5)))
		}
	}
	resource.UnitTest(t, fb.testCase(steps(
		[]resource.TestStep{{
			Config: cfg("v1", 256, enc, 45, "second"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair(a, "redrive_policy.dead_letter_target_srn", addr("dlq"), "queue_srn"),
				resource.TestCheckResourceAttr(a, "redrive_policy.max_receive_count", "4"),
				resource.TestCheckResourceAttr(a, "delivery_delay", "5"),
				resource.TestCheckResourceAttr(a, "encryption.id", fakeKmsKeyID),
				resource.TestCheckResourceAttr(addr("dlq"), "redrive_allow_policy.redrive_permission", "allowAll"),
				fb.checkQueue("e2e-rf1-main", intact(true, 45)),
			),
		}},
		// Standard + redrive + delay + encryption import, allowAll DLQ import
		importSteps(a),
		importSteps(addr("dlq")),
		[]resource.TestStep{
			// update only description -> other settings stay as they are
			{
				Config: cfg("v2", 256, enc, 45, "second"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(a, plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction(addr("dlq"), plancheck.ResourceActionNoop),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(a, "description", "v2"),
					fb.checkQueue("e2e-rf1-main", func(q fakeQueue) error {
						return firstErr(eq("description", deref(q.description), any("v2")), intact(true, 45)(q))
					}),
				),
			},
			// update only message_size -> config call. encryption must be sent again to be kept
			{
				Config:           cfg("v2", 64, enc, 45, "second"),
				ConfigPlanChecks: expectAction("main", plancheck.ResourceActionUpdate),
				Check: fb.checkQueue("e2e-rf1-main", func(q fakeQueue) error {
					return firstErr(eq("messageSizeKB", q.messageSizeKB, int64(64)), intact(true, 45)(q))
				}),
			},
			// change the VT unit (round-trips in the stored unit)
			{
				Config: cfg("v2", 64, enc, 1, "minute"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(a, "visibility_timeout", "1"),
					resource.TestCheckResourceAttr(a, "visibility_timeout_unit", "minute"),
					fb.checkQueue("e2e-rf1-main", intact(true, 60)),
				),
			},
			// remove the encryption block = cleared. redrive/VT are kept
			{
				Config: cfg("v2", 64, "", 1, "minute"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(a, "encryption.id"),
					resource.TestCheckNoResourceAttr(a, "data_key_reuse_period"),
					fb.checkQueue("e2e-rf1-main", intact(false, 60)),
				),
			},
			// re-add encryption
			{
				Config: cfg("v2", 64, enc, 1, "minute"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(a, "encryption.id", fakeKmsKeyID),
					fb.checkQueue("e2e-rf1-main", intact(true, 60)),
				),
			},
		},
	)...))
}

// ---------------------------------------------------------------------------
// Scenario 4 -- removing and re-adding the redrive block
//
//	redrive_policy in PUT /config is cleared only by an explicit null,
//	max_receive_count omitted -> 3,
//	empty permission in the allow block -> denyAll
//
// ---------------------------------------------------------------------------
func TestE2E_RedriveRemoveAndReAdd(t *testing.T) {
	fb := newE2E(t)
	src := addr("src")
	dlq := addr("dlq")
	cfg := func(allow, redrive string) string {
		return fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "dlq" {
  name                          = "e2e-dlq"
  message_size                  = 256
  message_retention_period      = 14
  message_retention_period_unit = "day"
  %s
}

resource "samsungcloudplatformv2_queueservice_queue" "src" {
  name                          = "e2e-src"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  %s
}
`, allow, redrive))
	}
	allowAll := `redrive_allow_policy = { redrive_permission = "allowAll" }`
	redrive5 := `redrive_policy = {
    dead_letter_target_srn = samsungcloudplatformv2_queueservice_queue.dlq.queue_srn
    max_receive_count      = 5
  }`
	redriveDefault := `redrive_policy = {
    dead_letter_target_srn = samsungcloudplatformv2_queueservice_queue.dlq.queue_srn
  }`
	dlqSRN := func() string {
		q, _ := fb.queueByName("e2e-dlq")
		return fb.srnOf(q.id)
	}
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: cfg(allowAll, redrive5),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair(src, "redrive_policy.dead_letter_target_srn", dlq, "queue_srn"),
				resource.TestCheckResourceAttr(src, "redrive_policy.max_receive_count", "5"),
				resource.TestCheckResourceAttr(dlq, "redrive_allow_policy.redrive_permission", "allowAll"),
				fb.checkQueue("e2e-src", func(q fakeQueue) error {
					if q.redrive == nil {
						return fmt.Errorf("redrive is not set")
					}
					return firstErr(eq("srn", q.redrive.targetSRN, dlqSRN()), eq("max", q.redrive.maxReceiveCount, int64(5)))
				}),
			),
		},
		// remove redrive_policy -> an explicit JSON null must be sent to clear it. Omitting the key keeps it in the fake, so the test would fail
		resource.TestStep{
			Config:           cfg(allowAll, ""),
			ConfigPlanChecks: expectAction("src", plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(src, "redrive_policy.dead_letter_target_srn"),
				fb.checkQueue("e2e-src", func(q fakeQueue) error { return eq("redrive cleared", q.redrive == nil, true) }),
			),
		},
		// remove redrive_allow_policy -> denyAll is sent (omitting means keep, so it would not be cleared)
		resource.TestStep{
			Config: cfg("", ""),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(dlq, "redrive_allow_policy.redrive_permission"),
				fb.checkQueue("e2e-dlq", func(q fakeQueue) error { return eq("allowPerm", q.allowPerm, "denyAll") }),
			),
		},
		// re-add: max_receive_count omitted -> the backend fills in 3
		resource.TestStep{
			Config: cfg(allowAll, redriveDefault),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(dlq, "redrive_allow_policy.redrive_permission", "allowAll"),
				resource.TestCheckResourceAttr(src, "redrive_policy.max_receive_count", "3"),
				fb.checkQueue("e2e-src", func(q fakeQueue) error {
					if q.redrive == nil {
						return fmt.Errorf("redrive was not set again")
					}
					return eq("max", q.redrive.maxReceiveCount, int64(3))
				}),
			),
		},
	))
}

// ---------------------------------------------------------------------------
// Scenario 4b -- removing redrive_allow_policy = denyAll + import
//
//	The backend read returns {denyAll,[]} for both unset and an explicit denyAll, so the explicit form is
//	rejected at plan time and denyAll is written by omitting the block. The plan right after import is empty.
//
// ---------------------------------------------------------------------------
// Removing redrive_allow_policy sets denyAll, and an import of that queue plans no changes.
// An explicit denyAll block is rejected at plan time (validate_config_e2e_test.go): the backend returns
// the same for it and for no policy, so import could not restore it.
func TestE2E_RedriveAllowOmittedIsDenyAll(t *testing.T) {
	fb := newE2E(t)
	a := addr("deny")
	withPolicy := fb.cfg(`
resource "samsungcloudplatformv2_queueservice_queue" "deny" {
  name                          = "e2e-deny"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  redrive_allow_policy = {
    redrive_permission = "allowAll"
  }
}
`)
	withoutPolicy := fb.cfg(`
resource "samsungcloudplatformv2_queueservice_queue" "deny" {
  name                          = "e2e-deny"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
}
`)
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: withPolicy,
			Check: fb.checkQueue("e2e-deny", func(q fakeQueue) error {
				return eq("allowPerm", q.allowPerm, "allowAll")
			}),
		},
		resource.TestStep{
			Config: withoutPolicy,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(a, "redrive_allow_policy.redrive_permission"),
				fb.checkQueue("e2e-deny", func(q fakeQueue) error {
					return firstErr(eq("allowPerm", q.allowPerm, "denyAll"), eq("allowSrns", len(q.allowSrns), 0))
				}),
			),
		},
		resource.TestStep{
			ResourceName:      a,
			ImportState:       true,
			ImportStateVerify: true,
		},
		resource.TestStep{
			// Development guide: import, then the plan has no changes.
			ResourceName:    a,
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithID,
		},
	))
}

// ---------------------------------------------------------------------------
// Scenario 5 -- partial allow_ip_access change -- only additions are added, only removals are removed
//
//	ACL is a delta API and adding an already registered IP again is a 400
//
// ---------------------------------------------------------------------------
func aclConfig(fb *fakeBackend, name, acl string) string {
	line := ""
	if acl != "-" {
		line = "allow_ip_access = " + acl
	}
	return fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "acl" {
  name                          = %q
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  %s
}
`, name, line))
}

func TestE2E_AllowIpAccessPartialChange(t *testing.T) {
	fb := newE2E(t)
	a := addr("acl")
	var mark int
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: aclConfig(fb, "e2e-acl", `["10.0.0.1", "10.0.0.2"]`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(a, aclCount, "2"),
				fb.checkQueue("e2e-acl", func(q fakeQueue) error { return eq("acl", sortedACL(q), "10.0.0.1,10.0.0.2") }),
			),
		},
		resource.TestStep{
			PreConfig:        func() { mark = fb.mark() },
			Config:           aclConfig(fb, "e2e-acl", `["10.0.0.2", "10.0.0.3"]`),
			ConfigPlanChecks: expectAction("acl", plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(a, aclCount, "2"),
				resource.TestCheckTypeSetElemAttr(a, "allow_ip_access.*", "10.0.0.2"),
				resource.TestCheckTypeSetElemAttr(a, "allow_ip_access.*", "10.0.0.3"),
				fb.checkQueue("e2e-acl", func(q fakeQueue) error { return eq("acl", sortedACL(q), "10.0.0.2,10.0.0.3") }),
				func(*terraform.State) error {
					return firstErr(
						eq("acl_add targets", ipsOf(fb.callsSince(mark, "POST", `/acl$`)), "10.0.0.3"),
						eq("acl_remove targets", ipsOf(fb.callsSince(mark, "DELETE", `/acl$`)), "10.0.0.1"),
					)
				},
			),
		},
	))
}

// ---------------------------------------------------------------------------
// Scenario 6 -- removing every allow_ip_access entry + import
//
//	The backend read returns no ACL for both unset and [], so [] is rejected at plan time and every IP is
//	removed by omitting allow_ip_access. The plan right after import is empty.
//
// ---------------------------------------------------------------------------
// Removing every IP means omitting allow_ip_access; an import of that queue plans no changes.
// allow_ip_access = [] is rejected at plan time (validate_config_e2e_test.go): the backend returns no ACL
// for it and for unset, so import could not restore it.
func TestE2E_AllowIpAccessRemoveAll(t *testing.T) {
	fb := newE2E(t)
	a := addr("acl")
	empty := func(q fakeQueue) error { return eq("acl", sortedACL(q), "") }
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: aclConfig(fb, "e2e-empty", `["192.168.0.0/24"]`),
			Check:  fb.checkQueue("e2e-empty", func(q fakeQueue) error { return eq("acl", sortedACL(q), "192.168.0.0/24") }),
		},
		resource.TestStep{
			Config: aclConfig(fb, "e2e-empty", "-"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(a, aclCount),
				fb.checkQueue("e2e-empty", empty),
			),
		},
		resource.TestStep{
			ResourceName:      a,
			ImportState:       true,
			ImportStateVerify: true,
		},
		resource.TestStep{
			// Development guide: import, then the plan has no changes.
			ResourceName:    a,
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithID,
		},
	))
}

// ---------------------------------------------------------------------------
// Scenario 7 -- delete outside terraform -> plan recreates. A 404 on destroy is a success
//
//	GET/DELETE of a deleted queue is 404
//
// ---------------------------------------------------------------------------
func TestE2E_DeletedOutsideTerraform(t *testing.T) {
	fb := newE2E(t)
	a := addr("min")
	config := fb.cfg(fmt.Sprintf(standardMinimal, "e2e-gone"))
	var firstID string
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: config,
			Check: func(s *terraform.State) error {
				firstID = s.RootModule().Resources[a].Primary.ID
				return nil
			},
		},
		resource.TestStep{
			PreConfig:        func() { fb.deleteOutside("e2e-gone") },
			Config:           config,
			ConfigPlanChecks: expectAction("min", plancheck.ResourceActionCreate),
			Check: func(s *terraform.State) error {
				id := s.RootModule().Resources[a].Primary.ID
				if id == firstID {
					return fmt.Errorf("the id is unchanged after recreate (%s)", id)
				}
				q, ok := fb.queueByName("e2e-gone")
				if !ok || q.id != id {
					return fmt.Errorf("state id %s differs from the backend queue", id)
				}
				return nil
			},
		},
		// the next destroy's DELETE gets a 404 as for an already deleted queue -> it must be treated as success
		resource.TestStep{
			Config: config,
			Check: func(*terraform.State) error {
				fb.set(func(fb *fakeBackend) { fb.vanishOnDelete = true })
				return nil
			},
		},
	))
}

// ---------------------------------------------------------------------------
// Scenario 8 -- even when the backend swallows a ResourceManager failure for body.tags on create, tags in state match reality (RM)
//
// ---------------------------------------------------------------------------
func TestE2E_TagCreateFailureSwallowed(t *testing.T) {
	fb := newE2E(t)
	fb.set(func(fb *fakeBackend) { fb.dropCreateTags = true })
	a := addr("tagged")
	cfg := func(tags string) string {
		return fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "tagged" {
  name                          = "e2e-tagged"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  tags = %s
}
`, tags))
	}
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: cfg(`{ env = "e2e", team = "mq" }`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(a, "tags.%", "2"),
				resource.TestCheckResourceAttr(a, "tags.team", "mq"),
				fb.checkTags("e2e-tagged", map[string]string{"env": "e2e", "team": "mq"}),
			),
		},
		resource.TestStep{
			Config:           cfg(`{ env = "prod" }`),
			ConfigPlanChecks: expectAction("tagged", plancheck.ResourceActionUpdate),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(a, "tags.%", "1"),
				resource.TestCheckResourceAttr(a, "tags.env", "prod"),
				fb.checkTags("e2e-tagged", map[string]string{"env": "prod"}),
			),
		},
	))
}

// ---------------------------------------------------------------------------
// Scenario 9 -- convergence after a partial failure during update -- acl_add returning 500 fails the apply, the next apply converges to the real state
// ---------------------------------------------------------------------------
func TestE2E_AclAddFailureConverges(t *testing.T) {
	fb := newE2E(t)
	a := addr("acl")
	target := aclConfig(fb, "e2e-partial", `["192.168.1.1", "192.168.1.2", "192.168.1.3"]`)
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: aclConfig(fb, "e2e-partial", `["192.168.1.1"]`),
		},
		resource.TestStep{
			PreConfig:   func() { fb.set(func(fb *fakeBackend) { fb.failAclAdd = true }) },
			Config:      target,
			ExpectError: regexp.MustCompile(`(?i)(500|internal\s+server\s+error|injected\s+acl_add\s+failure)`),
		},
		resource.TestStep{
			PreConfig: func() { fb.set(func(fb *fakeBackend) { fb.failAclAdd = false }) },
			Config:    target,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(a, aclCount, "3"),
				fb.checkQueue("e2e-partial", func(q fakeQueue) error {
					return eq("acl", sortedACL(q), "192.168.1.1,192.168.1.2,192.168.1.3")
				}),
			),
		},
	))
}

// Replacing an IP (remove a, add b) must not drop the existing restriction when the add fails:
// the provider adds first and removes afterwards, so a rejected add leaves the old ACL in place.
// The check runs in the next step's PreConfig, before any apply that would re-add the IP and hide the loss.
func TestE2E_AclReplaceAddFailureKeepsExisting(t *testing.T) {
	fb := newE2E(t)
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: aclConfig(fb, "e2e-keep", `["192.168.4.22"]`),
		},
		resource.TestStep{
			PreConfig:   func() { fb.set(func(fb *fakeBackend) { fb.failAclAdd = true }) },
			Config:      aclConfig(fb, "e2e-keep", `["192.168.4.30"]`),
			ExpectError: regexp.MustCompile(`(?i)(500|internal\s+server\s+error|injected\s+acl_add\s+failure)`),
		},
		resource.TestStep{
			PreConfig: func() {
				q, ok := fb.queueByName("e2e-keep")
				if !ok {
					t.Fatal("fake: queue e2e-keep is not in the backend")
				}
				if got := sortedACL(q); got != "192.168.4.22" {
					t.Errorf("after a failed add the existing ACL must remain: got %q, want %q", got, "192.168.4.22")
				}
				fb.set(func(fb *fakeBackend) { fb.failAclAdd = false })
			},
			Config: aclConfig(fb, "e2e-keep", `["192.168.4.30"]`),
			Check: fb.checkQueue("e2e-keep", func(q fakeQueue) error {
				return eq("acl", sortedACL(q), "192.168.4.30")
			}),
		},
	))
}

// ---------------------------------------------------------------------------
// Scenario 9b -- partial failure during create -- a follow-up call after POST 201 (acl_add / ResourceManager tag update) fails
//
//	POST /v1/queues is synchronous and a 201 means the queue already exists.
//	If a later call fails, the apply fails but the queue must remain in state (terraform marks it tainted).
//	The next apply replaces the tainted queue (delete then create) and exactly one queue must remain in the backend -- an orphan queue
//	eats into the account quota (20 active queues).
//
// ---------------------------------------------------------------------------
func testCreatePartialFailure(t *testing.T, inject func(fb *fakeBackend, on bool), errRe string, extra string, check resource.TestCheckFunc) {
	fb := newE2E(t)
	a := addr("pf")
	name := "e2e-pf"
	config := fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "pf" {
  name                          = %q
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  %s
}
`, name, extra))
	var oldID string
	var mark int
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			PreConfig:   func() { fb.set(func(fb *fakeBackend) { inject(fb, true) }) },
			Config:      config,
			ExpectError: regexp.MustCompile(errRe),
		},
		resource.TestStep{
			PreConfig: func() {
				fb.set(func(fb *fakeBackend) { inject(fb, false) })
				if n := fb.countQueues(); n != 1 {
					t.Errorf("queue count in backend right after the failed create = %d, want 1 (POST returned 201)", n)
				}
				q, _ := fb.queueByName(name)
				oldID = q.id
				mark = fb.mark()
			},
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				// if it were not tracked in state, a Create would appear and fail with 400 (duplicate name) for the same name
				plancheck.ExpectResourceAction(a, plancheck.ResourceActionReplace),
				expectPriorID(a, func() string { return oldID }),
			}},
			Check: resource.ComposeAggregateTestCheckFunc(
				func(s *terraform.State) error {
					id := s.RootModule().Resources[a].Primary.ID
					q, ok := fb.queueByName(name)
					return firstErr(
						eq("backend queue count", fb.countQueues(), 1),
						eq("queue exists in backend", ok, true),
						eq("state id == backend id", id, q.id),
						eq("new id != failed id", id != oldID, true),
						eq("DELETE calls for the failed queue", len(fb.callsSince(mark, "DELETE", `^/v1/queues/`+oldID+`$`)), 1),
					)
				},
				check,
			),
		},
	))
}

func TestE2E_CreatePartialFailureAclAdd(t *testing.T) {
	a := addr("pf")
	testCreatePartialFailure(t,
		func(fb *fakeBackend, on bool) { fb.failAclAdd = on },
		`(?i)(500|internal\s+server\s+error|injected\s+acl_add\s+failure)`,
		`allow_ip_access = ["192.168.4.22", "192.168.4.30"]`,
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(a, aclCount, "2"),
			resource.TestCheckTypeSetElemAttr(a, "allow_ip_access.*", "192.168.4.22"),
			resource.TestCheckTypeSetElemAttr(a, "allow_ip_access.*", "192.168.4.30"),
		),
	)
}

func TestE2E_CreatePartialFailureTags(t *testing.T) {
	a := addr("pf")
	testCreatePartialFailure(t,
		func(fb *fakeBackend, on bool) { fb.failTagPut = on },
		`(?i)(500|internal\s+server\s+error|injected\s+tag\s+update\s+failure)`,
		`tags = { env = "pf" }`,
		resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(a, "tags.%", "1"),
			resource.TestCheckResourceAttr(a, "tags.env", "pf"),
		),
	)
}

// ---------------------------------------------------------------------------
// Scenario 10 -- data source -- same values as the resource, no permanent diff
// ---------------------------------------------------------------------------
func TestE2E_DataSource(t *testing.T) {
	fb := newE2E(t)
	r := addr("src")
	d := "data." + queueType + ".src"
	config := fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "src" {
  name                          = "e2e-ds"
  description                   = "data source"
  message_size                  = 200
  message_retention_period      = 90
  message_retention_period_unit = "minute"
  encryption = {
    id   = %q
    name = %q
  }
  data_key_reuse_period         = 1
  data_key_reuse_period_unit    = "hour"
  visibility_timeout            = 3
  visibility_timeout_unit       = "minute"
  allow_ip_access               = ["10.10.10.0/24"]
  tags = { env = "ds" }
}

data "samsungcloudplatformv2_queueservice_queue" "src" {
  id = samsungcloudplatformv2_queueservice_queue.src.id
}
`, fakeKmsKeyID2, fakeKmsKeyName2))
	pairs := []string{
		"id", "name", "type", "state", "account_id", "description", "message_size",
		"message_retention_period", "message_retention_period_unit",
		"encryption.id", "encryption.name", "data_key_reuse_period", "data_key_reuse_period_unit",
		"visibility_timeout", "visibility_timeout_unit", "delivery_delay", "delivery_delay_unit",
		"receive_message_wait_time_seconds", "content_based_deduplication",
		"queue_srn", "queue_url", "privatelink_service_id", "created_at", "tags.%", "tags.env",
		aclCount,
	}
	checks := []resource.TestCheckFunc{resource.TestCheckResourceAttrPair(d, "id", r, "id")}
	for _, p := range pairs {
		checks = append(checks, resource.TestCheckResourceAttrPair(d, "queue."+p, r, p))
	}
	checks = append(checks,
		resource.TestCheckResourceAttr(d, "queue.message_retention_period", "90"),
		resource.TestCheckResourceAttr(d, "queue.message_retention_period_unit", "minute"),
		resource.TestCheckResourceAttr(d, "queue.number_wait_messages", "0"),
		resource.TestCheckTypeSetElemAttr(d, "queue.allow_ip_access.*", "10.10.10.0/24"),
		resource.TestCheckNoResourceAttr(d, "queue.redrive_policy.dead_letter_target_srn"),   // read {"",0} -> null
		resource.TestCheckNoResourceAttr(d, "queue.redrive_allow_policy.redrive_permission"), // read {denyAll,[]} -> null
	)
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: config,
			Check:  resource.ComposeAggregateTestCheckFunc(checks...),
		},
	))
}

// ---------------------------------------------------------------------------
// Scenario 11 -- plan rejection + per-kind rules -- inputs the backend rejects with 400 must be blocked at plan time and never reach the backend
//
//	dedup fields on Standard,
//	missing scope on FIFO (same file :530-533), delivery_delay on FIFO,
//	VT value/unit only one of them, encryption without a data key.
//	ExpectError is narrowed to words that are not in the config (if an attribute name is in the config it also matches terraform's source snippet and passes falsely).
//
// ---------------------------------------------------------------------------
func TestE2E_PlanRejects(t *testing.T) {
	requireTerraform(t)
	t.Parallel()
	cases := []struct {
		name  string
		extra string
		qname string
		re    string
	}{
		{"standard_with_deduplication_scope", `deduplication_scope = "Queue"`, "e2e-std-scope", `(?i)fifo`},
		{"standard_with_content_based_deduplication_false", `content_based_deduplication = false`, "e2e-std-cbd", `(?i)fifo`},
		{"fifo_without_deduplication_scope", ``, "e2e-noscope.fifo", `(?i)dedup\w*[_\s-]+scope`},
		{"fifo_with_delivery_delay", "deduplication_scope = \"Queue\"\n  delivery_delay = 0\n  delivery_delay_unit = \"second\"", "e2e-delay.fifo", `(?i)(standard|basic|not\s+(supported|allowed)|only)`},
		{"visibility_timeout_without_unit", `visibility_timeout = 30`, "e2e-vt", `(?i)(visibility_timeout_unit|together|both|pair)`},
		{"encryption_without_data_key", fmt.Sprintf("encryption = {\n    id   = %q\n    name = %q\n  }", fakeKmsKeyID, fakeKmsKeyName), "e2e-enc", `(?i)data_key_reuse_period`},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fb := newFakeBackend(t)
			resource.UnitTest(t, fb.testCase(
				resource.TestStep{
					Config: fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "bad" {
  name                          = %q
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  %s
}
`, tc.qname, tc.extra)),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tc.re),
				},
			))
			if n := len(fb.callsSince(0, "POST", `^/v1/queues$`)); n != 0 {
				t.Errorf("%s: should be blocked at plan time, but create was called %d times", tc.name, n)
			}
			if fb.countQueues() != 0 {
				t.Errorf("%s: a queue was created in the backend", tc.name)
			}
		})
	}
}

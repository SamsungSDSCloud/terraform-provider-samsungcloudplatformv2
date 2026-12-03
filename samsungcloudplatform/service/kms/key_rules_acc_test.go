package kms_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
	kms1d5 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/kms/1.5"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// Acceptance tests of the KMS rules in provider-gen tests/kms/rules.md that terraform test cannot
// express: changes made outside Terraform between steps, and errors expected from plan or apply.
// The quality gate (L4.acc) runs them with TF_ACC=1 and SCP_TF_* keys; names start with
// QG_NAME_PREFIX so its residual check finds what they leave behind.

var accProviders = map[string]func() (tfprotov6.ProviderServer, error){
	"samsungcloudplatformv2": providerserver.NewProtocol6WithError(samsungcloudplatform.NewProvider("test")),
}

func accName(t *testing.T, suffix string) string {
	prefix := os.Getenv("QG_NAME_PREFIX")
	if prefix == "" {
		prefix = "tftestacc" + time.Now().Format("0102150405")
	}
	return prefix + suffix
}

// accSDK is a KMS SDK client with the provider's settings, for changes made outside Terraform.
func accSDK(t *testing.T) *kms1d5.APIClient {
	t.Helper()
	pc := &config.ProviderConfig{
		AuthUrl:          types.StringValue(os.Getenv("SCP_TF_AUTH_URL")),
		DefaultRegion:    types.StringValue(os.Getenv("SCP_TF_DEFAULT_REGION")),
		AccessKey:        types.StringValue(os.Getenv("SCP_TF_ACCESS_KEY")),
		SecretKey:        types.StringValue(os.Getenv("SCP_TF_SECRET_KEY")),
		EndpointOverride: types.StringValue(os.Getenv("SCP_TF_ENDPOINT_OVERRIDE")),
		AuthToken:        types.StringValue(""),
	}
	return kms1d5.NewAPIClient(client.NewDefaultConfig(pc, kms.ServiceType))
}

func keyID(s *terraform.State, address string) (string, error) {
	rs, ok := s.RootModule().Resources[address]
	if !ok {
		return "", fmt.Errorf("%s is not in the state", address)
	}
	return rs.Primary.ID, nil
}

// deleteOutside deletes a key the way the console does (scheduled) or immediately.
func deleteOutside(t *testing.T, address string, directly bool, state **terraform.State) func() {
	return func() {
		id, err := keyID(*state, address)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := accSDK(t).KmsV1TransitConsoleApiAPI.DeleteKey(context.Background(), id).IsDirectly(directly).Execute(); err != nil {
			t.Fatalf("delete %s outside Terraform: %v", id, err)
		}
	}
}

// remember keeps the state of the last step for the PreConfig of the next one.
func remember(state **terraform.State) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		*state = s
		return nil
	}
}

// serverKey checks the key as KMS has it, not as the state says.
func serverKey(t *testing.T, address string, check func(kms1d5.KeyIncludePrivateAclAndSrnV1Dot4) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		id, err := keyID(s, address)
		if err != nil {
			return err
		}
		data, _, err := accSDK(t).KmsV1TransitConsoleApiAPI.ShowKey(context.Background(), id).Execute()
		if err != nil {
			return fmt.Errorf("show %s: %w", id, err)
		}
		return check(data.Key)
	}
}

func notScheduled(want string) func(kms1d5.KeyIncludePrivateAclAndSrnV1Dot4) error {
	return func(k kms1d5.KeyIncludePrivateAclAndSrnV1Dot4) error {
		if k.GetState() != want || k.GetDeleteTargetYn() == "Y" || k.DeleteAt.Get() != nil {
			return fmt.Errorf("key %s: state %s, delete_target_yn %s, delete_at %v; want %s and no scheduled deletion",
				k.Id, k.GetState(), k.GetDeleteTargetYn(), k.DeleteAt.Get(), want)
		}
		return nil
	}
}

// checkKeysGone is the CheckDestroy of every test: no key of the test is left.
func checkKeysGone(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for address, rs := range s.RootModule().Resources {
			if rs.Type != "samsungcloudplatformv2_kms_key" {
				continue
			}
			_, httpResp, err := accSDK(t).KmsV1TransitConsoleApiAPI.ShowKey(context.Background(), rs.Primary.ID).Execute()
			if err == nil || httpResp == nil || httpResp.StatusCode != 404 {
				return fmt.Errorf("%s (%s) still exists after destroy", address, rs.Primary.ID)
			}
		}
		return nil
	}
}

func accKey(label, name, extra string) string {
	return fmt.Sprintf(`
resource "samsungcloudplatformv2_kms_key" %q {
  name         = %q
  purpose      = "aes256-gcm96"
  description  = "quality gate acceptance test"
  auto_rotate  = "N"
  rotate_cycle = 0
%s
}
`, label, name, extra)
}

// KMS-020, KMS-021: a key deleted in the console (To_Be_Terminated) that is still in the
// configuration is brought back: Active by default, Stop when configured, with no deletion left.
func TestAccKmsKeyScheduledDeletionRevived(t *testing.T) {
	name := accName(t, "rev")
	const address = "samsungcloudplatformv2_kms_key.key"
	var state *terraform.State
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{
				Config: accKey("key", name, ""),
				Check:  resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(address, "state", "Active"), remember(&state)),
			},
			{
				PreConfig: deleteOutside(t, address, false, &state),
				Config:    accKey("key", name, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "state", "Active"),
					serverKey(t, address, notScheduled("Active")),
					remember(&state),
				),
			},
			{
				PreConfig: deleteOutside(t, address, false, &state),
				Config:    accKey("key", name, `  state = "Stop"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "state", "Stop"),
					serverKey(t, address, notScheduled("Stop")),
				),
			},
		},
	})
}

// KMS-002, KMS-003: a name in use is rejected before the key is created, and an immediately deleted key's name
// can be used again at once.
func TestAccKmsKeyNameRules(t *testing.T) {
	name := accName(t, "dup")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{Config: accKey("first", name, "")},
			{
				Config:      accKey("first", name, "") + accKey("second", name, ""),
				ExpectError: regexp.MustCompile(`already\s+has\s+the\s+name`),
			},
			{Config: `locals {}`},
			{
				Config: accKey("again", name, ""),
				Check:  resource.TestCheckResourceAttr("samsungcloudplatformv2_kms_key.again", "name", name),
			},
		},
	})
}

// KMS-002: create_before_destroy cannot keep the name, because the old key still holds it.
func TestAccKmsKeyCreateBeforeDestroySameName(t *testing.T) {
	name := accName(t, "cbd")
	lifecycle := "  lifecycle {\n    create_before_destroy = true\n  }"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{Config: accKey("key", name, lifecycle)},
			{
				Config:      rsa(accKey("key", name, lifecycle)),
				ExpectError: regexp.MustCompile(`already\s+has\s+the\s+name\s+"` + regexp.QuoteMeta(name) + `"`),
			},
		},
	})
}

// KMS-004: name, purpose and key_type have no update API; changing them replaces the key.
func TestAccKmsKeyImmutableFieldsReplace(t *testing.T) {
	name := accName(t, "imm")
	const address = "samsungcloudplatformv2_kms_key.key"
	var previousID string
	checkID := func(replaced bool) resource.TestCheckFunc {
		return func(state *terraform.State) error {
			key, ok := state.RootModule().Resources[address]
			if !ok || key.Primary == nil || key.Primary.ID == "" {
				return fmt.Errorf("%s has no remote key ID", address)
			}
			currentID := key.Primary.ID
			if key.Primary.Attributes["id"] != currentID {
				return fmt.Errorf("%s id attribute differs from its resource ID", address)
			}
			if replaced && currentID == previousID {
				return fmt.Errorf("%s replacement retained the previous remote ID", address)
			}
			previousID = currentID
			return nil
		}
	}
	replace := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate),
		plancheck.ExpectUnknownValue(address, tfjsonpath.New("id")),
	}}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{Config: accKey("key", name, ""), Check: checkID(false)},
			// Every immutable field must plan an unknown ID and create a distinct remote key.
			{Config: rsa(accKey("key", name, "")), ConfigPlanChecks: replace, Check: checkID(true)},
			{Config: rsa(accKey("key", name+"n", "")), ConfigPlanChecks: replace, Check: checkID(true)},
			{Config: rsa(accKey("key", name+"n", `  key_type = "basic"`)), ConfigPlanChecks: replace, Check: checkID(true)},
		},
	})
}

func rsa(cfg string) string { return strings.Replace(cfg, `"aes256-gcm96"`, `"rsa-2048"`, 1) }

// KMS-012: rotation settings of a basic key cannot change.
func TestAccKmsKeyBasicRotationRejected(t *testing.T) {
	name := accName(t, "bas")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{Config: accKey("key", name, `  key_type = "basic"`)},
			{
				Config:      strings.Replace(strings.Replace(accKey("key", name, `  key_type = "basic"`), `"N"`, `"Y"`, 1), "rotate_cycle = 0", "rotate_cycle = 30", 1),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`only\s+advanced\s+keys\s+accept\s+rotation\s+changes`),
			},
		},
	})
}

// KMS-023: deleting the key drops its ciphertexts from the state, so Terraform encrypts again.
func TestAccKmsCiphertextKeyDeleted(t *testing.T) {
	name := accName(t, "ctd")
	const address = "samsungcloudplatformv2_kms_key.key"
	cfg := accKey("key", name, "") + `
data "samsungcloudplatformv2_kms_ciphertext" "secret" {
  key_id    = samsungcloudplatformv2_kms_key.key.id
  plaintext = "quality gate"
}
`
	var state *terraform.State
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{Config: cfg, Check: remember(&state)},
			{
				PreConfig: deleteOutside(t, address, true, &state),
				Config:    cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionCreate),
				}},
				Check: resource.TestCheckResourceAttrPair("data.samsungcloudplatformv2_kms_ciphertext.secret", "key_id", address, "id"),
			},
		},
	})
}

// KMS-024, KMS-054: encryption needs an Active key of a purpose that encrypts; the provider says so
// at plan time instead of the server's 404 or 400.
func TestAccKmsCiphertextUnusableKey(t *testing.T) {
	keys := strings.Replace(accKey("hmac", accName(t, "hm"), ""), `"aes256-gcm96"`, `"hmac"`, 1) +
		accKey("stopped", accName(t, "st"), `  state = "Stop"`) + accKey("ok", accName(t, "ok"), "")
	ciphertext := func(key string) string {
		return fmt.Sprintf(`
data "samsungcloudplatformv2_kms_ciphertext" "secret" {
  key_id    = samsungcloudplatformv2_kms_key.%s.id
  plaintext = "quality gate"
}
`, key)
	}
	purpose := regexp.MustCompile(`purpose\s+hmac,\s+which\s+cannot\s+encrypt\s+or\s+decrypt`)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{Config: keys + ciphertext("ok")},
			// A new ciphertext on an hmac key.
			{Config: keys + ciphertext("ok") + strings.Replace(ciphertext("hmac"), `"secret"`, `"other"`, 1), PlanOnly: true, ExpectError: purpose},
			// An existing ciphertext moved to an hmac key (a replacement: its create is planned without the old state).
			{Config: keys + ciphertext("hmac"), PlanOnly: true, ExpectError: purpose},
			{
				Config: keys + ciphertext("ok") + `
data "samsungcloudplatformv2_kms_ciphertext" "stopped" {
  key_id    = samsungcloudplatformv2_kms_key.stopped.id
  plaintext = "quality gate"
}
`,
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`is\s+Stop;\s+encryption\s+and\s+decryption\s+need\s+an\s+Active\s+key`),
			},
		},
	})
}

// KMS-028: the kms_keys name filter matches substrings.
func TestAccKmsKeysNameMatchesSubstring(t *testing.T) {
	short, long := accName(t, "sub"), accName(t, "subx")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{Config: accKey("short", short, "") + accKey("long", long, "")},
			{
				Config: accKey("short", short, "") + accKey("long", long, "") + fmt.Sprintf(`
data "samsungcloudplatformv2_kms_keys" "by_name" {
  name = %q
}
`, short),
				Check: resource.TestCheckResourceAttr("data.samsungcloudplatformv2_kms_keys.by_name", "keys.#", "2"),
			},
		},
	})
}

// KMS-042: a private ACL resource that is not a Virtual Server of the account is refused.
func TestAccKmsKeyPrivateAclUnknownResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{
				Config:      accKey("key", accName(t, "acl"), "  private_acl_enabled      = true\n  private_acl_resource_ids = [\"00000000000000000000000000000000\"]"),
				ExpectError: regexp.MustCompile(`is\s+not\s+exist\s+on\s+the\s+Virtual\s+Server`),
			},
		},
	})
}

// KMS-047: createKey stores the private ACL in the same request.
func TestAccKmsKeyCreateWithPrivateAcl(t *testing.T) {
	const address = "samsungcloudplatformv2_kms_key.key"
	cfg := `
data "samsungcloudplatformv2_virtualserver_servers" "active" {
  state = "ACTIVE"
}

locals {
  candidates = sort(data.samsungcloudplatformv2_virtualserver_servers.active.ids)
}

# count, not for_each: terraform-plugin-testing cannot read for_each data sources from the state.
data "samsungcloudplatformv2_virtualserver_server" "each" {
  count = length(local.candidates)
  id    = local.candidates[count.index]
}

locals {
  vm = [for i, id in local.candidates : id if data.samsungcloudplatformv2_virtualserver_server.each[i].server.product_offering == "virtual_server"][0]
}
`
	if selected := os.Getenv("QG_VAR_dependency_virtualserver_id"); selected != "" {
		cfg = fmt.Sprintf(`
data "samsungcloudplatformv2_virtualserver_server" "prepared" {
  id = %q
}
locals {
  vm = data.samsungcloudplatformv2_virtualserver_server.prepared.server.id
}
`, selected)
	}
	cfg += accKey("key", accName(t, "pacl"), "  private_acl_enabled      = true\n  private_acl_resource_ids = [local.vm]")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "private_acl_enabled", "true"),
					resource.TestCheckResourceAttr(address, "private_acl_resource_ids.#", "1"),
					serverKey(t, address, func(k kms1d5.KeyIncludePrivateAclAndSrnV1Dot4) error {
						if !k.GetPrivateAclEnabled() || k.PrivateAclResources == nil {
							return fmt.Errorf("key %s has no private ACL on the server", k.Id)
						}
						return nil
					}),
				),
			},
		},
	})
}

// KMS-007, KMS-050: an aria key is created (KCMVP) and stored without rotation.
func TestAccKmsKeyAria(t *testing.T) {
	const address = "samsungcloudplatformv2_kms_key.key"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{
				Config: strings.Replace(accKey("key", accName(t, "aria"), ""), `"aes256-gcm96"`, `"aria"`, 1),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "purpose", "aria"),
					resource.TestCheckResourceAttr(address, "auto_rotate", "N"),
					resource.TestCheckResourceAttr(address, "rotate_cycle", "0"),
				),
			},
		},
	})
}

// KMS-001, KMS-009, KMS-041: input rules the provider rejects at plan time, and the description
// limit counted in characters.
func TestAccKmsKeyPlanRejects(t *testing.T) {
	name := accName(t, "rej")
	steps := []resource.TestStep{}
	for _, c := range []struct{ cfg, match string }{
		{accKey("key", "TFTESTUPPER", ""), `Invalid Attribute Value`},
		{accKey("key", "ab", ""), `Invalid Attribute Value`},
		{strings.Replace(accKey("key", name, ""), "quality gate acceptance test", strings.Repeat("d", 101), 1), `Invalid Attribute Value`},
		{accKey("key", name, "  private_acl_enabled      = true\n  private_acl_resource_ids = []"), `Missing private ACL resources`},
		{accKey("key", name, "  private_acl_enabled      = false\n  private_acl_resource_ids = [\"00000000000000000000000000000000\"]"), `Unexpected private ACL resources`},
		{strings.Replace(accKey("key", name, ""), "quality gate acceptance test", strings.Repeat("키", 101), 1), `Invalid Attribute Value`},
	} {
		steps = append(steps, resource.TestStep{Config: c.cfg, PlanOnly: true, ExpectError: regexp.MustCompile(c.match)})
	}
	// The limit counts characters like the server: 100 Korean characters (300 bytes) plan.
	steps = append(steps, resource.TestStep{
		Config:             strings.Replace(accKey("key", name, ""), "quality gate acceptance test", strings.Repeat("키", 100), 1),
		PlanOnly:           true,
		ExpectNonEmptyPlan: true,
	})
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: accProviders, Steps: steps})
}

// KMS-024: a key that the same apply activates (Stop to Active) can encrypt in that apply; the
// state is checked when the ciphertext is created, not at plan.
func TestAccKmsCiphertextKeyActivatedInSameApply(t *testing.T) {
	name := accName(t, "act")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             checkKeysGone(t),
		Steps: []resource.TestStep{
			{Config: accKey("key", name, `  state = "Stop"`)},
			{
				// The data source depends on the key, which has changes, so Terraform reads it at apply.
				Config: accKey("key", name, `  state = "Active"`) + `
data "samsungcloudplatformv2_kms_ciphertext" "secret" {
  key_id    = samsungcloudplatformv2_kms_key.key.id
  plaintext = "quality gate"
}

data "samsungcloudplatformv2_kms_secrets" "secret" {
  secret {
    name       = "s"
    key_id     = samsungcloudplatformv2_kms_key.key.id
    ciphertext = data.samsungcloudplatformv2_kms_ciphertext.secret.ciphertext
  }
}
`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("samsungcloudplatformv2_kms_key.key", "state", "Active"),
					resource.TestCheckResourceAttrSet("data.samsungcloudplatformv2_kms_ciphertext.secret", "ciphertext"),
					resource.TestCheckResourceAttr("data.samsungcloudplatformv2_kms_secrets.secret", "plaintext.s", "quality gate"),
				),
			},
		},
	})
}

// KMS-051: KMS creates the key even when Resource Manager refuses its tags (measured on dev3
// 2026-10-14 with a '#' value, which KMS accepted and Resource Manager refused). The provider now
// refuses every tag Resource Manager refuses at plan time: characters, lengths in characters and
// at most 50 tags. A Resource Manager outage after create is left to afterCreate (unit test).
func TestAccKmsKeyTagRulesAtPlan(t *testing.T) {
	name := accName(t, "tag")
	var many []string
	for i := 0; i < 51; i++ {
		many = append(many, fmt.Sprintf("    k%02d = \"v\"", i))
	}
	steps := []resource.TestStep{}
	for _, c := range []struct{ tags, match string }{
		{"    qg = \"bad#value\"", `may\s+contain\s+only`},
		{strings.Join(many, "\n"), `at\s+most\s+50`},
		{"    qg = null", `null\s+value`},
	} {
		steps = append(steps, resource.TestStep{Config: accKey("key", name, "  tags = {\n"+c.tags+"\n  }"), PlanOnly: true, ExpectError: regexp.MustCompile(c.match)})
	}
	// 256 Korean characters (768 bytes) is a valid value.
	steps = append(steps, resource.TestStep{
		Config:             accKey("key", name, "  tags = {\n    팀 = \""+strings.Repeat("키", 256)+"\"\n  }"),
		PlanOnly:           true,
		ExpectNonEmptyPlan: true,
	})
	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: accProviders, Steps: steps})
}

// KMS-026: an SCP-managed key of the account (made by another SCP service) cannot be managed; the
// plan stops with the Provider's managed_type diagnostic. The import is planned only, so the key
// is never in a state to destroy. showKey returns current_version of an SCP-managed key as a string
// ("1"; scp-security kms_key_details_service make_next_rotate_date_from_vault_response, measured
// on dev3 2026-10-14; user keys get an integer, also after rotateKey). A decode failure does not
// establish that the Provider rejected the import and must fail this test. ModifyPlan rejection is
// tested separately in the unit test.
func TestAccKmsKeyScpManagedImportRejected(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("acceptance test (TF_ACC)")
	}
	page, _, err := accSDK(t).KmsV1ManagedKmsTransitConsoleApiAPI.ListManagedKeys(context.Background()).Execute()
	if err != nil {
		t.Fatalf("list SCP-managed keys: %v", err)
	}
	var id string
	for _, k := range page.Keys {
		if k.GetState() == "Active" {
			id = k.Id
			break
		}
	}
	if id == "" {
		t.Fatal("the account has no Active SCP-managed key to import (create one with an SCP service, for example Secrets Manager)")
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
import {
  to = samsungcloudplatformv2_kms_key.managed
  id = %q
}
`, id) + accKey("managed", accName(t, "mgd"), ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`managed_type\s+=\s+scp`),
			},
		},
	})
}

// KMS-044 is excluded and unverified: reproducing stale VM ACL rows requires
// deleting a Virtual Server. VM dependencies are lookup-only in this scope.

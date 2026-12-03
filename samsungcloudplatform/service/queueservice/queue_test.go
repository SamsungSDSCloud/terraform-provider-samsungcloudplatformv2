package queueservice_test

// Acceptance tests (TF_ACC=1) against a real account. They read the provider settings and the
// credentials from ~/.scpconf; clear SCP_TF_* first so the tests and the sweeper see the same account.
//
//	TF_ACC=1 go test ./samsungcloudplatform/service/queueservice/ -run TestAcc -v
//	go test ./samsungcloudplatform/service/queueservice/ -sweep=<region> -sweep-run=samsungcloudplatformv2_queueservice_queue

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/resourcemanager"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const (
	testAccQueueResourceType = "samsungcloudplatformv2_queueservice_queue"
	testAccQueueName         = testAccQueueResourceType + ".test"
	// Every queue the tests create carries this tag. The queue list API returns only queue URLs (no
	// ids), so the sweeper finds the test queues through the tag in ResourceManager.
	testAccSweeperTagKey   = "test-acc-sweeper"
	testAccSweeperTagValue = "queueservice"
	testAccNamePrefix      = "test-acc"
)

func testAccQueueProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"samsungcloudplatformv2": providerserver.NewProtocol6WithError(samsungcloudplatform.NewProvider("test")),
	}
}

func testAccQueueConfig(name, description string, visibilityTimeout int) string {
	return fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "test" {
  name                          = %q
  description                   = %q
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  visibility_timeout            = %d
  visibility_timeout_unit       = "second"
  tags = {
    %q = %q
  }
}
`, name, description, visibilityTimeout, testAccSweeperTagKey, testAccSweeperTagValue)
}

// TestAccQueueserviceQueueResourceTest is the lifecycle test: create, update, replace, import and delete.
func TestAccQueueserviceQueueResourceTest(t *testing.T) {
	// A different name for every run, with the prefix the sweeper looks for.
	name := acctest.RandomWithPrefix(testAccNamePrefix)
	// The id must change between the create step and the replace step.
	compareID := statecheck.CompareValue(compare.ValuesDiffer())
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccQueueProviderFactories(),
		CheckDestroy:             testAccCheckQueueDestroy, // 5. Delete: runs after the final destroy
		Steps: []resource.TestStep{
			{ // 1. Create: the state holds what the config wrote and what the API decided
				Config: testAccQueueConfig(name, "test-acc", 30),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(testAccQueueName, "name", name),
					resource.TestCheckResourceAttr(testAccQueueName, "description", "test-acc"),
					resource.TestCheckResourceAttr(testAccQueueName, "type", "Basic"),
					resource.TestCheckResourceAttr(testAccQueueName, "visibility_timeout", "30"),
					resource.TestCheckResourceAttr(testAccQueueName, "tags."+testAccSweeperTagKey, testAccSweeperTagValue),
					resource.TestCheckResourceAttrSet(testAccQueueName, "id"),
					resource.TestCheckResourceAttrSet(testAccQueueName, "queue_srn"),
					resource.TestCheckResourceAttrSet(testAccQueueName, "queue_url"),
					resource.TestCheckResourceAttrSet(testAccQueueName, "state"),
					resource.TestCheckResourceAttrSet(testAccQueueName, "created_at"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					compareID.AddStateValue(testAccQueueName, tfjsonpath.New("id")),
				},
			},
			// Idempotency: after every step, plugin-testing runs a plan and fails if it is not empty.
			{ // 2. Update: description and visibility_timeout are updated in place
				Config: testAccQueueConfig(name, "test-acc updated", 60),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccQueueName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(testAccQueueName, "description", "test-acc updated"),
					resource.TestCheckResourceAttr(testAccQueueName, "visibility_timeout", "60"),
				),
			},
			{ // 3. Replace: name has RequiresReplace, so a new queue is created
				Config: testAccQueueConfig(name+"-new", "test-acc updated", 60),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccQueueName, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.TestCheckResourceAttr(testAccQueueName, "name", name+"-new"),
				ConfigStateChecks: []statecheck.StateCheck{
					compareID.AddStateValue(testAccQueueName, tfjsonpath.New("id")),
				},
			},
			{ // 4. Import: the imported state is the same as the state made by apply
				Config:            testAccQueueConfig(name+"-new", "test-acc updated", 60),
				ResourceName:      testAccQueueName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{ // 5. The plan right after the import is empty
				Config:          testAccQueueConfig(name+"-new", "test-acc updated", 60),
				ResourceName:    testAccQueueName,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
			},
		},
	})
}

// TestAccQueueserviceQueueResourceDriftTest checks that changes made outside Terraform show up in the plan:
// a changed description is restored in place, and a deleted queue is created again.
func TestAccQueueserviceQueueResourceDriftTest(t *testing.T) {
	name := acctest.RandomWithPrefix(testAccNamePrefix)
	cfg := testAccQueueConfig(name, "test-acc", 30)
	var id string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccQueueProviderFactories(),
		CheckDestroy:             testAccCheckQueueDestroy,
		Steps: []resource.TestStep{
			{ // 1. Create and keep the id
				Config: cfg,
				Check: func(s *terraform.State) error {
					id = s.RootModule().Resources[testAccQueueName].Primary.ID
					return nil
				},
			},
			{ // 2. Change the description outside Terraform: the plan must show the change
				PreConfig: func() {
					inst, err := SharedClientForRegion("")
					if err != nil {
						t.Fatal(err)
					}
					if err := inst.Client.Queueservice.UpdateQueueDescription(context.Background(), id, "changed outside terraform"); err != nil {
						t.Fatal(err)
					}
				},
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{ // 3. Apply the same config: the description is restored in place
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccQueueName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr(testAccQueueName, "description", "test-acc"),
			},
			{ // 4. Delete the queue outside Terraform: Read drops it (404) and the plan creates it again
				PreConfig: func() {
					inst, err := SharedClientForRegion("")
					if err != nil {
						t.Fatal(err)
					}
					if _, err := inst.Client.Queueservice.DeleteQueue(context.Background(), id); err != nil {
						t.Fatal(err)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(testAccQueueName, plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})
}

func testAccQueueRedriveConfig(base string, withSource bool, maxReceiveCount int) string {
	cfg := fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "dlq" {
  name                          = %q
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  # A dead letter queue must allow its source; omitting the policy means denyAll.
  redrive_allow_policy = {
    redrive_permission = "allowAll"
  }
  tags = {
    %q = %q
  }
}
`, base+"-dlq", testAccSweeperTagKey, testAccSweeperTagValue)
	if withSource {
		cfg += fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "src" {
  name                          = %q
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  redrive_policy = {
    dead_letter_target_srn = samsungcloudplatformv2_queueservice_queue.dlq.queue_srn
    max_receive_count      = %d
  }
  tags = {
    %q = %q
  }
}
`, base+"-src", maxReceiveCount, testAccSweeperTagKey, testAccSweeperTagValue)
	}
	return cfg
}

// TestAccQueueserviceQueueRedriveTest covers a source queue and its dead letter queue in one config:
// attach, change max_receive_count in place, and remove the source while the dead letter queue stays.
func TestAccQueueserviceQueueRedriveTest(t *testing.T) {
	base := acctest.RandomWithPrefix(testAccNamePrefix)
	const dlq = testAccQueueResourceType + ".dlq"
	const src = testAccQueueResourceType + ".src"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccQueueProviderFactories(),
		CheckDestroy:             testAccCheckQueueDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccQueueRedriveConfig(base, true, 3),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(src, "redrive_policy.dead_letter_target_srn", dlq, "queue_srn"),
					resource.TestCheckResourceAttr(src, "redrive_policy.max_receive_count", "3"),
					resource.TestCheckResourceAttr(dlq, "redrive_allow_policy.redrive_permission", "allowAll"),
				),
			},
			{
				Config: testAccQueueRedriveConfig(base, true, 5),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(src, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr(src, "redrive_policy.max_receive_count", "5"),
			},
			{
				// The source queue is removed while the dead letter queue is kept.
				Config: testAccQueueRedriveConfig(base, false, 0),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(src, plancheck.ResourceActionDestroy),
					},
				},
				Check: resource.TestCheckResourceAttr(dlq, "name", base+"-dlq"),
			},
		},
	})
}

// TestAccQueueserviceQueueDataSourceTest creates the queue in the same config and looks it up:
// the result matches the resource, and a tag filter the queue does not satisfy leaves queue null.
func TestAccQueueserviceQueueDataSourceTest(t *testing.T) {
	name := acctest.RandomWithPrefix(testAccNamePrefix)
	const ds = "data." + testAccQueueResourceType + ".test"
	withFilter := func(value string) string {
		return testAccQueueConfig(name, "test-acc", 30) + fmt.Sprintf(`
data "samsungcloudplatformv2_queueservice_queue" "test" {
  id   = samsungcloudplatformv2_queueservice_queue.test.id
  tags = {
    %q = %q
  }
}
`, testAccSweeperTagKey, value)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccQueueProviderFactories(),
		CheckDestroy:             testAccCheckQueueDestroy,
		Steps: []resource.TestStep{
			{
				Config: withFilter(testAccSweeperTagValue),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(ds, "queue.id", testAccQueueName, "id"),
					resource.TestCheckResourceAttrPair(ds, "queue.name", testAccQueueName, "name"),
					resource.TestCheckResourceAttrPair(ds, "queue.queue_srn", testAccQueueName, "queue_srn"),
					resource.TestCheckResourceAttr(ds, "queue.tags."+testAccSweeperTagKey, testAccSweeperTagValue),
				),
			},
			{
				Config: withFilter("other"),
				Check:  resource.TestCheckNoResourceAttr(ds, "queue.id"),
			},
		},
	})
}

// testAccCheckQueueDestroy reads every queue of the last state. Each must be gone (404).
func testAccCheckQueueDestroy(s *terraform.State) error {
	inst, err := SharedClientForRegion("")
	if err != nil {
		return err
	}
	for _, rs := range s.RootModule().Resources {
		if rs.Type != testAccQueueResourceType {
			continue
		}
		_, status, err := inst.Client.Queueservice.GetQueue(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("queue %s still exists after destroy", rs.Primary.ID)
		}
		if status != http.StatusNotFound {
			return fmt.Errorf("unexpected error while checking queue %s: %v", rs.Primary.ID, err)
		}
	}
	return nil
}

func init() {
	resource.AddTestSweepers(testAccQueueResourceType, &resource.Sweeper{
		Name: testAccQueueResourceType,
		F:    sweepQueues,
	})
}

// sweepQueues deletes the queues left by failed or interrupted acceptance tests. The queue list API
// returns only queue URLs, so the test queues are found through their sweeper tag in ResourceManager;
// a queue is deleted only when its name also has the test prefix. Source queues go first because a
// dead letter queue may still be referenced by them; tags are removed before the queue, as Delete does.
func sweepQueues(region string) error {
	ctx := context.Background()
	inst, err := SharedClientForRegion(region)
	if err != nil {
		return fmt.Errorf("error getting client for region %s: %v", region, err)
	}
	tagged, err := inst.Client.ResourceManager.GetTagList(ctx, resourcemanager.TagDataSource{
		Key:   types.StringValue(testAccSweeperTagKey),
		Value: types.StringValue(testAccSweeperTagValue),
	})
	if err != nil {
		return fmt.Errorf("error listing queues tagged %s=%s: %v", testAccSweeperTagKey, testAccSweeperTagValue, err)
	}
	var sources, others []string
	for _, item := range tagged.Content {
		id := queueIDFromSRN(item.Srn)
		if id == "" {
			continue
		}
		show, status, err := inst.Client.Queueservice.GetQueue(ctx, id)
		if status == http.StatusNotFound {
			continue // already deleted; only its tag is left
		}
		if err != nil {
			return fmt.Errorf("error reading queue %s: %v", id, err)
		}
		// Delete only what the tests created.
		if !strings.HasPrefix(show.Name, testAccNamePrefix) {
			continue
		}
		if show.RedrivePolicy.DeadLetterTargetSrn != "" {
			sources = append(sources, id)
		} else {
			others = append(others, id)
		}
	}
	for _, id := range append(sources, others...) {
		if srn, err := tag.GetSRN(inst.Client, "queueservice", "queue", id, false); err == nil {
			if err := inst.Client.ResourceManager.DeleteResourceTags(ctx, srn); err != nil && !strings.HasPrefix(err.Error(), "404") {
				return fmt.Errorf("error deleting tags of queue %s: %v", id, err)
			}
		}
		if status, err := inst.Client.Queueservice.DeleteQueue(ctx, id); err != nil && status != http.StatusNotFound {
			return fmt.Errorf("error deleting queue %s: %v", id, err)
		}
	}
	return nil
}

// queueIDFromSRN returns the queue id of a Queue Service queue SRN
// ("srn:<offering>::<account>:<region>::queueservice:queue/<id>", plain or base64), or "" for other resources.
func queueIDFromSRN(srn string) string {
	const marker = "::queueservice:queue/"
	if !strings.Contains(srn, marker) {
		decoded, err := base64.StdEncoding.DecodeString(srn)
		if err != nil {
			return ""
		}
		srn = string(decoded)
	}
	i := strings.Index(srn, marker)
	if i < 0 {
		return ""
	}
	return srn[i+len(marker):]
}

func TestQueueIDFromSRN(t *testing.T) {
	plain := "srn:offering::acct:region::queueservice:queue/0123456789abcdef0123456789abcdef"
	cases := []struct{ srn, want string }{
		{plain, "0123456789abcdef0123456789abcdef"},
		{base64.StdEncoding.EncodeToString([]byte(plain)), "0123456789abcdef0123456789abcdef"},
		{"srn:offering::acct:region::vpc:vpc/abc", ""},
		{"not-an-srn", ""},
	}
	for _, c := range cases {
		if got := queueIDFromSRN(c.srn); got != c.want {
			t.Errorf("queueIDFromSRN(%q) = %q, want %q", c.srn, got, c.want)
		}
	}
}

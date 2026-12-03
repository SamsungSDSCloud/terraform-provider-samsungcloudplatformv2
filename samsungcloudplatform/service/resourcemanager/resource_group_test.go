package resourcemanager_test

import (
	"context"
	"fmt"
	sysuser "os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/resourcemanagerv1d1"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
	"github.com/hashicorp/terraform-plugin-framework/attr"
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

const resourceGroupName = "samsungcloudplatformv2_resourcemanager_resource_group.test"

var testAccProviders = map[string]func() (tfprotov6.ProviderServer, error){
	"samsungcloudplatformv2": providerserver.NewProtocol6WithError(samsungcloudplatform.NewProvider("test")),
}

// TestAccResourceGroupResourceTest is the life cycle test: create, update, replace, import and delete.
func TestAccResourceGroupResourceTest(t *testing.T) {
	// A different name for every run, with the prefix the sweeper looks for.
	name := acctest.RandomWithPrefix("test-acc")

	// The id must change between the create step and the replace step.
	compareID := statecheck.CompareValue(compare.ValuesDiffer())

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy:             testAccCheckResourceGroupDestroy, // 5. Delete: runs after the final destroy
		Steps: []resource.TestStep{
			{ // 1. Create: the state holds what the config wrote and what the API decided
				Config: testAccResourceGroupConfig(name, "test-acc"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceGroupName, "name", name),
					resource.TestCheckResourceAttr(resourceGroupName, "description", "test-acc"),
					resource.TestCheckResourceAttr(resourceGroupName, "resource_types.#", "1"),
					resource.TestCheckResourceAttr(resourceGroupName, "resource_types.0", "iam:policy"),
					resource.TestCheckResourceAttrSet(resourceGroupName, "id"),
					resource.TestCheckResourceAttrSet(resourceGroupName, "resource_group.created_at"),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					compareID.AddStateValue(resourceGroupName, tfjsonpath.New("id")),
				},
			},
			// Idempotency: after every step, plugin-testing runs a plan and fails if it is not empty.
			{ // 2. Update: description is updated in place
				Config: testAccResourceGroupConfig(name, "test-acc updated"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceGroupName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr(resourceGroupName, "description", "test-acc updated"),
			},
			{ // 3. Replace: name has RequiresReplace, so a new resource group is created
				Config: testAccResourceGroupConfig(name+"-new", "test-acc updated"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceGroupName, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.TestCheckResourceAttr(resourceGroupName, "name", name+"-new"),
				ConfigStateChecks: []statecheck.StateCheck{
					compareID.AddStateValue(resourceGroupName, tfjsonpath.New("id")),
				},
			},
			{ // 4. Import: the imported state is the same as the state made by apply
				Config:            testAccResourceGroupConfig(name+"-new", "test-acc updated"),
				ResourceName:      resourceGroupName,
				ImportState:       true,
				ImportStateVerify: true,
				// last_updated is set by Terraform on create and update. The API does not return it.
				ImportStateVerifyIgnore: []string{"last_updated"},
			},
			{ // 5. The plan right after the import is empty: plan with an import block must be a no-op import
				Config:          testAccResourceGroupConfig(name+"-new", "test-acc updated"),
				ResourceName:    resourceGroupName,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
			},
		},
	})
}

// TestAccResourceGroupResourceDriftTest checks that a change made outside Terraform shows up in the plan.
func TestAccResourceGroupResourceDriftTest(t *testing.T) {
	name := acctest.RandomWithPrefix("test-acc")
	cfg := testAccResourceGroupConfig(name, "test-acc")
	var id string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProviders,
		CheckDestroy:             testAccCheckResourceGroupDestroy,
		Steps: []resource.TestStep{
			{ // 1. Create and keep the id
				Config: cfg,
				Check: func(s *terraform.State) error {
					id = s.RootModule().Resources[resourceGroupName].Primary.ID
					return nil
				},
			},
			{ // 2. Change the description outside Terraform: the plan must show the change
				PreConfig: func() {
					inst, err := testAccClient()
					if err != nil {
						t.Fatal(err)
					}
					_, err = inst.Client.ResourceManagerV1Dot1.UpdateResourceGroup(context.Background(), id, resourcemanagerv1d1.ResourceGroupResource{
						Description:         types.StringValue("changed outside terraform"),
						ResourceTypes:       types.ListValueMust(types.StringType, []attr.Value{types.StringValue("iam:policy")}),
						GroupDefinitionTags: types.MapNull(types.StringType),
					})
					if err != nil {
						t.Fatal(err)
					}
				},
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{ // 3. Apply the same config: the value is restored in place
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceGroupName, plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
}

func testAccResourceGroupConfig(name, description string) string {
	return fmt.Sprintf(`
resource "samsungcloudplatformv2_resourcemanager_resource_group" "test" {
  name           = %q
  description    = %q
  resource_types = ["iam:policy"]
}
`, name, description)
}

// testAccCheckResourceGroupDestroy reads every resource group of the last state. Each must be gone (404).
func testAccCheckResourceGroupDestroy(s *terraform.State) error {
	inst, err := testAccClient()
	if err != nil {
		return err
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "samsungcloudplatformv2_resourcemanager_resource_group" {
			continue
		}

		_, err := inst.Client.ResourceManagerV1Dot1.GetResourceGroup(context.Background(), rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("resource group %s still exists after destroy", rs.Primary.ID)
		}
		if !strings.HasPrefix(err.Error(), "404") {
			return fmt.Errorf("unexpected error while checking resource group %s: %v", rs.Primary.ID, err)
		}
	}
	return nil
}

// testAccClient builds a client from ~/.scpconf, the same files the provider reads in the test.
func testAccClient() (client.Instance, error) {
	user, err := sysuser.Current()
	if err != nil {
		return client.Instance{}, err
	}

	providerConfig := config.ProviderConfig{}
	config.LoadServiceConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.ServiceConfigFile), &providerConfig)
	config.LoadCredentialsConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.CredentialConfigFile), &providerConfig)

	scpClient, err := client.NewSCPClient(&providerConfig)
	if err != nil {
		return client.Instance{}, fmt.Errorf("error creating SCP client: %w", err)
	}
	return client.Instance{Client: scpClient}, nil
}

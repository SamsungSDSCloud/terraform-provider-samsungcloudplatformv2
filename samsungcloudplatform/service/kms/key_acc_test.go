package kms_test

import (
	"fmt"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccKmsKeyResource(t *testing.T) {
	name := accName(t, "res")
	resourceName := "samsungcloudplatformv2_kms_key.test"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"samsungcloudplatformv2": providerserver.NewProtocol6WithError(samsungcloudplatform.NewProvider("test")),
		},
		Steps: []resource.TestStep{
			{
				Config: testAccKmsKeyConfig(name, "Y", 30, "transaction refactor regression", "Active"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "purpose", "aes256-gcm96"),
					resource.TestCheckResourceAttr(resourceName, "auto_rotate", "Y"),
					resource.TestCheckResourceAttr(resourceName, "rotate_cycle", "30"),
					resource.TestCheckResourceAttr(resourceName, "state", "Active"),
					resource.TestCheckResourceAttr(resourceName, "tags.%", "1"),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				// showKey rewrites the key on every read, so modified_at moves (measured on dev3, 2026-10-14).
				ImportStateVerifyIgnore: []string{"modified_at"},
			},
			{
				Config: testAccKmsKeyConfig(name, "N", 0, "transaction refactor updated", "Stop"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "auto_rotate", "N"),
					resource.TestCheckResourceAttr(resourceName, "rotate_cycle", "0"),
					resource.TestCheckResourceAttr(resourceName, "description", "transaction refactor updated"),
					resource.TestCheckResourceAttr(resourceName, "state", "Stop"),
				),
			},
		},
	})
}

func testAccKmsKeyConfig(name string, autoRotate string, rotateCycle int, description string, state string) string {
	return fmt.Sprintf(`
resource "samsungcloudplatformv2_kms_key" "test" {
  name         = %q
  purpose      = "aes256-gcm96"
  key_type     = "advanced"
  auto_rotate  = %q
  rotate_cycle = %d
  description  = %q
  state        = %q
  tags = {
    testscope = "transactionrefactor"
  }
}
`, name, autoRotate, rotateCycle, description, state)
}

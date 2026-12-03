// Window CMD: set TF_ACC=1 && go test -v -count=1 -timeout=30m ./samsungcloudplatform/service/vpn/vpngateway_test.go

// Prerequisites (must exist in the target account before running with TF_ACC=1):
//   - At least one ACTIVE Internet Gateway (the VPC of the first match is used).
//   - At least one RESERVED IGW public IP (associated with the VPC on creation).
//
// See selectVpcAndPublicipForTest for the lookup logic.

package vpn_test

import (
	"context"
	"fmt"
	"os"
	sysuser "os/user"
	"path/filepath"
	"testing"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/vpcv1d3"
	vpnclient "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/vpn"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// createdVpnGatewayId records the ID of the VPN gateway created during the test
// so the sweeper can delete it directly by ID.
var createdVpnGatewayId string

// -----------------------------------------------------------------------
// VPN Gateway test
// -----------------------------------------------------------------------

func TestAccVpnGatewayResource(t *testing.T) {
	if os.Getenv("TF_ACC") == "" {
		t.Skip("Acceptance tests skipped unless TF_ACC is set")
	}

	const resourceName = "samsungcloudplatformv2_vpn_vpn_gateway.vgw"

	name := testVpnGatewayResourceName("vgw")

	// Query a VPC with an ACTIVE Internet Gateway and a usable public IP
	// before the test executes.
	inst, err := vpnTestClient()
	if err != nil {
		t.Fatalf("error getting client: %v", err)
	}

	vpcId, ipId, ipAddress, err := selectVpcAndPublicipForTest(inst)
	if err != nil {
		t.Fatalf("no suitable VPC/public IP found for test: %v", err)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"samsungcloudplatformv2": providerserver.NewProtocol6WithError(samsungcloudplatform.NewProvider("test")),
		},
		Steps: []resource.TestStep{
			{ // step1. create with description = null
				PreConfig: func() { t.Log("[CREATE] creating VPN gateway with null description") },
				Config: testAccVpnGatewayConfig(vpnGatewayParams{
					name:      name,
					vpcId:     vpcId,
					ipId:      ipId,
					ipAddress: ipAddress,
					nullDesc:  true,
				}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "description", ""),
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "ip_type", "PUBLIC"),
					captureVpnGatewayId(resourceName),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{ // step2. update description
				PreConfig: func() { t.Log("[UPDATE] changing description") },
				Config: testAccVpnGatewayConfig(vpnGatewayParams{
					name:        name,
					description: "updated description",
					vpcId:       vpcId,
					ipId:        ipId,
					ipAddress:   ipAddress,
				}),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "description", "updated description"),
					resource.TestCheckResourceAttr(resourceName, "ip_type", "PUBLIC"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
			{ // step3. import state check
				PreConfig:               func() { t.Log("[IMPORT] importing by ID") },
				Config:                  testAccVpnGatewayConfig(vpnGatewayParams{name: name, description: "updated description", vpcId: vpcId, ipId: ipId, ipAddress: ipAddress}),
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"tags"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[resourceName]
					if !ok {
						return "", fmt.Errorf("resource not found: %s", resourceName)
					}
					return rs.Primary.ID, nil
				},
			},
		},
	})
}

// -----------------------------------------------------------------------
// Config helpers
// -----------------------------------------------------------------------

type vpnGatewayParams struct {
	name        string
	description string
	vpcId       string
	ipId        string
	ipAddress   string
	nullDesc    bool // when true, emit description = null instead of a literal
}

// testAccVpnGatewayConfig builds the VPN gateway config from literal values
// carried in params (no data sources), so there is no drift across refreshes.
func testAccVpnGatewayConfig(p vpnGatewayParams) string {
	descClause := fmt.Sprintf("description = %q", p.description)
	if p.nullDesc {
		descClause = "description = null"
	}

	return fmt.Sprintf(`
		resource "samsungcloudplatformv2_vpn_vpn_gateway" "vgw" {
			name        = %q
			%s
			vpc_id      = %q
			ip_id       = %q
			ip_address  = %q
			ip_type     = "PUBLIC"
		}
	`, p.name, descClause, p.vpcId, p.ipId, p.ipAddress)
}

// -----------------------------------------------------------------------
// Pre-test queries
// -----------------------------------------------------------------------

// selectVpcAndPublicipForTest returns the VPC of the first ACTIVE Internet
// Gateway together with the first RESERVED IGW public IP. The VPN gateway API
// requires an Internet Gateway on the VPC. The public IP is not filtered by
// VPC because it is only associated with the VPC once the VPN gateway is
// created.
func selectVpcAndPublicipForTest(inst client.Instance) (vpcId, ipId, ipAddress string, err error) {
	igwResp, err := inst.Client.VpcV1Dot3.ListInternetGateways(context.Background(), vpcv1d3.InternetGatewayDataSource{
		State: types.StringValue("ACTIVE"),
		Size:  types.Int32Value(1),
	})
	if err != nil {
		return "", "", "", fmt.Errorf("error listing Internet Gateways: %v", err)
	}

	if igwResp == nil || len(igwResp.InternetGateways) == 0 {
		return "", "", "", fmt.Errorf("no ACTIVE Internet Gateway found; please create one before running this test")
	}

	vpcId = igwResp.InternetGateways[0].VpcId

	ipResp, err := inst.Client.VpcV1Dot3.ListPublicips(context.Background(), vpcv1d3.PublicipDataSource{
		State: types.StringValue("RESERVED"),
		Type:  types.StringValue("IGW"),
		Size:  types.Int32Value(1),
	})
	if err != nil {
		return "", "", "", fmt.Errorf("error listing public IPs: %v", err)
	}

	if ipResp == nil || len(ipResp.Publicips) == 0 {
		return "", "", "", fmt.Errorf("no RESERVED IGW public IP found; please reserve one before running this test")
	}

	return vpcId, ipResp.Publicips[0].Id, ipResp.Publicips[0].IpAddress, nil
}

// -----------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------

// testVpnGatewayResourceName returns a unique name for each test run to avoid
// conflicts with leaked resources from previous runs. The name must not
// contain "-" (not allowed by the VPN gateway API).
func testVpnGatewayResourceName(prefix string) string {
	return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano()%1000000)
}

// vpnTestClient creates an SCP client for VPN test operations.
func vpnTestClient() (client.Instance, error) {
	providerConfig := config.ProviderConfig{}
	user, _ := sysuser.Current()

	config.LoadServiceConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.ServiceConfigFile), &providerConfig)
	config.LoadCredentialsConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.CredentialConfigFile), &providerConfig)

	scpClient, err := client.NewSCPClient(&providerConfig)
	if err != nil {
		return client.Instance{}, fmt.Errorf("error creating SCP client: %v", err)
	}

	return client.Instance{Client: scpClient}, nil
}

// captureVpnGatewayId reads the created resource ID from state and stores it
// for the sweeper.
func captureVpnGatewayId(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found: %s", resourceName)
		}
		createdVpnGatewayId = rs.Primary.ID
		return nil
	}
}

func init() {
	resource.AddTestSweepers("samsungcloudplatformv2_vpn_vpn_gateway", &resource.Sweeper{
		Name: "samsungcloudplatformv2_vpn_vpn_gateway",
		F:    sweepVpnGateway,
	})
}

func sweepVpnGateway(_ string) error {
	if createdVpnGatewayId == "" {
		return nil
	}

	inst, err := vpnTestClient()
	if err != nil {
		return fmt.Errorf("error getting client: %v", err)
	}

	if err := inst.Client.Vpn.DeleteVpnGateway(context.Background(), createdVpnGatewayId); err != nil {
		return fmt.Errorf("error deleting VPN gateway %s: %v", createdVpnGatewayId, err)
	}

	return nil
}

// TestVpnGatewayAttributeTypes is a unit test that verifies the VpnGateway
// model exposes all expected attribute type keys.
func TestVpnGatewayAttributeTypes(t *testing.T) {
	t.Log("[UNIT] verifying VpnGateway model attribute types")
	v := vpnclient.VpnGateway{}
	types := v.AttributeTypes()

	expectedKeys := []string{
		"account_id", "created_at", "created_by", "description",
		"id", "ip_address", "ip_id", "ip_type",
		"modified_at", "modified_by", "name", "state",
		"vpc_id", "vpc_name",
	}

	if len(types) != len(expectedKeys) {
		t.Fatalf("expected %d attribute types, got %d", len(expectedKeys), len(types))
	}

	for _, key := range expectedKeys {
		if _, ok := types[key]; !ok {
			t.Errorf("missing attribute type for %q", key)
		}
	}
}

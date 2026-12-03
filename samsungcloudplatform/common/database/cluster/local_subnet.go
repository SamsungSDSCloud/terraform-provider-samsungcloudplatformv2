package cluster

import (
	"context"
	"fmt"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/vpcv1d3"
	vpc "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/vpc/1.3"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// PreflightValidateLocalSubnet checks local_subnet_id before an HA cluster is
// created, saving the minutes a create takes to fail: the subnet must be LOCAL,
// in the same VPC as subnet_id, and that VPC must be in a Public Zone.
// Lookup failures are skipped (the create API validates again); only a wrong
// type/VPC/zone is an error. Non-HA or unset/unknown values are not checked.
func PreflightValidateLocalSubnet(ctx context.Context, clients *client.SCPClient, haEnabled types.Bool, subnetId, localSubnetId types.String) error {
	if !haEnabled.ValueBool() || localSubnetId.IsNull() || localSubnetId.IsUnknown() || localSubnetId.ValueString() == "" ||
		subnetId.IsNull() || subnetId.IsUnknown() {
		return nil
	}
	found := lookupSubnets(ctx, clients.VpcV1Dot3, subnetId.ValueString(), localSubnetId.ValueString())
	if found == nil {
		return nil
	}
	local, subnet, vpcResp := found.local, found.subnet, found.vpc

	if string(local.Subnet.Type) != "LOCAL" {
		return fmt.Errorf("local_subnet_id (%s) must be a LOCAL-type subnet, got type %q",
			localSubnetId.ValueString(), string(local.Subnet.Type))
	}
	if local.Subnet.VpcId != subnet.Subnet.VpcId {
		return fmt.Errorf("local_subnet_id (%s) must be in the same VPC as subnet_id (%s): local VPC %q != subnet VPC %q",
			localSubnetId.ValueString(), subnetId.ValueString(), local.Subnet.VpcId, subnet.Subnet.VpcId)
	}
	zoneTypePtr := vpcResp.Vpc.ZoneType.Get()
	if zoneTypePtr == nil || *zoneTypePtr != "PUBLIC" {
		zoneType := "<empty>"
		if zoneTypePtr != nil {
			zoneType = *zoneTypePtr
		}
		return fmt.Errorf("VPC (%s) must be in a Public Zone (zone_type=\"PUBLIC\"), got zone_type %q",
			local.Subnet.VpcId, zoneType)
	}
	return nil
}

// subnetLookup holds what PreflightValidateLocalSubnet checks.
type subnetLookup struct {
	local, subnet *vpc.SubnetShowResponseV1Dot3
	vpc           *vpc.VpcShowResponseV1Dot3
}

// lookupSubnets reads the local subnet, the subnet and the VPC of the local
// subnet. It returns nil if any lookup fails; the preflight check is then
// skipped.
func lookupSubnets(ctx context.Context, vpcClient *vpcv1d3.Client, subnetId, localSubnetId string) *subnetLookup {
	local, err := vpcClient.GetSubnet(ctx, localSubnetId)
	if err != nil || local == nil {
		return nil
	}
	subnet, err := vpcClient.GetSubnet(ctx, subnetId)
	if err != nil || subnet == nil {
		return nil
	}
	vpcResp, err := vpcClient.GetVpc(ctx, local.Subnet.VpcId)
	if err != nil || vpcResp == nil {
		return nil
	}
	return &subnetLookup{local: local, subnet: subnet, vpc: vpcResp}
}

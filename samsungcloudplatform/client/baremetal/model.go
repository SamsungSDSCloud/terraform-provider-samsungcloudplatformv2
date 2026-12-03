package baremetal

import (
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/filter"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

const ServiceType = "scp-baremetal"

type BaremetalDataSourceIds struct {
	Ids        []types.String  `tfsdk:"ids"`
	Ip         types.String    `tfsdk:"policy_ip"`
	ServerName types.String    `tfsdk:"server_name"`
	State      types.String    `tfsdk:"state"`
	VpcId      types.String    `tfsdk:"vpc_id"`
	Filter     []filter.Filter `tfsdk:"filter"`
}

type BaremetalDataSource struct {
	AccountId          types.String `tfsdk:"account_id"`
	CreatedAt          types.String `tfsdk:"created_at"`
	CreatedBy          types.String `tfsdk:"created_by"`
	HyperThreadingUse  types.Bool   `tfsdk:"hyper_threading_use"`
	Id                 types.String `tfsdk:"id"`
	ImageId            types.String `tfsdk:"image_id"`
	ImageVersion       types.String `tfsdk:"image_version"`
	InitScript         types.String `tfsdk:"init_script"`
	LocalSubnetInfo    types.List   `tfsdk:"local_subnet_info"`
	LockEnabled        types.Bool   `tfsdk:"lock_enabled"`
	ModifiedAt         types.String `tfsdk:"modified_at"`
	ModifiedBy         types.String `tfsdk:"modified_by"`
	OsType             types.String `tfsdk:"os_type"`
	PlacementGroupName types.String `tfsdk:"placement_group_name"`
	ProductTypeId      types.String `tfsdk:"product_type_id"`
	RegionId           types.String `tfsdk:"region_id"`
	RootAccount        types.String `tfsdk:"root_account"`
	ServerName         types.String `tfsdk:"server_name"`
	ServerRole         types.String `tfsdk:"server_role"`
	ServerType         types.String `tfsdk:"server_type"`
	State              types.String `tfsdk:"state"`
	SubnetInfo         types.List   `tfsdk:"subnet_info"`
	TimeZone           types.String `tfsdk:"time_zone"`
	UseLocalSubnet     types.Bool   `tfsdk:"use_local_subnet"`
	VpcId              types.String `tfsdk:"vpc_id"`
	Zone               types.String `tfsdk:"zone"`
}

type LocalSubnetInfoType struct {
	basetypes.ObjectType
}

type LocalSubnetInfo struct {
	InterfaceName       types.String `tfsdk:"interface_name"`
	LocalSubnetId       types.String `tfsdk:"local_subnet_id"`
	PolicyLocalSubnetIp types.String `tfsdk:"policy_local_subnet_ip"`
	State               types.String `tfsdk:"state"`
	SubnetRoleType      types.String `tfsdk:"subnet_role_type"`
	VlanId              types.String `tfsdk:"vlan_id"`
	VniRoleName         types.String `tfsdk:"vni_role_name"`
	state               attr.ValueState
}

func (v LocalSubnetInfo) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"interface_name":         types.StringType,
		"local_subnet_id":        types.StringType,
		"policy_local_subnet_ip": types.StringType,
		"state":                  types.StringType,
		"subnet_role_type":       types.StringType,
		"vlan_id":                types.StringType,
		"vni_role_name":          types.StringType,
	}
}

type SubnetInfo struct {
	IpAddress      types.String `tfsdk:"ip_address"`
	PrivateNatInfo types.Object `tfsdk:"private_nat_info"`
	PublicNatInfo  types.Object `tfsdk:"public_nat_info"`
	SubnetId       types.String `tfsdk:"subnet_id"`
	SubnetRoleType types.String `tfsdk:"subnet_role_type"`
}

func (v SubnetInfo) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"ip_address":       types.StringType,
		"private_nat_info": types.ObjectType{AttrTypes: PrivateNatInfoValue{}.AttributeTypes()},
		"public_nat_info":  types.ObjectType{AttrTypes: PublicNatInfoValue{}.AttributeTypes()},
		"subnet_id":        types.StringType,
		"subnet_role_type": types.StringType,
	}
}

type BaremetalResource struct {
	AccountId          types.String   `tfsdk:"account_id"`
	CreatedAt          types.String   `tfsdk:"created_at"`
	CreatedBy          types.String   `tfsdk:"created_by"`
	ImageId            types.String   `tfsdk:"image_id"`
	ImageVersion       types.String   `tfsdk:"image_version"`
	InitScript         types.String   `tfsdk:"init_script"`
	LockEnabled        types.Bool     `tfsdk:"lock_enabled"`
	ModifiedAt         types.String   `tfsdk:"modified_at"`
	ModifiedBy         types.String   `tfsdk:"modified_by"`
	OsType             types.String   `tfsdk:"os_type"`
	OsUserId           types.String   `tfsdk:"os_user_id"`
	OsUserPassword     types.String   `tfsdk:"os_user_password"`
	PlacementGroupName types.String   `tfsdk:"placement_group_name"`
	RegionId           types.String   `tfsdk:"region_id"`
	RootAccount        types.String   `tfsdk:"root_account"`
	ServerDetails      types.Map      `tfsdk:"server_details"`
	ServerRole         types.String   `tfsdk:"server_role"`
	Subnets            types.Map      `tfsdk:"subnets"`
	TimeZone           types.String   `tfsdk:"time_zone"`
	UsePlacementGroup  types.Bool     `tfsdk:"use_placement_group"`
	VpcId              types.String   `tfsdk:"vpc_id"`
	Tags               types.Map      `tfsdk:"tags"`
	Timeouts           timeouts.Value `tfsdk:"timeouts"`
}

type ServerDetails struct {
	Id                  types.String `tfsdk:"id"`
	LocalDiskPartitions types.List   `tfsdk:"local_disk_partitions"`
	LocalDiskType       types.String `tfsdk:"local_disk_type"`
	ServerTypeId        types.String `tfsdk:"server_type_id"`
	State               types.String `tfsdk:"state"`
	SubnetIps           types.Map    `tfsdk:"subnet_ips"`
	Zone                types.String `tfsdk:"zone"`
}

func (v ServerDetails) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                    types.StringType,
		"local_disk_partitions": types.ListType{ElemType: types.ObjectType{AttrTypes: LocalDiskPartition{}.AttributeTypes()}},
		"local_disk_type":       types.StringType,
		"server_type_id":        types.StringType,
		"state":                 types.StringType,
		"subnet_ips":            types.MapType{ElemType: types.ObjectType{AttrTypes: SubnetIp{}.AttributeTypes()}},
		"zone":                  types.StringType,
	}
}

type SubnetIp struct {
	IpAddress         types.String `tfsdk:"ip_address"`
	NatEnabled        types.Bool   `tfsdk:"nat_enabled"`
	NatIp             types.String `tfsdk:"nat_ip"`
	PublicIpAddressId types.String `tfsdk:"public_ip_address_id"`
}

func (v SubnetIp) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"ip_address":           types.StringType,
		"nat_enabled":          types.BoolType,
		"nat_ip":               types.StringType,
		"public_ip_address_id": types.StringType,
	}
}

type LocalDiskPartition struct {
	MountPoint    types.String `tfsdk:"mount_point"`
	PartitionName types.String `tfsdk:"partition_name"`
	PartitionSize types.Int32  `tfsdk:"partition_size"`
	PartitionType types.String `tfsdk:"partition_type"`
}

func (v LocalDiskPartition) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"mount_point":    types.StringType,
		"partition_name": types.StringType,
		"partition_size": types.Int32Type,
		"partition_type": types.StringType,
	}
}

// BaremetalResourceV0 is the v0 state model for StateUpgrader (server_details list, subnet_id).
type BaremetalResourceV0 struct {
	AccountId          types.String   `tfsdk:"account_id"`
	CreatedAt          types.String   `tfsdk:"created_at"`
	CreatedBy          types.String   `tfsdk:"created_by"`
	ImageId            types.String   `tfsdk:"image_id"`
	ImageVersion       types.String   `tfsdk:"image_version"`
	InitScript         types.String   `tfsdk:"init_script"`
	LockEnabled        types.Bool     `tfsdk:"lock_enabled"`
	ModifiedAt         types.String   `tfsdk:"modified_at"`
	ModifiedBy         types.String   `tfsdk:"modified_by"`
	NetworkId          types.String   `tfsdk:"network_id"`
	OsType             types.String   `tfsdk:"os_type"`
	OsUserId           types.String   `tfsdk:"os_user_id"`
	OsUserPassword     types.String   `tfsdk:"os_user_password"`
	PlacementGroupName types.String   `tfsdk:"placement_group_name"`
	RegionId           types.String   `tfsdk:"region_id"`
	RootAccount        types.String   `tfsdk:"root_account"`
	ServerDetails      types.List     `tfsdk:"server_details"`
	SubnetId           types.String   `tfsdk:"subnet_id"`
	TimeZone           types.String   `tfsdk:"time_zone"`
	UsePlacementGroup  types.Bool     `tfsdk:"use_placement_group"`
	VpcId              types.String   `tfsdk:"vpc_id"`
	Tags               types.Map      `tfsdk:"tags"`
	Timeouts           timeouts.Value `tfsdk:"timeouts"`
}

// ServerDetailsV0 is the v0 state model of server_details element.
type ServerDetailsV0 struct {
	BareMetalLocalSubnetId        types.String `tfsdk:"bare_metal_local_subnet_id"`
	BareMetalLocalSubnetIpAddress types.String `tfsdk:"bare_metal_local_subnet_ip_address"`
	BareMetalServerName           types.String `tfsdk:"bare_metal_server_name"`
	IpAddress                     types.String `tfsdk:"ip_address"`
	NatEnabled                    types.Bool   `tfsdk:"nat_enabled"`
	PublicIpAddressId             types.String `tfsdk:"public_ip_address_id"`
	ServerTypeId                  types.String `tfsdk:"server_type_id"`
	Zone                          types.String `tfsdk:"zone"`
	Id                            types.String `tfsdk:"id"`
	State                         types.String `tfsdk:"state"`
}

type PublicNatInfoValue struct {
	NatIp       types.String `tfsdk:"nat_ip"`
	NatIpId     types.String `tfsdk:"nat_ip_id"`
	State       types.String `tfsdk:"state"`
	StaticNatId types.String `tfsdk:"static_nat_id"`
}

func (v PublicNatInfoValue) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"nat_ip":        types.StringType,
		"nat_ip_id":     types.StringType,
		"state":         types.StringType,
		"static_nat_id": types.StringType,
	}
}

type PrivateNatInfoValue struct {
	NatId       types.String `tfsdk:"nat_id"`
	NatIp       types.String `tfsdk:"nat_ip"`
	NatIpId     types.String `tfsdk:"nat_ip_id"`
	State       types.String `tfsdk:"state"`
	StaticNatId types.String `tfsdk:"static_nat_id"`
}

func (v PrivateNatInfoValue) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"nat_id":        types.StringType,
		"nat_ip":        types.StringType,
		"nat_ip_id":     types.StringType,
		"state":         types.StringType,
		"static_nat_id": types.StringType,
	}
}

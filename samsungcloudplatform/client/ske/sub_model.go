package ske

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Image struct {
	CustomImageName types.String `tfsdk:"custom_image_name"`
	Os              types.String `tfsdk:"os"`
	OsVersion       types.String `tfsdk:"os_version"`
	ScpGpuDriver    types.String `tfsdk:"scp_gpu_driver"` // v1.4
}

type ServerType struct {
	Description types.String `tfsdk:"description"`
	Id          types.String `tfsdk:"id"`
}

type VolumeTypeSummary struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

type VolumeType struct {
	Encrypt types.Bool   `tfsdk:"encrypt"`
	Id      types.String `tfsdk:"id"`
	Name    types.String `tfsdk:"name"`
}

type ExternalResource struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

type ExternalResourceId struct {
	Id types.String `tfsdk:"id"`
}

type PrivateEndpointAccessControlResource struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	Type types.String `tfsdk:"type"`
}

type IdMapType struct {
	Id types.String `tfsdk:"id"`
}

type NameMapType struct {
	Name types.String `tfsdk:"name"`
}

type Label struct {
	Key   types.String `tfsdk:"key"`
	Value types.String `tfsdk:"value"`
}

type Taint struct {
	Effect types.String `tfsdk:"effect"`
	Key    types.String `tfsdk:"key"`
	Value  types.String `tfsdk:"value"`
}

type AdvancedSettings struct {
	AllowedUnsafeSysctls types.String `tfsdk:"allowed_unsafe_sysctls"` // TODO: check type
	ContainerLogMaxFiles types.Int32  `tfsdk:"container_log_max_files"`
	ContainerLogMaxSize  types.Int32  `tfsdk:"container_log_max_size"`
	ImageGcHighThreshold types.Int32  `tfsdk:"image_gc_high_threshold"`
	ImageGcLowThreshold  types.Int32  `tfsdk:"image_gc_low_threshold"`
	MaxPods              types.Int32  `tfsdk:"max_pods"`
	PodMaxPids           types.Int32  `tfsdk:"pod_max_pids"`
}

type LinkedResource struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	Type types.String `tfsdk:"type"`
}

// DeletionProtectedNodepool represents a nodepool with deletion protection enabled (v1.7).
type DeletionProtectedNodepool struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

//------------ Cluster NFS Volume -------------------//

type ClusterNfsVolumeResource struct {
	Id          types.String `tfsdk:"id"`
	ClusterId   types.String `tfsdk:"cluster_id"`
	NfsVolumeId types.String `tfsdk:"nfs_volume_id"`
	Cluster     types.Object `tfsdk:"cluster"`
}

//------------ Nodepool Security Groups -------------------//

type NodepoolSecurityGroupsResource struct {
	Id               types.String `tfsdk:"id"`
	NodepoolId       types.String `tfsdk:"nodepool_id"`
	SecurityGroupIds types.List   `tfsdk:"security_group_ids"`
}

type ClusterNfsVolumeDataSource struct {
	Id        types.String `tfsdk:"id"`
	ClusterId types.String `tfsdk:"cluster_id"`
	NfsVolume types.Object `tfsdk:"nfs_volume"`
}

type NfsVolume struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

func (m NfsVolume) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"id":   types.StringType,
		"name": types.StringType,
	}
}

//------------ Pods (v1.7) -------------------//

// Pod represents a pod summary returned by ListNamespacedPods (v1.7).
type Pod struct {
	Age             types.String `tfsdk:"age"`
	ClusterId       types.String `tfsdk:"cluster_id"`
	ContainerStatus types.String `tfsdk:"container_status"`
	CreatedAt       types.String `tfsdk:"created_at"`
	Name            types.String `tfsdk:"name"`
	NamespaceName   types.String `tfsdk:"namespace_name"`
	NodeName        types.String `tfsdk:"node_name"`
	PodIp           types.String `tfsdk:"pod_ip"`
	PodStatus       types.String `tfsdk:"pod_status"`
	Restarts        types.String `tfsdk:"restarts"`
	Uid             types.String `tfsdk:"uid"`
}

func (m Pod) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"age":              types.StringType,
		"cluster_id":       types.StringType,
		"container_status": types.StringType,
		"created_at":       types.StringType,
		"name":             types.StringType,
		"namespace_name":   types.StringType,
		"node_name":        types.StringType,
		"pod_ip":           types.StringType,
		"pod_status":       types.StringType,
		"restarts":         types.StringType,
		"uid":              types.StringType,
	}
}

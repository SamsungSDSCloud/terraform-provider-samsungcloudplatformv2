package database

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ValidateLocalIpAddressConsistency enforces that instance_groups[*].instances[*].local_ip_address
// is either set for every instance of a group or for none of them (the API does not support
// mixing automatic and manual allocation).
func ValidateLocalIpAddressConsistency(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) {
	var instanceGroupList types.List
	diags.Append(config.GetAttribute(ctx, path.Root("instance_groups"), &instanceGroupList)...)
	if diags.HasError() || instanceGroupList.IsNull() || instanceGroupList.IsUnknown() {
		return
	}

	var instanceGroups []InstanceGroup
	diags.Append(instanceGroupList.ElementsAs(ctx, &instanceGroups, true)...)
	if diags.HasError() {
		return
	}

	for igIndex, instanceGroup := range instanceGroups {
		if instanceGroup.Instances.IsNull() || instanceGroup.Instances.IsUnknown() {
			continue
		}
		var instances []Instance
		diags.Append(instanceGroup.Instances.ElementsAs(ctx, &instances, true)...)
		validateLocalIpAddressConsistency(instances, path.Root("instance_groups").AtListIndex(igIndex).AtName("instances"), diags)
	}
}

func validateLocalIpAddressConsistency(instances []Instance, instancesPath path.Path, diags *diag.Diagnostics) {
	specified := 0
	for _, instance := range instances {
		// An unknown value (e.g. a reference resolved during apply) may turn out either way, so defer.
		if instance.LocalIpAddress.IsUnknown() {
			return
		}
		if !instance.LocalIpAddress.IsNull() {
			specified++
		}
	}
	if specified > 0 && specified < len(instances) {
		diags.AddAttributeError(
			instancesPath.AtName("local_ip_address"),
			"Inconsistent Local IP Allocation",
			"local_ip_address must be either specified for all instances or left empty for all of them; mixing automatic and manual allocation is not supported.",
		)
	}
}

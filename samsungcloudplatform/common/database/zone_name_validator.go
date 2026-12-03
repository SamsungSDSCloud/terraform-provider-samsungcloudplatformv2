package database

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ValidateIdenticalZoneNames enforces that every instance in every instance group uses the same
// zone_name, either all set to one value or all omitted. Products such as sqlserver, searchengine
// and eventstreams reject anything else at create time with "All zone names must be identical".
func ValidateIdenticalZoneNames(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) {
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

	var all []Instance
	for _, instanceGroup := range instanceGroups {
		// Instances not known yet may resolve to any zone, so defer the whole check.
		if instanceGroup.Instances.IsUnknown() {
			return
		}
		if instanceGroup.Instances.IsNull() {
			continue
		}
		var instances []Instance
		diags.Append(instanceGroup.Instances.ElementsAs(ctx, &instances, true)...)
		if diags.HasError() {
			return
		}
		all = append(all, instances...)
	}
	validateIdenticalZoneNames(all, path.Root("instance_groups"), diags)
}

func validateIdenticalZoneNames(instances []Instance, instanceGroupsPath path.Path, diags *diag.Diagnostics) {
	zones := map[string]struct{}{}
	for _, instance := range instances {
		if instance.ZoneName.IsUnknown() {
			return
		}
		// An omitted zone_name counts as its own value: mixing omitted and set is rejected too.
		zones[instance.ZoneName.ValueString()] = struct{}{}
	}
	if len(zones) > 1 {
		diags.AddAttributeError(
			instanceGroupsPath,
			"Inconsistent Zone Names",
			"zone_name must be identical for all instances of the cluster: either set every instance to the same zone or omit it for all of them.",
		)
	}
}

package database

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const volumeTypeSsdProvisioned = "SSD_Provisioned"

// ValidateBlockStorageQos enforces the max_iops / max_throughput rules of every
// instance_groups[*].block_storage_groups[*]: both are required when volume_type is
// SSD_Provisioned and must be absent otherwise (the API only accepts QoS for that type).
func ValidateBlockStorageQos(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) {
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
		if instanceGroup.BlockStorageGroups.IsNull() || instanceGroup.BlockStorageGroups.IsUnknown() {
			continue
		}
		var blockStorages []BlockStorageGroup
		diags.Append(instanceGroup.BlockStorageGroups.ElementsAs(ctx, &blockStorages, true)...)
		for bsIndex, blockStorage := range blockStorages {
			bsPath := path.Root("instance_groups").AtListIndex(igIndex).AtName("block_storage_groups").AtListIndex(bsIndex)
			validateBlockStorageQos(blockStorage, bsPath, diags)
		}
	}
}

func validateBlockStorageQos(blockStorage BlockStorageGroup, bsPath path.Path, diags *diag.Diagnostics) {
	// The rule depends on volume_type, so it cannot be decided before volume_type is known.
	if blockStorage.VolumeType.IsNull() || blockStorage.VolumeType.IsUnknown() {
		return
	}

	provisioned := blockStorage.VolumeType.ValueString() == volumeTypeSsdProvisioned
	for _, f := range []struct {
		name       string
		validRange string
		value      types.Int32
	}{
		{"max_iops", "5000-20000", blockStorage.MaxIops},
		{"max_throughput", "250-1000 MB/s", blockStorage.MaxThroughput},
	} {
		switch {
		case provisioned && f.value.IsNull():
			diags.AddAttributeError(bsPath.AtName(f.name), "Missing required attribute",
				f.name+" is required when volume_type is SSD_Provisioned (valid range: "+f.validRange+").")
		case !provisioned && !f.value.IsNull():
			diags.AddAttributeError(bsPath.AtName(f.name), "Invalid attribute combination",
				f.name+" can only be specified when volume_type is SSD_Provisioned.")
		}
	}
}

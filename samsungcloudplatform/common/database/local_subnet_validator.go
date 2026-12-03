package database

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ValidateLocalSubnetIdForHA reports an error when ha_enabled = true but local_subnet_id is not set.
// The local subnet carries the heartbeat network, which the API requires for HA clusters.
func ValidateLocalSubnetIdForHA(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) {
	var haEnabled types.Bool
	diags.Append(config.GetAttribute(ctx, path.Root("ha_enabled"), &haEnabled)...)
	if diags.HasError() || haEnabled.IsNull() || haEnabled.IsUnknown() || !haEnabled.ValueBool() {
		return
	}

	var localSubnetId types.String
	diags.Append(config.GetAttribute(ctx, path.Root("local_subnet_id"), &localSubnetId)...)
	if diags.HasError() {
		return
	}

	// An unknown value (e.g. a subnet created in the same apply) is resolved later, so only null is rejected.
	if localSubnetId.IsNull() {
		diags.AddAttributeError(
			path.Root("local_subnet_id"),
			"Missing required attribute",
			"local_subnet_id is required when ha_enabled = true. "+
				"It must be a LOCAL-type Public Zone Subnet in the same VPC as subnet_id.",
		)
	}
}

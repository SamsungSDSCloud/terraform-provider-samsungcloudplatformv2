package cluster

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	databaseUtils "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ApplyCreateTags writes the planned tags to Resource Manager once a new
// cluster is RUNNING. The create request carries the tags too, but DBaaS
// applies them later, so a plan right after create would show them as missing.
// Writing them here, as Update does, makes them visible at once. On failure the
// cluster is kept: a warning is added and tags are set to null in state, so the
// next apply sets them again as an update.
func ApplyCreateTags(ctx context.Context, clients *client.SCPClient, serviceName, resourceType, clusterId string, tags types.Map, state *tfsdk.State, diags *diag.Diagnostics) {
	if tags.IsNull() || tags.IsUnknown() || len(tags.Elements()) == 0 {
		return
	}
	if _, err := tag.UpdateTags(clients, serviceName, resourceType, clusterId, tags.Elements(), false); err != nil {
		diags.AddWarning(
			"Error Setting Cluster Tags",
			"Cluster "+clusterId+" was created but its tags could not be set: "+err.Error()+
				". The next apply sets them again.",
		)
		diags.Append(state.SetAttribute(ctx, path.Root("tags"), types.MapNull(types.StringType))...)
	}
}

// ReadTags reads the cluster tags.
//
// Right after a create or update (databaseUtils.IsAfterWrite) it returns the
// applied tags (prior) without asking Resource Manager. Tags are stored there,
// a separate system, and may show up later than the cluster change, so reading
// them back too early drops them from state ("element has vanished"). This is
// what the other products do: they store the tags they sent (tag.UpdateTags
// returns its input). A normal refresh still reads Resource Manager, so tags
// that were not stored or were changed outside Terraform show up as drift.
func ReadTags(ctx context.Context, clients *client.SCPClient, serviceName, resourceType, clusterId string, prior types.Map) (types.Map, error) {
	if databaseUtils.IsAfterWrite(ctx) && !prior.IsUnknown() {
		return prior, nil
	}

	tags, err := tag.GetTags(clients, serviceName, resourceType, clusterId, false)
	if err != nil {
		return types.Map{}, err
	}
	return common.NullTagCheck(tags, prior), nil
}

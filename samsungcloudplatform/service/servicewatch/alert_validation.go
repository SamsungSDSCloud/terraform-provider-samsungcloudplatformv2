package servicewatch

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.ResourceWithValidateConfig = (*serviceWatchAlertResource)(nil)

// ValidateConfig enforces the count constraints of the ServiceWatch API.
func (r *serviceWatchAlertResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var evaluationCount, violationCount types.Int32
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("evaluation_count"), &evaluationCount)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("violation_count"), &violationCount)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for _, item := range []struct {
		name  string
		value types.Int32
	}{
		{name: "evaluation_count", value: evaluationCount},
		{name: "violation_count", value: violationCount},
	} {
		if !item.value.IsNull() && !item.value.IsUnknown() && item.value.ValueInt32() < 1 {
			resp.Diagnostics.AddAttributeError(path.Root(item.name), "Invalid alert count", item.name+" must be at least 1.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if !evaluationCount.IsNull() && !evaluationCount.IsUnknown() &&
		!violationCount.IsNull() && !violationCount.IsUnknown() &&
		violationCount.ValueInt32() > evaluationCount.ValueInt32() {
		resp.Diagnostics.AddAttributeError(path.Root("violation_count"), "Invalid alert count", "violation_count must not exceed evaluation_count.")
	}
}

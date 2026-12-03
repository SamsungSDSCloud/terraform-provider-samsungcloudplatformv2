package database

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type computedNullToUnknownPlanModifier struct{}

func ComputedNullToUnknown() planmodifier.String {
	return computedNullToUnknownPlanModifier{}
}

func (m computedNullToUnknownPlanModifier) Description(_ context.Context) string {
	return "Marks a computed attribute unknown for newly added collection elements so server-assigned values do not cause inconsistent-result errors."
}

func (m computedNullToUnknownPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m computedNullToUnknownPlanModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	// User explicitly set a value: keep it.
	if !req.ConfigValue.IsNull() {
		return
	}
	// Existing element (prior state at this path): keep the state-derived value.
	if !req.StateValue.IsNull() {
		return
	}
	// Already unknown: nothing to do.
	if req.PlanValue.IsUnknown() {
		return
	}
	// The element itself already exists in state and the server left this value
	// null (e.g. no public IP when NAT is disabled): keep it null. Marking it
	// unknown here would show "(known after apply)" on every plan.
	if elementExistsInState(ctx, req) {
		return
	}
	resp.PlanValue = types.StringUnknown()
}

// elementExistsInState reports whether the object that holds this attribute
// (the parent path, e.g. instances[2]) is present in prior state.
func elementExistsInState(ctx context.Context, req planmodifier.StringRequest) bool {
	parent := req.Path.ParentPath()
	if len(parent.Steps()) == 0 || req.State.Raw.IsNull() {
		return false
	}
	var obj types.Object
	if diags := req.State.GetAttribute(ctx, parent, &obj); diags.HasError() {
		return false
	}
	return !obj.IsNull() && !obj.IsUnknown()
}

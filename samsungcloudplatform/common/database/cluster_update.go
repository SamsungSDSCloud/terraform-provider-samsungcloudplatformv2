package database

import (
	"context"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// UpdateHandler applies one group of changed fields during Update.
type UpdateHandler struct {
	Fields  []string
	Handler func(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error
}

// ReadFunc is the signature of resource.Resource.Read.
type ReadFunc func(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse)

type afterWriteKey struct{}

// IsAfterWrite reports whether ctx comes from RefreshState, i.e. the Read runs
// right after a create or update. Read uses it to keep values that another
// system applies asynchronously (tags) instead of reporting them as removed.
func IsAfterWrite(ctx context.Context) bool {
	v, _ := ctx.Value(afterWriteKey{}).(bool)
	return v
}

// RefreshState runs read on state and returns the refreshed state. Read
// diagnostics are appended to diags, and a cluster that is gone right after a
// create or update is reported as an error instead of being dropped silently.
func RefreshState(ctx context.Context, state tfsdk.State, read ReadFunc, diags *diag.Diagnostics) tfsdk.State {
	return refreshState(context.WithValue(ctx, afterWriteKey{}, true), state, read, diags)
}

// refreshState is RefreshState without the after-write marker, for reading
// back a cluster whose update failed part way (the prior tags may be gone).
func refreshState(ctx context.Context, state tfsdk.State, read ReadFunc, diags *diag.Diagnostics) tfsdk.State {
	readResp := &resource.ReadResponse{State: state}
	read(ctx, resource.ReadRequest{State: state}, readResp)
	diags.Append(readResp.Diagnostics...)
	if !diags.HasError() && readResp.State.Raw.IsNull() {
		diags.AddError(
			"Error Reading Cluster",
			"The cluster was not found when reading it back after the change.",
		)
	}
	return readResp.State
}

// RunUpdate is the shared Update flow of the DBaaS cluster resources: detect
// changed settable fields, reject immutable ones, run each handler whose fields
// changed, then store the plan and refresh it with read.
func RunUpdate[T any](
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
	plan, state T,
	immutableFields []string,
	handlers []UpdateHandler,
	read ReadFunc,
) {
	var settableFields []string
	for attrName, attribute := range req.Plan.Schema.GetAttributes() {
		if attribute.IsRequired() || attribute.IsOptional() {
			settableFields = append(settableFields, SnakeToPascal(attrName))
		}
	}

	changedFields, err := GetChangedFields(plan, state, settableFields)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Cluster",
			"Could not compare plan and state: "+err.Error(),
		)
		return
	}
	tflog.Info(ctx, "cluster update: changed fields", map[string]interface{}{"fields": changedFields})

	if violated := OverlapFields(immutableFields, changedFields); len(violated) > 0 {
		resp.Diagnostics.AddError(
			"Error Updating Cluster",
			"Immutable fields cannot be modified: "+strings.Join(violated, ", "),
		)
		return
	}

	for _, h := range orderHandlers(ctx, req, handlers) {
		if !IsOverlapFields(h.Fields, changedFields) {
			continue
		}
		tflog.Info(ctx, "cluster update: running handler", map[string]interface{}{"fields": h.Fields})
		if err := h.Handler(ctx, req, resp); err != nil {
			resp.Diagnostics.AddError(
				"Error Updating Cluster",
				"Could not update cluster ("+strings.Join(h.Fields, ", ")+"), unexpected error: "+err.Error(),
			)
			storeCurrentState(ctx, req, resp, read)
			return
		}
		if resp.Diagnostics.HasError() {
			storeCurrentState(ctx, req, resp, read)
			return
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.State = RefreshState(ctx, resp.State, read, &resp.Diagnostics)
}

// storeCurrentState is called when an update handler failed. Earlier handlers
// may already have changed the cluster, so the cluster is read back and stored
// so that the next plan does not resend those changes. If the read fails the
// prior state is kept.
func storeCurrentState(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse, read ReadFunc) {
	var readDiags diag.Diagnostics
	if refreshed := refreshState(ctx, req.State, read, &readDiags); !readDiags.HasError() {
		resp.State = refreshed
	}
}

// orderHandlers moves the service_state handler last when the cluster is
// being stopped: the other modify APIs need a RUNNING cluster, so stopping
// first would make them fail (or wait for a state that never comes).
func orderHandlers(ctx context.Context, req resource.UpdateRequest, handlers []UpdateHandler) []UpdateHandler {
	var desired types.String
	if d := req.Plan.GetAttribute(ctx, path.Root("service_state"), &desired); d.HasError() || desired.ValueString() != "STOPPED" {
		return handlers
	}
	ordered := make([]UpdateHandler, 0, len(handlers))
	var last []UpdateHandler
	for _, h := range handlers {
		if slices.Contains(h.Fields, "ServiceState") {
			last = append(last, h)
			continue
		}
		ordered = append(ordered, h)
	}
	return append(ordered, last...)
}

// BackupAction is what an Update has to do with the backup setting.
type BackupAction int

const (
	BackupNone BackupAction = iota
	BackupSet
	BackupUnset
)

// DecideBackupAction returns whether the backup setting must be set (first
// set or changed), unset, or left alone.
func DecideBackupAction(stateEmpty, planEmpty, equal bool) BackupAction {
	switch {
	case !planEmpty && (stateEmpty || !equal):
		return BackupSet
	case !stateEmpty && planEmpty:
		return BackupUnset
	default:
		return BackupNone
	}
}

// Int32PtrIfNonZero returns nil for 0 (the "not set" value of a resize
// request) and a pointer to v otherwise.
func Int32PtrIfNonZero(v int32) *int32 {
	if v == 0 {
		return nil
	}
	return &v
}

// Int32PtrIfKnown returns nil for a null or unknown value. ValueInt32Pointer
// would return a pointer to 0 for an unknown value and send 0 to the API.
func Int32PtrIfKnown(v types.Int32) *int32 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return v.ValueInt32Pointer()
}

// LocalSubnetIdState maps local_subnet_id. The API does not echo the value for
// a non-HA cluster, so a known prior (plan/state) value is kept when the
// response has none.
func LocalSubnetIdState(resp *string, prior types.String) types.String {
	if resp != nil && *resp != "" {
		return types.StringValue(*resp)
	}
	if !prior.IsNull() && !prior.IsUnknown() {
		return prior
	}
	return types.StringPointerValue(resp)
}

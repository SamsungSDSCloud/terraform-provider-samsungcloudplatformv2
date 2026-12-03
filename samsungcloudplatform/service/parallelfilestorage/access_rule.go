package parallelfilestorage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/parallelfilestorage"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &parallelFileStorageAccessRuleResource{}
	_ resource.ResourceWithConfigure   = &parallelFileStorageAccessRuleResource{}
	_ resource.ResourceWithImportState = &parallelFileStorageAccessRuleResource{}
)

func NewParallelFileStorageAccessRuleResource() resource.Resource {
	return &parallelFileStorageAccessRuleResource{}
}

type parallelFileStorageAccessRuleResource struct {
	client  *parallelfilestorage.Client
	clients *client.SCPClient
}

func (r *parallelFileStorageAccessRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_parallel_filestorage_access_rule"
}

func (r *parallelFileStorageAccessRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Parallel File Storage Access Rule. Use this resource to grant access to a Parallel File Storage Volume for a specific object (GPU_NODE). " +
			"Each rule is managed independently, allowing mixed management with external automation (e.g., Kubernetes Auto Scaling).\n" +
			"Since all fields use RequiresReplace(), this resource does not support in-place updates. " +
			"The Read function checks rule existence and refreshes access_state (no other attribute drift) — if a rule is removed externally, " +
			"Terraform will detect it as gone and recreate it on the next apply.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The unique identifier of the access rule.\n" +
					"  - format: {volume_id}:{object_type}:{object_id} \n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"volume_id": schema.StringAttribute{
				Description: "The identifier of the Parallel File Storage Volume that the access rule belongs to.\n" +
					"  - example : 'bfdbabf2-04d9-4e8b-a205-020f8e6da438' \n",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"object_id": schema.StringAttribute{
				Description: "The identifier of the object to grant access to. \n" +
					"  - example : '43fq3347-02q4-4aa8-ccf9-affe4917bb6f' \n",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"object_type": schema.StringAttribute{
				Description: "The type of the object to grant access to.\n" +
					"  - example : 'GPU_NODE' \n" +
					"  - valid : GPU_NODE \n",
				Required: true,
				Validators: []validator.String{
					stringvalidator.OneOf("GPU_NODE"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"access_state": schema.StringAttribute{
				Description: "The access state of the rule as reported by the server's access rule list. " +
					"The add request may succeed while the rule is applied with an error state, so check this value after apply.\n" +
					"  - example : 'all', 'error' \n",
				Computed: true,
				// access_state is mutable on the server, but this resource has no in-place update
				// (every input attribute requires replacement), so USFU never freezes it into an
				// update plan: a replacement is planned as a create (null prior state), and Read
				// refreshes the value regardless of plan modifiers.
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *parallelFileStorageAccessRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	inst, ok := req.ProviderData.(client.Instance)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected client.Instance, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = inst.Client.ParallelFileStorage
	r.clients = inst.Client
}

func (r *parallelFileStorageAccessRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan parallelfilestorage.ParallelFileStorageAccessRuleResource

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule := parallelfilestorage.AccessRuleResource{
		ObjectId:   plan.ObjectId,
		ObjectType: plan.ObjectType,
	}

	err := r.client.UpdateVolumeAccessRule(ctx, plan.VolumeId.ValueString(), rule, "add")
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error creating parallel file storage access rule",
			"Could not create parallel file storage access rule, unexpected error: "+err.Error()+reasonPrefix+detail,
		)
		return
	}

	plan.Id = types.StringValue(parallelfilestorage.BuildAccessRuleResourceID(
		plan.VolumeId.ValueString(),
		plan.ObjectType.ValueString(),
		plan.ObjectId.ValueString(),
	))
	// Unknown values cannot be persisted; access_state is filled in once the rule is listed.
	plan.AccessState = types.StringNull()

	// Save state before waiting: if the wait fails, the rule may still be applied on the server,
	// so Terraform must keep tracking it (it will be marked tainted and replaced on the next apply).
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The server accepts "add" and applies it asynchronously; wait until the rule is listed.
	accessState, err := waitForAccessRule(ctx, r.client, plan.VolumeId.ValueString(), plan.ObjectType.ValueString(), plan.ObjectId.ValueString(), true)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error waiting for parallel file storage access rule creation",
			"The add request was accepted, but the access rule did not appear on the volume: "+err.Error(),
		)
		return
	}

	// The add request succeeded, so report the listed access_state as-is (it may be "error")
	// instead of failing the create.
	plan.AccessState = types.StringValue(accessState)
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *parallelFileStorageAccessRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state parallelfilestorage.ParallelFileStorageAccessRuleResource

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := r.client.GetVolumeAccessRules(ctx, state.VolumeId.ValueString())
	if err != nil {
		// The volume itself is gone, so the rule cannot exist either.
		if strings.Contains(err.Error(), "404") {
			resp.State.RemoveResource(ctx)
			return
		}
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error reading parallel file storage access rule",
			"Could not read parallel file storage access rules: "+err.Error()+reasonPrefix+detail,
		)
		return
	}

	found := false
	for _, rule := range data.AccessRules {
		if rule.ObjectId == state.ObjectId.ValueString() && rule.ObjectType == state.ObjectType.ValueString() {
			found = true
			state.AccessState = types.StringValue(rule.AccessState)
			break
		}
	}

	// The rule was removed externally: drop it from state so the next apply recreates it.
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

func (r *parallelFileStorageAccessRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// No-op: all fields use RequiresReplace(), so Terraform will destroy and recreate
	// instead of calling this method. This satisfies the Resource interface.
}

func (r *parallelFileStorageAccessRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state parallelfilestorage.ParallelFileStorageAccessRuleResource

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	rule := parallelfilestorage.AccessRuleResource{
		ObjectId:   state.ObjectId,
		ObjectType: state.ObjectType,
	}

	err := r.client.UpdateVolumeAccessRule(ctx, state.VolumeId.ValueString(), rule, "remove")
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			return
		}
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error deleting parallel file storage access rule",
			"Could not delete parallel file storage access rule, unexpected error: "+err.Error()+reasonPrefix+detail,
		)
		return
	}

	// The server accepts "remove" and applies it asynchronously (observed: still listed ~2s later).
	// Wait until the rule is gone so that a following volume delete or a re-add of the same object
	// does not race with the pending removal.
	_, err = waitForAccessRule(ctx, r.client, state.VolumeId.ValueString(), state.ObjectType.ValueString(), state.ObjectId.ValueString(), false)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error waiting for parallel file storage access rule deletion",
			"The remove request was accepted, but the access rule is still listed on the volume: "+err.Error(),
		)
		return
	}
}

const (
	accessRuleWaitTimeout    = 10 * time.Minute
	accessRuleWaitDelay      = 2 * time.Second
	accessRuleWaitMinTimeout = 2 * time.Second

	accessRuleStatePending = "PENDING"
	accessRuleStateDone    = "DONE"
)

// waitForAccessRule polls the volume's access rule list until the given rule is present
// (wantPresent=true) or absent (wantPresent=false).
// Completion is judged by presence only, because the access_state enum is not documented yet
// (observed: "all", "error"). The access_state of the rule at the last poll where it was listed
// is returned so the caller can expose it as-is.
func waitForAccessRule(ctx context.Context, c *parallelfilestorage.Client, volumeId, objectType, objectId string, wantPresent bool) (string, error) {
	accessState := ""
	err := client.WaitForStatus(ctx, nil, []string{accessRuleStatePending}, []string{accessRuleStateDone}, func() (interface{}, string, error) {
		data, err := c.GetVolumeAccessRules(ctx, volumeId)
		if err != nil {
			// When removing, a deleted volume means the rule is gone as well.
			if !wantPresent && strings.Contains(err.Error(), "404") {
				return volumeId, accessRuleStateDone, nil
			}
			return nil, "", err
		}

		present := false
		for _, rule := range data.AccessRules {
			if rule.ObjectId == objectId && rule.ObjectType == objectType {
				present = true
				accessState = rule.AccessState
				tflog.Debug(ctx, "parallel file storage access rule state", map[string]interface{}{
					"volume_id":    volumeId,
					"object_id":    objectId,
					"access_state": rule.AccessState,
					"object_state": rule.ObjectState,
					"want_present": wantPresent,
				})
				break
			}
		}

		if present == wantPresent {
			return data, accessRuleStateDone, nil
		}
		// Return a non-nil result so StateChangeConf does not treat it as "not found".
		return data, accessRuleStatePending, nil
	}, accessRuleWaitTimeout, accessRuleWaitDelay, accessRuleWaitMinTimeout, -1)
	return accessState, err
}

func (r *parallelFileStorageAccessRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	volumeId, objectType, objectId, err := parallelfilestorage.ParseAccessRuleResourceID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			"Expected format: {volume_id}:{object_type}:{object_id}, got: "+req.ID,
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("volume_id"), volumeId)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("object_type"), objectType)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("object_id"), objectId)...)
}

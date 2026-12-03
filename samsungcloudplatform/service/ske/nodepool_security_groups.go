package ske

import (
	"context"
	"fmt"
	"net/http"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/ske"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &skeNodepoolSecurityGroupsResource{}
	_ resource.ResourceWithConfigure   = &skeNodepoolSecurityGroupsResource{}
	_ resource.ResourceWithImportState = &skeNodepoolSecurityGroupsResource{}
)

// skeNodepoolSecurityGroupsResource is the resource implementation.
type skeNodepoolSecurityGroupsResource struct {
	client  *ske.Client
	clients *client.SCPClient
}

// NewSkeNodepoolSecurityGroupsResource is a helper function to simplify the provider implementation.
func NewSkeNodepoolSecurityGroupsResource() resource.Resource {
	return &skeNodepoolSecurityGroupsResource{}
}

// Metadata returns the resource type name.
func (r *skeNodepoolSecurityGroupsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ske_nodepool_security_groups"
}

// Schema defines the schema for the resource.
func (r *skeNodepoolSecurityGroupsResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages the security groups attached to an SKE nodepool.\n" +
			"  - API: PUT /v1/nodepools/{nodepool_id}/security-groups",
		MarkdownDescription: "Manages the security groups attached to an SKE nodepool.\n" +
			"  - API: PUT /v1/nodepools/{nodepool_id}/security-groups",
		Attributes: map[string]schema.Attribute{
			"nodepool_id": schema.StringAttribute{
				Required:            true,
				Description:         "Nodepool ID\n  - example: bdfda539-bd2e-4a5c-9021-ec6d52d1ca79",
				MarkdownDescription: "Nodepool ID\n  - example: bdfda539-bd2e-4a5c-9021-ec6d52d1ca79",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"security_group_ids": schema.ListAttribute{
				ElementType:         types.StringType,
				Required:            true,
				Description:         "List of security group IDs to attach to the nodepool (at most 1)\n  - example: ['xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx']",
				MarkdownDescription: "List of security group IDs to attach to the nodepool (at most 1)\n  - example: ['xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx']",
				Validators: []validator.List{
					listvalidator.SizeAtMost(1),
				},
			},
			"id": schema.StringAttribute{
				Description: "Identifier of the resource. Uses nodepool_id as the resource ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *skeNodepoolSecurityGroupsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	inst, ok := req.ProviderData.(client.Instance)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Instance, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = inst.Client.Ske
	r.clients = inst.Client
}

// Create attaches security groups to a nodepool.
func (r *skeNodepoolSecurityGroupsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ske.NodepoolSecurityGroupsResource
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	nodepoolId := plan.NodepoolId.ValueString()
	var securityGroupIds []string
	_ = plan.SecurityGroupIds.ElementsAs(ctx, &securityGroupIds, false)

	_, err := r.client.SetNodepoolSecurityGroups(ctx, nodepoolId, securityGroupIds)
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Setting Nodepool Security Groups",
			"Could not set security groups on nodepool, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	plan.Id = types.StringValue(nodepoolId)

	// Wait for the nodepool to return to Running.
	err = waitForNodepoolStatus(ctx, r.client, nodepoolId, []string{"Updating"}, []string{"Running"}, true)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Setting Nodepool Security Groups",
			"Error waiting for nodepool to become running: "+err.Error(),
		)
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Refresh state from the server.
	readReq := resource.ReadRequest{
		State: resp.State,
	}
	readResp := &resource.ReadResponse{
		State: resp.State,
	}
	r.Read(ctx, readReq, readResp)
	resp.Diagnostics.Append(readResp.Diagnostics...)
	resp.State = readResp.State
}

// Read refreshes the Terraform state with the latest data.
func (r *skeNodepoolSecurityGroupsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ske.NodepoolSecurityGroupsResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	nodepoolId := state.NodepoolId.ValueString()

	data, httpStatus, err := r.client.GetNodepool(ctx, nodepoolId)
	if err != nil {
		if httpStatus == http.StatusNotFound {
			resp.State.RemoveResource(ctx)
			return
		}
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Reading Nodepool Security Groups",
			"Could not read nodepool ID "+nodepoolId+": "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	if data != nil {
		sgIds := data.Nodepool.SecurityGroupIds
		if sgIds == nil {
			sgIds = []string{}
		}
		sgValues := make([]types.String, 0, len(sgIds))
		for _, id := range sgIds {
			sgValues = append(sgValues, types.StringValue(id))
		}
		sgList, listDiags := types.ListValueFrom(ctx, types.StringType, sgValues)
		resp.Diagnostics.Append(listDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		state.SecurityGroupIds = sgList
	}

	state.Id = types.StringValue(nodepoolId)
	state.NodepoolId = types.StringValue(nodepoolId)

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Update updates the security groups on a nodepool.
func (r *skeNodepoolSecurityGroupsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ske.NodepoolSecurityGroupsResource
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	nodepoolId := plan.NodepoolId.ValueString()
	var securityGroupIds []string
	_ = plan.SecurityGroupIds.ElementsAs(ctx, &securityGroupIds, false)

	_, err := r.client.SetNodepoolSecurityGroups(ctx, nodepoolId, securityGroupIds)
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Updating Nodepool Security Groups",
			"Could not update security groups on nodepool, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	plan.Id = types.StringValue(nodepoolId)

	// Wait for the nodepool to return to Running.
	err = waitForNodepoolStatus(ctx, r.client, nodepoolId, []string{"Updating"}, []string{"Running"}, true)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Nodepool Security Groups",
			"Error waiting for nodepool to become running: "+err.Error(),
		)
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Refresh state from the server.
	readReq := resource.ReadRequest{
		State: resp.State,
	}
	readResp := &resource.ReadResponse{
		State: resp.State,
	}
	r.Read(ctx, readReq, readResp)
	resp.Diagnostics.Append(readResp.Diagnostics...)
	resp.State = readResp.State
}

// Delete clears the security groups from a nodepool by sending an empty list.
func (r *skeNodepoolSecurityGroupsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ske.NodepoolSecurityGroupsResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	nodepoolId := state.NodepoolId.ValueString()

	_, httpStatus, err := r.client.ClearNodepoolSecurityGroups(ctx, nodepoolId)
	if err != nil {
		if httpStatus == http.StatusNotFound {
			// Nodepool already deleted; nothing to clear.
			return
		}
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Clearing Nodepool Security Groups",
			"Could not clear security groups from nodepool, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	// Wait for the nodepool to return to Running. The 404 case (nodepool already gone) is
	// handled above before reaching the wait; fail fast if the nodepool vanishes mid-wait.
	err = waitForNodepoolStatus(ctx, r.client, nodepoolId, []string{"Updating"}, []string{"Running"}, true)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Clearing Nodepool Security Groups",
			"Error waiting for nodepool to become running: "+err.Error(),
		)
		return
	}
}

// ImportState imports an existing nodepool's security groups.
func (r *skeNodepoolSecurityGroupsResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	resource.ImportStatePassthroughID(ctx, path.Root("nodepool_id"), req, resp)
}

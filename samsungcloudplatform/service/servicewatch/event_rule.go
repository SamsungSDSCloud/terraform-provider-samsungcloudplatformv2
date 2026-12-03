package servicewatch

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/servicewatch"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	servicewatch2 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/servicewatch/1.6"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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
	_ resource.Resource                = &serviceWatchEventRuleResource{}
	_ resource.ResourceWithConfigure   = &serviceWatchEventRuleResource{}
	_ resource.ResourceWithImportState = &serviceWatchEventRuleResource{}
)

const reasonPrefix = "\nReason: "

// NewServiceWatchEventRuleResource is a helper function to simplify the provider implementation.
func NewServiceWatchEventRuleResource() resource.Resource {
	return &serviceWatchEventRuleResource{}
}

// serviceWatchEventRuleResource is the data source implementation.
type serviceWatchEventRuleResource struct {
	config  *scpsdk.Configuration
	client  *servicewatch.Client
	clients *client.SCPClient
}

// Metadata returns the data source type name.
func (r *serviceWatchEventRuleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_servicewatch_event_rule"
}

func (r *serviceWatchEventRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Event Rule Resource",
		Attributes: map[string]schema.Attribute{
			"last_updated": schema.StringAttribute{
				Description: "Timestamp of the last Terraform update of the Resource Group.\n" +
					" - example : 2024-05-17T00:23:17Z\n",
				Computed: true,
			},
			common.ToSnakeCase("Id"): schema.StringAttribute{
				Description: "The unique identifier of the event Rule.\n" +
					" - example : b73f95c698f540dab18860f72fafd03f\n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("Description"): schema.StringAttribute{
				Optional: true,
				Description: "Event rule description.\n" +
					" - example : Event rule 1 description\n",
			},
			common.ToSnakeCase("EventIds"): schema.ListAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "List of Event IDs.\n" +
					" - example : [\"EVENT-001\", \"EVENT-002\"]\n",
			},
			common.ToSnakeCase("EventRuleId"): schema.StringAttribute{
				Optional: true,
				Description: "The unique identifier of the event rule.\n" +
					" - example : b73f95c698f540dab18860f72fafd03f\n",
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Required: true,
				Description: "The name of the event rule. It cannot be changed after the event rule is created.\n" +
					" - example : Event rule 1\n",
				PlanModifiers: []planmodifier.String{
					eventRuleNameImmutable{},
				},
			},
			common.ToSnakeCase("RecipientIds"): schema.ListAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "Notification recipient IDs. All of them share the recipient_type.\n" +
					" - example : [\"user-abc\", \"user-def\"]\n",
			},
			common.ToSnakeCase("RecipientType"): schema.StringAttribute{
				Optional: true,
				Description: "The type of every recipient in recipient_ids - USER, GROUP.\n" +
					" - example : USER\n",
				Validators: []validator.String{
					stringvalidator.OneOf(RecipientTypeUser, RecipientTypeGroup),
				},
			},
			common.ToSnakeCase("ResourceTypeId"): schema.StringAttribute{
				Optional: true,
				Description: "The unique identifier of the resource type.\n" +
					" - example : 596bf16709e84e27b7df397bf59b877c\n",
			},
			common.ToSnakeCase("ServiceId"): schema.StringAttribute{
				Required: true,
				Description: "The unique identifier of the service.\n" +
					" - example : 2778de83d7e247609445bbd570a4eba9\n",
			},
			common.ToSnakeCase("SrnList"): schema.ListAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "List of SDS cloud Resource Names.\n" +
					" - example : [\"srn:dev2::account-id:region::scp-servicewatch:event-rule/rule-id\"]\n",
			},
			common.ToSnakeCase("ActiveYn"): schema.StringAttribute{
				Optional: true,
				Description: "Whether the Alert is activated or not.\n" +
					" - example : Y\n",
				Validators: []validator.String{
					stringvalidator.OneOf("Y", "N"),
				},
			},
			common.ToSnakeCase("NoneAttributes"): schema.ListAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "List of attributes to assign to None.\n" +
					" - example : [\"attribute1\", \"attribute2\"]\n",
			},
			"tags": createOnlyTagsSchema("event rule"),
			"event_rule": schema.SingleNestedAttribute{
				Attributes: map[string]schema.Attribute{
					"account_id": schema.StringAttribute{
						Computed: true,
						Description: "The unique identifier of the account.\n" +
							" - example : 1bcf39b344ac41cbaf0466ff0d2bebad\n",
					},
					"active_yn": schema.StringAttribute{
						Computed: true,
						Description: "Whether the Event rule is active.\n" +
							" - example : Y\n",
					},
					"created_at": schema.StringAttribute{
						Computed: true,
						Description: "The timestamp when the resource was created, in ISO 8601 format.\n" +
							" - example : 2024-05-17T00:23:17Z\n",
					},
					"created_by": schema.StringAttribute{
						Computed: true,
						Description: "The user id that created the resource.\n" +
							" - example : 90dddfc2b1e04edba54ba2b41539a9ac\n",
					},
					"description": schema.StringAttribute{
						Computed: true,
						Description: "Event rule description.\n" +
							" - example : Event rule 1 description\n",
					},
					"id": schema.StringAttribute{
						Computed: true,
						Description: "The unique identifier of the event rule.\n" +
							" - example : b73f95c698f540dab18860f72fafd03f\n",
					},
					"modified_at": schema.StringAttribute{
						Computed: true,
						Description: "The timestamp when the resource was last modified, in ISO 8601 format.\n" +
							" - example : 2024-05-17T00:23:17Z\n",
					},
					"modified_by": schema.StringAttribute{
						Computed: true,
						Description: "The user id that last modified the resource.\n" +
							" - example : 90dddfc2b1e04edba54ba2b41539a9ac\n",
					},
					"name": schema.StringAttribute{
						Computed: true,
						Description: "The name of the event rule.\n" +
							" - example : Event rule 1\n",
					},
					"resource_type_id": schema.StringAttribute{
						Computed: true,
						Description: "The unique identifier of the resource type.\n" +
							" - example : 596bf16709e84e27b7df397bf59b877c\n",
					},
					"service_id": schema.StringAttribute{
						Computed: true,
						Description: "The unique identifier of the service.\n" +
							" - example : 2778de83d7e247609445bbd570a4eba9\n",
					},
				},
				Computed: true,
				Description: "List of event rule.\n" +
					" - example : {\"id\": \"b73f95c698f540dab18860f72fafd03f\", \"name\": \"Event rule 1\"}\n",
			},
		},
	}
}

// Configure adds the provider configured client to the data source.
func (r *serviceWatchEventRuleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Add a nil check when handling ProviderData because Terraform
	// sets that data after it calls the ConfigureProvider RPC.
	if req.ProviderData == nil {
		return
	}

	inst, ok := req.ProviderData.(client.Instance)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Instance, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = inst.Client.ServiceWatch
	r.clients = inst.Client
}

// Create creates the resource and sets the initial Terraform state.
func (r *serviceWatchEventRuleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan servicewatch.EventRuleResource
	diags := req.Plan.Get(ctx, &plan)

	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create new EventRule
	data, err := r.client.CreateEventRule(ctx, plan) // client 를 호출한다.
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error creating Event Rule",
			"Could not create Event Rule, unexpected error: "+err.Error()+reasonPrefix+detail,
		)
		return
	}

	// The creation API has no active_yn: an event rule is always created active.
	// Honour an explicit "N" by sending it through the update API right after create.
	if plan.ActiveYn.ValueString() == YnNo {
		eventRuleId := data.EventRule.Id
		_, err = r.client.UpdateEventRule(ctx, eventRuleId, plan)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Updating Event Rule",
				"Could not deactivate Event Rule "+eventRuleId+" after create, unexpected error: "+err.Error()+reasonPrefix+detail,
			)
			return
		}

		// Fetch the deactivated rule so that the computed event_rule reflects active_yn "N".
		data, err = r.client.GetEventRule(ctx, eventRuleId)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Reading Event Rule",
				"Could not read Event Rule ID "+eventRuleId+": "+err.Error()+reasonPrefix+detail,
			)
			return
		}
	}

	// Map response body to schema and populate Computed attribute values
	eventRule := convertEventRule(&data.EventRule)
	eventRuleObjectValue, d := types.ObjectValueFrom(ctx, eventRule.AttributeTypes(), eventRule)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.Id = types.StringValue(eventRule.Id.ValueString())
	plan.EventRule = eventRuleObjectValue
	plan.LastUpdated = types.StringValue(time.Now().Format(time.RFC850))

	// Set state to fully populated data
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Read refreshes the Terraform state with the latest data.
func (r *serviceWatchEventRuleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state servicewatch.EventRuleResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get refreshed value from Resource Group
	data, err := r.client.GetEventRule(ctx, state.Id.ValueString())
	if err != nil && data == nil {
		if strings.Contains(err.Error(), "404") {
			resp.State.RemoveResource(ctx)
			return
		}
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Reading Event Rule",
			"Could not read Event Rule ID "+state.Id.ValueString()+": "+err.Error()+reasonPrefix+detail,
		)
		return
	}
	// 존재하지 않는 event rule 조회 시 null 로 return
	if data.EventRule.GetId() == "" {
		state.EventRule = types.ObjectNull(state.EventRule.AttributeTypes(ctx))
		resp.State.Set(ctx, &state)
		return
	}

	// Map response body to schema and populate Computed attribute values
	eventRule := convertEventRule(&data.EventRule)
	eventRuleObjectValue, d := types.ObjectValueFrom(ctx, eventRule.AttributeTypes(), eventRule)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.EventRule = eventRuleObjectValue
	state.LastUpdated = types.StringValue(time.Now().Format(time.RFC850))

	// Set refreshed state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *serviceWatchEventRuleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) { // 아직 정의하지 않은 Update 메서드를 추가한다.
	// Retrieve values from plan
	var state servicewatch.EventRuleResource
	diags := req.Plan.Get(ctx, &state) // resource 블록에 작성된 configuration data 를 읽어온다.
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update existing Resource Group
	_, err := r.client.UpdateEventRule(ctx, state.Id.ValueString(), state)
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Updating Event Rule",
			"Could not update Event Rule, unexpected error: "+err.Error()+reasonPrefix+detail,
		)
		return
	}

	// Fetch updated items from GetResourceGroup as UpdateResourceGroup items are not populated.
	data, err := r.client.GetEventRule(ctx, state.Id.ValueString())
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Reading resourceGroup",
			"Could not read resourceGroup ID "+state.Id.ValueString()+": "+err.Error()+reasonPrefix+detail,
		)
		return
	}

	// Map response body to schema and populate Computed attribute values
	eventRule := convertEventRule(&data.EventRule)
	eventRuleObjectValue, d := types.ObjectValueFrom(ctx, eventRule.AttributeTypes(), eventRule)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.EventRule = eventRuleObjectValue
	state.LastUpdated = types.StringValue(time.Now().Format(time.RFC850))

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *serviceWatchEventRuleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Retrieve values from state
	var state servicewatch.EventRuleResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	eventRuleId := state.Id.ValueString()

	// Delete existing Resource Group
	_, err := r.client.DeleteEventRule(ctx, []string{eventRuleId})
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Deleting Event Rule",
			"Could not delete Event Rule, unexpected error: "+err.Error()+reasonPrefix+detail,
		)
		return
	}
}

func convertEventRule(eventRuleResp *servicewatch2.EventRuleDTO) servicewatch.EventRule {
	return servicewatch.EventRule{
		AccountId:      types.StringValue(eventRuleResp.AccountId),
		ActiveYn:       types.StringValue(string(eventRuleResp.ActiveYn)),
		CreatedAt:      types.StringValue(eventRuleResp.CreatedAt.Format("2006-01-02 15:04:05")),
		CreatedBy:      types.StringValue(eventRuleResp.CreatedBy),
		Description:    types.StringPointerValue(eventRuleResp.Description.Get()),
		Id:             types.StringValue(eventRuleResp.Id),
		ModifiedAt:     types.StringValue(eventRuleResp.ModifiedAt.Format("2006-01-02 15:04:05")),
		ModifiedBy:     types.StringValue(eventRuleResp.ModifiedBy),
		Name:           types.StringValue(eventRuleResp.Name),
		ResourceTypeId: types.StringPointerValue(eventRuleResp.ResourceTypeId.Get()),
		ServiceId:      types.StringValue(eventRuleResp.ServiceId),
	}
}

// ImportState imports an existing resource into Terraform state using its ID.
func (r *serviceWatchEventRuleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// eventRuleNameImmutable rejects a name change at plan time.
// The event rule update API does not accept a name, so renaming is not supported.
type eventRuleNameImmutable struct{}

func (m eventRuleNameImmutable) Description(_ context.Context) string {
	return "Rejects changes to the event rule name at plan time."
}

func (m eventRuleNameImmutable) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m eventRuleNameImmutable) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	// Create (no prior state), destroy (null plan), or not-yet-known plan: nothing to compare.
	if req.StateValue.IsNull() || req.PlanValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}

	if !req.PlanValue.Equal(req.StateValue) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Event Rule Name Cannot Be Changed",
			"The event rule name cannot be changed after the event rule is created (current: "+
				req.StateValue.ValueString()+", requested: "+req.PlanValue.ValueString()+").",
		)
	}
}

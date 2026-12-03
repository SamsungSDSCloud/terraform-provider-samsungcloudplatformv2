package parallelfilestorage

import (
	"context"
	"fmt"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/parallelfilestorage"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpparallelfilestorage "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/parallelfilestorage/1.2"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"regexp"
	"strings"
	"time"
)

const reasonPrefix = "\nReason: "

var (
	_ resource.Resource                 = &parallelFileStorageVolumeResource{}
	_ resource.ResourceWithConfigure    = &parallelFileStorageVolumeResource{}
	_ resource.ResourceWithImportState  = &parallelFileStorageVolumeResource{}
	_ resource.ResourceWithUpgradeState = &parallelFileStorageVolumeResource{}
)

func NewParallelFileStorageVolumeResource() resource.Resource {
	return &parallelFileStorageVolumeResource{}
}

type parallelFileStorageVolumeResource struct {
	config  *scpsdk.Configuration
	client  *parallelfilestorage.Client
	clients *client.SCPClient
}

func (r *parallelFileStorageVolumeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_parallel_filestorage_volume"
}

func (r *parallelFileStorageVolumeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = VolumeResourceSchema()
}
func VolumeResourceSchema() schema.Schema {
	return schema.Schema{
		Version: 1,
		Description: "Manages a Parallel File Storage Volume on Samsung Cloud Platform.\n" +
			"Access rules are managed with the separate `samsungcloudplatformv2_parallel_filestorage_access_rule` resource.",
		Attributes: map[string]schema.Attribute{
			"account_id": schema.StringAttribute{
				Computed: true,
				Description: "Account ID \n" +
					"  - example : 'rwww523320dfvwbbefefsdvwdadsfa24c' \n",
			},
			"created_at": schema.StringAttribute{
				Computed: true,
				Description: "Created At \n" +
					"  - example : '2024-07-30T04:54:33.219373' \n",
			},
			"capacity_tb": schema.Int32Attribute{
				Description: "Volume capacity(TB). \n" +
					"  - example : 10 \n" +
					"  - maximum : 1000 \n" +
					"  - minimum : 1 \n",
				Required: true,
				Validators: []validator.Int32{
					int32validator.Between(1, 1000),
				},
			},
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Identifier of the resource.",
				// planmodifier 별도 추가
				PlanModifiers: []planmodifier.String{ //  PlanModifiers 추가
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required: true,
				Description: "Volume Name \n" +
					"  - example : 'my_volume' \n" +
					"  - maxLength: 21  \n" +
					"  - minLength: 3  \n" +
					"  - pattern: `^[a-z]([a-z0-9_]){2,20}$` \n",
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile("^[a-z]([a-z0-9_]){2,20}$"), "Enter 3~21 char.(lower case, numbers, _) starting with lower case."),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name_uuid": schema.StringAttribute{
				Computed:    true,
				Description: "Actual Volume Name on the server (may include a unique suffix appended by the server).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"type_name": schema.StringAttribute{
				Required: true,
				Description: "Volume Type Name \n" +
					"  - example : 'SSD_IB' \n",
				PlanModifiers: []planmodifier.String{
					// Do not replace volumes upgraded from schema v0, whose type_name is still null in state.
					stringplanmodifier.RequiresReplaceIf(
						func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
							resp.RequiresReplace = !req.StateValue.IsNull()
						},
						"Changing type_name forces replacement, except when it is unset in a state upgraded from schema v0.",
						"Changing `type_name` forces replacement, except when it is unset in a state upgraded from schema v0.",
					),
				},
			},
			"zone": schema.StringAttribute{
				Required:    true,
				Description: "Zone",
			},
			"state": schema.StringAttribute{
				Computed:            true,
				Description:         "Volume State",
				MarkdownDescription: "Volume State",
			},
			"tags": tag.ResourceSchema(),
		},
	}
}

func (r *parallelFileStorageVolumeResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}

	inst, ok := request.ProviderData.(client.Instance)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Instance, got: %T. Please report this issue to the provider developers.", request.ProviderData),
		)

		return
	}

	r.client = inst.Client.ParallelFileStorage
	r.clients = inst.Client
}

func (r *parallelFileStorageVolumeResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	// Values from plan
	var plan parallelfilestorage.VolumeResource

	diags := request.Config.Get(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	// Create volume
	data, err := r.client.CreateVolume(ctx, plan)
	if err != nil {
		detail := client.GetDetailFromError(err)
		response.Diagnostics.AddError(
			"Error creating volume",
			"Could not create volume, unexpected error: "+err.Error()+reasonPrefix+detail,
		)
		return
	}

	// Volume State Polling
	getData, err := waitForVolumeStatus(ctx, r.client, data.Id, []string{}, []string{"available", "error"})
	if err != nil {
		response.Diagnostics.AddError(
			"Error creating volume",
			"Error waiting for volume to become available: "+err.Error(),
		)
		return
	}

	if getData.State == "error" {
		response.Diagnostics.AddError(
			"Error creating volume",
			"Error States for volume to become error",
		)
		return
	}

	volume := getData
	// Map response body to schema and populate Computed attribute values
	plan.Id = types.StringValue(volume.Id)

	tagsMap, err := tag.GetTags(r.clients, "parallel-filestorage", "volume", volume.Id, false)

	if err != nil {
		response.Diagnostics.AddError(
			"Error Reading Tag",
			err.Error(),
		)
		return
	}

	tagsMap = common.NullTagCheck(tagsMap, plan.Tags)

	state := r.MapGetResponseToState(volume, plan, tagsMap)

	diags = response.State.Set(ctx, state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

}

func (r *parallelFileStorageVolumeResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state parallelfilestorage.VolumeResource
	diags := request.State.Get(ctx, &state)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	data, err := r.client.GetVolume(ctx, state.Id.ValueString())
	if err != nil {
		detail := client.GetDetailFromError(err)
		response.Diagnostics.AddError(
			"Error Reading Volume",
			"Could not read Volume ID "+state.Id.ValueString()+": "+err.Error()+reasonPrefix+detail,
		)
		return
	}

	tagsMap, err := tag.GetTags(r.clients, "parallel-filestorage", "volume", state.Id.ValueString(), false)
	if err != nil {
		response.Diagnostics.AddError(
			"Error Reading Tag",
			err.Error(),
		)
		return
	}
	tagsMap = common.NullTagCheck(tagsMap, state.Tags)

	newState := r.MapGetResponseToState(data, state, tagsMap)

	// Set refreshed state
	diags = response.State.Set(ctx, &newState)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

}

func (r *parallelFileStorageVolumeResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state parallelfilestorage.VolumeResource
	diags := request.Plan.Get(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	diags = request.State.Get(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	//--------------- Volume Update ---------------//
	if plan.CapacityTb != state.CapacityTb {
		err := r.client.UpdateVolumeCapacityTb(ctx, plan.Id.ValueString(), plan)
		if err != nil {
			detail := client.GetDetailFromError(err)
			response.Diagnostics.AddError(
				"Error Updating Volume Capacity Tb",
				"Could not update Volume, unexpected error: "+err.Error()+reasonPrefix+detail,
			)
			return
		}
	}

	data, detailErr := r.client.GetVolume(ctx, plan.Id.ValueString())
	if detailErr != nil {
		detail := client.GetDetailFromError(detailErr)
		response.Diagnostics.AddError(
			"Error Reading Volume Capacity Tb",
			"Could not read Volume ID "+plan.Id.ValueString()+": "+detailErr.Error()+reasonPrefix+detail,
		)
		return
	}

	tagElements := plan.Tags.Elements()
	tagsMap, err := tag.UpdateTags(r.clients, "parallel-filestorage", "volume", plan.Id.ValueString(), tagElements, false)
	if err != nil {
		response.Diagnostics.AddError(
			"Error Updating Tag",
			err.Error(),
		)
		return
	}
	tagsMap = common.NullTagCheck(tagsMap, plan.Tags)

	newState := r.MapGetResponseToState(data, plan, tagsMap)
	diags = response.State.Set(ctx, newState)
	response.Diagnostics.Append(diags...)

	if response.Diagnostics.HasError() {
		return
	}
}

func (r *parallelFileStorageVolumeResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state parallelfilestorage.VolumeResource
	diags := request.State.Get(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteVolume(ctx, state.Id.ValueString())
	if err != nil {
		detail := client.GetDetailFromError(err)
		response.Diagnostics.AddError(
			"Error Deleting Volume",
			"Could not delete Volume, unexpected error: "+err.Error()+reasonPrefix+detail+
				"\nA volume cannot be deleted while access rules remain. "+
				"Rules managed by this configuration are removed first via dependency ordering; "+
				"rules registered by external automation (e.g. K8s Auto Scaling) are intentionally NOT removed by Terraform. "+
				"Inspect remaining rules with the samsungcloudplatformv2_parallel_filestorage_access_rules data source, "+
				"remove them from their owning system (stop the consumers first), then retry.",
		)
		return
	}
}

func (r *parallelFileStorageVolumeResource) MapGetResponseToState(resp *scpparallelfilestorage.VolumeShowResponseV1Dot1, state parallelfilestorage.VolumeResource, tagsMap types.Map) parallelfilestorage.VolumeResource {
	return parallelfilestorage.VolumeResource{
		AccountId:  types.StringValue(resp.AccountId),
		CreatedAt:  types.StringValue(resp.CreatedAt.Format(time.RFC3339)),
		Id:         types.StringValue(resp.Id),
		Name:       types.StringValue(state.Name.ValueString()),
		NameUuid:   types.StringValue(resp.Name),
		State:      types.StringValue(resp.State),
		TypeName:   types.StringValue(resp.TypeName),
		Zone:       types.StringValue(resp.Zone),
		CapacityTb: types.Int32Value(resp.CapacityTb),
		Tags:       tagsMap,
	}
}

func waitForVolumeStatus(ctx context.Context, parallelFilestorageClient *parallelfilestorage.Client, id string, pendingStates []string, targetStates []string) (*scpparallelfilestorage.VolumeShowResponseV1Dot1, error) {
	var showResponse *scpparallelfilestorage.VolumeShowResponseV1Dot1
	err := client.WaitForStatus(ctx, nil, pendingStates, targetStates, func() (interface{}, string, error) {
		info, err := parallelFilestorageClient.GetVolume(ctx, id)
		if err != nil {
			return nil, "", err
		}
		showResponse = info
		return info, info.State, nil
	}, -1, -1, -1, -1)
	return showResponse, err
}

func (r *parallelFileStorageVolumeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, ",")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			"Import ID must be in the format: <id>,<name>",
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[1])...)
}

// State Upgrader: v0 (access_rules included, type_name absent) → v1 (access_rules removed, type_name added)
//
// type_name is left null here; the next Read refreshes it from the API before plan,
// so existing volumes are not replaced because of the new RequiresReplace attribute.
// Access rules that were managed through the volume stay on the server untouched.
// To keep managing them in Terraform, import them as samsungcloudplatformv2_parallel_filestorage_access_rule.

// volumeResourceSchemaV0 is used only as PriorSchema to decode v0 state; the framework reads its type
// (PriorSchema.Type()) and never plans with it. Attribute flags therefore do not matter and every
// attribute is declared Optional — plan modifiers would never run here.
func volumeResourceSchemaV0() schema.Schema {
	return schema.Schema{
		Attributes: map[string]schema.Attribute{
			"account_id":  schema.StringAttribute{Optional: true},
			"created_at":  schema.StringAttribute{Optional: true},
			"capacity_tb": schema.Int32Attribute{Optional: true},
			"id":          schema.StringAttribute{Optional: true},
			"name":        schema.StringAttribute{Optional: true},
			"name_uuid":   schema.StringAttribute{Optional: true},
			"zone":        schema.StringAttribute{Optional: true},
			"state":       schema.StringAttribute{Optional: true},
			"tags":        tag.ResourceSchema(),
			"access_rules": schema.SetNestedAttribute{
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"object_id":   schema.StringAttribute{Optional: true},
						"object_type": schema.StringAttribute{Optional: true},
					},
				},
			},
		},
	}
}

func (r *parallelFileStorageVolumeResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	schemaV0 := volumeResourceSchemaV0()
	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: &schemaV0,
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				var prior parallelfilestorage.VolumeModelV0
				resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
				if resp.Diagnostics.HasError() {
					return
				}
				upgraded := parallelfilestorage.VolumeResource{
					AccountId:  prior.AccountId,
					CapacityTb: prior.CapacityTb,
					CreatedAt:  prior.CreatedAt,
					Id:         prior.Id,
					Name:       prior.Name,
					NameUuid:   prior.NameUuid,
					State:      prior.State,
					TypeName:   types.StringNull(),
					Zone:       prior.Zone,
					Tags:       prior.Tags,
				}
				resp.Diagnostics.Append(resp.State.Set(ctx, upgraded)...)
			},
		},
	}
}

package resourcemanager

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	resourcemanager "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/resourcemanagerv1d1"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/region"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpresourcemanager "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/resourcemanager/1.1"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &resourceManagerResourceGroupResource{}
	_ resource.ResourceWithConfigure   = &resourceManagerResourceGroupResource{}
	_ resource.ResourceWithImportState = &resourceManagerResourceGroupResource{}
)

// NewResourceManagerResourceGroupResource is a helper function to simplify the provider implementation.
func NewResourceManagerResourceGroupResource() resource.Resource {
	return &resourceManagerResourceGroupResource{}
}

func (r *resourceManagerResourceGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// ID 기반 단일 리소스 import 시 표준 패턴
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// resourceManagerResourceGroupResource is the data source implementation.
type resourceManagerResourceGroupResource struct {
	config  *scpsdk.Configuration
	client  *resourcemanager.Client
	clients *client.SCPClient
}

// Metadata returns the data source type name.
func (r *resourceManagerResourceGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resourcemanager_resource_group"
}

// Schema defines the schema for the data source.
func (r *resourceManagerResourceGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Resource Group",
		Attributes: map[string]schema.Attribute{
			"region": region.ResourceSchema(),
			"tags":   tag.ResourceSchema(),
			"id": schema.StringAttribute{
				Description: "The unique identifier of the resource group.  \n" +
					"  - example : '1486t61d84b354fb9135cc467owe1346'  \n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"last_updated": schema.StringAttribute{
				Description: "Timestamp of the last Terraform update of the Resource Group.  \n" +
					"  - example : '2024-05-17T00:23:17Z'  \n",
				Computed: true,
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description: "Name of the resource group.  \n" +
					"  - example : 'resource-group-1'  \n" +
					"  - maxLength : 64  \n" +
					"  - minLength : 3  \n" +
					"  - pattern : '^[가-힣ㄱ-ㅎㅏ-ㅣa-zA-Z0-9+=,.\\@_-]+$'  \n",
				Required: true,
				PlanModifiers: []planmodifier.String{
					// The update API does not accept name, so a new name needs a new resource group.
					stringplanmodifier.RequiresReplace(),
				},
			},
			common.ToSnakeCase("Description"): schema.StringAttribute{
				Description: "Description of the resource group.  \n" +
					"  - example : 'This is a resource group description.'  \n",
				Optional: true,
			},
			common.ToSnakeCase("ResourceTypes"): schema.ListAttribute{
				ElementType: types.StringType,
				Description: "A list of resource types associated with the group.  \n" +
					"  - example : [\"resourcemanager:resource-group\", \"loggingaudit:trail\"]  \n",
				Optional: true,
			},
			common.ToSnakeCase("GroupDefinitionTags"): schema.MapAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Group Definition Tags.  \n" +
					"  - example : [{\"key\": \"key1\", \"value\": \"value1\"}, {\"key\": \"key2\", \"value\": \"value2\"}]  \n",
			},
			common.ToSnakeCase("ResourceGroup"): schema.SingleNestedAttribute{
				Description: "The detailed information of the resource group.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					// The tags actually attached to the resource group, read with tag.GetTags.
					"tags": schema.MapAttribute{
						Description: "Tags attached to the resource group.",
						ElementType: types.StringType,
						Computed:    true,
					},
					common.ToSnakeCase("CreatedAt"): schema.StringAttribute{
						Description: "Creation timestamp.  \n" +
							"  - example : '2024-05-17T00:23:17Z'  \n",
						Computed: true,
					},
					common.ToSnakeCase("CreatedBy"): schema.StringAttribute{
						Description: "Creator identifier.  \n" +
							"  - example : '90dddfc2b1e04edba54ba2b41539a9ac'  \n",
						Computed: true,
					},
					common.ToSnakeCase("Description"): schema.StringAttribute{
						Description: "Description of the resource group.  \n" +
							"  - example : 'This is a discription of resource group'  \n",
						Computed: true,
					},
					common.ToSnakeCase("Id"): schema.StringAttribute{
						Description: "The unique identifier of the resource group.  \n" +
							"  - example : '1486t61d84b354fb9135cc467owe1346'  \n",
						Computed: true,
					},
					common.ToSnakeCase("ModifiedAt"): schema.StringAttribute{
						Description: "Modification timestamp.  \n" +
							"  - example : '2024-05-17T00:23:17Z'  \n",
						Computed: true,
					},
					common.ToSnakeCase("ModifiedBy"): schema.StringAttribute{
						Description: "Modifier identifier.  \n" +
							"  - example : '90dddfc2b1e04edba54ba2b41539a9ac'  \n",
						Computed: true,
					},
					common.ToSnakeCase("Name"): schema.StringAttribute{
						Description: "Name of the resource group.  \n" +
							"  - example : 'resource-group-1'  \n" +
							"  - maxLength : 64  \n" +
							"  - minLength : 3  \n" +
							"  - pattern : '^[가-힣ㄱ-ㅎㅏ-ㅣa-zA-Z0-9+=,.\\@_-]+$'  \n",
						Computed: true,
					},
					common.ToSnakeCase("Region"): schema.StringAttribute{
						Description: "The region code where the resource is located.  \n" +
							"  - example : 'kr-west1'  \n",
						Computed: true,
					},
					common.ToSnakeCase("Srn"): schema.StringAttribute{
						Description: "The Samsung Cloud Platform Resource Name (SRN) of the resource group.  \n" +
							"  - example : 'srn:s::13d97ad943ca452481d624f78391df13:kr-west1::resourcemanager:resource-group/70636f984e564b3c9e54e74a53f9318d'  \n",
						Computed: true,
					},
					common.ToSnakeCase("ResourceTypes"): schema.ListAttribute{
						ElementType: types.StringType,
						Description: "A list of resource types associated with the group.  \n" +
							"  - example : [\"resourcemanager:resource-group\", \"loggingaudit:trail\"]  \n",
						Computed: true,
					},
					common.ToSnakeCase("GroupDefinitionTags"): schema.ListNestedAttribute{
						Description:         "List of group definition tags.",
						MarkdownDescription: "A list of key-value pairs representing group definition tags.\n\nExample: `[{Key: Environment, Value: Production}]`",
						Computed:            true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								common.ToSnakeCase("Key"): schema.StringAttribute{
									Description: "The key of the tag.  \n" +
										"  - example : 'Environment'  \n" +
										"  - maxLength : 128  \n" +
										"  - minLength : 1  \n" +
										"  - pattern : '^[a-zA-Z0-9가-힣ㄱ-ㅎㅏ-ㅣ \\+\\-\\=\\.\\_:/@]*$'  \n",
									Computed: true,
								},
								common.ToSnakeCase("Value"): schema.StringAttribute{
									Description: "The value of the tag.  \n" +
										"  - example : 'production'  \n" +
										"  - maxLength : 256  \n" +
										"  - minLength : 0  \n" +
										"  - pattern : '^[a-zA-Z0-9가-힣ㄱ-ㅎㅏ-ㅣ \\+\\-\\=\\.\\_:/@]*$'  \n",
									Computed: true,
								},
							},
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the data source.
func (r *resourceManagerResourceGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = inst.Client.ResourceManagerV1Dot1
	r.clients = inst.Client
}

// Create creates the resource and sets the initial Terraform state.
func (r *resourceManagerResourceGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan resourcemanager.ResourceGroupResource
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create new Resource Group
	data, err := r.client.CreateResourceGroup(ctx, plan)

	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error creating Resource Group",
			"Could not create Resource Group, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	resourceGroup := data.ResourceGroup
	// Map response body to schema and populate Computed attribute values
	plan.Id = types.StringValue(resourceGroup.Id)

	// ID가 유효한 경우에만 폴링
	if !plan.Id.IsNull() && plan.Id.ValueString() != "" {
		// 생성 후 리소스가 준비될 때까지 대기
		err = r.waitForResourceGroupReady(ctx, plan.Id.ValueString(), 60*time.Second)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error waiting for resource group",
				"Resource Group was created but failed to become ready: "+err.Error(),
			)
			return
		}

		// 최신 상태 다시 조회
		// 1. 변수명을 showData로 변경하여 타입 충돌 방지
		showData, err := r.client.GetResourceGroup(ctx, plan.Id.ValueString())
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error reading resource group after creation",
				// 2. plan.Id를 문자열로 변환 (ValueString 사용)
				"Could not read Resource Group ID "+plan.Id.ValueString()+": "+err.Error()+"\nReason: "+detail,
			)
			return
		}
		// 3. 변수명 동기화
		resourceGroup = showData.ResourceGroup
	}

	// Refresh the input attributes from the API value, not from what the user wrote.
	resp.Diagnostics.Append(setResourceGroupInputs(ctx, &plan, resourceGroup)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tagElements := plan.Tags.Elements()
	tagsMap, err := tag.UpdateTags(r.clients, "resourcemanager", "resource-group", resourceGroup.Id, tagElements, false)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating tags",
			err.Error(),
		)
		return
	}

	var resourceTypes []string
	for _, resourceType := range resourceGroup.ResourceTypes {
		resourceTypes = append(resourceTypes, resourceType)
	}
	resourceTypesObject, diags := types.ListValueFrom(ctx, types.StringType, resourceTypes)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var groupDefinitionTags []resourcemanager.Tag
	for _, t := range resourceGroup.Tags {
		tagState := resourcemanager.Tag{
			Key:   types.StringValue(t.Key),
			Value: types.StringPointerValue(t.Value.Get()),
		}
		groupDefinitionTags = append(groupDefinitionTags, tagState)
	}

	resourceGroupModel := resourcemanager.ResourceGroup{
		CreatedAt:           types.StringValue(resourceGroup.CreatedAt.Format(time.RFC3339)),
		CreatedBy:           types.StringValue(resourceGroup.CreatedBy),
		Description:         types.StringPointerValue(resourceGroup.Description.Get()),
		Id:                  types.StringValue(resourceGroup.Id),
		ModifiedAt:          types.StringValue(resourceGroup.ModifiedAt.Format(time.RFC3339)),
		ModifiedBy:          types.StringValue(resourceGroup.ModifiedBy),
		Name:                types.StringPointerValue(resourceGroup.Name.Get()),
		Region:              types.StringPointerValue(resourceGroup.Region.Get()),
		Srn:                 types.StringValue(resourceGroup.Srn),
		Tags:                tagsMap,
		ResourceTypes:       resourceTypesObject,
		GroupDefinitionTags: groupDefinitionTags,
	}
	resourceGroupObjectValue, diags := types.ObjectValueFrom(ctx, resourceGroupModel.AttributeTypes(), resourceGroupModel)
	plan.ResourceGroup = resourceGroupObjectValue
	plan.LastUpdated = types.StringValue(time.Now().Format(time.RFC850))

	// Set state to fully populated data
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Read refreshes the Terraform state with the latest data.
func (r *resourceManagerResourceGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state resourcemanager.ResourceGroupResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get refreshed value from Resource Group
	data, err := r.client.GetResourceGroup(ctx, state.Id.ValueString())

	if err != nil {
		// 404 Not Found 감지 시 상태 제거 (SDK 에러 처리 방식에 따라 조건 수정 필요)
		if strings.Contains(err.Error(), "404") {
			resp.State.RemoveResource(ctx)
			return
		}

		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Reading Resource Group",
			"Could not read Resource Group ID "+state.Id.ValueString()+": "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	resourceGroup := data.ResourceGroup

	// Refresh the input attributes from the API value. This is what detects drift and fills an imported state.
	resp.Diagnostics.Append(setResourceGroupInputs(ctx, &state, resourceGroup)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Get Tags
	tagsMap, err := tag.GetTags(r.clients, "resourcemanager", "resource-group", resourceGroup.Id, false)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Resource Group",
			err.Error(),
		)
		return
	}

	var resourceTypes []string
	for _, resourceType := range resourceGroup.ResourceTypes {
		resourceTypes = append(resourceTypes, resourceType)
	}

	resourceTypesObject, diags := types.ListValueFrom(ctx, types.StringType, resourceTypes)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var groupDefinitionTags []resourcemanager.Tag
	for _, t := range resourceGroup.Tags {
		tagState := resourcemanager.Tag{
			Key:   types.StringValue(t.Key),
			Value: types.StringPointerValue(t.Value.Get()),
		}
		groupDefinitionTags = append(groupDefinitionTags, tagState)
	}

	resourceGroupModel := resourcemanager.ResourceGroup{
		CreatedAt:           types.StringValue(resourceGroup.CreatedAt.Format(time.RFC3339)),
		CreatedBy:           types.StringValue(resourceGroup.CreatedBy),
		Description:         types.StringPointerValue(resourceGroup.Description.Get()),
		Id:                  types.StringValue(resourceGroup.Id),
		ModifiedAt:          types.StringValue(resourceGroup.ModifiedAt.Format(time.RFC3339)),
		ModifiedBy:          types.StringValue(resourceGroup.ModifiedBy),
		Name:                types.StringPointerValue(resourceGroup.Name.Get()),
		Region:              types.StringPointerValue(resourceGroup.Region.Get()),
		Srn:                 types.StringValue(resourceGroup.Srn),
		Tags:                tagsMap,
		ResourceTypes:       resourceTypesObject,
		GroupDefinitionTags: groupDefinitionTags,
	}
	resourceGroupObjectValue, diags := types.ObjectValueFrom(ctx, resourceGroupModel.AttributeTypes(), resourceGroupModel)
	state.ResourceGroup = resourceGroupObjectValue

	// Set refreshed state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *resourceManagerResourceGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Retrieve values from plan
	var state resourcemanager.ResourceGroupResource
	diags := req.Plan.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Update existing Resource Group
	_, err := r.client.UpdateResourceGroup(ctx, state.Id.ValueString(), state)
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Updating Resource Group",
			"Could not update Resource Group, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	// Fetch updated items from GetResourceGroup as UpdateResourceGroup items are not populated.
	data, err := r.client.GetResourceGroup(ctx, state.Id.ValueString())
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Reading resourceGroup",
			"Could not read resourceGroup ID "+state.Id.ValueString()+": "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	resourceGroup := data.ResourceGroup

	resp.Diagnostics.Append(setResourceGroupInputs(ctx, &state, resourceGroup)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tagElements := state.Tags.Elements()
	tagsMap, err := tag.UpdateTags(r.clients, "resourcemanager", "resource-group", resourceGroup.Id, tagElements, false)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error updating tags",
			err.Error(),
		)
		return
	}

	var resourceTypes []string
	for _, resourceType := range resourceGroup.ResourceTypes {
		resourceTypes = append(resourceTypes, resourceType)
	}
	resourceTypesObject, diags := types.ListValueFrom(ctx, types.StringType, resourceTypes)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var groupDefinitionTags []resourcemanager.Tag
	for _, t := range resourceGroup.Tags {
		tagState := resourcemanager.Tag{
			Key:   types.StringValue(t.Key),
			Value: types.StringPointerValue(t.Value.Get()),
		}
		groupDefinitionTags = append(groupDefinitionTags, tagState)
	}

	resourceGroupModel := resourcemanager.ResourceGroup{
		CreatedAt:           types.StringValue(resourceGroup.CreatedAt.Format(time.RFC3339)),
		CreatedBy:           types.StringValue(resourceGroup.CreatedBy),
		Description:         types.StringPointerValue(resourceGroup.Description.Get()),
		Id:                  types.StringValue(resourceGroup.Id),
		ModifiedAt:          types.StringValue(resourceGroup.ModifiedAt.Format(time.RFC3339)),
		ModifiedBy:          types.StringValue(resourceGroup.ModifiedBy),
		Name:                types.StringPointerValue(resourceGroup.Name.Get()),
		Region:              types.StringPointerValue(resourceGroup.Region.Get()),
		Srn:                 types.StringValue(resourceGroup.Srn),
		Tags:                tagsMap,
		ResourceTypes:       resourceTypesObject,
		GroupDefinitionTags: groupDefinitionTags,
	}
	resourceGroupObjectValue, diags := types.ObjectValueFrom(ctx, resourceGroupModel.AttributeTypes(), resourceGroupModel)
	state.ResourceGroup = resourceGroupObjectValue
	state.LastUpdated = types.StringValue(time.Now().Format(time.RFC850))

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *resourceManagerResourceGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Retrieve values from state
	var state resourcemanager.ResourceGroupResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tag.UpdateTags(r.clients, "resourcemanager", "resource-group", state.Id.ValueString(), make(map[string]attr.Value), false)

	// Delete existing Resource Group
	err := r.client.DeleteResourceGroup(ctx, state.Id.ValueString())
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Deleting Resource Group",
			"Could not delete Resource Group, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}
}

// waitForResourceGroupReady waits until the resource group can be read.
// A resource group has no status, so "readable" is the target state.
func (r *resourceManagerResourceGroupResource) waitForResourceGroupReady(ctx context.Context, id string, timeout time.Duration) error {
	return client.WaitForStatus(ctx, nil, []string{"NOT_FOUND"}, []string{"READY"}, func() (interface{}, string, error) {
		data, err := r.client.GetResourceGroup(ctx, id)
		if err != nil {
			// Not visible yet right after the creation: keep waiting.
			if strings.HasPrefix(err.Error(), "404") {
				return struct{}{}, "NOT_FOUND", nil
			}
			return nil, "", err
		}

		if data.ResourceGroup.Id != "" {
			return data, "READY", nil
		}
		return struct{}{}, "NOT_FOUND", nil
	}, timeout, -1, -1, -1)
}

// setResourceGroupInputs refreshes the input attributes with the value read from the API.
// If they are not refreshed, a change made outside Terraform is never detected,
// and the attributes stay empty after an import.
func setResourceGroupInputs(ctx context.Context, state *resourcemanager.ResourceGroupResource, rg scpresourcemanager.CreateResourceGroup) diag.Diagnostics {
	var diags diag.Diagnostics

	state.Name = types.StringPointerValue(rg.Name.Get())
	state.Description = stringOrNull(state.Description, rg.Description.Get())

	resourceTypes, d := stringListOrNull(ctx, state.ResourceTypes, rg.ResourceTypes)
	diags.Append(d...)
	state.ResourceTypes = resourceTypes

	groupDefinitionTags := make(map[string]attr.Value, len(rg.Tags))
	for _, t := range rg.Tags {
		groupDefinitionTags[t.Key] = types.StringPointerValue(t.Value.Get())
	}
	if len(groupDefinitionTags) == 0 && state.GroupDefinitionTags.IsNull() {
		state.GroupDefinitionTags = types.MapNull(types.StringType)
	} else {
		tagsValue, d := types.MapValue(types.StringType, groupDefinitionTags)
		diags.Append(d...)
		state.GroupDefinitionTags = tagsValue
	}

	return diags
}

// stringOrNull keeps null when the API returns an empty value and the user did not write the argument.
func stringOrNull(prior types.String, value *string) types.String {
	if (value == nil || *value == "") && prior.IsNull() {
		return types.StringNull()
	}
	return types.StringPointerValue(value)
}

// stringListOrNull keeps null when the API returns an empty list and the user did not write the argument.
func stringListOrNull(ctx context.Context, prior types.List, values []string) (types.List, diag.Diagnostics) {
	if len(values) == 0 && prior.IsNull() {
		return types.ListNull(types.StringType), nil
	}
	return types.ListValueFrom(ctx, types.StringType, append([]string{}, values...))
}

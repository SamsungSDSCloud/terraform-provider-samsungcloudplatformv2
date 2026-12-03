package resourcemanager

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	resourcemanager "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/resourcemanagerv1d1"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/filter"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/region"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &resourceManagerResourceGroupDataSource{}
	_ datasource.DataSourceWithConfigure = &resourceManagerResourceGroupDataSource{}
)

// NewResourceManagerResourceGroupDataSource is a helper function to simplify the provider implementation.
func NewResourceManagerResourceGroupDataSource() datasource.DataSource {
	return &resourceManagerResourceGroupDataSource{}
}

// resourceManagerResourceGroupDataSource is the data source implementation.
type resourceManagerResourceGroupDataSource struct {
	config  *scpsdk.Configuration
	client  *resourcemanager.Client
	clients *client.SCPClient
}

// Metadata returns the data source type name.
func (d *resourceManagerResourceGroupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_resourcemanager_resource_group"
}

// Schema defines the schema for the data source.
func (d *resourceManagerResourceGroupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "resource group.",
		Attributes: map[string]schema.Attribute{
			"region": region.DataSourceSchema(),
			"tags":   tag.DataSourceSchema(),
			common.ToSnakeCase("Id"): schema.StringAttribute{
				Description: "The unique identifier of the resource group.  \n" +
					"  - example : '1486t61d84b354fb9135cc467owe1346'  \n",
				Optional: true,
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description: "The name of the resource group.  \n" +
					"  - example : 'resource-group-1'  \n" +
					"  - maxLength : 256  \n" +
					"  - minLength : 1  \n",
				Optional: true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 256),
				},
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
							"  - example : 'resource-group-1'  \n",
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
		Blocks: map[string]schema.Block{
			"filter": filter.DataSourceSchema(),
		},
	}
}

// Configure adds the provider configured client to the data source.
func (d *resourceManagerResourceGroupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.ResourceManagerV1Dot1
	d.clients = inst.Client
}

// Read refreshes the Terraform state with the latest data.
func (d *resourceManagerResourceGroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state resourcemanager.ResourceGroupDataSource

	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids, err := GetResourceGroups(d.clients, state.Id, state.Name, state.Filter, state.Tags.Elements(), "id")
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Resource Group",
			err.Error(),
		)
	}

	if len(ids) > 0 {
		id := ids[0]

		// Get refreshed value from Resource Group
		data, err := d.client.GetResourceGroup(ctx, id.ValueString())
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Reading Resource Group",
				"Could not read Resource Group ID "+state.Id.ValueString()+": "+err.Error()+"\nReason: "+detail,
			)
			return
		}

		resourceGroup := data.ResourceGroup

		var resourceTypes []string
		for _, resourceType := range resourceGroup.ResourceTypes {
			resourceTypes = append(resourceTypes, resourceType)
		}
		resourceTypesObject, _ := types.ListValueFrom(ctx, types.StringType, resourceTypes)

		var groupDefinitionTags []resourcemanager.Tag
		for _, t := range resourceGroup.Tags {
			tagState := resourcemanager.Tag{
				Key:   types.StringValue(t.Key),
				Value: types.StringPointerValue(t.Value.Get()),
			}
			groupDefinitionTags = append(groupDefinitionTags, tagState)
		}

		// The response holds the tags of the resource group itself, not the tags argument, which is a search condition.
		tagsMap, err := tag.GetTags(d.clients, "resourcemanager", "resource-group", resourceGroup.Id, false)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error reading Resource Group tags",
				"Could not read tags of Resource Group ID "+resourceGroup.Id+": "+err.Error()+"\nReason: "+detail,
			)
			return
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
		resourceGroupObjectValue, _ := types.ObjectValueFrom(ctx, resourceGroupModel.AttributeTypes(), resourceGroupModel)
		state.ResourceGroup = resourceGroupObjectValue
	}

	// Set refreshed state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

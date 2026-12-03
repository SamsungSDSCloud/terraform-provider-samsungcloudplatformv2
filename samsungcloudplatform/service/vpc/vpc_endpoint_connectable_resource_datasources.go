package vpc

import (
	"context"
	"fmt"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	vpcV1Dot4 "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/vpcv1d4"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &vpcEndpointConnectableResourceDataSource{}
	_ datasource.DataSourceWithConfigure = &vpcEndpointConnectableResourceDataSource{}
)

// NewVpcEndpointConnectableResourceDataSource is a helper function to simplify the provider implementation.
func NewVpcEndpointConnectableResourceDataSource() datasource.DataSource {
	return &vpcEndpointConnectableResourceDataSource{}
}

// vpcEndpointConnectableResourceDataSource is the data source implementation.
type vpcEndpointConnectableResourceDataSource struct {
	client1d4 *vpcV1Dot4.Client
}

func (d *vpcEndpointConnectableResourceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client1d4 = inst.Client.VpcV1Dot4 // For VPC endpoint connectable resources v1.4
}

func (d *vpcEndpointConnectableResourceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpc_vpc_endpoint_connectable_resources"
}

// Schema defines the schema for the data source.
func (d *vpcEndpointConnectableResourceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "list of vpc endpoint connectable resources.",
		Attributes: map[string]schema.Attribute{
			// Input
			common.ToSnakeCase("ResourceType"): schema.StringAttribute{
				Description: "The type of the target resource.(File Storage : FS, Object Storage : OBS, Container Registry : SCR, DNS : DNS)\n" +
					"  - example : FS | OBS | SCR | DNS",
				Required: true,
				Validators: []validator.String{
					stringvalidator.OneOf("FS", "OBS", "SCR", "DNS"),
				},
			},
			common.ToSnakeCase("VpcId"): schema.StringAttribute{
				Description: "The identifier of the VPC to list the connectable resources for.\n" +
					"  - example : 7df8abb4912e4709b1cb237daccca7a8",
				Required: true,
			},

			// Output
			common.ToSnakeCase("TotalCount"): schema.Int32Attribute{
				Description: "Count \n" +
					"  - example : 20 \n",
				Computed: true,
			},
			common.ToSnakeCase("VpcEndpointConnectableResources"): schema.ListNestedAttribute{
				Description: "A list of connectable resources.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						common.ToSnakeCase("ResourceType"): schema.StringAttribute{
							Description: "The type of the target resource.(File Storage : FS, Object Storage : OBS, Container Registry : SCR, DNS : DNS)\n" +
								"  - example : FS | OBS | SCR | DNS",
							Computed: true,
						},
						common.ToSnakeCase("ResourceKey"): schema.StringAttribute{
							Description: "The key identifying the target resource of the endpoint.\n" +
								"  - example(case: SCR/DNS) : 07c5364702384471b650147321b52173 \n" +
								"  - example(case: FS/OBS) : 1.1.1.1",
							Computed: true,
						},
						common.ToSnakeCase("ResourceInfo"): schema.StringAttribute{
							Description: "The information about the target resource of the endpoint.\n" +
								"  - example : x.samsungsdscloud.com(Registry)",
							Computed: true,
						},
					},
				},
			},
		},
	}
}

// Read refreshes the Terraform state with the latest data.
func (d *vpcEndpointConnectableResourceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state vpcV1Dot4.VpcEndpointConnectableResourceList

	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := d.client1d4.GetVpcEndpointConnectableResourceList(ctx, state)
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error reading vpc endpoint connectable resources",
			"Could not read vpc endpoint connectable resources, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	state.TotalCount = types.Int32Value(data.Count)

	// Map response body to model
	for _, resource := range data.VpcEndpointConnectableResources {
		resourceState := vpcV1Dot4.VpcEndpointConnectableResource{
			ResourceType: types.StringValue(string(resource.ResourceType)),
			ResourceKey:  types.StringValue(resource.ResourceKey),
			ResourceInfo: types.StringValue(resource.ResourceInfo),
		}
		state.VpcEndpointConnectableResources = append(state.VpcEndpointConnectableResources, resourceState)
	}

	// Set state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

package vpn

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/vpn"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &vpnVpnGatewayDataSources{}
	_ datasource.DataSourceWithConfigure = &vpnVpnGatewayDataSources{}
)

// NewVpnVpnGatewayDataSources is a helper function to simplify the provider implementation.
func NewVpnVpnGatewayDataSources() datasource.DataSource {
	return &vpnVpnGatewayDataSources{}
}

// vpnVpnGatewayDataSources is the data source implementation.
type vpnVpnGatewayDataSources struct {
	config  *scpsdk.Configuration
	client  *vpn.Client
	clients *client.SCPClient
}

// Metadata returns the data source type name.
func (d *vpnVpnGatewayDataSources) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpn_vpn_gateways"
}

func (d *vpnVpnGatewayDataSources) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "List of vpn gateway",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("Size"): schema.Int32Attribute{
				Description: "The number of items per page.\n" +
					"  - example: 20\n" +
					"  - constraints: min: 1",
				Optional: true,
			},
			common.ToSnakeCase("Sort"): schema.StringAttribute{
				Description: "The sorting criteria.\n" +
					"  - example: created_at:desc\n" +
					"  - valid: field_name:asc or field_name:desc.",
				Optional: true,
			},
			common.ToSnakeCase("Page"): schema.Int32Attribute{
				Description: "The page number for pagination.\n" +
					"  - example: 1\n" +
					"  - constraints: min: 1",
				Optional: true,
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description: "The name of the resource.\n" +
					"  - example: vpnGWProd\n" +
					"  - valid: English letters and numbers only\n" +
					"  - constraints: minLength: 1, maxLength: 20",
				Optional: true,
			},
			common.ToSnakeCase("IpAddress"): schema.StringAttribute{
				Description: "The IP address assigned to the resource.\n" +
					"  - example: 10.0.0.0/24",
				Optional: true,
			},
			common.ToSnakeCase("VpcId"): schema.StringAttribute{
				Description: "The identifier of the VPC that the resource belongs to.\n" +
					"  - example: f32265726b694b32920aa3b111f4c715",
				Optional: true,
			},
			common.ToSnakeCase("VpcName"): schema.StringAttribute{
				Description: "The name of the VPC that the resource belongs to.\n" +
					"  - example: vpcProd01",
				Optional: true,
			},
			common.ToSnakeCase("TotalCount"): schema.Int32Attribute{
				Description: "The total number of Vpn Gateway resources.\n" +
					"  - example : 2",
				Computed: true,
			},
			common.ToSnakeCase("VpnGateways"): schema.ListNestedAttribute{
				Description: "A list of vpn gateways.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						common.ToSnakeCase("Id"): schema.StringAttribute{
							Description: "The unique identifier of the resource.\n" +
								"  - example: 6a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d",
							Computed: true,
						},
						common.ToSnakeCase("AccountId"): schema.StringAttribute{
							Description: "The account ID associated with the resource.\n" +
								"  - example: 297615908b8e4ec69520a99a6777add3",
							Computed: true,
						},
						common.ToSnakeCase("Name"): schema.StringAttribute{
							Description: "The name of the resource.\n" +
								"  - example: vpnGWProd",
							Computed: true,
						},
						common.ToSnakeCase("Description"): schema.StringAttribute{
							Description: "A brief explanation or note about this resource.\n" +
								"  - example: VPN test",
							Computed: true,
						},
						common.ToSnakeCase("IpAddress"): schema.StringAttribute{
							Description: "The IP address assigned to the resource.\n" +
								"  - example: 10.0.0.0/24",
							Computed: true,
						},
						common.ToSnakeCase("IpId"): schema.StringAttribute{
							Description: "The identifier of the IP address assigned to the resource.\n" +
								"  - example: bd07e102fe574edf8a1748957c45bdbf",
							Computed: true,
						},
						common.ToSnakeCase("IpType"): schema.StringAttribute{
							Description: "The type of the IP address assigned to the resource.\n" +
								"  - example: PUBLIC\n" +
								"  - valid: PUBLIC",
							Computed: true,
						},
						common.ToSnakeCase("State"): schema.StringAttribute{
							Description: "The current state of the resource.\n" +
								"  - example: ACTIVE",
							Computed: true,
						},
						common.ToSnakeCase("VpcId"): schema.StringAttribute{
							Description: "The identifier of the VPC that the resource belongs to.\n" +
								"  - example: f32265726b694b32920aa3b111f4c715",
							Computed: true,
						},
						common.ToSnakeCase("VpcName"): schema.StringAttribute{
							Description: "The name of the VPC that the resource belongs to.\n" +
								"  - example: vpcProd01",
							Computed: true,
						},
						common.ToSnakeCase("CreatedAt"): schema.StringAttribute{
							Description: "The timestamp when the resource was created in ISO 8601 format.\n" +
								"  - example: 2025-01-15T10:30:00Z",
							Computed: true,
						},
						common.ToSnakeCase("CreatedBy"): schema.StringAttribute{
							Description: "The user ID that created the resource.\n" +
								"  - example: 6a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d",
							Computed: true,
						},
						common.ToSnakeCase("ModifiedAt"): schema.StringAttribute{
							Description: "The timestamp when the resource was last modified in ISO 8601 format.\n" +
								"  - example: 2025-06-01T14:22:00Z",
							Computed: true,
						},
						common.ToSnakeCase("ModifiedBy"): schema.StringAttribute{
							Description: "The user ID that modified the resource.\n" +
								"  - example: 6a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d",
							Computed: true,
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the data source.
func (d *vpnVpnGatewayDataSources) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.Vpn
	d.clients = inst.Client
}

func (d *vpnVpnGatewayDataSources) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state vpn.VpnGatewayDataSourceIds

	diags := req.Config.Get(ctx, &state) // datasource 블록에 작성된 configuration data 를 읽어온다.
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := d.clients.Vpn.GetVpnGatewayList(ctx, state.Size, state.Page, state.Sort, state.Name, state.IpAddress, state.VpcName, state.VpcId)

	if err != nil {
		errorMessage := fmt.Sprintf("Unable to Read Vpn Gateways. Error: %s, Config: %+v", err.Error(), state)
		resp.Diagnostics.AddError(
			"VPN Gateway Read Error",
			errorMessage,
		)
		return
	}

	contents := data.VpnGateways

	var gateways []vpn.VpnGateway

	// Map response body to model
	for _, content := range contents {
		gateway := vpn.VpnGateway{
			AccountId:   types.StringValue(content.AccountId),
			CreatedAt:   types.StringValue(content.CreatedAt.Format(time.RFC3339)),
			CreatedBy:   types.StringValue(content.CreatedBy),
			Description: types.StringPointerValue(content.Description.Get()),
			Id:          types.StringValue(content.Id),
			IpAddress:   types.StringValue(content.IpAddress),
			IpId:        types.StringValue(content.IpId),
			IpType:      types.StringValue(content.IpType),
			ModifiedAt:  types.StringValue(content.ModifiedAt.Format(time.RFC3339)),
			ModifiedBy:  types.StringValue(content.ModifiedBy),
			Name:        types.StringValue(content.Name),
			State:       types.StringValue(string(content.State)),
			VpcId:       types.StringValue(content.VpcId),
			VpcName:     types.StringValue(content.VpcName),
		}
		gateways = append(gateways, gateway)
	}

	// Map response body to model
	state.VpnGateways = gateways
	state.TotalCount = types.Int32Value(data.Count)
	state.Page = types.Int32Value(data.Page)
	state.Size = types.Int32Value(data.Size)

	// Set state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

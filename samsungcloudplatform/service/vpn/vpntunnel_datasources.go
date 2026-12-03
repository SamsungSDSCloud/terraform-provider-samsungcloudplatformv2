package vpn

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/vpn"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpvpn "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/vpn/1.1"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &vpnVpnTunnelDataSources{}
	_ datasource.DataSourceWithConfigure = &vpnVpnTunnelDataSources{}
)

// NewVpnVpnTunnelDataSources is a helper function to simplify the provider implementation.
func NewVpnVpnTunnelDataSources() datasource.DataSource {
	return &vpnVpnTunnelDataSources{}
}

// vpnVpnTunnelDataSources is the data source implementation.
type vpnVpnTunnelDataSources struct {
	config  *scpsdk.Configuration
	client  *vpn.Client
	clients *client.SCPClient
}

// Metadata returns the data source type name.
func (d *vpnVpnTunnelDataSources) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vpn_vpn_tunnels"
}

func (d *vpnVpnTunnelDataSources) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "List of vpn tunnel",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("Size"): schema.Int32Attribute{
				Description: "The number of items per page.\n" +
					"  - example: 20\n" +
					"  - constraints: min: 1",
				Optional: true,
			},
			common.ToSnakeCase("Page"): schema.Int32Attribute{
				Description: "The page number for pagination.\n" +
					"  - example: 1\n" +
					"  - constraints: min: 1",
				Optional: true,
			},
			common.ToSnakeCase("Sort"): schema.StringAttribute{
				Description: "The sorting criteria.\n" +
					"  - example: created_at:desc\n" +
					"  - valid: field_name:asc or field_name:desc.",
				Optional: true,
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description: "The name of the resource.\n" +
					"  - example: vpnGWProd\n" +
					"  - valid: English letters and numbers only\n" +
					"  - constraints: minLength: 1, maxLength: 20",
				Optional: true,
			},
			common.ToSnakeCase("VpnGatewayId"): schema.StringAttribute{
				Description: "The identifier of the VPN gateway that the resource belongs to.\n" +
					"  - example: 01c543eb4b8d42a9a3502345d4025147",
				Optional: true,
			},
			common.ToSnakeCase("VpnGatewayName"): schema.StringAttribute{
				Description: "The name of the VPN gateway that the resource belongs to.\n" +
					"  - example: vpnGWProd",
				Optional: true,
			},
			common.ToSnakeCase("Ids"): schema.ListAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "Vpn Tunnel Id List.\n" +
					"  - example: [8e83f42d823941d7a4883f0f99101ef9]",
			},
			common.ToSnakeCase("VpnTunnels"): schema.ListNestedAttribute{
				Description: "List of VPN Tunnels",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						common.ToSnakeCase("AccountId"): schema.StringAttribute{
							Description: "The account ID associated with the resource.\n" +
								"  - example: 0e3dffc50eb247a1adf4f2e5c82c4f99",
							Computed: true,
						},
						common.ToSnakeCase("CreatedAt"): schema.StringAttribute{
							Description: "The timestamp when the resource was created in ISO 8601 format.\n" +
								"  - example: 2024-05-17T00:23:17Z",
							Computed: true,
						},
						common.ToSnakeCase("CreatedBy"): schema.StringAttribute{
							Description: "The user ID that created the resource.\n" +
								"  - example: 90dddfc2b1e04edba54ba2b41539a9ac",
							Computed: true,
						},
						common.ToSnakeCase("Description"): schema.StringAttribute{
							Description: "A brief explanation or note about this resource.\n" +
								"  - example: Example Description for VPN Tunnel",
							Computed: true,
						},
						common.ToSnakeCase("Id"): schema.StringAttribute{
							Description: "The unique identifier of the resource.\n" +
								"  - example: 0fdd87aab8cb46f59b7c1f81ed03fb3e",
							Computed: true,
						},
						common.ToSnakeCase("ModifiedAt"): schema.StringAttribute{
							Description: "The timestamp when the resource was last modified in ISO 8601 format.\n" +
								"  - example: 2024-05-17T00:23:17Z",
							Computed: true,
						},
						common.ToSnakeCase("ModifiedBy"): schema.StringAttribute{
							Description: "The user ID that modified the resource.\n" +
								"  - example: 90dddfc2b1e04edba54ba2b41539a9ac",
							Computed: true,
						},
						common.ToSnakeCase("Name"): schema.StringAttribute{
							Description: "The name of the resource.\n" +
								"  - example: ExampleVpnTunnel1",
							Computed: true,
						},
						common.ToSnakeCase("Phase1"): schema.SingleNestedAttribute{
							Description: "The IKE phase 1 negotiation settings of the VPN tunnel.",
							Computed:    true,
							Attributes: map[string]schema.Attribute{
								"dpd_retry_interval": schema.Int32Attribute{
									Description: "The Dead Peer Detection retry interval in seconds.\n" +
										"  - example: 60",
									Computed: true,
								},
								"ike_version": schema.Int32Attribute{
									Description: "The IKE (Internet Key Exchange) protocol version.\n" +
										"  - example: 2",
									Computed: true,
								},
								"life_time": schema.Int32Attribute{
									Description: "The lifetime of the IKE phase 1 security association in seconds.\n" +
										"  - example: 86400",
									Computed: true,
								},
								"peer_gateway_ip": schema.StringAttribute{
									Description: "The IP address of the peer VPN gateway.\n" +
										"  - example: 123.0.0.2",
									Computed: true,
								},
							},
						},
						common.ToSnakeCase("Phase2"): schema.SingleNestedAttribute{
							Description: "The IKE phase 2 negotiation settings of the VPN tunnel.",
							Computed:    true,
							Attributes: map[string]schema.Attribute{
								"life_time": schema.Int32Attribute{
									Description: "The lifetime of the IKE phase 2 security association in seconds.\n" +
										"  - example: 43200",
									Computed: true,
								},
								"perfect_forward_secrecy": schema.StringAttribute{
									Description: "The Perfect Forward Secrecy setting for IKE phase 2.\n" +
										"  - valid: ENABLE | DISABLE\n" +
										"  - example: ENABLE",
									Computed: true,
								},
								"remote_subnets": schema.ListAttribute{
									Description: "The list of remote subnets for IKE phase 2.\n" +
										"  - example: [\"10.1.1.0/24\", \"10.1.2.0/24\", \"10.1.3.0/24\"]",
									Computed:    true,
									ElementType: types.StringType,
								},
							},
						},
						common.ToSnakeCase("State"): schema.StringAttribute{
							Description: "The current state of the resource.\n" +
								"  - valid: ACTIVE | ERROR | CREATING | EDITING | DELETING\n" +
								"  - example: ACTIVE",
							Computed: true,
						},
						common.ToSnakeCase("VpcId"): schema.StringAttribute{
							Description: "The identifier of the VPC that the resource belongs to.\n" +
								"  - example: ceb44ea5ecb34a49b16495f9a63b0718",
							Computed: true,
						},
						common.ToSnakeCase("VpcName"): schema.StringAttribute{
							Description: "The name of the VPC that the resource belongs to.\n" +
								"  - example: ExampleVPC1",
							Computed: true,
						},
						common.ToSnakeCase("VpnGatewayId"): schema.StringAttribute{
							Description: "The identifier of the VPN gateway that the resource belongs to.\n" +
								"  - example: b156740b6335468d8354eb9ef8eddf5a",
							Computed: true,
						},
						common.ToSnakeCase("VpnGatewayIpAddress"): schema.StringAttribute{
							Description: "The IP address of the VPN gateway.\n" +
								"  - example: 123.0.0.1",
							Computed: true,
						},
						common.ToSnakeCase("VpnGatewayName"): schema.StringAttribute{
							Description: "The name of the VPN gateway that the resource belongs to.\n" +
								"  - example: ExampleVpnGW1",
							Computed: true,
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the data source.
func (d *vpnVpnTunnelDataSources) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *vpnVpnTunnelDataSources) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state vpn.VpnTunnelData1d1Source

	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tunnels, ids, err := getVpnTunnelList(d.clients, state.Page, state.Size, state.Sort, state.Name, state.VpnGatewayId, state.VpnGatewayName)
	if err != nil {
		errorMessage := fmt.Sprintf("Unable to Read Vpn Tunnels v1.1. Error: %s, Config: %+v", err.Error(), state)
		resp.Diagnostics.AddError(
			"VPN Tunnel Read Error",
			errorMessage,
		)
		return
	}

	state.Ids = ids
	state.VpnTunnels = tunnels

	// Set state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func getVpnTunnelList(clients *client.SCPClient, page types.Int32, size types.Int32, sort types.String, name types.String,
	vpnGatewayId types.String, vpnGatewayName types.String) ([]vpn.VpnTunnelListItem, []types.String, error) {

	ctx := context.Background()

	data, err := clients.Vpn.GetVpnTunnelList(ctx, page, size, sort, name, vpnGatewayId, vpnGatewayName)
	if err != nil {
		return nil, nil, err
	}

	contents := data.VpnTunnels

	var tunnels []vpn.VpnTunnelListItem
	var ids []types.String

	// Map response body to model
	for _, content := range contents {
		tunnels = append(tunnels, mapVpnTunnelListItem(content))
		ids = append(ids, types.StringValue(content.Id))
	}

	return tunnels, ids, nil
}

func mapVpnTunnelListItem(content scpvpn.VpnTunnelV1Dot1) vpn.VpnTunnelListItem {
	var remoteSubnets []types.String
	for _, subnet := range content.Phase2.RemoteSubnets {
		remoteSubnets = append(remoteSubnets, types.StringValue(subnet))
	}

	return vpn.VpnTunnelListItem{
		AccountId:   types.StringValue(content.AccountId),
		CreatedAt:   types.StringValue(content.CreatedAt.Format(time.RFC3339)),
		CreatedBy:   types.StringValue(content.CreatedBy),
		Description: types.StringPointerValue(content.Description.Get()),
		Id:          types.StringValue(content.Id),
		ModifiedAt:  types.StringValue(content.ModifiedAt.Format(time.RFC3339)),
		ModifiedBy:  types.StringValue(content.ModifiedBy),
		Name:        types.StringValue(content.Name),
		Phase1: vpn.VpnPhase1ListItem{
			DpdRetryInterval: types.Int32Value(content.Phase1.DpdRetryInterval),
			IkeVersion:       types.Int32Value(content.Phase1.IkeVersion),
			LifeTime:         types.Int32Value(content.Phase1.LifeTime),
			PeerGatewayIp:    types.StringValue(content.Phase1.PeerGatewayIp),
		},
		Phase2: vpn.VpnPhase2ListItem{
			LifeTime:              types.Int32Value(content.Phase2.LifeTime),
			PerfectForwardSecrecy: types.StringValue(content.Phase2.PerfectForwardSecrecy),
			RemoteSubnets:         remoteSubnets,
		},
		State:               types.StringValue(string(content.State)),
		VpcId:               types.StringValue(content.VpcId),
		VpcName:             types.StringValue(content.VpcName),
		VpnGatewayId:        types.StringValue(content.VpnGatewayId),
		VpnGatewayIpAddress: types.StringValue(content.VpnGatewayIpAddress),
		VpnGatewayName:      types.StringValue(content.VpnGatewayName),
	}
}

package loadbalancer

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/loadbalancerv1d5"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	virtualserverutil "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/virtualserver"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &loadbalancerLoadbalancerDataSources{}
	_ datasource.DataSourceWithConfigure = &loadbalancerLoadbalancerDataSources{}
)

// NewLoadbalancerLoadbalancerDataSources is a helper function to simplify the provider implementation.
func NewLoadbalancerLoadbalancerDataSources() datasource.DataSource {
	return &loadbalancerLoadbalancerDataSources{}
}

// loadbalancerLoadbalancerDataSources is the data source implementation.
type loadbalancerLoadbalancerDataSources struct {
	config  *scpsdk.Configuration
	client  *loadbalancerv1d5.Client
	clients *client.SCPClient
}

// Metadata returns the data source type name.
func (d *loadbalancerLoadbalancerDataSources) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_loadbalancer_loadbalancers"
}

// Schema defines the schema for the data source.
func (d *loadbalancerLoadbalancerDataSources) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) { // 아직 정의하지 않은 Schema 메서드를 추가한다.
	resp.Schema = schema.Schema{
		Description: "Get List of Loadbalancers.",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("Size"): schema.Int32Attribute{
				Description: "The number of items per page.\n" +
					"  - example : 20\n",
				Optional: true,
			},
			common.ToSnakeCase("Page"): schema.Int32Attribute{
				Description: "The page number for pagination.\n" +
					"  - example : 0\n",
				Optional: true,
			},
			common.ToSnakeCase("Sort"): schema.StringAttribute{
				Description: "The sorting criteria in the format 'field_name:asc' for ascending or 'field_name:desc' for descending order.\n" +
					"  - example : created_at:desc\n",
				Optional: true,
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description: "The name of the LoadBalancer.\n" +
					"  - example : LoadBalancer01\n" +
					"  - minLength : 1\n" +
					"  - maxLength : 63\n" +
					"  - pattern : ^[a-zA-Z0-9._-]+$\n",
				Optional: true,
			},
			common.ToSnakeCase("ServiceIp"): schema.StringAttribute{
				Description: "The service IP address of the LoadBalancer.\n" +
					"  - example : 192.168.1.100\n",
				Optional: true,
			},
			common.ToSnakeCase("SubnetId"): schema.StringAttribute{
				Description: "The subnet ID where the resource is located.\n" +
					"  - example : 46c681018e33453085ca7c8db54e0076\n",
				Optional: true,
			},
			common.ToSnakeCase("VpcId"): schema.StringAttribute{
				Description: "The VPC ID where the resource is located.\n" +
					"  - example : 46c681018e33453085ca7c8db54e0076\n",
				Optional: true,
			},
			common.ToSnakeCase("Loadbalancers"): schema.ListNestedAttribute{
				Description: "List of LoadBalancers.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						common.ToSnakeCase("Id"): schema.StringAttribute{
							Description: "The unique identifier of the LoadBalancer.\n" +
								"  - example : 46c681018e33453085ca7c8db54e0076\n",
							Optional: true,
						},
						common.ToSnakeCase("Name"): schema.StringAttribute{
							Description: "The name of the LoadBalancer.\n" +
								"  - example : LoadBalancer01\n" +
								"  - minLength : 1\n" +
								"  - maxLength : 63\n" +
								"  - pattern : ^[a-zA-Z0-9._-]+$\n",
							Optional: true,
						},
						common.ToSnakeCase("ServiceIp"): schema.StringAttribute{
							Description: "The service IP address.\n" +
								"  - example : 192.168.1.100\n",
							Optional: true,
						},
						common.ToSnakeCase("SourceNatIp"): schema.StringAttribute{
							Description: "The source NAT IP address.\n" +
								"  - example : 192.168.1.101\n",
							Optional: true,
						},
						common.ToSnakeCase("State"): schema.StringAttribute{
							Description: "The current state of the Load Balancer.\n" +
								"  - example : ACTIVE\n" +
								"  - pattern : CREATING | ACTIVE | DELETING | ERROR\n",
							Optional: true,
						},
						common.ToSnakeCase("ListenerCount"): schema.Int32Attribute{
							Description: "The number of listeners attached to the LoadBalancer.\n" +
								"  - example : 2\n",
							Optional: true,
						},
						common.ToSnakeCase("PublicNatEnabled"): schema.BoolAttribute{
							Description: "Whether public NAT is enabled.\n" +
								"  - example : true\n",
							Optional: true,
						},
						common.ToSnakeCase("LayerType"): schema.StringAttribute{
							Description: "The layer type of the Load Balancer.\n" +
								"  - example : L7\n" +
								"  - pattern : L4 | L4_DSR | L7\n",
							Optional: true,
						},
						common.ToSnakeCase("SubnetId"): schema.StringAttribute{
							Description: "The subnet ID where the resource is located.\n" +
								"  - example : 46c681018e33453085ca7c8db54e0076\n",
							Optional: true,
						},
						common.ToSnakeCase("VpcId"): schema.StringAttribute{
							Description: "The VPC ID where the resource is located.\n" +
								"  - example : 46c681018e33453085ca7c8db54e0076\n",
							Optional: true,
						},
						common.ToSnakeCase("FirewallId"): schema.StringAttribute{
							Description: "The firewall ID associated with the LoadBalancer.\n" +
								"  - example : 46c681018e33453085ca7c8db54e0076\n",
							Optional: true,
						},
						common.ToSnakeCase("CreatedAt"): schema.StringAttribute{
							Description: "The timestamp when the resource was created, in ISO 8601 format.\n" +
								"  - example : 2024-01-01T00:00:00Z\n",
							Computed: true,
						},
						common.ToSnakeCase("CreatedBy"): schema.StringAttribute{
							Description: "The user id that created the resource.\n" +
								"  - example : 46c681018e33453085ca7c8db54e0076\n",
							Computed: true,
						},
						common.ToSnakeCase("ModifiedAt"): schema.StringAttribute{
							Description: "The timestamp when the resource was last modified, in ISO 8601 format.\n" +
								"  - example : 2024-01-01T00:00:00Z\n",
							Computed: true,
						},
						common.ToSnakeCase("ModifiedBy"): schema.StringAttribute{
							Description: "The user id that last modified the resource.\n" +
								"  - example : 46c681018e33453085ca7c8db54e0076\n",
							Computed: true,
						},
						common.ToSnakeCase("Zones"): schema.ListAttribute{
							ElementType: types.StringType,
							Description: "The list of availability zones where the subnet is located.\n" +
								"  - example : [\"zone-1\", \"zone-2\"]",
							MarkdownDescription: "The list of availability zones where the subnet is located.\n" +
								"  - example : [\"zone-1\", \"zone-2\"]",
							Computed: true,
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the data source.
func (d *loadbalancerLoadbalancerDataSources) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.LoadBalancerV1d5
	d.clients = inst.Client
}

// Read refreshes the Terraform state with the latest data.
func (d *loadbalancerLoadbalancerDataSources) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state loadbalancerv1d5.LoadbalancerDataSource

	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := d.client.GetLoadbalancerList(ctx, state)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Loadbalancers",
			err.Error(),
		)
		return
	}

	// Map response body to model
	for _, loadbalancerElement := range data.Loadbalancers {
		loadbalancerState := loadbalancerv1d5.Loadbalancer{
			Id:               types.StringValue(loadbalancerElement.Id),
			Name:             virtualserverutil.ToNullableStringValue(loadbalancerElement.Name.Get()),
			ServiceIp:        virtualserverutil.ToNullableStringValue(loadbalancerElement.ServiceIp.Get()),
			SourceNatIp:      virtualserverutil.ToNullableStringValue(loadbalancerElement.SourceNatIp.Get()),
			State:            virtualserverutil.ToNullableStringValue(loadbalancerElement.State.Get()),
			ListenerCount:    ToNullableIntValue(loadbalancerElement.ListenerCount.Get()),
			PublicNatEnabled: common.ToNullableBoolValue(loadbalancerElement.PublicNatEnabled.Get()),
			LayerType:        virtualserverutil.ToNullableStringValue(loadbalancerElement.LayerType.Get()),
			SubnetId:         virtualserverutil.ToNullableStringValue(loadbalancerElement.SubnetId.Get()),
			VpcId:            virtualserverutil.ToNullableStringValue(loadbalancerElement.VpcId.Get()),
			FirewallId:       virtualserverutil.ToNullableStringValue(loadbalancerElement.FirewallId.Get()),
			CreatedAt:        types.StringValue(loadbalancerElement.CreatedAt.Format(time.RFC3339)),
			CreatedBy:        types.StringValue(loadbalancerElement.CreatedBy),
			ModifiedAt:       types.StringValue(loadbalancerElement.ModifiedAt.Format(time.RFC3339)),
			ModifiedBy:       types.StringValue(loadbalancerElement.ModifiedBy),
			Zones:            convertList(loadbalancerElement.Zones),
		}

		state.Loadbalancers = append(state.Loadbalancers, loadbalancerState)
	}

	// Set state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func ToNullableIntValue(v *int32) types.Int32 {
	if v == nil {
		return types.Int32Value(0)
	}
	return types.Int32Value(*v)
}

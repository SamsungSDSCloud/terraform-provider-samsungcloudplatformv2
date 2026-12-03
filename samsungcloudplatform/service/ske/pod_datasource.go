package ske

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/ske"
	scpske "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/ske/1.7"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &skePodDataSource{}
	_ datasource.DataSourceWithConfigure = &skePodDataSource{}
)

func NewSkePodDataSource() datasource.DataSource {
	return &skePodDataSource{}
}

type skePodDataSource struct {
	client  *ske.Client
	clients *client.SCPClient
}

func (d *skePodDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ske_pods"
}

func (d *skePodDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Lists pods in a namespace of an SKE cluster (SKE API v1.7). Returns all pods including system pods — the system_object filter parameter was removed in v1.7.",
		MarkdownDescription: "Lists pods in a namespace of an SKE cluster (SKE API v1.7). Returns all pods including system pods — the system_object filter parameter was removed in v1.7.",
		Attributes: map[string]schema.Attribute{
			"cluster_id": schema.StringAttribute{
				Required:            true,
				Description:         "Cluster ID\n  - example: 9d6e2bcb69594f2c8c253471eb470ecc",
				MarkdownDescription: "Cluster ID\n  - example: 9d6e2bcb69594f2c8c253471eb470ecc",
			},
			"namespace_name": schema.StringAttribute{
				Required:            true,
				Description:         "Namespace Name\n  - example: default",
				MarkdownDescription: "Namespace Name\n  - example: default",
			},
			"total_count": schema.Int32Attribute{
				Computed:            true,
				Description:         "Number of pods returned\n  - example: 3",
				MarkdownDescription: "Number of pods returned\n  - example: 3",
			},
			"pods": schema.ListNestedAttribute{
				Computed:            true,
				Description:         "List of pods in the namespace\n  - example: {name='coredns-abc', pod_status='Running', ...}",
				MarkdownDescription: "List of pods in the namespace\n  - example: {name='coredns-abc', pod_status='Running', ...}",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"age": schema.StringAttribute{
							Computed:            true,
							Description:         "Pod age\n  - example: 1h",
							MarkdownDescription: "Pod age\n  - example: 1h",
						},
						"cluster_id": schema.StringAttribute{
							Computed:            true,
							Description:         "Cluster ID\n  - example: 9d6e2bcb69594f2c8c253471eb470ecc",
							MarkdownDescription: "Cluster ID\n  - example: 9d6e2bcb69594f2c8c253471eb470ecc",
						},
						"container_status": schema.StringAttribute{
							Computed:            true,
							Description:         "Container status\n  - example: Running",
							MarkdownDescription: "Container status\n  - example: Running",
						},
						"created_at": schema.StringAttribute{
							Computed:            true,
							Description:         "Created at (RFC3339)\n  - example: 2026-10-21T00:00:00Z",
							MarkdownDescription: "Created at (RFC3339)\n  - example: 2026-10-21T00:00:00Z",
						},
						"name": schema.StringAttribute{
							Computed:            true,
							Description:         "Pod Name\n  - example: coredns-abc123",
							MarkdownDescription: "Pod Name\n  - example: coredns-abc123",
						},
						"namespace_name": schema.StringAttribute{
							Computed:            true,
							Description:         "Namespace Name\n  - example: kube-system",
							MarkdownDescription: "Namespace Name\n  - example: kube-system",
						},
						"node_name": schema.StringAttribute{
							Computed:            true,
							Description:         "Node Name\n  - example: node-1",
							MarkdownDescription: "Node Name\n  - example: node-1",
						},
						"pod_ip": schema.StringAttribute{
							Computed:            true,
							Description:         "Pod IP\n  - example: 10.0.0.1",
							MarkdownDescription: "Pod IP\n  - example: 10.0.0.1",
						},
						"pod_status": schema.StringAttribute{
							Computed:            true,
							Description:         "Pod Status\n  - example: Running",
							MarkdownDescription: "Pod Status\n  - example: Running",
						},
						"restarts": schema.StringAttribute{
							Computed:            true,
							Description:         "Restart count\n  - example: 0",
							MarkdownDescription: "Restart count\n  - example: 0",
						},
						"uid": schema.StringAttribute{
							Computed:            true,
							Description:         "Resource ID (Pod UID)\n  - example: abc-123-def",
							MarkdownDescription: "Resource ID (Pod UID)\n  - example: abc-123-def",
						},
					},
				},
			},
		},
	}
}

func (d *skePodDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.Ske
	d.clients = inst.Client
}

func (d *skePodDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config skePodDataSourceModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, _, err := d.client.ListPods(ctx, config.ClusterId.ValueString(), config.NamespaceName.ValueString())
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Reading SKE Pods",
			"Could not read pods for cluster "+config.ClusterId.ValueString()+", namespace "+config.NamespaceName.ValueString()+": "+err.Error()+"\nReason: "+detail,
		)
		return
	}
	if data == nil {
		resp.Diagnostics.AddError(
			"Error Reading SKE Pods",
			"Empty response from ListPods for cluster "+config.ClusterId.ValueString()+", namespace "+config.NamespaceName.ValueString(),
		)
		return
	}

	config.TotalCount = types.Int32Value(data.GetCount())

	allPods := data.GetPods()
	pods := make([]ske.Pod, 0, len(allPods))
	for _, p := range allPods {
		pods = append(pods, convertPodFromSDK(p))
	}
	config.Pods = pods

	diags = resp.State.Set(ctx, &config)
	resp.Diagnostics.Append(diags...)
}

type skePodDataSourceModel struct {
	ClusterId     types.String `tfsdk:"cluster_id"`
	NamespaceName types.String `tfsdk:"namespace_name"`
	TotalCount    types.Int32  `tfsdk:"total_count"`
	Pods          []ske.Pod    `tfsdk:"pods"`
}

// convertPodFromSDK maps a SDK v1.7 PodSummary to the Terraform Pod model.
func convertPodFromSDK(p scpske.PodSummary) ske.Pod {
	var createdAtStr types.String
	if t := p.CreatedAt.Get(); t != nil {
		createdAtStr = types.StringValue(t.Format(time.RFC3339))
	} else {
		createdAtStr = types.StringNull()
	}

	return ske.Pod{
		Age:             types.StringPointerValue(p.Age.Get()),
		ClusterId:       types.StringValue(p.GetClusterId()),
		ContainerStatus: types.StringPointerValue(p.ContainerStatus.Get()),
		CreatedAt:       createdAtStr,
		Name:            types.StringValue(p.GetName()),
		NamespaceName:   types.StringValue(p.GetNamespaceName()),
		NodeName:        types.StringPointerValue(p.NodeName.Get()),
		PodIp:           types.StringPointerValue(p.PodIp.Get()),
		PodStatus:       types.StringPointerValue(p.PodStatus.Get()),
		Restarts:        types.StringPointerValue(p.Restarts.Get()),
		Uid:             types.StringValue(p.GetUid()),
	}
}

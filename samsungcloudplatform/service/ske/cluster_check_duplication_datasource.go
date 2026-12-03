package ske

import (
	"context"
	"fmt"
	"regexp"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/ske"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &skeClusterCheckDuplicationDataSource{}
	_ datasource.DataSourceWithConfigure = &skeClusterCheckDuplicationDataSource{}
)

func NewSkeClusterCheckDuplicationDataSource() datasource.DataSource {
	return &skeClusterCheckDuplicationDataSource{}
}

type skeClusterCheckDuplicationDataSource struct {
	client  *ske.Client
	clients *client.SCPClient
}

func (d *skeClusterCheckDuplicationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ske_cluster_check_duplication"
}

func (d *skeClusterCheckDuplicationDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Checks whether a cluster name is already in use in the project.",
		MarkdownDescription: "Checks whether a cluster name is already in use in the project.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Required:            true,
				Description:         "Cluster Name to check for duplication\n  - maxLength: 30\n  - minLength: 3\n  - pattern: ^[a-z][a-z0-9\\-]*[a-z0-9]$\n  - example: sample-cluster",
				MarkdownDescription: "Cluster Name to check for duplication\n  - maxLength: 30\n  - minLength: 3\n  - pattern: ^[a-z][a-z0-9\\-]*[a-z0-9]$\n  - example: sample-cluster",
				Validators: []validator.String{
					stringvalidator.LengthBetween(3, 30),
					stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z][a-z0-9\-]*[a-z0-9]$`), ""),
				},
			},
			"is_duplicated": schema.BoolAttribute{
				Description:         "Whether the cluster name is already in use. True when a cluster with the same name exists, false when the name is available.\n  - example: true",
				MarkdownDescription: "Whether the cluster name is already in use. True when a cluster with the same name exists, false when the name is available.\n  - example: true",
				Computed:            true,
			},
		},
	}
}

func (d *skeClusterCheckDuplicationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *skeClusterCheckDuplicationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config skeClusterCheckDuplicationDataSourceModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := d.client.CheckClusterNameDuplication(ctx, config.Name.ValueString())
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Checking SKE Cluster Name Duplication",
			"Could not check duplication for cluster name "+config.Name.ValueString()+": "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	config.IsDuplicated = types.BoolValue(data.IsDuplicated)

	diags = resp.State.Set(ctx, &config)
	resp.Diagnostics.Append(diags...)
}

type skeClusterCheckDuplicationDataSourceModel struct {
	Name         types.String `tfsdk:"name"`
	IsDuplicated types.Bool   `tfsdk:"is_duplicated"`
}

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
	_ datasource.DataSource              = &skeNodepoolCheckDuplicationDataSource{}
	_ datasource.DataSourceWithConfigure = &skeNodepoolCheckDuplicationDataSource{}
)

// skeNodepoolCheckDuplicationDataSource is the data source implementation.
type skeNodepoolCheckDuplicationDataSource struct {
	client *ske.Client
}

func NewSkeNodepoolCheckDuplicationDataSource() datasource.DataSource {
	return &skeNodepoolCheckDuplicationDataSource{}
}

//// datasource.DataSource Interface Methods

func (d *skeNodepoolCheckDuplicationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ske_nodepool_check_duplication"
}

func (d *skeNodepoolCheckDuplicationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Checks whether a nodepool name is already in use in an SKE cluster.",
		MarkdownDescription: "Checks whether a nodepool name is already in use in an SKE cluster.",
		Attributes: map[string]schema.Attribute{
			"cluster_id": schema.StringAttribute{
				Required:            true,
				Description:         "Cluster ID\n  - example: 70a599e031e749b7b260868f441e862b",
				MarkdownDescription: "Cluster ID\n  - example: 70a599e031e749b7b260868f441e862b",
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^[0-9a-f]{32}$`), "cluster_id must be 32 lowercase hexadecimal characters"),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				Description:         "Nodepool Name\n  - minLength: 3\n  - maxLength: 20\n  - pattern: ^[a-z][a-z0-9\\-]*[a-z0-9]$\n  - example: sample-nodepool",
				MarkdownDescription: "Nodepool Name\n  - minLength: 3\n  - maxLength: 20\n  - pattern: ^[a-z][a-z0-9\\-]*[a-z0-9]$\n  - example: sample-nodepool",
				Validators: []validator.String{
					stringvalidator.LengthBetween(3, 20),
					stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z][a-z0-9\-]*[a-z0-9]$`), "name must start with a lowercase letter, end with a lowercase letter or digit, and contain only lowercase letters, digits, or hyphens"),
				},
			},
			"is_duplicated": schema.BoolAttribute{
				Computed:            true,
				Description:         "Whether the nodepool name is already in use in the cluster (true: duplicated, false: available). Names of deleting nodepools are also considered in use.",
				MarkdownDescription: "Whether the nodepool name is already in use in the cluster (true: duplicated, false: available). Names of deleting nodepools are also considered in use.",
			},
		},
	}
}

func (d *skeNodepoolCheckDuplicationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state ske.NodepoolCheckDuplicationDataSource

	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := d.client.CheckNodepoolNameDuplication(ctx, state.ClusterId.ValueString(), state.Name.ValueString())

	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Checking Nodepool Name Duplication",
			"Could not check duplication for cluster "+state.ClusterId.ValueString()+", name "+state.Name.ValueString()+": "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	if data == nil {
		resp.Diagnostics.AddError(
			"Empty Response from SKE API",
			fmt.Sprintf("API returned success but an empty body for cluster %s, name %s. Retry or contact support.", state.ClusterId.ValueString(), state.Name.ValueString()),
		)
		return
	}

	state.IsDuplicated = types.BoolValue(data.GetIsDuplicated())

	// Set refreshed state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

//// datasource.DataSourceWithConfigure Interface Methods

func (d *skeNodepoolCheckDuplicationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.Ske
}

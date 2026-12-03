package filestorage

import (
	"context"
	"fmt"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/filestorage"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &fileStorageVolumeDataSources{}
	_ datasource.DataSourceWithConfigure = &fileStorageVolumeDataSources{}
)

func NewFileStorageVolumeDataSources() datasource.DataSource {
	return &fileStorageVolumeDataSources{}
}

type fileStorageVolumeDataSources struct {
	config  *scpsdk.Configuration
	client  *filestorage.Client
	clients *client.SCPClient
}

func (d *fileStorageVolumeDataSources) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_filestorage_volumes"
}

func (d *fileStorageVolumeDataSources) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Lists of Volumes.",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("Offset"): schema.Int32Attribute{
				Description: "Offset \n" +
					"  - example : 0 \n" +
					"  - maximum: 10000  \n" +
					"  - minimum: 0  \n",
				Optional: true,
				Validators: []validator.Int32{
					int32validator.Between(0, 10000),
				},
			},
			common.ToSnakeCase("Limit"): schema.Int32Attribute{
				Description: "Limit \n" +
					"  - example : 20 \n",
				Optional: true,
			},
			common.ToSnakeCase("Sort"): schema.StringAttribute{
				Description: "Sort \n" +
					"  - example : 'created_at:asc' \n",
				Optional: true,
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description: "Volume Name to search for. Partial, case-sensitive match against the actual volume name on the server, " +
					"which includes the suffix appended by the server (see `name_uuid` of the volume resource). \n" +
					"  - example : 'my_volume' \n" +
					"  - minLength: 1  \n",
				Optional: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			common.ToSnakeCase("TypeName"): schema.StringAttribute{
				Description: "The storage tier type for filtering volumes, e.g. HDD (standard HDD), SSD (solid-state drive), HighPerformanceSSD (high-performance SSD), SSD_SAP_S (SAP standard), SSD_SAP_E (SAP enterprise). Available values depend on the environment and product. \n" +
					"  - example: 'HDD' \n",
				Optional: true,
			},
			common.ToSnakeCase("Ids"): schema.ListAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "Volume ID List \n" +
					"  - example: ['bfdbabf2-04d9-4e8b-a205-020f8e6da438'] \n",
			},
		},
	}
}

func (d *fileStorageVolumeDataSources) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}

	inst, ok := request.ProviderData.(client.Instance)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Instance, got: %T. Plase report this issue to the provider developers.", request.ProviderData),
		)

		return
	}

	d.client = inst.Client.FileStorage
	d.clients = inst.Client
}

func (d *fileStorageVolumeDataSources) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state filestorage.VolumeDataSourceIds

	diags := request.Config.Get(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	ids, err := GetVolumeIds(d.clients, ctx, state)
	if err != nil {
		response.Diagnostics.AddError("Unable to Read Volumes", err.Error())
		return
	}

	state.Ids = ids

	diags = response.State.Set(ctx, &state)
	response.Diagnostics.Append(diags...)

	if response.Diagnostics.HasError() {
		return
	}

}

func GetVolumeIds(client *client.SCPClient, ctx context.Context, state filestorage.VolumeDataSourceIds) ([]types.String, error) {
	data, err := client.FileStorage.GetVolumeList(ctx, state)
	if err != nil {
		return nil, err
	}

	contents := data.Filestorages

	var ids []types.String
	for _, content := range contents {
		ids = append(ids, types.StringValue(content.Id))
	}

	return ids, nil
}

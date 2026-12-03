package backup

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/backup"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	backuputil "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/backup"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/filter"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &backupBackupDataSource{}
	_ datasource.DataSourceWithConfigure = &backupBackupDataSource{}
)

func NewBackupBackupDataSource() datasource.DataSource {
	return &backupBackupDataSource{}
}

type backupBackupDataSource struct {
	config  *scpsdk.Configuration
	client  *backup.Client
	clients *client.SCPClient
}

func (d *backupBackupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_backup_backup"
}

func (d *backupBackupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Show Backup.",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("Id"): schema.StringAttribute{
				Description: "ID" +
					"  - example: 'b9261af7ab4a48fd9f1b7c46608767f2'",
				Optional: true,
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description: "Backup name" +
					"  - example: 'terraformtestbackup01'",
				Optional: true,
			},
			common.ToSnakeCase("ServerName"): schema.StringAttribute{
				Description: "Backup server name",
				Optional:    true,
			},
			common.ToSnakeCase("Backup"): schema.SingleNestedAttribute{
				Description: "A detail of Backup.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					common.ToSnakeCase("Id"): schema.StringAttribute{
						Description: "ID \n" +
							"  - example: 'b9261af7ab4a48fd9f1b7c46608767f2'",
						Computed: true,
					},
					common.ToSnakeCase("Name"): schema.StringAttribute{
						Description: "Backup name \n" +
							"  - example: 'terraformtestbackup01'",
						Computed: true,
					},
					common.ToSnakeCase("PolicyType"): schema.StringAttribute{
						Description: "PolicyType is the type field of a Backup policy \n" +
							"  - example: 'VM_IMAGE' \n" +
							"  - pattern: `^(VM_IMAGE)$`",
						Computed: true,
					},
					common.ToSnakeCase("RetentionPeriod"): schema.StringAttribute{
						Description: "Backup retention period \n" +
							"  - example: 'MONTH_1' \n" +
							"  - pattern: `^(WEEK_2|MONTH_1|MONTH_3|MONTH_6|YEAR_1)$`",
						Computed: true,
					},
					common.ToSnakeCase("RoleType"): schema.StringAttribute{
						Description: "Backup role type \n" +
							"  - example: 'ORIGINAL' \n" +
							"  - pattern: `^(ORIGINAL)$`",
						Computed: true,
					},
					common.ToSnakeCase("ServerName"): schema.StringAttribute{
						Description: "Backup server name",
						Computed:    true,
					},
					common.ToSnakeCase("State"): schema.StringAttribute{
						Description: "Backup state \n" +
							"  - example: 'AVAILABLE' \n",
						Computed: true,
					},
					common.ToSnakeCase("EncryptEnabled"): schema.BoolAttribute{
						Description: "Whether to use Encryption \n" +
							"  - example: true",
						Computed: true,
					},
					common.ToSnakeCase("PolicyCategory"): schema.StringAttribute{
						Description: "PolicyCategory is the category field of a Backup policy. \n" +
							"  - example: 'AGENTLESS' \n" +
							"  - pattern: `^(AGENTLESS)$`",
						Computed: true,
					},
					common.ToSnakeCase("ServerCategory"): schema.StringAttribute{
						Description: "Category of the server to be backup \n" +
							"  - example: 'VIRTUAL_SERVER' \n" +
							"  - pattern: `^(VIRTUAL_SERVER|ACCELERATED_SERVER|GPU_SERVER)$`",
						Computed: true,
					},
					common.ToSnakeCase("ServerUuid"): schema.StringAttribute{
						Description: "Backup server UUID \n" +
							"  - example: 'YOUR RESOURCE'S SERVER_UUID'",
						Computed: true,
					},
					common.ToSnakeCase("ModifiedAt"): schema.StringAttribute{
						Description: "Modified At \n" +
							"  - example: 2024-05-17T00:23:17Z",
						Computed: true,
					},
					common.ToSnakeCase("ModifiedBy"): schema.StringAttribute{
						Description: "Modified By \n" +
							"  - example: 7d21d8f464b54de6a44ebfd2c0a56787",
						Computed: true,
					},

					common.ToSnakeCase("CreatedAt"): schema.StringAttribute{
						Description: "Created At \n" +
							"  - example: 2024-05-17T00:23:17Z",
						Computed: true,
					},
					common.ToSnakeCase("CreatedBy"): schema.StringAttribute{
						Description: "Created By \n" +
							"  - example: 7d21d8f464b54de6a44ebfd2c0a56787",
						Computed: true,
					},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"filter": filter.DataSourceSchema(),
		},
	}
}

func (d *backupBackupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.Backup
	d.clients = inst.Client
}

func (d *backupBackupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state backup.BackupDataSource

	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ids, err := GetBackups(d.clients, state.Name, state.ServerName, state.Filter)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Backup",
			err.Error(),
		)
	}

	if len(ids) > 0 || !state.Id.IsNull() {
		id := backuputil.SetResourceIdentifier(state.Id, ids, &resp.Diagnostics)
		if resp.Diagnostics.HasError() {
			return
		}

		data, _, err := d.client.GetBackup(ctx, id.ValueString())
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Reading Backup",
				"Could not read Backup ID "+id.ValueString()+": "+err.Error()+"\nReason: "+detail,
			)
			return
		}

		var backupModel = backup.Backup{
			State:           types.StringValue(data.State),
			ServerName:      types.StringValue(data.ServerName),
			RoleType:        types.StringValue(data.RoleType),
			RetentionPeriod: types.StringValue(data.RetentionPeriod),
			PolicyType:      types.StringValue(data.PolicyType),
			Name:            types.StringValue(data.Name),
			EncryptEnabled:  types.BoolPointerValue(data.EncryptEnabled.Get()),
			PolicyCategory:  types.StringValue(data.PolicyCategory),
			ServerCategory:  types.StringValue(data.ServerCategory),
			ServerUuid:      types.StringValue(data.ServerUuid),
			ModifiedBy:      types.StringValue(data.ModifiedBy),
			ModifiedAt:      types.StringValue(data.ModifiedAt.Format(time.RFC3339)),
			Id:              types.StringValue(data.Id),
			CreatedBy:       types.StringValue(data.CreatedBy),
			CreatedAt:       types.StringValue(data.CreatedAt.Format(time.RFC3339)),
		}
		backupObjectValue, _ := types.ObjectValueFrom(ctx, backupModel.AttributeTypes(), backupModel)
		state.Backup = backupObjectValue
	}

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

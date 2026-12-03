package vertica

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/vertica"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &verticaClusterDataSource{}
	_ datasource.DataSourceWithConfigure = &verticaClusterDataSource{}
)

func NewVerticaClusterDataSource() datasource.DataSource {
	return &verticaClusterDataSource{}
}

type verticaClusterDataSource struct {
	config  *scpsdk.Configuration
	client  *vertica.Client
	clients *client.SCPClient
}

func (d *verticaClusterDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vertica_cluster"
}

func (d *verticaClusterDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Show Cluster.",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("Id"): schema.StringAttribute{
				Description:         "Cluster ID\n  - example: a153487c60a84cd086667590b0f3700a",
				MarkdownDescription: "Cluster ID\n  - example: a153487c60a84cd086667590b0f3700a",
				Optional:            true,
			},
			common.ToSnakeCase("Cluster"): schema.SingleNestedAttribute{
				Description: "A detail of Cluster.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					common.ToSnakeCase("AccountId"): schema.StringAttribute{
						Description: "The identifier of the account that owns the endpoint.\n" +
							"  - example : 7df8abb4912e4709b1cb237daccca7a8",
						MarkdownDescription: "The identifier of the account that owns the endpoint.\n" +
							"  - example : 7df8abb4912e4709b1cb237daccca7a8",
						Computed: true,
					},
					common.ToSnakeCase("AllowableIpAddresses"): schema.SetAttribute{
						ElementType:         types.StringType,
						Description:         "Allowed IP addresses list  \n  - example: ['192.168.10.1/32']",
						MarkdownDescription: "Allowed IP addresses list  \n  - example: ['192.168.10.1/32']",
						Computed:            true,
					},
					common.ToSnakeCase("ConsoleIncluded"): schema.BoolAttribute{
						Description:         "Management Console included state\n  - example: false",
						MarkdownDescription: "Management Console included state\n  - example: false",
						Computed:            true,
					},
					common.ToSnakeCase("NatEnabled"): schema.BoolAttribute{
						Description:         "NAT availability\n  - example: true",
						MarkdownDescription: "NAT availability\n  - example: true",
						Computed:            true,
					},
					common.ToSnakeCase("DbaasEngine"): schema.StringAttribute{
						Description:         "DBaaS engine\n  - example: Vertica",
						MarkdownDescription: "DBaaS engine\n  - example: Vertica",
						Computed:            true,
					},
					common.ToSnakeCase("DbaasEngineVersionName"): schema.StringAttribute{
						Description:         "DBaaS engine version name\n  - example: Vertica ENTERPRISE 24.2.0-2",
						MarkdownDescription: "DBaaS engine version name\n  - example: Vertica ENTERPRISE 24.2.0-2",
						Computed:            true,
					},
					common.ToSnakeCase("Id"): schema.StringAttribute{
						Description:         "Identifier of the resource.\n  - example: a153487c60a84cd086667590b0f3700a",
						MarkdownDescription: "Identifier of the resource.\n  - example: a153487c60a84cd086667590b0f3700a",
						Computed:            true,
					},
					common.ToSnakeCase("InitConfigOption"): schema.SingleNestedAttribute{
						Description: "InitConfigOption.",
						Computed:    true,
						Attributes: map[string]schema.Attribute{
							common.ToSnakeCase("BackupOption"): schema.SingleNestedAttribute{
								Description: "BackupOption",
								Computed:    true,
								Attributes: map[string]schema.Attribute{
									common.ToSnakeCase("RetentionPeriodDay"): schema.StringAttribute{
										Description:         "Backup retention period (day) \n  - example: 7",
										MarkdownDescription: "Backup retention period (day) \n  - example: 7",
										Computed:            true,
									},
									common.ToSnakeCase("StartingTimeHour"): schema.StringAttribute{
										Description:         "Backup starting time (hour) \n  - example: 12",
										MarkdownDescription: "Backup starting time (hour) \n  - example: 12",
										Computed:            true,
									},
								},
							},
							common.ToSnakeCase("DatabaseLocale"): schema.StringAttribute{
								Description:         "Database locale\n  - example: ko_KR.utf8",
								MarkdownDescription: "Database locale\n  - example: ko_KR.utf8",
								Computed:            true,
							},
							common.ToSnakeCase("DatabaseName"): schema.StringAttribute{
								Description:         "Database name\n  - example: mydb",
								MarkdownDescription: "Database name\n  - example: mydb",
								Computed:            true,
							},
							common.ToSnakeCase("DatabasePort"): schema.Int32Attribute{
								Description:         "Database service port\n  - example: 5433",
								MarkdownDescription: "Database service port\n  - example: 5433",
								Computed:            true,
							},
							common.ToSnakeCase("DatabaseUserName"): schema.StringAttribute{
								Description:         "Database user name\n  - example: mydb",
								MarkdownDescription: "Database user name\n  - example: mydb",
								Computed:            true,
							},
							common.ToSnakeCase("McPort"): schema.Int32Attribute{
								Description:         "Management Console port\n  - example: 5450",
								MarkdownDescription: "Management Console port\n  - example: 5450",
								Computed:            true,
							},
						},
					},
					common.ToSnakeCase("InstanceCount"): schema.Int32Attribute{
						Description:         "Instance Count\n  - example: 3",
						MarkdownDescription: "Instance Count\n  - example: 3",
						Computed:            true,
					},
					common.ToSnakeCase("InstanceGroups"): schema.ListNestedAttribute{
						Description: "InstanceGroups",
						Computed:    true,
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								common.ToSnakeCase("Id"): schema.StringAttribute{
									Description:         "Instance group ID.\n  - example: ee48b333d5a84097adc079dec17ab872",
									MarkdownDescription: "Instance group ID.\n  - example: ee48b333d5a84097adc079dec17ab872",
									Computed:            true,
								},
								common.ToSnakeCase("RoleType"): schema.StringAttribute{
									Description:         "Role type\n  - example: DATA",
									MarkdownDescription: "Role type\n  - example: DATA",
									Computed:            true,
								},
								common.ToSnakeCase("ServerTypeName"): schema.StringAttribute{
									Description:         "Server type name\n  - example: db1v1m2",
									MarkdownDescription: "Server type name\n  - example: db1v1m2",
									Computed:            true,
								},
								common.ToSnakeCase("BlockStorageGroups"): schema.ListNestedAttribute{
									Description: "BlockStorageGroups",
									Computed:    true,
									NestedObject: schema.NestedAttributeObject{
										Attributes: map[string]schema.Attribute{
											common.ToSnakeCase("Id"): schema.StringAttribute{
												Description:         "Block storage group ID\n  - example: 1cf2c013bace4960878dfff31f6feec5",
												MarkdownDescription: "Block storage group ID\n  - example: 1cf2c013bace4960878dfff31f6feec5",
												Computed:            true,
											},
											common.ToSnakeCase("Name"): schema.StringAttribute{
												Description:         "Block storage group name\n  - example: cluster-Disk-00",
												MarkdownDescription: "Block storage group name\n  - example: cluster-Disk-00",
												Computed:            true,
											},
											common.ToSnakeCase("RoleType"): schema.StringAttribute{
												Description:         "Block storage role type\n  - example: OS",
												MarkdownDescription: "Block storage role type\n  - example: OS",
												Computed:            true,
											},
											common.ToSnakeCase("SizeGb"): schema.Int32Attribute{
												Description:         "Size (GB)\n  - example: 104",
												MarkdownDescription: "Size (GB)\n  - example: 104",
												Computed:            true,
											},
											common.ToSnakeCase("VolumeType"): schema.StringAttribute{
												Description:         "Volume type\n  - example: SSD",
												MarkdownDescription: "Volume type\n  - example: SSD",
												Computed:            true,
											},
											common.ToSnakeCase("MaxIops"): schema.Int32Attribute{
												Description:         "Max IOPS (only for SSD_Provisioned volume type)\n  - example: 5000",
												MarkdownDescription: "Max IOPS (only for SSD_Provisioned volume type)\n  - example: 5000",
												Computed:            true,
											},
											common.ToSnakeCase("MaxThroughput"): schema.Int32Attribute{
												Description:         "Max throughput in MB/s (only for SSD_Provisioned volume type)\n  - example: 250",
												MarkdownDescription: "Max throughput in MB/s (only for SSD_Provisioned volume type)\n  - example: 250",
												Computed:            true,
											},
										},
									},
								},
								common.ToSnakeCase("Instances"): schema.ListNestedAttribute{
									Description: "Instances",
									Computed:    true,
									NestedObject: schema.NestedAttributeObject{
										Attributes: map[string]schema.Attribute{
											common.ToSnakeCase("Name"): schema.StringAttribute{
												Description:         "Instance name\n  - example: test001",
												MarkdownDescription: "Instance name\n  - example: test001",
												Computed:            true,
											},
											common.ToSnakeCase("RoleType"): schema.StringAttribute{
												Description:         "Role type\n  - example: DATA",
												MarkdownDescription: "Role type\n  - example: DATA",
												Computed:            true,
											},
											common.ToSnakeCase("ServiceIpAddress"): schema.StringAttribute{
												Description:         "User subnet IP address\n  - example: 192.168.4.22",
												MarkdownDescription: "User subnet IP address\n  - example: 192.168.4.22",
												Computed:            true,
											},
											common.ToSnakeCase("PublicIpId"): schema.StringAttribute{
												Description:         "Public IP ID\n  - example: 90a68b14850741598ecacd0eb190873e",
												MarkdownDescription: "Public IP ID\n  - example: 90a68b14850741598ecacd0eb190873e",
												Computed:            true,
											},
											common.ToSnakeCase("ZoneName"): schema.StringAttribute{
												Description:         "Zone name where the instance is deployed\n  - example: kr-west1-a",
												MarkdownDescription: "Zone name where the instance is deployed\n  - example: kr-west1-a",
												Computed:            true,
											},
											common.ToSnakeCase("LocalIpAddress"): schema.StringAttribute{
												Description:         "Local IP address allocated in the Local Subnet\n  - example: 192.168.10.10",
												MarkdownDescription: "Local IP address allocated in the Local Subnet\n  - example: 192.168.10.10",
												Computed:            true,
											},
										},
									},
								},
							},
						},
					},
					common.ToSnakeCase("MaintenanceOption"): schema.SingleNestedAttribute{
						Description: "MaintenanceOption",
						Computed:    true,
						Attributes: map[string]schema.Attribute{
							common.ToSnakeCase("PeriodHour"): schema.StringAttribute{
								Description:         "Period in hours\n  - example: 1",
								MarkdownDescription: "Period in hours\n  - example: 1",
								Computed:            true,
							},
							common.ToSnakeCase("StartingDayOfWeek"): schema.StringAttribute{
								Description:         "Starting day of week\n  - example: MON",
								MarkdownDescription: "Starting day of week\n  - example: MON",
								Computed:            true,
							},
							common.ToSnakeCase("StartingTime"): schema.StringAttribute{
								Description:         "Starting time\n  - example: 0000",
								MarkdownDescription: "Starting time\n  - example: 0000",
								Computed:            true,
							},
							common.ToSnakeCase("UseMaintenanceOption"): schema.BoolAttribute{
								Description:         "Use maintenance option\n  - example: true",
								MarkdownDescription: "Use maintenance option\n  - example: true",
								Computed:            true,
							},
						},
					},
					common.ToSnakeCase("Name"): schema.StringAttribute{
						Description:         "Cluster name\n  - example: mytest",
						MarkdownDescription: "Cluster name\n  - example: mytest",
						Computed:            true,
					},
					common.ToSnakeCase("ProductType"): schema.StringAttribute{
						Description:         "Product type\n  - example: Vertica",
						MarkdownDescription: "Product type\n  - example: Vertica",
						Computed:            true,
					},
					common.ToSnakeCase("RoleType"): schema.StringAttribute{
						Description:         "Role type\n  - example: ORIGIN",
						MarkdownDescription: "Role type\n  - example: ORIGIN",
						Computed:            true,
					},
					common.ToSnakeCase("ServiceState"): schema.StringAttribute{
						Description:         "Service state\n  - example: RUNNING",
						MarkdownDescription: "Service state\n  - example: RUNNING",
						Computed:            true,
					},
					common.ToSnakeCase("SoftwareVersion"): schema.StringAttribute{
						Description:         "Software version\n  - example: ENTERPRISE 24.2.0-2",
						MarkdownDescription: "Software version\n  - example: ENTERPRISE 24.2.0-2",
						Computed:            true,
					},
					common.ToSnakeCase("SubnetId"): schema.StringAttribute{
						Description:         "Subnet ID\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
						MarkdownDescription: "Subnet ID\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
						Computed:            true,
					},
					common.ToSnakeCase("LocalSubnetId"): schema.StringAttribute{
						Description:         "Local Subnet ID for the heartbeat network\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
						MarkdownDescription: "Local Subnet ID for the heartbeat network\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
						Computed:            true,
					},
					common.ToSnakeCase("Timezone"): schema.StringAttribute{
						Description:         "Timezone\n  - example: Asia/Seoul",
						MarkdownDescription: "Timezone\n  - example: Asia/Seoul",
						Computed:            true,
					},
					common.ToSnakeCase("CreatedAt"): schema.StringAttribute{
						Description:         "Created At\n  - example: 2024-05-17T00:23:17Z",
						MarkdownDescription: "Created At\n  - example: 2024-05-17T00:23:17Z",
						Computed:            true,
					},
					common.ToSnakeCase("CreatedBy"): schema.StringAttribute{
						Description:         "Created by\n  - example: 7d21d8f464b54de6a44ebfd2c0a56787",
						MarkdownDescription: "Created by\n  - example: 7d21d8f464b54de6a44ebfd2c0a56787",
						Computed:            true,
					},
					common.ToSnakeCase("ModifiedAt"): schema.StringAttribute{
						Description:         "Modified At\n  - example: 2024-05-17T00:23:17Z",
						MarkdownDescription: "Modified At\n  - example: 2024-05-17T00:23:17Z",
						Computed:            true,
					},
					common.ToSnakeCase("ModifiedBy"): schema.StringAttribute{
						Description:         "Modified by\n  - example: 7d21d8f464b54de6a44ebfd2c0a56787",
						MarkdownDescription: "Modified by\n  - example: 7d21d8f464b54de6a44ebfd2c0a56787",
						Computed:            true,
					},
					common.ToSnakeCase("ServiceWatchLogCollection"): schema.BoolAttribute{
						Description:         "ServiceWatchLogCollection\n - example: false",
						MarkdownDescription: "ServiceWatchLogCollection\n - example: false",
						Computed:            true,
					},
				},
			},
		},
	}
}

func (d *verticaClusterDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.Vertica
	d.clients = inst.Client
}

func (d *verticaClusterDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state vertica.ClusterDataSourceDetail

	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, _, err := d.client.GetCluster(ctx, state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Cluster",
			err.Error(),
		)
		return
	}

	var allowableIpAddresses types.Set
	if len(data.AllowableIpAddresses) == 0 {
		allowableIpAddresses, _ = types.SetValue(types.StringType, []attr.Value{})
	} else {
		ipAddresses := make([]attr.Value, len(data.AllowableIpAddresses))
		for i, ipAddress := range data.AllowableIpAddresses {
			ipAddresses[i] = types.StringValue(ipAddress)
		}
		allowableIpAddresses, _ = types.SetValue(types.StringType, ipAddresses)
	}

	var BackupOption = vertica.BackupOption{}
	if data.InitConfigOption.BackupOption.Get() != nil {
		BackupOption = vertica.BackupOption{
			RetentionPeriodDay: types.StringValue(data.InitConfigOption.BackupOption.Get().RetentionPeriodDay),
			StartingTimeHour:   types.StringValue(data.InitConfigOption.BackupOption.Get().StartingTimeHour),
		}
	}

	var initConfigOption = &vertica.InitConfigOptionBase{
		BackupOption:     BackupOption,
		DatabasePort:     types.Int32PointerValue(data.InitConfigOption.DatabasePort.Get()),
		DatabaseLocale:   types.StringPointerValue(data.InitConfigOption.DatabaseLocale.Get()),
		DatabaseName:     types.StringValue(data.InitConfigOption.DatabaseName),
		DatabaseUserName: types.StringValue(data.InitConfigOption.DatabaseUserName),
		McPort:           types.Int32Value(data.InitConfigOption.GetMcPort()),
	}

	var InstanceGroups []database.InstanceGroup
	for _, instanceGroup := range data.InstanceGroups {
		var BlockStorage []database.BlockStorageGroup
		for _, blockStorage := range instanceGroup.BlockStorageGroups {
			BlockStorage = append(BlockStorage, database.BlockStorageGroup{
				Id:            types.StringValue(blockStorage.Id),
				Name:          types.StringValue(blockStorage.Name),
				RoleType:      types.StringValue(string(blockStorage.RoleType)),
				SizeGb:        types.Int32Value(blockStorage.SizeGb),
				VolumeType:    types.StringValue(string(blockStorage.VolumeType)),
				MaxIops:       types.Int32PointerValue(blockStorage.MaxIops.Get()),
				MaxThroughput: types.Int32PointerValue(blockStorage.MaxThroughput.Get()),
			})
		}

		var Instance []database.Instance
		for _, instance := range instanceGroup.Instances {
			Instance = append(Instance, database.Instance{
				Name:             types.StringValue(instance.Name),
				RoleType:         types.StringValue(string(instance.RoleType)),
				ServiceIpAddress: types.StringPointerValue(instance.ServiceIpAddress.Get()),
				PublicIpId:       types.StringPointerValue(instance.PublicIpId.Get()),
				ZoneName:         types.StringPointerValue(instance.Zone.Get()),
				LocalIpAddress:   types.StringPointerValue(instance.LocalIpAddress.Get()),
			})
		}

		blockStorageGroupList, blockStorageDiags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: database.BlockStorageGroup{}.AttributeTypes()}, BlockStorage)
		resp.Diagnostics.Append(blockStorageDiags...)
		instanceList, instanceDiags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: database.Instance{}.AttributeTypes()}, Instance)
		resp.Diagnostics.Append(instanceDiags...)

		InstanceGroups = append(InstanceGroups, database.InstanceGroup{
			Id:                 types.StringValue(instanceGroup.Id),
			BlockStorageGroups: blockStorageGroupList,
			Instances:          instanceList,
			RoleType:           types.StringValue(string(instanceGroup.RoleType)),
			ServerTypeName:     types.StringValue(instanceGroup.ServerTypeName),
		})
	}

	var MaintenanceOption *vertica.MaintenanceOption
	if data.MaintenanceOption.IsSet() && data.MaintenanceOption.Get() != nil {
		MaintenanceOption = &vertica.MaintenanceOption{
			PeriodHour:           types.StringPointerValue(data.MaintenanceOption.Get().PeriodHour.Get()),
			StartingDayOfWeek:    types.StringPointerValue((*string)(data.MaintenanceOption.Get().StartingDayOfWeek.Get())),
			StartingTime:         types.StringPointerValue(data.MaintenanceOption.Get().StartingTime.Get()),
			UseMaintenanceOption: types.BoolPointerValue(data.MaintenanceOption.Get().UseMaintenanceOption),
		}
	}

	var verticaState = vertica.ClusterDetail{
		AccountId:                 types.StringValue(data.AccountId),
		AllowableIpAddresses:      allowableIpAddresses,
		ConsoleIncluded:           types.BoolPointerValue(data.ConsoleIncluded),
		NatEnabled:                types.BoolPointerValue(data.NatEnabled.Get()),
		DbaasEngine:               types.StringValue(string(data.DbaasEngine)),
		DbaasEngineVersionName:    types.StringValue(data.DbaasEngineVersionName),
		Id:                        types.StringValue(data.Id),
		InitConfigOption:          initConfigOption,
		InstanceCount:             types.Int32PointerValue(data.InstanceCount),
		InstanceGroups:            InstanceGroups,
		LocalSubnetId:             types.StringPointerValue(data.LocalSubnetId),
		MaintenanceOption:         MaintenanceOption,
		Name:                      types.StringValue(data.Name),
		ProductType:               types.StringValue(string(data.ProductType)),
		RoleType:                  types.StringPointerValue((*string)(data.RoleType.Get())),
		ServiceState:              types.StringValue(string(data.ServiceState)),
		SoftwareVersion:           types.StringValue(data.SoftwareVersion),
		SubnetId:                  types.StringValue(data.SubnetId),
		Timezone:                  types.StringValue(data.Timezone),
		CreatedAt:                 types.StringValue(data.CreatedAt.Format(time.RFC3339)),
		CreatedBy:                 types.StringValue(data.CreatedBy),
		ModifiedAt:                types.StringValue(data.ModifiedAt.Format(time.RFC3339)),
		ModifiedBy:                types.StringValue(data.ModifiedBy),
		ServiceWatchLogCollection: types.BoolValue(data.GetServiceWatchLogCollection()),
	}
	state.ClusterDetail = &verticaState

	if resp.Diagnostics.HasError() {
		return
	}

	// Set state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

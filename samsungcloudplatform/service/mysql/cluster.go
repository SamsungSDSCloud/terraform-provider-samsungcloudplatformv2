package mysql

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/mysql"
	common "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	databaseUtils "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	dbCluster "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database/cluster"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpMysql "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/mysql/1.4"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &mysqlClusterResource{}
	_ resource.ResourceWithConfigure      = &mysqlClusterResource{}
	_ resource.ResourceWithImportState    = &mysqlClusterResource{}
	_ resource.ResourceWithValidateConfig = &mysqlClusterResource{}
)

func NewMysqlClusterResource() resource.Resource {
	return &mysqlClusterResource{}
}

type mysqlClusterResource struct {
	config  *scpsdk.Configuration
	client  *mysql.Client
	clients *client.SCPClient
}

func (r *mysqlClusterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mysql_cluster"
}

func (r *mysqlClusterResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "mysql",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:         "Identifier of the resource.\n  - example: 35e21d596d4f41e9b7b66d8f2129213a",
				MarkdownDescription: "Identifier of the resource.\n  - example: 35e21d596d4f41e9b7b66d8f2129213a",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("AllowableIpAddresses"): schema.SetAttribute{
				Description: databaseUtils.DescAllowedIPAddressesList +
					"  - example: ['192.168.10.1/32']",
				MarkdownDescription: databaseUtils.DescAllowedIPAddressesList +
					"  - example: ['192.168.10.1/32']",
				Required:    true,
				ElementType: types.StringType,
			},
			common.ToSnakeCase("DbaasEngineVersionId"): schema.StringAttribute{
				Description: databaseUtils.DescDBaaSEngineVersionID +
					"  - example: '03cf36ee3162415e854c411e3690c85e' (MySQL Community 8.0.41)",
				MarkdownDescription: databaseUtils.DescDBaaSEngineVersionID +
					"  - example: '03cf36ee3162415e854c411e3690c85e' (MySQL Community 8.0.41)",
				Required:  true,
				WriteOnly: true,
			},
			common.ToSnakeCase("HaEnabled"): schema.BoolAttribute{
				Description: databaseUtils.DescHAAvailability +
					databaseUtils.DescExampleFalse,
				MarkdownDescription: databaseUtils.DescHAAvailability +
					databaseUtils.DescExampleFalse,
				Required: true,
				PlanModifiers: []planmodifier.Bool{
					databaseUtils.ImmutableBool(),
				},
			},
			common.ToSnakeCase("NatEnabled"): schema.BoolAttribute{
				Description: databaseUtils.DescNATAvailability +
					databaseUtils.DescExampleFalse,
				MarkdownDescription: databaseUtils.DescNATAvailability +
					databaseUtils.DescExampleFalse,
				Required: true,
				PlanModifiers: []planmodifier.Bool{
					databaseUtils.ImmutableBool(),
				},
			},
			common.ToSnakeCase("InitConfigOption"): schema.SingleNestedAttribute{
				Description: "Init config option",
				Required:    true,
				Attributes: map[string]schema.Attribute{
					common.ToSnakeCase("BackupOption"): schema.SingleNestedAttribute{
						Description: "Backup option",
						Required:    true,
						Attributes: map[string]schema.Attribute{
							common.ToSnakeCase("ArchiveFrequencyMinute"): schema.StringAttribute{
								Description: databaseUtils.DescBackupStartingTimeMinute +
									databaseUtils.DescExample60 +
									databaseUtils.DescPatternMinuteOptions,
								MarkdownDescription: databaseUtils.DescBackupStartingTimeMinute +
									databaseUtils.DescExample60 +
									databaseUtils.DescPatternMinuteOptions,
								Optional: true,
							},
							common.ToSnakeCase("RetentionPeriodDay"): schema.StringAttribute{
								Description: databaseUtils.DescBackupRetentionPeriodDay +
									databaseUtils.DescExample7 +
									databaseUtils.DescMin7 +
									databaseUtils.DescMax35,
								MarkdownDescription: databaseUtils.DescBackupRetentionPeriodDay +
									databaseUtils.DescExample7 +
									databaseUtils.DescMin7 +
									databaseUtils.DescMax35,
								Optional: true,
							},
							common.ToSnakeCase("StartingTimeHour"): schema.StringAttribute{
								Description: databaseUtils.DescBackupStartingTimeHour +
									databaseUtils.DescExample12 +
									databaseUtils.DescMin00 +
									databaseUtils.DescMax23,
								MarkdownDescription: databaseUtils.DescBackupStartingTimeHour +
									databaseUtils.DescExample12 +
									databaseUtils.DescMin00 +
									databaseUtils.DescMax23,
								Optional: true,
							},
						},
					},
					common.ToSnakeCase("DatabaseCaseSensitive"): schema.BoolAttribute{
						Description: "Database case sensitivity \n" +
							databaseUtils.DescExampleFalse,
						MarkdownDescription: "Database case sensitivity \n" +
							databaseUtils.DescExampleFalse,
						Required:  true,
						WriteOnly: true,
					},
					common.ToSnakeCase("OriginRegion"): schema.StringAttribute{
						Description:         "Origin region of the source cluster (set for restored/replica clusters)\n  - example: kr-west1",
						MarkdownDescription: "Origin region of the source cluster (set for restored/replica clusters)\n  - example: kr-west1",
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					common.ToSnakeCase("DatabaseCharacterSet"): schema.StringAttribute{
						Description: databaseUtils.DescDatabaseEncoding +
							"  - example: 'utf8mb3' \n",
						MarkdownDescription: databaseUtils.DescDatabaseEncoding +
							"  - example: 'utf8mb3' \n",
						Required: true,
					},
					common.ToSnakeCase("DatabaseName"): schema.StringAttribute{
						Description: databaseUtils.DescDatabaseName +
							databaseUtils.DescExampleTest2 +
							databaseUtils.DescMinLength3 +
							databaseUtils.DescMaxLength20 +
							databaseUtils.DescPatternAlphaAlnum,
						MarkdownDescription: databaseUtils.DescDatabaseName +
							databaseUtils.DescExampleTest2 +
							databaseUtils.DescMinLength3 +
							databaseUtils.DescMaxLength20 +
							databaseUtils.DescPatternAlphaAlnum,
						Required: true,
					},
					common.ToSnakeCase("DatabasePort"): schema.Int32Attribute{
						Description: databaseUtils.DescDatabaseServicePort +
							databaseUtils.DescExample2866,
						MarkdownDescription: databaseUtils.DescDatabaseServicePort +
							databaseUtils.DescExample2866,
						Required: true,
					},
					common.ToSnakeCase("DatabaseUserName"): schema.StringAttribute{
						Description: databaseUtils.DescDatabaseUserName +
							databaseUtils.DescExampleTest2 +
							databaseUtils.DescMinLength2 +
							databaseUtils.DescMaxLength20 +
							databaseUtils.DescPatternLowerAlpha,
						MarkdownDescription: databaseUtils.DescDatabaseUserName +
							databaseUtils.DescExampleTest2 +
							databaseUtils.DescMinLength2 +
							databaseUtils.DescMaxLength20 +
							databaseUtils.DescPatternLowerAlpha,
						Required: true,
					},
					common.ToSnakeCase("DatabaseUserPassword"): schema.StringAttribute{
						Description: databaseUtils.DescDatabaseUserPassword +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPassword,
						MarkdownDescription: databaseUtils.DescDatabaseUserPassword +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPassword,
						Required:  true,
						WriteOnly: true,
					},
				},
			},
			common.ToSnakeCase("InstanceGroups"): schema.ListNestedAttribute{
				Description: "Instance groups",
				Required:    true,
				PlanModifiers: []planmodifier.List{
					databaseUtils.InstanceGroupsPlanModifier(),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						common.ToSnakeCase("BlockStorageGroups"): schema.ListNestedAttribute{
							Description: "BlockStorage groups",
							Required:    true,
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
										Description: databaseUtils.DescRoleType +
											databaseUtils.DescExampleOS,
										MarkdownDescription: databaseUtils.DescRoleType +
											databaseUtils.DescExampleOS,
										Required: true,
										Validators: []validator.String{
											stringvalidator.OneOf(databaseUtils.BSRoleTypesFull...),
										},
									},
									common.ToSnakeCase("SizeGb"): schema.Int32Attribute{
										Description: databaseUtils.DescSizeInGB +
											databaseUtils.DescExample104 +
											databaseUtils.DescMinLength16 +
											databaseUtils.DescMaxLength5120,
										MarkdownDescription: databaseUtils.DescSizeInGB +
											databaseUtils.DescExample104 +
											databaseUtils.DescMinLength16 +
											databaseUtils.DescMaxLength5120,
										Required: true,
									},
									common.ToSnakeCase("VolumeType"): schema.StringAttribute{
										Description: databaseUtils.DescVolumeType +
											databaseUtils.DescExampleSSD,
										MarkdownDescription: databaseUtils.DescVolumeType +
											databaseUtils.DescExampleSSD,
										Required: true,
										Validators: []validator.String{
											stringvalidator.OneOf(databaseUtils.VolumeTypes...),
										},
									},
									common.ToSnakeCase("MaxIops"): schema.Int32Attribute{
										Description:         "Max IOPS (Required when VolumeType=SSD_Provisioned, 5000~20000)\n  - example: 5000",
										MarkdownDescription: "Max IOPS (Required when VolumeType=SSD_Provisioned, 5000~20000)\n  - example: 5000",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.Int32{
											int32planmodifier.UseStateForUnknown(),
										},
										Validators: []validator.Int32{
											int32validator.Between(databaseUtils.MaxIopsMin, databaseUtils.MaxIopsMax),
										},
									},
									common.ToSnakeCase("MaxThroughput"): schema.Int32Attribute{
										Description:         "Max throughput in MB/s (Required when VolumeType=SSD_Provisioned, 250~1000)\n  - example: 250",
										MarkdownDescription: "Max throughput in MB/s (Required when VolumeType=SSD_Provisioned, 250~1000)\n  - example: 250",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.Int32{
											int32planmodifier.UseStateForUnknown(),
										},
										Validators: []validator.Int32{
											int32validator.Between(databaseUtils.MaxThroughputMin, databaseUtils.MaxThroughputMax),
										},
									},
								},
							},
						},
						common.ToSnakeCase("Id"): schema.StringAttribute{
							Description:         "Instance group ID.\n  - example: ee48b333d5a84097adc079dec17ab872",
							MarkdownDescription: "Instance group ID.\n  - example: ee48b333d5a84097adc079dec17ab872",
							Computed:            true,
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						common.ToSnakeCase("Instances"): schema.ListNestedAttribute{
							Description: "Instances",
							Required:    true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									common.ToSnakeCase("Name"): schema.StringAttribute{
										Description:         "Instance name\n  - example: test001",
										MarkdownDescription: "Instance name\n  - example: test001",
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
									},
									common.ToSnakeCase("RoleType"): schema.StringAttribute{
										Description: databaseUtils.DescRoleType +
											databaseUtils.DescExampleACTIVE +
											databaseUtils.DescPatternActiveStandbyReplica,
										MarkdownDescription: databaseUtils.DescRoleType +
											databaseUtils.DescExampleACTIVE +
											databaseUtils.DescPatternActiveStandbyReplica,
										Required: true,
										Validators: []validator.String{
											stringvalidator.OneOf("ACTIVE", "STANDBY", "REPLICA"),
										},
									},
									common.ToSnakeCase("ServiceIpAddress"): schema.StringAttribute{
										Description:         "User subnet IP address\n  - example: 192.168.4.22",
										MarkdownDescription: "User subnet IP address\n  - example: 192.168.4.22",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
									},
									common.ToSnakeCase("PublicIpId"): schema.StringAttribute{
										Description:         "Public IP ID (Required when NatEnabled=True & HaEnabled=False)\n  - example: 90a68b14850741598ecacd0eb190873e",
										MarkdownDescription: "Public IP ID (Required when NatEnabled=True & HaEnabled=False)\n  - example: 90a68b14850741598ecacd0eb190873e",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
									},
									common.ToSnakeCase("ZoneName"): schema.StringAttribute{
										Description:         "Zone name to deploy the instance. If not specified, the default zone is used.\n  - example: kr-west1-a",
										MarkdownDescription: "Zone name to deploy the instance. If not specified, the default zone is used.\n  - example: kr-west1-a",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
									},
									common.ToSnakeCase("LocalIpAddress"): schema.StringAttribute{
										Description:         "Local IP address. If not specified, it is automatically allocated. When specified, it must be an available and non-duplicated IP in the Local Subnet. Either all instances must use automatic allocation or all must be specified manually.\n  - example: 192.168.10.10",
										MarkdownDescription: "Local IP address. If not specified, it is automatically allocated. When specified, it must be an available and non-duplicated IP in the Local Subnet. Either all instances must use automatic allocation or all must be specified manually.\n  - example: 192.168.10.10",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
									},
								},
							},
						},
						common.ToSnakeCase("RoleType"): schema.StringAttribute{
							Description: databaseUtils.DescRoleType +
								databaseUtils.DescExampleACTIVE +
								databaseUtils.DescPatternActiveStandbyHaReplica,
							MarkdownDescription: databaseUtils.DescRoleType +
								databaseUtils.DescExampleACTIVE +
								databaseUtils.DescPatternActiveStandbyHaReplica,
							Required: true,
							Validators: []validator.String{
								stringvalidator.OneOf("ACTIVE", "ACTIVE_STANDBY", "REPLICA"),
							},
						},
						common.ToSnakeCase("ServerTypeName"): schema.StringAttribute{
							Description: databaseUtils.DescServerTypeName +
								databaseUtils.DescExampleDb1v2m4,
							Required: true,
						},
					},
				},
			},
			common.ToSnakeCase("InstanceNamePrefix"): schema.StringAttribute{
				Description: databaseUtils.DescInstanceNamePrefix +
					databaseUtils.DescExampleTest +
					databaseUtils.DescMinLength3 +
					databaseUtils.DescMaxLength13 +
					databaseUtils.DescPatternLowerAlnumDash,
				MarkdownDescription: databaseUtils.DescInstanceNamePrefix +
					databaseUtils.DescExampleTest +
					databaseUtils.DescMinLength3 +
					databaseUtils.DescMaxLength13 +
					databaseUtils.DescPatternLowerAlnumDash,
				Required:  true,
				WriteOnly: true,
			},
			common.ToSnakeCase("MaintenanceOption"): schema.SingleNestedAttribute{
				Description: "Maintenance option",
				Required:    true,
				Validators: []validator.Object{
					databaseUtils.MaintenanceOptionValidator(),
				},
				Attributes: map[string]schema.Attribute{
					common.ToSnakeCase("PeriodHour"): schema.StringAttribute{
						Description: databaseUtils.DescPeriodInHours +
							databaseUtils.DescExample1,
						MarkdownDescription: databaseUtils.DescPeriodInHours +
							databaseUtils.DescExample1,
						Optional: true,
					},
					common.ToSnakeCase("StartingDayOfWeek"): schema.StringAttribute{
						Description: databaseUtils.DescStartingDayOfWeek +
							databaseUtils.DescExampleMON,
						MarkdownDescription: databaseUtils.DescStartingDayOfWeek +
							databaseUtils.DescExampleMON,
						Optional: true,
					},
					common.ToSnakeCase("StartingTime"): schema.StringAttribute{
						Description: databaseUtils.DescStartingTime +
							databaseUtils.DescExample0000,
						MarkdownDescription: databaseUtils.DescStartingTime +
							databaseUtils.DescExample0000,
						Optional: true,
					},
					common.ToSnakeCase("UseMaintenanceOption"): schema.BoolAttribute{
						Description: databaseUtils.DescUseMaintenanceOption +
							databaseUtils.DescExampleFalse,
						MarkdownDescription: databaseUtils.DescUseMaintenanceOption +
							databaseUtils.DescExampleFalse,
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.Bool{
							boolplanmodifier.UseNonNullStateForUnknown(),
						},
					},
				},
			},
			"tags": tag.ResourceSchema(),
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description: databaseUtils.DescClusterName +
					databaseUtils.DescExampleTest +
					databaseUtils.DescMinLength3 +
					databaseUtils.DescMaxLength20 +
					databaseUtils.DescPatternAlpha,
				MarkdownDescription: databaseUtils.DescClusterName +
					databaseUtils.DescExampleTest +
					databaseUtils.DescMinLength3 +
					databaseUtils.DescMaxLength20 +
					databaseUtils.DescPatternAlpha,
				Required: true,
				PlanModifiers: []planmodifier.String{
					databaseUtils.ImmutableString(),
				},
			},
			common.ToSnakeCase("ServiceState"): schema.StringAttribute{
				Description: databaseUtils.DescServiceState +
					databaseUtils.DescExampleRunningStopped,
				MarkdownDescription: databaseUtils.DescServiceState +
					databaseUtils.DescExampleRunningStopped,
				Required: true,
				Validators: []validator.String{
					stringvalidator.OneOf(databaseUtils.ServiceStates...),
				},
			},
			common.ToSnakeCase("SubnetId"): schema.StringAttribute{
				Description:         "Subnet ID\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
				MarkdownDescription: "Subnet ID\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					databaseUtils.ImmutableString(),
				},
			},
			common.ToSnakeCase("LocalSubnetId"): schema.StringAttribute{
				Description:         "Local Subnet ID (Required when HaEnabled=true). Must be a LOCAL type Public Zone Subnet in the same VPC as subnet_id\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
				MarkdownDescription: "Local Subnet ID (Required when HaEnabled=true). Must be a LOCAL type Public Zone Subnet in the same VPC as subnet_id\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					databaseUtils.ImmutableString(),
				},
			},
			common.ToSnakeCase("Timezone"): schema.StringAttribute{
				Description: databaseUtils.DescTimezone +
					databaseUtils.DescExampleAsiaSeoul,
				MarkdownDescription: databaseUtils.DescTimezone +
					databaseUtils.DescExampleAsiaSeoul,
				Required: true,
				PlanModifiers: []planmodifier.String{
					databaseUtils.ImmutableString(),
				},
			},
			common.ToSnakeCase("OriginClusterId"): schema.StringAttribute{
				Description:         "Origin cluster ID to create this cluster from (restore/replica)\n  - example: 35e21d596d4f41e9b7b66d8f2129213a",
				MarkdownDescription: "Origin cluster ID to create this cluster from (restore/replica)\n  - example: 35e21d596d4f41e9b7b66d8f2129213a",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					databaseUtils.ImmutableString(),
				},
			},
			common.ToSnakeCase("VipPublicIpId"): schema.StringAttribute{
				Description:         "VIP Public IP ID (Required when NatEnabled=True & HaEnabled=True)\n  - example: 88a68b14850741599ecacd0eb190999a",
				MarkdownDescription: "VIP Public IP ID (Required when NatEnabled=True & HaEnabled=True)\n  - example: 88a68b14850741599ecacd0eb190999a",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					databaseUtils.ImmutableString(),
				},
			},
			common.ToSnakeCase("VirtualIpAddress"): schema.StringAttribute{
				Description:         "Virtual IP address\n  - example: 192.168.4.30",
				MarkdownDescription: "Virtual IP address\n  - example: 192.168.4.30",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					databaseUtils.ImmutableString(),
				},
			},
			common.ToSnakeCase("ServiceWatchLogCollection"): schema.BoolAttribute{
				Description:         "ServiceWatchLogCollection\n - example: false",
				MarkdownDescription: "ServiceWatchLogCollection\n - example: false",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
					databaseUtils.ImmutableBool(),
				},
			},
		},
	}
}

func (r *mysqlClusterResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = inst.Client.Mysql
	r.clients = inst.Client
}

// ValidateConfig enforces cross-attribute rules that cannot be expressed with
// per-attribute validators:
//   - max_iops and max_throughput are required when a block storage uses
//     volume_type SSD_Provisioned, and must be absent otherwise
//   - local_ip_address must be either set for every instance or none of them
//   - local_subnet_id is required when ha_enabled = true
//
// Only the attributes the rules need are decoded individually (via
// GetAttribute) instead of the whole config into mysql.ClusterResource,
// because during plan the Optional+Computed sub-attributes of
// maintenance_option / init_config_option are unknown and the plain
// *MaintenanceOption / *InitConfigOption struct pointers cannot represent
// unknown values.
func (r *mysqlClusterResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	databaseUtils.ValidateBlockStorageQos(ctx, req.Config, &resp.Diagnostics)
	databaseUtils.ValidateLocalSubnetIdForHA(ctx, req.Config, &resp.Diagnostics)

	databaseUtils.ValidateLocalIpAddressConsistency(ctx, req.Config, &resp.Diagnostics)
}

func (r *mysqlClusterResource) nullOutWriteOnlyFields(plan *mysql.ClusterResource) {
	plan.DbaasEngineVersionId = types.StringNull()
	plan.InstanceNamePrefix = types.StringNull()
	if plan.InitConfigOption != nil {
		plan.InitConfigOption.DatabaseCaseSensitive = types.BoolNull()
		plan.InitConfigOption.DatabaseUserPassword = types.StringNull()
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *mysqlClusterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan mysql.ClusterResource
	diags := req.Config.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Check local_subnet_id before spending minutes on a create that would fail.
	if err := dbCluster.PreflightValidateLocalSubnet(ctx, r.clients, plan.HaEnabled, plan.SubnetId, plan.LocalSubnetId); err != nil {
		resp.Diagnostics.AddError("Invalid local_subnet_id", err.Error())
		return
	}

	// Create new cluster
	data, err := r.client.CreateCluster(ctx, plan)
	if err != nil {
		r.nullOutWriteOnlyFields(&plan)

		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error creating cluster",
			"Could not create cluster, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	// cluster id 반환
	clusterId := data.Resource.Id

	// Save state immediately after creation to prevent orphan resources
	plan.Id = types.StringValue(clusterId)
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	err = dbCluster.WaitForStatus(ctx, r.clusterStatus, clusterId, []string{"CREATING"}, []string{"RUNNING"}, true)
	if err != nil {
		r.nullOutWriteOnlyFields(&plan)
		resp.State.Set(ctx, plan)

		resp.Diagnostics.AddError(
			"Error waiting for Cluster",
			"Cluster was created but failed to become RUNNING: "+err.Error(),
		)
		return
	}

	dbCluster.ApplyCreateTags(ctx, r.clients, "mysql", "mysql", clusterId, plan.Tags, &resp.State, &resp.Diagnostics)
	resp.State = databaseUtils.RefreshState(ctx, resp.State, r.Read, &resp.Diagnostics)
}

func (r *mysqlClusterResource) MapGetResponseToState(ctx context.Context, resp *scpMysql.MysqlClusterDetailResponseV1Dot4, plan mysql.ClusterResource, tagsMap types.Map) (mysql.ClusterResource, error) {

	var allowableIpAddresses types.Set
	if len(resp.AllowableIpAddresses) == 0 {
		allowableIpAddresses, _ = types.SetValue(types.StringType, []attr.Value{})
	} else {
		ipAddresses := make([]attr.Value, len(resp.AllowableIpAddresses))
		for i, ipAddress := range resp.AllowableIpAddresses {
			ipAddresses[i] = types.StringValue(ipAddress)
		}
		allowableIpAddresses, _ = types.SetValue(types.StringType, ipAddresses)
	}

	var dbUserPassword types.String
	if plan.InitConfigOption != nil {
		dbUserPassword = plan.InitConfigOption.DatabaseUserPassword
	} else {
		dbUserPassword = types.StringNull()
	}

	var dbCaseSensitive types.Bool
	if plan.InitConfigOption != nil {
		dbCaseSensitive = plan.InitConfigOption.DatabaseCaseSensitive
	} else {
		dbCaseSensitive = types.BoolNull()
	}

	var initConfigOption *mysql.InitConfigOption
	{
		var backupOption = mysql.BackupOption{}
		if resp.InitConfigOption.BackupOption.Get() != nil {
			backupOption = mysql.BackupOption{
				ArchiveFrequencyMinute: types.StringPointerValue(resp.InitConfigOption.BackupOption.Get().ArchiveFrequencyMinute.Get()),
				RetentionPeriodDay:     types.StringPointerValue(resp.InitConfigOption.BackupOption.Get().RetentionPeriodDay.Get()),
				StartingTimeHour:       types.StringPointerValue(resp.InitConfigOption.BackupOption.Get().StartingTimeHour.Get()),
			}
		}

		initConfigOption = &mysql.InitConfigOption{
			InitConfigOptionBase: mysql.InitConfigOptionBase{
				BackupOption:         backupOption,
				DatabaseCharacterSet: types.StringPointerValue(resp.InitConfigOption.DatabaseCharacterSet.Get()),
				DatabaseName:         types.StringValue(resp.InitConfigOption.DatabaseName),
				DatabasePort:         types.Int32PointerValue(resp.InitConfigOption.DatabasePort.Get()),
				DatabaseUserName:     types.StringValue(resp.InitConfigOption.DatabaseUserName),
				OriginRegion:         types.StringPointerValue(resp.InitConfigOption.OriginRegion.Get()),
			},
			DatabaseCaseSensitive: dbCaseSensitive,
			DatabaseUserPassword:  dbUserPassword,
		}
	}

	instanceGroupsList := databaseUtils.MapInstanceGroupsList(ctx, plan.InstanceGroups, mysql.MapInstanceGroupResponses(resp.InstanceGroups))

	var maintenanceOption *mysql.MaintenanceOption
	if resp.MaintenanceOption.IsSet() && resp.MaintenanceOption.Get() != nil {
		maintenanceOption = &mysql.MaintenanceOption{
			PeriodHour:           types.StringPointerValue(resp.MaintenanceOption.Get().PeriodHour.Get()),
			StartingDayOfWeek:    types.StringPointerValue((*string)(resp.MaintenanceOption.Get().StartingDayOfWeek.Get())),
			StartingTime:         types.StringPointerValue(resp.MaintenanceOption.Get().StartingTime.Get()),
			UseMaintenanceOption: types.BoolPointerValue(resp.MaintenanceOption.Get().UseMaintenanceOption),
		}
	} else {
		// cluster가 failed 상태이면 API가 maintenance_option을 null로 반환하므로,
		// 응답으로 덮어쓰지 않고 직전 plan/state 값을 유지한다.
		maintenanceOption = plan.MaintenanceOption
	}

	return mysql.ClusterResource{
		Id:                   types.StringValue(resp.Id),
		AllowableIpAddresses: allowableIpAddresses,
		DbaasEngineVersionId: plan.DbaasEngineVersionId,
		NatEnabled:           types.BoolPointerValue(resp.NatEnabled),
		HaEnabled:            types.BoolPointerValue(resp.HaEnabled),
		InitConfigOption:     initConfigOption,
		InstanceGroups:       instanceGroupsList,
		InstanceNamePrefix:   plan.InstanceNamePrefix,
		MaintenanceOption:    maintenanceOption,
		Name:                 types.StringValue(resp.Name),
		OriginClusterId:      types.StringValue(resp.GetOriginClusterId()),
		ServiceState:         types.StringValue(string(resp.ServiceState)),
		SubnetId:             types.StringValue(resp.SubnetId),
		LocalSubnetId:        databaseUtils.LocalSubnetIdState(resp.LocalSubnetId, plan.LocalSubnetId),
		Tags:                 tagsMap,
		Timezone:             types.StringValue(resp.Timezone),
		VipPublicIpId:        types.StringValue(resp.GetVipPublicIpId()),
		//VipPublicIpAddress:   types.StringValue(resp.GetVipPublicIpAddress()),
		VirtualIpAddress:          types.StringValue(resp.GetVirtualIpAddress()),
		ServiceWatchLogCollection: types.BoolValue(resp.GetServiceWatchLogCollection()),
	}, nil
}

func (r *mysqlClusterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state mysql.ClusterResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, _, err := r.client.GetCluster(ctx, state.Id.ValueString())
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			resp.State.RemoveResource(ctx)
			return
		}
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Reading Cluster",
			"Could not read Cluster name "+state.Name.ValueString()+": "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	// read Tag
	tagsMap, err := dbCluster.ReadTags(ctx, r.clients, "mysql", "mysql", state.Id.ValueString(), state.Tags)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Tag",
			err.Error(),
		)
		return
	}

	newState, err := r.MapGetResponseToState(ctx, data, state, tagsMap)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Cluster",
			err.Error(),
		)
		return
	}

	diags = resp.State.Set(ctx, &newState)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *mysqlClusterResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan mysql.ClusterResource
	var state mysql.ClusterResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	immutableFields := []string{"id", "DbaasEngineVersionId", "HaEnabled", "NatEnabled", "InstanceNamePrefix", "Name", "OriginClusterId", "SubnetId", "LocalSubnetId", "Timezone", "VipPublicIpId", "VirtualIpAddress", "ServiceWatchLogCollection"}

	// InitConfigOption is immutable except for BackupOption: guard it only when a
	// field other than BackupOption changed.
	initConfigOnlyBackup := plan.InitConfigOption != nil && state.InitConfigOption != nil &&
		databaseUtils.OnlyBackupOptionChanged(*plan.InitConfigOption, *state.InitConfigOption)
	if !initConfigOnlyBackup {
		immutableFields = append(immutableFields, "InitConfigOption")
	}

	handlers := []databaseUtils.UpdateHandler{
		{Fields: []string{"ServiceState"}, Handler: r.handlerUpdateClusterState},
		{Fields: []string{"MaintenanceOption"}, Handler: r.handlerUpdateMaintenance},
		{Fields: []string{"InitConfigOption"}, Handler: r.handlerUpdateClusterInitConfig},
		{Fields: []string{"AllowableIpAddresses"}, Handler: r.handlerUpdateClusterAllowableIpAddresses},
		{Fields: []string{"InstanceGroups"}, Handler: r.handlerUpdateInstanceGroups},
		{Fields: []string{"Tags"}, Handler: r.handlerUpdateTag},
	}

	databaseUtils.RunUpdate(ctx, req, resp, plan, state, immutableFields, handlers, r.Read)
}

func (r *mysqlClusterResource) handlerUpdateClusterState(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateServiceState(ctx, req, resp, r.client, r.clusterStatus)
}

func (r *mysqlClusterResource) handlerUpdateMaintenance(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateMaintenance(ctx, req, resp, dbCluster.MaintenanceOps{
		Set:   r.client.SetMaintenance,
		Unset: r.client.UnsetMaintenance,
	}, r.clusterStatus)
}

func (r *mysqlClusterResource) handlerUpdateClusterInitConfig(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	var plan mysql.ClusterResource
	var state mysql.ClusterResource
	diags := req.Plan.Get(ctx, &plan)
	diags.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return fmt.Errorf("failed to read plan or state")
	}

	clusterId := plan.Id.ValueString()

	var backupState mysql.BackupOption
	if state.InitConfigOption != nil {
		backupState = state.InitConfigOption.BackupOption
	}
	var backupPlan mysql.BackupOption
	if plan.InitConfigOption != nil {
		backupPlan = plan.InitConfigOption.BackupOption
	}

	switch databaseUtils.DecideBackupAction(isEmpty(backupState), isEmpty(backupPlan), reflect.DeepEqual(backupState, backupPlan)) {
	case databaseUtils.BackupSet:
		err := r.client.SetBackup(ctx, clusterId, backupPlan.ArchiveFrequencyMinute.ValueString(), backupPlan.StartingTimeHour.ValueString(), backupPlan.RetentionPeriodDay.ValueString())
		if err != nil {
			return err
		}
	case databaseUtils.BackupUnset:
		if err := r.client.UnSetBackup(ctx, clusterId); err != nil {
			return err
		}
	default:
		return nil
	}

	return dbCluster.WaitForRunning(ctx, r.clusterStatus, clusterId)
}

func isEmpty(sp mysql.BackupOption) bool {
	return sp.ArchiveFrequencyMinute.IsNull() && sp.StartingTimeHour.IsNull() && sp.RetentionPeriodDay.IsNull()
}

func (r *mysqlClusterResource) handlerUpdateClusterAllowableIpAddresses(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateAllowableIpAddresses(ctx, req, resp, r.client.SetSecurityGroupRules, r.clusterStatus)
}

func (r *mysqlClusterResource) handlerUpdateInstanceGroups(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateInstanceGroups(ctx, req, resp, dbCluster.InstanceGroupOps{
		Product:       "mysql",
		SetServerType: r.client.SetServerType,
		ResizeBlockStorage: func(ctx context.Context, id string, sizeGb int32, maxIops, maxThroughput *int32) error {
			return r.client.SetBlockStorageSize(ctx, id, sizeGb, dbCluster.Deref(maxIops), dbCluster.Deref(maxThroughput))
		},
		AddBlockStorage: func(ctx context.Context, igId, roleType string, sizeGb int32, volumeType string, maxIops, maxThroughput *int32) error {
			return r.client.AddBlockStorages(ctx, igId, roleType, sizeGb, volumeType, dbCluster.Deref(maxIops), dbCluster.Deref(maxThroughput))
		},
	}, r.clusterStatus)
}

func (r *mysqlClusterResource) handlerUpdateTag(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateTags(ctx, req, resp, r.clients, "mysql", "mysql")
}

func (r *mysqlClusterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	dbCluster.Delete(ctx, req, resp, r.client.DeleteCluster, r.clusterStatus)
}

func (r *mysqlClusterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// clusterStatus adapts GetCluster to dbCluster.StatusGetter.
func (r *mysqlClusterResource) clusterStatus(ctx context.Context, clusterId string) (string, int, error) {
	info, httpStatus, err := r.client.GetCluster(ctx, clusterId)
	if info == nil {
		return "", httpStatus, err
	}
	return string(info.ServiceState), httpStatus, err
}

package epas

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/epas"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	databaseUtils "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	dbCluster "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database/cluster"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpEpas "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/epas/1.4"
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
	_ resource.Resource                   = &epasClusterResource{}
	_ resource.ResourceWithConfigure      = &epasClusterResource{}
	_ resource.ResourceWithImportState    = &epasClusterResource{}
	_ resource.ResourceWithValidateConfig = &epasClusterResource{}
)

func NewEpasClusterResource() resource.Resource {
	return &epasClusterResource{}
}

type epasClusterResource struct {
	config  *scpsdk.Configuration
	client  *epas.Client
	clients *client.SCPClient
}

func (r *epasClusterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_epas_cluster"
}

func (r *epasClusterResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "epas",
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
					"  - example: '821110c054044f0188b0811e53ef9ed6' (EPAS 16.8)",
				MarkdownDescription: databaseUtils.DescDBaaSEngineVersionID +
					"  - example: '821110c054044f0188b0811e53ef9ed6' (EPAS 16.8)",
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
					common.ToSnakeCase("AuditEnabled"): schema.BoolAttribute{
						Description:         "Audit Log Setting\n  - example: true",
						MarkdownDescription: "Audit Log Setting\n  - example: true",
						Required:            true,
					},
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
					common.ToSnakeCase("DatabaseEncoding"): schema.StringAttribute{
						Description: databaseUtils.DescDatabaseEncoding +
							databaseUtils.DescExampleUTF8,
						MarkdownDescription: databaseUtils.DescDatabaseEncoding +
							databaseUtils.DescExampleUTF8,
						Required: true,
					},
					common.ToSnakeCase("DatabaseLocale"): schema.StringAttribute{
						Description: databaseUtils.DescDatabaseLocale +
							databaseUtils.DescExampleC,
						MarkdownDescription: databaseUtils.DescDatabaseLocale +
							databaseUtils.DescExampleC,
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
					common.ToSnakeCase("OriginRegion"): schema.StringAttribute{
						Description:         "Origin region of the source cluster (set for restored/replica clusters)\n  - example: kr-west1",
						MarkdownDescription: "Origin region of the source cluster (set for restored/replica clusters)\n  - example: kr-west1",
						Computed:            true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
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
										Description:         "Maximum Iops. Required when volume_type is SSD_PROVISIONED.\n  - example: 10000\n  - min: 5000\n  - max: 20000",
										MarkdownDescription: "Maximum Iops. Required when volume_type is SSD_PROVISIONED.\n  - example: 10000\n  - min: 5000\n  - max: 20000",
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
										Description:         "Maximum throughput (MB/s). Required when volume_type is SSD_PROVISIONED.\n  - example: 500\n  - min: 250\n  - max: 1000",
										MarkdownDescription: "Maximum throughput (MB/s). Required when volume_type is SSD_PROVISIONED.\n  - example: 500\n  - min: 250\n  - max: 1000",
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
											databaseUtils.DescPatternActiveStandby,
										MarkdownDescription: databaseUtils.DescRoleType +
											databaseUtils.DescExampleACTIVE +
											databaseUtils.DescPatternActiveStandby,
										Required: true,
										Validators: []validator.String{
											stringvalidator.OneOf("ACTIVE", "STANDBY"),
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
										Description:         "Zone name. The zone must be available in the region. Omit to use the cluster default zone.\n  - example: kr-west1-a",
										MarkdownDescription: "Zone name. The zone must be available in the region. Omit to use the cluster default zone.\n  - example: kr-west1-a",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
									},
									common.ToSnakeCase("LocalIpAddress"): schema.StringAttribute{
										Description:         "Local IP address. Auto-assigned when omitted. Enter it for every instance or omit it for all of them.\n  - example: 192.168.10.10",
										MarkdownDescription: "Local IP address. Auto-assigned when omitted. Enter it for every instance or omit it for all of them.\n  - example: 192.168.10.10",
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
								databaseUtils.DescPatternActiveStandbyHa,
							MarkdownDescription: databaseUtils.DescRoleType +
								databaseUtils.DescExampleACTIVE +
								databaseUtils.DescPatternActiveStandbyHa,
							Required: true,
							Validators: []validator.String{
								stringvalidator.OneOf("ACTIVE", "ACTIVE_STANDBY"),
							},
						},
						common.ToSnakeCase("ServerTypeName"): schema.StringAttribute{
							Description: databaseUtils.DescServerTypeName +
								databaseUtils.DescExampleDb1v2m4,
							MarkdownDescription: databaseUtils.DescServerTypeName +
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
				Description:         "Local subnet ID. Required when ha_enabled is true. Must be a LOCAL type Public Zone Subnet in the same VPC as subnet_id.\n  - example: 1ddd7f1e4a8a43ed8b82d70cade0b322",
				MarkdownDescription: "Local subnet ID. Required when ha_enabled is true. Must be a LOCAL type Public Zone Subnet in the same VPC as subnet_id.\n  - example: 1ddd7f1e4a8a43ed8b82d70cade0b322",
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

func (r *epasClusterResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	databaseUtils.ValidateLocalSubnetIdForHA(ctx, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	databaseUtils.ValidateBlockStorageQos(ctx, req.Config, &resp.Diagnostics)
	databaseUtils.ValidateLocalIpAddressConsistency(ctx, req.Config, &resp.Diagnostics)
}

func (r *epasClusterResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = inst.Client.Epas
	r.clients = inst.Client
}

func (r *epasClusterResource) nullOutWriteOnlyFields(plan *epas.ClusterResource) {
	plan.DbaasEngineVersionId = types.StringNull()
	plan.InstanceNamePrefix = types.StringNull()
	if plan.InitConfigOption != nil {
		plan.InitConfigOption.DatabaseUserPassword = types.StringNull()
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *epasClusterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan epas.ClusterResource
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
	dbCluster.ApplyCreateTags(ctx, r.clients, "epas", "epas", clusterId, plan.Tags, &resp.State, &resp.Diagnostics)
	resp.State = databaseUtils.RefreshState(ctx, resp.State, r.Read, &resp.Diagnostics)
}

func (r *epasClusterResource) MapGetResponseToState(ctx context.Context,
	resp *scpEpas.EpasClusterDetailResponseV1Dot4, plan epas.ClusterResource, tagsMap types.Map) (epas.ClusterResource, error) {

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

	var initConfigOption *epas.InitConfigOption
	{
		var dbUserPassword types.String
		if plan.InitConfigOption != nil {
			dbUserPassword = plan.InitConfigOption.DatabaseUserPassword
		} else {
			dbUserPassword = types.StringNull()
		}

		var backupOption = epas.BackupOption{}
		if resp.InitConfigOption.BackupOption.Get() != nil {
			backupOption = epas.BackupOption{
				ArchiveFrequencyMinute: types.StringPointerValue(resp.InitConfigOption.BackupOption.Get().ArchiveFrequencyMinute.Get()),
				RetentionPeriodDay:     types.StringPointerValue(resp.InitConfigOption.BackupOption.Get().RetentionPeriodDay.Get()),
				StartingTimeHour:       types.StringPointerValue(resp.InitConfigOption.BackupOption.Get().StartingTimeHour.Get()),
			}
		}

		initConfigOption = &epas.InitConfigOption{
			InitConfigOptionBase: epas.InitConfigOptionBase{
				AuditEnabled:     types.BoolPointerValue(resp.InitConfigOption.AuditEnabled),
				BackupOption:     backupOption,
				DatabaseEncoding: types.StringPointerValue(resp.InitConfigOption.DatabaseEncoding.Get()),
				DatabaseLocale:   types.StringPointerValue(resp.InitConfigOption.DatabaseLocale.Get()),
				DatabaseName:     types.StringValue(resp.InitConfigOption.DatabaseName),
				DatabasePort:     types.Int32PointerValue(resp.InitConfigOption.DatabasePort.Get()),
				DatabaseUserName: types.StringValue(resp.InitConfigOption.DatabaseUserName),
				OriginRegion:     types.StringPointerValue(resp.InitConfigOption.OriginRegion.Get()),
			},
			DatabaseUserPassword: dbUserPassword,
		}
	}

	instanceGroupsList := databaseUtils.MapInstanceGroupsList(ctx, plan.InstanceGroups, epas.MapInstanceGroupResponses(resp.InstanceGroups))

	var maintenanceOption *epas.MaintenanceOption
	if resp.MaintenanceOption.IsSet() && resp.MaintenanceOption.Get() != nil {
		maintenanceOption = &epas.MaintenanceOption{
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

	return epas.ClusterResource{
		Id:                        types.StringValue(resp.Id),
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      plan.DbaasEngineVersionId,
		NatEnabled:                types.BoolPointerValue(resp.NatEnabled),
		HaEnabled:                 types.BoolPointerValue(resp.HaEnabled),
		InitConfigOption:          initConfigOption,
		InstanceGroups:            instanceGroupsList,
		InstanceNamePrefix:        plan.InstanceNamePrefix,
		LocalSubnetId:             databaseUtils.LocalSubnetIdState(resp.LocalSubnetId, plan.LocalSubnetId),
		MaintenanceOption:         maintenanceOption,
		Name:                      types.StringValue(resp.Name),
		OriginClusterId:           types.StringValue(resp.GetOriginClusterId()),
		ServiceState:              types.StringValue(string(resp.ServiceState)),
		SubnetId:                  types.StringValue(resp.SubnetId),
		Tags:                      tagsMap,
		Timezone:                  types.StringValue(resp.Timezone),
		VipPublicIpId:             types.StringValue(resp.GetVipPublicIpId()),
		VirtualIpAddress:          types.StringValue(resp.GetVirtualIpAddress()),
		ServiceWatchLogCollection: types.BoolValue(resp.GetServiceWatchLogCollection()),
	}, nil
}

func (r *epasClusterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state epas.ClusterResource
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
	tagsMap, err := dbCluster.ReadTags(ctx, r.clients, "epas", "epas", state.Id.ValueString(), state.Tags)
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

func (r *epasClusterResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan epas.ClusterResource
	var state epas.ClusterResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	immutableFields := []string{"id", "HaEnabled", "NatEnabled", "Name", "OriginClusterId", "SubnetId", "LocalSubnetId", "Timezone", "VipPublicIpId", "VirtualIpAddress", "ServiceWatchLogCollection"}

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

func (r *epasClusterResource) handlerUpdateClusterState(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateServiceState(ctx, req, resp, r.client, r.clusterStatus)
}

func (r *epasClusterResource) handlerUpdateMaintenance(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateMaintenance(ctx, req, resp, dbCluster.MaintenanceOps{
		Set:   r.client.SetMaintenance,
		Unset: r.client.UnsetMaintenance,
	}, r.clusterStatus)
}

func (r *epasClusterResource) handlerUpdateClusterInitConfig(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	var plan epas.ClusterResource
	var state epas.ClusterResource
	diags := req.Plan.Get(ctx, &plan)
	diags.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return fmt.Errorf("failed to read plan or state")
	}

	clusterId := plan.Id.ValueString()

	var backupState epas.BackupOption
	if state.InitConfigOption != nil {
		backupState = state.InitConfigOption.BackupOption
	}
	var backupPlan epas.BackupOption
	if plan.InitConfigOption != nil {
		backupPlan = plan.InitConfigOption.BackupOption
	}

	switch databaseUtils.DecideBackupAction(isEmpty(backupState), isEmpty(backupPlan), reflect.DeepEqual(backupState, backupPlan)) {
	case databaseUtils.BackupSet:
		if err := r.client.SetBackup(ctx, clusterId, backupPlan.ArchiveFrequencyMinute.ValueString(), backupPlan.StartingTimeHour.ValueString(), backupPlan.RetentionPeriodDay.ValueString()); err != nil {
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

func isEmpty(sp epas.BackupOption) bool {
	return sp.ArchiveFrequencyMinute.IsNull() && sp.StartingTimeHour.IsNull() && sp.RetentionPeriodDay.IsNull()
}

func (r *epasClusterResource) handlerUpdateClusterAllowableIpAddresses(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateAllowableIpAddresses(ctx, req, resp, r.client.SetSecurityGroupRules, r.clusterStatus)
}

func (r *epasClusterResource) handlerUpdateInstanceGroups(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateInstanceGroups(ctx, req, resp, dbCluster.InstanceGroupOps{
		Product:            "epas",
		SetServerType:      r.client.SetServerType,
		ResizeBlockStorage: r.client.ResizeBlockStorage,
		AddBlockStorage:    r.client.AddBlockStorages,
	}, r.clusterStatus)
}

func (r *epasClusterResource) handlerUpdateTag(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateTags(ctx, req, resp, r.clients, "epas", "epas")
}

func (r *epasClusterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	dbCluster.Delete(ctx, req, resp, r.client.DeleteCluster, r.clusterStatus)
}

func (r *epasClusterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// clusterStatus adapts GetCluster to dbCluster.StatusGetter.
func (r *epasClusterResource) clusterStatus(ctx context.Context, clusterId string) (string, int, error) {
	info, httpStatus, err := r.client.GetCluster(ctx, clusterId)
	if info == nil {
		return "", httpStatus, err
	}
	return string(info.ServiceState), httpStatus, err
}

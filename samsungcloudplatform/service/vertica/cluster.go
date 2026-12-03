package vertica

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/vertica"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	databaseUtils "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	dbCluster "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database/cluster"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpVertica "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/vertica/1.3"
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
	_ resource.Resource                   = &verticaClusterResource{}
	_ resource.ResourceWithConfigure      = &verticaClusterResource{}
	_ resource.ResourceWithImportState    = &verticaClusterResource{}
	_ resource.ResourceWithValidateConfig = &verticaClusterResource{}
)

// Reusable description fragments to avoid duplicated string literals.
const (
	descExampleConsole     = "  - example: 'CONSOLE' \n"
	descPatternConsoleData = "  - pattern: CONSOLE / DATA \n"
)

func NewVerticaClusterResource() resource.Resource {
	return &verticaClusterResource{}
}

type verticaClusterResource struct {
	config  *scpsdk.Configuration
	client  *vertica.Client
	clients *client.SCPClient
}

func (r *verticaClusterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vertica_cluster"
}

func (r *verticaClusterResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "vertica",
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
					"  - example: '09c2fe88089040ffa035604e38f7e4e9' (Vertica ENTERPRISE 24.2.0-2)",
				MarkdownDescription: databaseUtils.DescDBaaSEngineVersionID +
					"  - example: '09c2fe88089040ffa035604e38f7e4e9' (Vertica ENTERPRISE 24.2.0-2)",
				Required:  true,
				WriteOnly: true,
			},
			common.ToSnakeCase("NatEnabled"): schema.BoolAttribute{
				Description: databaseUtils.DescNATAvailability +
					databaseUtils.DescExampleFalse,
				MarkdownDescription: databaseUtils.DescHAAvailability +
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
					common.ToSnakeCase("DatabaseLocale"): schema.StringAttribute{
						Description: "Database locale information\n" +
							"  - example: 'ko_KR.utf8' \n",
						MarkdownDescription: "Database locale information\n" +
							"  - example: 'ko_KR.utf8' \n",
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
							databaseUtils.DescPatternPasswordEng,
						MarkdownDescription: databaseUtils.DescDatabaseUserPassword +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPasswordEng,
						Required:  true,
						WriteOnly: true,
					},
					common.ToSnakeCase("DatabasePort"): schema.Int32Attribute{
						Description: databaseUtils.DescDatabaseServicePort +
							databaseUtils.DescExample2866,
						MarkdownDescription: databaseUtils.DescDatabaseServicePort +
							databaseUtils.DescExample2866,
						Computed: true,
						PlanModifiers: []planmodifier.Int32{
							int32planmodifier.UseStateForUnknown(),
						},
					},
					common.ToSnakeCase("McPort"): schema.Int32Attribute{
						Description: "Mc port \n" +
							databaseUtils.DescExample2866,
						MarkdownDescription: "Mc port \n" +
							databaseUtils.DescExample2866,
						Computed: true,
						PlanModifiers: []planmodifier.Int32{
							int32planmodifier.UseStateForUnknown(),
						},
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
											stringvalidator.OneOf(databaseUtils.BSRoleTypesOsData...),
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
											descExampleConsole +
											descPatternConsoleData,
										MarkdownDescription: databaseUtils.DescRoleType +
											descExampleConsole +
											descPatternConsoleData,
										Required: true,
										Validators: []validator.String{
											stringvalidator.OneOf("CONSOLE", "DATA"),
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
								descExampleConsole +
								descPatternConsoleData,
							MarkdownDescription: databaseUtils.DescRoleType +
								descExampleConsole +
								descPatternConsoleData,
							Required: true,
							Validators: []validator.String{
								stringvalidator.OneOf("CONSOLE", "DATA"),
							},
						},
						common.ToSnakeCase("ServerTypeName"): schema.StringAttribute{
							Description: databaseUtils.DescServerTypeName +
								databaseUtils.DescExampleDb1v1m2,
							MarkdownDescription: databaseUtils.DescServerTypeName +
								databaseUtils.DescExampleDb1v1m2,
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
			common.ToSnakeCase("License"): schema.StringAttribute{
				Description: "License \n" +
					"  - example: 'license'  \n",
				MarkdownDescription: "License \n" +
					"  - example: 'license'  \n",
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
				Description:         "Local Subnet ID for the heartbeat network. Must be a LOCAL-type Public Zone Subnet in the same VPC as subnet_id.\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
				MarkdownDescription: "Local Subnet ID for the heartbeat network. Must be a LOCAL-type Public Zone Subnet in the same VPC as subnet_id.\n  - example: 0c6d633730a9470c9cb3c66be1bc9249",
				Required:            true,
				PlanModifiers: []planmodifier.String{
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

func (r *verticaClusterResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = inst.Client.Vertica
	r.clients = inst.Client
}

// ValidateConfig enforces cross-attribute rules that cannot be expressed with
// per-attribute validators:
//   - max_iops and max_throughput are required when a block storage uses
//     volume_type SSD_Provisioned, and must be absent otherwise
//   - local_ip_address must be either set for every instance or none of them
//
// Only the attributes the rules need are decoded individually (via
// GetAttribute) instead of the whole config into vertica.ClusterResource,
// because during plan the Optional+Computed sub-attributes of
// maintenance_option / init_config_option are unknown and the plain
// *MaintenanceOption / *InitConfigOption struct pointers cannot represent
// unknown values.
func (r *verticaClusterResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	databaseUtils.ValidateBlockStorageQos(ctx, req.Config, &resp.Diagnostics)

	databaseUtils.ValidateLocalIpAddressConsistency(ctx, req.Config, &resp.Diagnostics)
}

func (r *verticaClusterResource) nullOutWriteOnlyFields(plan *vertica.ClusterResource) {
	plan.DbaasEngineVersionId = types.StringNull()
	plan.InstanceNamePrefix = types.StringNull()
	plan.License = types.StringNull()
	if plan.InitConfigOption != nil {
		plan.InitConfigOption.DatabaseUserPassword = types.StringNull()
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *verticaClusterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan vertica.ClusterResource
	diags := req.Config.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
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

	dbCluster.ApplyCreateTags(ctx, r.clients, "vertica", "vertica", clusterId, plan.Tags, &resp.State, &resp.Diagnostics)
	resp.State = databaseUtils.RefreshState(ctx, resp.State, r.Read, &resp.Diagnostics)
}

func (r *verticaClusterResource) MapGetResponseToState(ctx context.Context,
	resp *scpVertica.VerticaClusterDetailResponseV1Dot3, plan vertica.ClusterResource, tagsMap types.Map) (vertica.ClusterResource, error) {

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

	var initConfigOption *vertica.InitConfigOption
	{
		var dbUserPassword types.String
		if plan.InitConfigOption != nil {
			dbUserPassword = plan.InitConfigOption.DatabaseUserPassword
		} else {
			dbUserPassword = types.StringNull()
		}

		var backupOption = vertica.BackupOption{}
		if resp.InitConfigOption.BackupOption.Get() != nil {
			backupOption = vertica.BackupOption{
				RetentionPeriodDay: types.StringValue(resp.InitConfigOption.BackupOption.Get().RetentionPeriodDay),
				StartingTimeHour:   types.StringValue(resp.InitConfigOption.BackupOption.Get().StartingTimeHour),
			}
		}

		initConfigOption = &vertica.InitConfigOption{
			InitConfigOptionBase: vertica.InitConfigOptionBase{
				BackupOption:     backupOption,
				DatabaseLocale:   types.StringPointerValue(resp.InitConfigOption.DatabaseLocale.Get()),
				DatabaseName:     types.StringValue(resp.InitConfigOption.DatabaseName),
				DatabasePort:     types.Int32PointerValue(resp.InitConfigOption.DatabasePort.Get()),
				DatabaseUserName: types.StringValue(resp.InitConfigOption.DatabaseUserName),
				McPort:           types.Int32Value(resp.InitConfigOption.GetMcPort()),
			},
			DatabaseUserPassword: dbUserPassword,
		}
	}

	instanceGroupsList := databaseUtils.MapInstanceGroupsList(ctx, plan.InstanceGroups, vertica.MapInstanceGroupResponses(resp.InstanceGroups))

	var maintenanceOption *vertica.MaintenanceOption
	if resp.MaintenanceOption.IsSet() && resp.MaintenanceOption.Get() != nil {
		maintenanceOption = &vertica.MaintenanceOption{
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

	return vertica.ClusterResource{
		Id:                        types.StringValue(resp.Id),
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      plan.DbaasEngineVersionId,
		InitConfigOption:          initConfigOption,
		InstanceGroups:            instanceGroupsList,
		InstanceNamePrefix:        plan.InstanceNamePrefix,
		MaintenanceOption:         maintenanceOption,
		License:                   plan.License,
		LocalSubnetId:             types.StringPointerValue(resp.LocalSubnetId),
		Name:                      types.StringValue(resp.Name),
		NatEnabled:                types.BoolValue(resp.GetNatEnabled()),
		ServiceState:              types.StringValue(string(resp.ServiceState)),
		SubnetId:                  types.StringValue(resp.SubnetId),
		Tags:                      tagsMap,
		Timezone:                  types.StringValue(resp.Timezone),
		ServiceWatchLogCollection: types.BoolValue(resp.GetServiceWatchLogCollection()),
	}, nil
}

func (r *verticaClusterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vertica.ClusterResource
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
	tagsMap, err := dbCluster.ReadTags(ctx, r.clients, "vertica", "vertica", state.Id.ValueString(), state.Tags)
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

func (r *verticaClusterResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan vertica.ClusterResource
	var state vertica.ClusterResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	immutableFields := []string{"id", "DbaasEngineVersionId", "NatEnabled", "InstanceNamePrefix", "Name", "SubnetId", "LocalSubnetId", "Timezone", "License", "ServiceWatchLogCollection"}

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

func (r *verticaClusterResource) handlerUpdateClusterState(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateServiceState(ctx, req, resp, r.client, r.clusterStatus)
}

func (r *verticaClusterResource) handlerUpdateMaintenance(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateMaintenance(ctx, req, resp, dbCluster.MaintenanceOps{
		Set:   r.client.SetMaintenance,
		Unset: r.client.UnsetMaintenance,
	}, r.clusterStatus)
}

func (r *verticaClusterResource) handlerUpdateClusterInitConfig(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	var plan vertica.ClusterResource
	var state vertica.ClusterResource
	diags := req.Plan.Get(ctx, &plan)
	diags.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return fmt.Errorf("failed to read plan or state")
	}

	clusterId := plan.Id.ValueString()

	var backupState vertica.BackupOption
	if state.InitConfigOption != nil {
		backupState = state.InitConfigOption.BackupOption
	}
	var backupPlan vertica.BackupOption
	if plan.InitConfigOption != nil {
		backupPlan = plan.InitConfigOption.BackupOption
	}

	switch databaseUtils.DecideBackupAction(isEmpty(backupState), isEmpty(backupPlan), reflect.DeepEqual(backupState, backupPlan)) {
	case databaseUtils.BackupSet:
		if err := r.client.SetBackup(ctx, clusterId, backupPlan.StartingTimeHour.ValueString(), backupPlan.RetentionPeriodDay.ValueString()); err != nil {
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

func isEmpty(sp vertica.BackupOption) bool {
	return sp.StartingTimeHour.IsNull() && sp.RetentionPeriodDay.IsNull()
}

func (r *verticaClusterResource) handlerUpdateClusterAllowableIpAddresses(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateAllowableIpAddresses(ctx, req, resp, r.client.SetSecurityGroupRules, r.clusterStatus)
}

func (r *verticaClusterResource) handlerUpdateInstanceGroups(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateInstanceGroups(ctx, req, resp, dbCluster.InstanceGroupOps{
		Product:       "vertica",
		SetServerType: r.client.SetServerType,
		ResizeBlockStorage: func(ctx context.Context, id string, sizeGb int32, maxIops, maxThroughput *int32) error {
			return r.client.SetBlockStorageSize(ctx, id, sizeGb, dbCluster.Deref(maxIops), dbCluster.Deref(maxThroughput))
		},
		AddBlockStorage: func(ctx context.Context, igId, roleType string, sizeGb int32, volumeType string, maxIops, maxThroughput *int32) error {
			return r.client.AddBlockStorages(ctx, igId, roleType, sizeGb, volumeType, dbCluster.Deref(maxIops), dbCluster.Deref(maxThroughput))
		},
	}, r.clusterStatus)
}

func (r *verticaClusterResource) handlerUpdateTag(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateTags(ctx, req, resp, r.clients, "vertica", "vertica")
}

func (r *verticaClusterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	dbCluster.Delete(ctx, req, resp, r.client.DeleteCluster, r.clusterStatus)
}

func (r *verticaClusterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// clusterStatus adapts GetCluster to dbCluster.StatusGetter.
func (r *verticaClusterResource) clusterStatus(ctx context.Context, clusterId string) (string, int, error) {
	info, httpStatus, err := r.client.GetCluster(ctx, clusterId)
	if info == nil {
		return "", httpStatus, err
	}
	return string(info.ServiceState), httpStatus, err
}

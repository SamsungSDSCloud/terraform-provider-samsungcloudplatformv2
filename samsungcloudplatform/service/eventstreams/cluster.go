package eventstreams

import (
	"context"
	"fmt"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/eventstreams"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	databaseUtils "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	dbCluster "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database/cluster"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpEventstreams "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/eventstreams/1.3"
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
	_ resource.Resource                   = &eventstreamsClusterResource{}
	_ resource.ResourceWithConfigure      = &eventstreamsClusterResource{}
	_ resource.ResourceWithImportState    = &eventstreamsClusterResource{}
	_ resource.ResourceWithModifyPlan     = &eventstreamsClusterResource{}
	_ resource.ResourceWithValidateConfig = &eventstreamsClusterResource{}
)

// Reusable description fragments to avoid duplicated string literals.
const (
	descExampleZookeeperBroker = "  - example: 'ZOOKEEPER_BROKER' \n"
	descPatternLowerAsc        = "  - pattern: ^[a-z]+$ \n"
)

func NewEventstreamsClusterResource() resource.Resource {
	return &eventstreamsClusterResource{}
}

type eventstreamsClusterResource struct {
	config  *scpsdk.Configuration
	client  *eventstreams.Client
	clients *client.SCPClient
}

func (r *eventstreamsClusterResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_eventstreams_cluster"
}

// ValidateConfig enforces the block storage QoS (max_iops / max_throughput) rules
// and that every instance uses the same zone_name.
func (r *eventstreamsClusterResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	databaseUtils.ValidateBlockStorageQos(ctx, req.Config, &resp.Diagnostics)
	databaseUtils.ValidateIdenticalZoneNames(ctx, req.Config, &resp.Diagnostics)
}

func (r *eventstreamsClusterResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "eventstreams",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:         "Identifier of the resource.\n  - example: 35e21d596d4f41e9b7b66d8f2129213a",
				MarkdownDescription: "Identifier of the resource.\n  - example: 35e21d596d4f41e9b7b66d8f2129213a",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("AkhqEnabled"): schema.BoolAttribute{
				Description:         "AHKQ Enabled\n- example: false",
				MarkdownDescription: "AHKQ Enabled\n- example: false",
				Required:            true,
				WriteOnly:           true,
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
					"  - example: '189299a34f464cac94a24f2d8d57afec' (Kafka 3.8.0)",
				MarkdownDescription: databaseUtils.DescDBaaSEngineVersionID +
					"  - example: '189299a34f464cac94a24f2d8d57afec' (Kafka 3.8.0)",
				Required:  true,
				WriteOnly: true,
			},
			common.ToSnakeCase("IsCombined"): schema.BoolAttribute{
				Description:         "ZOOKEEPER,BROKER combined (IsCombined=true), ZOOKEEPER,BROKER seperated (IsCombined=False) \n- example: false",
				MarkdownDescription: "ZOOKEEPER,BROKER combined (IsCombined=true), ZOOKEEPER,BROKER seperated (IsCombined=False) \n- example: false",
				Required:            true,
				PlanModifiers: []planmodifier.Bool{
					databaseUtils.ImmutableBool(),
				},
			},
			common.ToSnakeCase("InitConfigOption"): schema.SingleNestedAttribute{
				Description: "Init config option",
				Required:    true,
				Attributes: map[string]schema.Attribute{
					common.ToSnakeCase("AkhqId"): schema.StringAttribute{
						Description: "Akhq ID \n" +
							databaseUtils.DescMinLength2 +
							databaseUtils.DescMaxLength20 +
							descPatternLowerAsc,
						MarkdownDescription: "Akhq ID \n" +
							databaseUtils.DescMinLength2 +
							databaseUtils.DescMaxLength20 +
							descPatternLowerAsc,
						Optional:  true,
						WriteOnly: true,
					},
					common.ToSnakeCase("AkhqPassword"): schema.StringAttribute{
						Description: "Akhq password \n" +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPassword,
						MarkdownDescription: "Akhq password password \n" +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPassword,
						Optional:  true,
						WriteOnly: true,
					},
					common.ToSnakeCase("BrokerPort"): schema.Int32Attribute{
						Description: "Broker port \n" +
							"  - example: 9091 \n",
						MarkdownDescription: "Broker port \n" +
							"  - example: 9091 \n",
						Required: true,
					},
					common.ToSnakeCase("BrokerSaslId"): schema.StringAttribute{
						Description: "Broker Sasl ID \n" +
							databaseUtils.DescMinLength2 +
							databaseUtils.DescMaxLength20 +
							descPatternLowerAsc,
						MarkdownDescription: "Broker Sasl ID \n" +
							databaseUtils.DescMinLength2 +
							databaseUtils.DescMaxLength20 +
							descPatternLowerAsc,
						Required:  true,
						WriteOnly: true,
					},
					common.ToSnakeCase("BrokerSaslPassword"): schema.StringAttribute{
						Description: "Broker Sasl password \n" +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPassword,
						MarkdownDescription: "Broker Sasl password \n" +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPassword,
						Required:  true,
						WriteOnly: true,
					},
					common.ToSnakeCase("ZookeeperPort"): schema.Int32Attribute{
						Description: "Zookeeper port \n" +
							"  - range: 1200~65535 \n" +
							"  - default: 2180 (applied when omitted) \n" +
							"  - example: 2180 \n",
						MarkdownDescription: "Zookeeper port \n" +
							"  - range: 1200~65535 \n" +
							"  - default: 2180 (applied when omitted) \n" +
							"  - example: 2180 \n",
						Optional: true,
						Computed: true,
						PlanModifiers: []planmodifier.Int32{
							int32planmodifier.UseStateForUnknown(),
						},
						Validators: []validator.Int32{
							int32validator.Between(1200, 65535),
						},
					},
					common.ToSnakeCase("ZookeeperSaslId"): schema.StringAttribute{
						Description: "Zookeeper Sasl ID (required in ZooKeeper mode, i.e. is_combined=true; omit in KRaft mode) \n" +
							databaseUtils.DescMinLength2 +
							databaseUtils.DescMaxLength20 +
							descPatternLowerAsc,
						MarkdownDescription: "Zookeeper Sasl ID (required in ZooKeeper mode, i.e. is_combined=true; omit in KRaft mode) \n" +
							databaseUtils.DescMinLength2 +
							databaseUtils.DescMaxLength20 +
							descPatternLowerAsc,
						Optional:  true,
						WriteOnly: true,
					},
					common.ToSnakeCase("ZookeeperSaslPassword"): schema.StringAttribute{
						Description: "Zookeeper Sasl password (required in ZooKeeper mode, i.e. is_combined=true; omit in KRaft mode) \n" +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPassword,
						MarkdownDescription: "Zookeeper Sasl password (required in ZooKeeper mode, i.e. is_combined=true; omit in KRaft mode) \n" +
							databaseUtils.DescMinLength8 +
							databaseUtils.DescMaxLength30 +
							databaseUtils.DescPatternPassword,
						Optional:  true,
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
										Description:         "Block storage role type\n  - example: OS",
										MarkdownDescription: "Block storage role type\n  - example: OS",
										Required:            true,
										Validators: []validator.String{
											stringvalidator.OneOf(databaseUtils.BSRoleTypesOsData...),
										},
									},
									common.ToSnakeCase("SizeGb"): schema.Int32Attribute{
										Description: databaseUtils.DescSizeInGB +
											databaseUtils.DescExample104 +
											databaseUtils.DescMinLength16 +
											databaseUtils.DescMaxLength5120 +
											"  - example: 104",
										MarkdownDescription: databaseUtils.DescSizeInGB +
											databaseUtils.DescExample104 +
											databaseUtils.DescMinLength16 +
											databaseUtils.DescMaxLength5120 +
											"  - example: 104",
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
										Description: "Maximum IOPS. Required when volume_type is SSD_Provisioned; cannot be set for other volume types \n" +
											"  - range: 5000~20000 \n" +
											"  - example: 5000 \n",
										MarkdownDescription: "Maximum IOPS. Required when volume_type is SSD_Provisioned; cannot be set for other volume types \n" +
											"  - range: 5000~20000 \n" +
											"  - example: 5000 \n",
										Optional: true,
										Computed: true,
										PlanModifiers: []planmodifier.Int32{
											int32planmodifier.UseStateForUnknown(),
										},
										Validators: []validator.Int32{
											int32validator.Between(databaseUtils.MaxIopsMin, databaseUtils.MaxIopsMax),
										},
									},
									common.ToSnakeCase("MaxThroughput"): schema.Int32Attribute{
										Description: "Maximum throughput (MB/s). Required when volume_type is SSD_Provisioned; cannot be set for other volume types \n" +
											"  - range: 250~1000 \n" +
											"  - example: 250 \n",
										MarkdownDescription: "Maximum throughput (MB/s). Required when volume_type is SSD_Provisioned; cannot be set for other volume types \n" +
											"  - range: 250~1000 \n" +
											"  - example: 250 \n",
										Optional: true,
										Computed: true,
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
											databaseUtils.ComputedNullToUnknown(),
										},
									},
									common.ToSnakeCase("RoleType"): schema.StringAttribute{
										Description: databaseUtils.DescRoleType +
											descExampleZookeeperBroker +
											"  - pattern: ZOOKEEPER_BROKER / ZOOKEEPER / BROKER / AKHQ / CONTROLLER / CONTROLLER_BROKER \n",
										MarkdownDescription: databaseUtils.DescRoleType +
											descExampleZookeeperBroker +
											"  - pattern: ZOOKEEPER_BROKER / ZOOKEEPER / BROKER / AKHQ / CONTROLLER / CONTROLLER_BROKER \n",
										Required: true,
										Validators: []validator.String{
											stringvalidator.OneOf("ZOOKEEPER_BROKER", "ZOOKEEPER", "BROKER", "AKHQ", "CONTROLLER", "CONTROLLER_BROKER"),
										},
									},
									common.ToSnakeCase("ServiceIpAddress"): schema.StringAttribute{
										Description:         "User subnet IP address\n  - example: 192.168.4.22",
										MarkdownDescription: "User subnet IP address\n  - example: 192.168.4.22",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
											databaseUtils.ComputedNullToUnknown(),
										},
									},
									common.ToSnakeCase("PublicIpId"): schema.StringAttribute{
										Description:         "Public IP ID (Required when NatEnabled=True)\n  - example: 90a68b14850741598ecacd0eb190873e",
										MarkdownDescription: "Public IP ID (Required when NatEnabled=True)\n  - example: 90a68b14850741598ecacd0eb190873e",
										Optional:            true,
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
											databaseUtils.ComputedNullToUnknown(),
										},
									},
									common.ToSnakeCase("ZoneName"): schema.StringAttribute{
										Description: "Zone name. All instances must specify the same zone, or all must omit it \n" +
											"  - example: 'kr-west1-a' \n",
										MarkdownDescription: "Zone name. All instances must specify the same zone, or all must omit it \n" +
											"  - example: 'kr-west1-a' \n",
										Optional: true,
										Computed: true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
											databaseUtils.ComputedNullToUnknown(),
										},
									},
									common.ToSnakeCase("LocalIpAddress"): schema.StringAttribute{
										Description:         "Local IP address\n  - example: 10.0.0.1",
										MarkdownDescription: "Local IP address\n  - example: 10.0.0.1",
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
								descExampleZookeeperBroker +
								"  - pattern: ZOOKEEPER_BROKER (IsCombined=True) / ZOOKEEPER, BROKER (IsCombined=False) / CONTROLLER, CONTROLLER_BROKER (KRaft) / AKHQ (optional) \n",
							MarkdownDescription: databaseUtils.DescRoleType +
								descExampleZookeeperBroker +
								"  - pattern: ZOOKEEPER_BROKER (IsCombined=True) / ZOOKEEPER, BROKER (IsCombined=False) / CONTROLLER, CONTROLLER_BROKER (KRaft) / AKHQ (optional) \n",
							Required: true,
							Validators: []validator.String{
								stringvalidator.OneOf("ZOOKEEPER_BROKER", "ZOOKEEPER", "BROKER", "AKHQ", "CONTROLLER", "CONTROLLER_BROKER"),
							},
						},
						common.ToSnakeCase("ServerTypeName"): schema.StringAttribute{
							Description: databaseUtils.DescServerTypeName +
								"  - example: 'es1v2m4' \n",
							MarkdownDescription: databaseUtils.DescServerTypeName +
								"  - example: 'es1v2m4' \n",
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
				Description: "MaintenanceOption",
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
			common.ToSnakeCase("Timezone"): schema.StringAttribute{
				Description:         "Timezone\n  - example: Asia/Seoul",
				MarkdownDescription: "Timezone\n  - example: Asia/Seoul",
				Required:            true,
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

func (r *eventstreamsClusterResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = inst.Client.Eventstreams
	r.clients = inst.Client
}

func (r *eventstreamsClusterResource) nullOutWriteOnlyFields(plan *eventstreams.ClusterResource) {
	plan.DbaasEngineVersionId = types.StringNull()
	plan.InstanceNamePrefix = types.StringNull()
	plan.AkhqEnabled = types.BoolNull()
	if plan.InitConfigOption != nil {
		plan.InitConfigOption.AkhqId = types.StringNull()
		plan.InitConfigOption.AkhqPassword = types.StringNull()
		plan.InitConfigOption.BrokerSaslId = types.StringNull()
		plan.InitConfigOption.BrokerSaslPassword = types.StringNull()
		plan.InitConfigOption.ZookeeperSaslId = types.StringNull()
		plan.InitConfigOption.ZookeeperSaslPassword = types.StringNull()
	}
}

// Create creates the resource and sets the initial Terraform state.
func (r *eventstreamsClusterResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan
	var plan eventstreams.ClusterResource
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

	dbCluster.ApplyCreateTags(ctx, r.clients, "eventstreams", "event-streams", clusterId, plan.Tags, &resp.State, &resp.Diagnostics)
	resp.State = databaseUtils.RefreshState(ctx, resp.State, r.Read, &resp.Diagnostics)
}

func (r *eventstreamsClusterResource) MapGetResponseToState(ctx context.Context,
	resp *scpEventstreams.EventStreamsClusterDetailResponseV1Dot3, plan eventstreams.ClusterResource, tagsMap types.Map) (eventstreams.ClusterResource, error) {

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

	var initConfigOption *eventstreams.InitConfigOption
	{
		var akhqId types.String
		var akhqPassword types.String
		var brokerSaslId types.String
		var brokerSaslPassword types.String
		var zookeeperSaslId types.String
		var zookeeperSaslPassword types.String
		if plan.InitConfigOption != nil {
			akhqId = plan.InitConfigOption.AkhqId
			akhqPassword = plan.InitConfigOption.AkhqPassword
			brokerSaslId = plan.InitConfigOption.BrokerSaslId
			brokerSaslPassword = plan.InitConfigOption.BrokerSaslPassword
			zookeeperSaslId = plan.InitConfigOption.ZookeeperSaslId
			zookeeperSaslPassword = plan.InitConfigOption.ZookeeperSaslPassword
		} else {
			akhqId = types.StringNull()
			akhqPassword = types.StringNull()
			brokerSaslId = types.StringNull()
			brokerSaslPassword = types.StringNull()
			zookeeperSaslId = types.StringNull()
			zookeeperSaslPassword = types.StringNull()
		}

		initConfigOption = &eventstreams.InitConfigOption{
			InitConfigOptionBase: eventstreams.InitConfigOptionBase{
				BrokerPort:    types.Int32PointerValue(resp.InitConfigOption.BrokerPort),
				ZookeeperPort: types.Int32PointerValue(resp.InitConfigOption.ZookeeperPort.Get()),
			},
			AkhqId:                akhqId,
			AkhqPassword:          akhqPassword,
			BrokerSaslId:          brokerSaslId,
			BrokerSaslPassword:    brokerSaslPassword,
			ZookeeperSaslId:       zookeeperSaslId,
			ZookeeperSaslPassword: zookeeperSaslPassword,
		}
	}

	instanceGroupsList := databaseUtils.MapInstanceGroupsList(ctx, plan.InstanceGroups, eventstreams.MapInstanceGroupResponses(resp.InstanceGroups))

	var maintenanceOption *eventstreams.MaintenanceOption
	if resp.MaintenanceOption.IsSet() && resp.MaintenanceOption.Get() != nil {
		maintenanceOption = &eventstreams.MaintenanceOption{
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

	return eventstreams.ClusterResource{
		Id:                        types.StringValue(resp.Id),
		AkhqEnabled:               plan.AkhqEnabled,
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      plan.DbaasEngineVersionId,
		InitConfigOption:          initConfigOption,
		InstanceGroups:            instanceGroupsList,
		InstanceNamePrefix:        plan.InstanceNamePrefix,
		IsCombined:                types.BoolPointerValue(resp.IsCombined.Get()),
		MaintenanceOption:         maintenanceOption,
		Name:                      types.StringValue(resp.Name),
		NatEnabled:                types.BoolPointerValue(resp.NatEnabled.Get()),
		ServiceState:              types.StringValue(string(resp.ServiceState)),
		SubnetId:                  types.StringValue(resp.SubnetId),
		Tags:                      tagsMap,
		Timezone:                  types.StringValue(resp.Timezone),
		ServiceWatchLogCollection: types.BoolPointerValue(resp.ServiceWatchLogCollection),
	}, nil
}

func (r *eventstreamsClusterResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state eventstreams.ClusterResource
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
	tagsMap, err := dbCluster.ReadTags(ctx, r.clients, "eventstreams", "event-streams", state.Id.ValueString(), state.Tags)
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

// eventstreamsScalableRoles are the instance groups the add-instances API adds
// to: it always expands the broker (data) tier.
var eventstreamsScalableRoles = []string{"BROKER", "ZOOKEEPER_BROKER", "CONTROLLER_BROKER"}

// ModifyPlan rejects instance changes that Update cannot apply (adding to a
// non-broker group, removing an instance, changing an existing instance) at
// plan time, before any modify API is called.
func (r *eventstreamsClusterResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var planList, stateList types.List
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("instance_groups"), &planList)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("instance_groups"), &stateList)...)
	if resp.Diagnostics.HasError() {
		return
	}
	databaseUtils.ValidateInstanceChanges(ctx, planList, stateList, eventstreamsScalableRoles, &resp.Diagnostics)
}

func (r *eventstreamsClusterResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan eventstreams.ClusterResource
	var state eventstreams.ClusterResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	immutableFields := []string{"id", "DbaasEngineVersionId", "IsCombined", "NatEnabled", "InstanceNamePrefix", "Name", "SubnetId", "Timezone", "VipPublicIpId", "VirtualIpAddress", "ServiceWatchLogCollection", "InitConfigOption"}

	handlers := []databaseUtils.UpdateHandler{
		{Fields: []string{"ServiceState"}, Handler: r.handlerUpdateClusterState},
		{Fields: []string{"MaintenanceOption"}, Handler: r.handlerUpdateMaintenance},
		{Fields: []string{"AllowableIpAddresses"}, Handler: r.handlerUpdateClusterAllowableIpAddresses},
		{Fields: []string{"InstanceGroups"}, Handler: r.handlerUpdateInstanceGroups},
		{Fields: []string{"Tags"}, Handler: r.handlerUpdateTag},
	}

	databaseUtils.RunUpdate(ctx, req, resp, plan, state, immutableFields, handlers, r.Read)
}

func (r *eventstreamsClusterResource) handlerUpdateClusterState(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateServiceState(ctx, req, resp, r.client, r.clusterStatus)
}

func (r *eventstreamsClusterResource) handlerUpdateMaintenance(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateMaintenance(ctx, req, resp, dbCluster.MaintenanceOps{
		Set:   r.client.SetMaintenance,
		Unset: r.client.UnsetMaintenance,
	}, r.clusterStatus)
}

func (r *eventstreamsClusterResource) handlerUpdateClusterAllowableIpAddresses(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateAllowableIpAddresses(ctx, req, resp, r.client.SetSecurityGroupRules, r.clusterStatus)
}

func (r *eventstreamsClusterResource) handlerUpdateInstanceGroups(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateInstanceGroups(ctx, req, resp, dbCluster.InstanceGroupOps{
		Product:            "eventstreams",
		SetServerType:      r.client.SetServerType,
		ResizeBlockStorage: r.client.SetBlockStorageSize,
		AddInstances:       r.client.AddInstances,
		ScalableRoles:      eventstreamsScalableRoles,
	}, r.clusterStatus)
}

func (r *eventstreamsClusterResource) handlerUpdateTag(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) error {
	return dbCluster.UpdateTags(ctx, req, resp, r.clients, "eventstreams", "event-streams")
}

func (r *eventstreamsClusterResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	dbCluster.Delete(ctx, req, resp, r.client.DeleteCluster, r.clusterStatus)
}

func (r *eventstreamsClusterResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// clusterStatus adapts GetCluster to dbCluster.StatusGetter.
func (r *eventstreamsClusterResource) clusterStatus(ctx context.Context, clusterId string) (string, int, error) {
	info, httpStatus, err := r.client.GetCluster(ctx, clusterId)
	if info == nil {
		return "", httpStatus, err
	}
	return string(info.ServiceState), httpStatus, err
}

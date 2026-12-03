package baremetal

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/baremetal"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	baremetalcommon "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/baremetal"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpbaremetal1d3 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/baremetal/1.3"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                 = &baremetalBaremetalResource{}
	_ resource.ResourceWithConfigure    = &baremetalBaremetalResource{}
	_ resource.ResourceWithModifyPlan   = &baremetalBaremetalResource{}
	_ resource.ResourceWithImportState  = &baremetalBaremetalResource{}
	_ resource.ResourceWithUpgradeState = &baremetalBaremetalResource{}
)

const errorReasonSuffix = "\nReason: "

// NewBaremetalBaremetalResource is a helper function to simplify the provider implementation.
func NewBaremetalBaremetalResource() resource.Resource {
	return &baremetalBaremetalResource{}
}

// resourceManagerResourceGroupResource is the data source implementation.
type baremetalBaremetalResource struct {
	config  *scpsdk.Configuration
	client  *baremetal.Client
	clients *client.SCPClient
}

// Metadata returns the data source type name.
func (r *baremetalBaremetalResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_baremetal_baremetal"
}

// Schema defines the schema for the data source.
func (r *baremetalBaremetalResource) Schema(c context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = BaremetalResourceSchema(c)
}

// Configure adds the provider configured client to the data source.
func (r *baremetalBaremetalResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = inst.Client.Baremetal
	r.clients = inst.Client
}

var subnetRoleTypes = func() []string {
	roles := make([]string, 0, len(scpbaremetal1d3.AllowedSubnetRoleTypeEnumEnumValues))
	for _, role := range scpbaremetal1d3.AllowedSubnetRoleTypeEnumEnumValues {
		roles = append(roles, string(role))
	}
	return roles
}()

var serverRoleTypes = func() []string {
	roles := make([]string, 0, len(scpbaremetal1d3.AllowedServerRoleTypeEnumValues))
	for _, role := range scpbaremetal1d3.AllowedServerRoleTypeEnumValues {
		roles = append(roles, string(role))
	}
	return roles
}()

// local disk partition rules follow the server side validation (create_validation_service.py).
const (
	localDiskTypeFlat = "flat"
	localDiskTypeLvm  = "lvm"

	partitionTypeExt4  = "ext4"
	partitionTypeXfs   = "xfs"
	partitionTypeBtrfs = "btrfs"
	partitionTypeSwap  = "swap"

	rootMountPoint     = "/"
	swapMountPoint     = "none"
	minRootPartitionGb = 50
)

var partitionTypes = []string{partitionTypeExt4, partitionTypeXfs, partitionTypeBtrfs, partitionTypeSwap}

// rhelFamilyOsTypes are the os types whose kernel does not support btrfs.
var rhelFamilyOsTypes = []string{"RHEL", "CENTOS", "ROCKY", "ORACLE"}

var (
	partitionNameRegex = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,14}$`)
	mountPointRegex    = regexp.MustCompile(`^/([a-zA-Z0-9_-]+(?:/[a-zA-Z0-9]+)*){1,14}$`)
)

func BaremetalResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Version:     1,
		Description: "Bare Metal Server Resource",
		Attributes: map[string]schema.Attribute{
			"account_id": schema.StringAttribute{
				Computed:            true,
				Description:         "Account ID\n  - example: f5c8e56a4d9b49a8bd89e14758a32d53",
				MarkdownDescription: "Account ID\n  - example: f5c8e56a4d9b49a8bd89e14758a32d53",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				Description:         "Created At\n  - example: 2024-05-17T00:23:17Z",
				MarkdownDescription: "Created At\n  - example: 2024-05-17T00:23:17Z",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"created_by": schema.StringAttribute{
				Computed:            true,
				Description:         "Created by\n  - example: ef716e80-1fac-4faa-892d-0132fc7f5583",
				MarkdownDescription: "Created by\n  - example: ef716e80-1fac-4faa-892d-0132fc7f5583",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"image_id": schema.StringAttribute{
				Required:            true,
				Description:         "OS image ID\n  - example: IMAGE-7XFMaJpLsapKvskFMjCtmm",
				MarkdownDescription: "OS image ID\n  - example: IMAGE-7XFMaJpLsapKvskFMjCtmm",
			},
			"image_version": schema.StringAttribute{
				Computed:            true,
				Description:         "Image version\n  - example: RHEL 8.7 for BM",
				MarkdownDescription: "Image version\n  - example: RHEL 8.7 for BM",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"init_script": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "init script\n" +
					"  - example: #!/bin/bash\\necho 'Hello World!'\n" +
					"  - maxLength: 16384",
				MarkdownDescription: "init script\n" +
					"  - example: #!/bin/bash\\necho 'Hello World!'\n" +
					"  - maxLength: 16384",
				Validators: []validator.String{
					stringvalidator.LengthAtMost(16384),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"lock_enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Description:         "Use Lock\n  - example: true",
				MarkdownDescription: "Use Lock\n  - example: true",
				Default:             booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"modified_at": schema.StringAttribute{
				Computed:            true,
				Description:         "Modified At\n  - example: 2024-05-17T00:23:17Z",
				MarkdownDescription: "Modified At\n  - example: 2024-05-17T00:23:17Z",
			},
			"modified_by": schema.StringAttribute{
				Computed:            true,
				Description:         "Modified by\n  - example: ef716e80-1fac-4faa-892d-0132fc7f5583",
				MarkdownDescription: "Modified by\n  - example: ef716e80-1fac-4faa-892d-0132fc7f5583",
			},
			"os_type": schema.StringAttribute{
				Computed:            true,
				Description:         "OS type\n  - example: WINDOWS",
				MarkdownDescription: "OS type\n  - example: WINDOWS",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"os_user_id": schema.StringAttribute{
				Required: true,
				Description: "OS User Id. When linux image value must be 'root'\n" +
					"  - example: root123\n" +
					"  - maxLength: 20\n" +
					"  - minLength: 5\n" +
					"  - pattern: ^[a-z0-9]{5,20}$",
				MarkdownDescription: "OS User Id. When linux image value must be 'root'\n" +
					"  - example: root123\n" +
					"  - maxLength: 20\n" +
					"  - minLength: 5\n" +
					"  - pattern: ^[a-z0-9]{5,20}$",
			},
			"os_user_password": schema.StringAttribute{
				Required:  true,
				WriteOnly: true,
				Description: "OS user password.\n" +
					"  - example: P@sswrd1!2\n" +
					"  - maxLength: 20\n" +
					"  - minLength: 9\n" +
					"  - pattern: ^[A-Za-z0-9@$!%*#&]+$",
				MarkdownDescription: "OS user password.\n" +
					"  - example: P@sswrd1!2\n" +
					"  - maxLength: 20\n" +
					"  - minLength: 9\n" +
					"  - pattern: ^[A-Za-z0-9@$!%*#&]+$",
				Validators: []validator.String{
					stringvalidator.LengthBetween(9, 20),
					stringvalidator.RegexMatches(regexp.MustCompile("^[A-Za-z0-9@$!%*#&]+$"), "English Capital letters, lowercase letters, numbers, @$!%*#& special characters only."),
					stringvalidator.RegexMatches(regexp.MustCompile("[A-Z]"), "Must contain capital letters."),
					stringvalidator.RegexMatches(regexp.MustCompile("[a-z]"), "Must contain lowercase characters."),
					stringvalidator.RegexMatches(regexp.MustCompile("[0-9]"), "Must contain number."),
					stringvalidator.RegexMatches(regexp.MustCompile("[@$!%*#&]"), "'@$!%*#&' must contain special characters"),
				},
			},
			"placement_group_name": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "placement group name\n" +
					"  - example: pg-group\n" +
					"  - maxLength: 15\n" +
					"  - minLength: 3\n" +
					"  - pattern: ^[a-z][a-z0-9-]{1,13}[a-z0-9]$\n",
				MarkdownDescription: "placement group name\n" +
					"  - example: pg-group\n" +
					"  - maxLength: 15\n" +
					"  - minLength: 3\n" +
					"  - pattern: ^[a-z][a-z0-9-]{1,13}[a-z0-9]$\n",
				Default: stringdefault.StaticString(""),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"region_id": schema.StringAttribute{
				Required:            true,
				Description:         "Region ID\n  - example: kr-west1",
				MarkdownDescription: "Region ID\n  - example: kr-west1",
			},
			"root_account": schema.StringAttribute{
				Computed:            true,
				Description:         "Root Account\n  - example: root",
				MarkdownDescription: "Root Account\n  - example: root",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"server_details": schema.MapNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							Description:         "Bare Metal Server ID\n  - example: 20c507a036c447cdb3b19468d8ea62ac",
							MarkdownDescription: "Bare Metal Server ID\n  - example: 20c507a036c447cdb3b19468d8ea62ac",
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"local_disk_partitions": schema.ListNestedAttribute{
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"mount_point": schema.StringAttribute{
										Required: true,
										Description: "Mount Point. The first non-swap partition must be the root partition ('/'), and swap partitions must use 'none'.\n" +
											"  - example: /data\n" +
											"  - maxLength: 15\n" +
											"  - pattern(non-root, non-swap): ^/([a-zA-Z0-9_-]+(?:/[a-zA-Z0-9]+)*){1,14}$",
										MarkdownDescription: "Mount Point. The first non-swap partition must be the root partition ('/'), and swap partitions must use 'none'.\n" +
											"  - example: /data\n" +
											"  - maxLength: 15\n" +
											"  - pattern(non-root, non-swap): ^/([a-zA-Z0-9_-]+(?:/[a-zA-Z0-9]+)*){1,14}$",
										Validators: []validator.String{
											stringvalidator.LengthBetween(1, 15),
										},
									},
									"partition_name": schema.StringAttribute{
										Optional: true,
										Description: "Partition Name. Required and unique for local_disk_type 'lvm', not allowed for 'flat'.\n" +
											"  - example: data01\n" +
											"  - pattern: ^[a-zA-Z][a-zA-Z0-9_-]{0,14}$",
										MarkdownDescription: "Partition Name. Required and unique for local_disk_type 'lvm', not allowed for 'flat'.\n" +
											"  - example: data01\n" +
											"  - pattern: ^[a-zA-Z][a-zA-Z0-9_-]{0,14}$",
										Validators: []validator.String{
											stringvalidator.RegexMatches(partitionNameRegex, "must start with a letter and be 1 to 15 characters long. Only letters, numbers, hyphens, and underscores are allowed."),
										},
									},
									"partition_size": schema.Int32Attribute{
										Required: true,
										Description: "Partition Size (GB). The root partition must be at least 50 GB.\n" +
											"  - example: 50\n" +
											"  - minimum: 1",
										MarkdownDescription: "Partition Size (GB). The root partition must be at least 50 GB.\n" +
											"  - example: 50\n" +
											"  - minimum: 1",
										Validators: []validator.Int32{
											int32validator.AtLeast(1),
										},
									},
									"partition_type": schema.StringAttribute{
										Required: true,
										Description: "Partition Type. btrfs is not allowed for RHEL family images (RHEL, CentOS, Rocky, Oracle), and the root partition cannot be swap.\n" +
											"  - example: ext4\n" +
											"  - pattern: ext4 | xfs | btrfs | swap",
										MarkdownDescription: "Partition Type. btrfs is not allowed for RHEL family images (RHEL, CentOS, Rocky, Oracle), and the root partition cannot be swap.\n" +
											"  - example: ext4\n" +
											"  - pattern: ext4 | xfs | btrfs | swap",
										Validators: []validator.String{
											stringvalidator.OneOf(partitionTypes...),
										},
									},
								},
							},
							Optional: true,
							Description: "Local disk partitions. Requires local_disk_type and is not allowed for Windows images. Applied only at creation. It is not refreshed from the server and is not restored on import.\n" +
								"  - example: [{mount_point='/', partition_size=50, partition_type='ext4'}, {mount_point='none', partition_size=8, partition_type='swap'}]\n" +
								"  - minItems: 1\n" +
								"  - maxItems: 10",
							MarkdownDescription: "Local disk partitions. Requires local_disk_type and is not allowed for Windows images. Applied only at creation. It is not refreshed from the server and is not restored on import.\n" +
								"  - example: [{mount_point='/', partition_size=50, partition_type='ext4'}, {mount_point='none', partition_size=8, partition_type='swap'}]\n" +
								"  - minItems: 1\n" +
								"  - maxItems: 10",
							Validators: []validator.List{
								listvalidator.SizeBetween(1, 10),
								listvalidator.AlsoRequires(path.MatchRelative().AtParent().AtName("local_disk_type")),
							},
						},
						"local_disk_type": schema.StringAttribute{
							Optional: true,
							Description: "Local disk type. Applied only at creation. It is not refreshed from the server and is not restored on import.\n" +
								"  - example: flat\n" +
								"  - pattern: flat | lvm",
							MarkdownDescription: "Local disk type. Applied only at creation. It is not refreshed from the server and is not restored on import.\n" +
								"  - example: flat\n" +
								"  - pattern: flat | lvm",
							Validators: []validator.String{
								stringvalidator.OneOf(localDiskTypeFlat, localDiskTypeLvm),
							},
						},
						"server_type_id": schema.StringAttribute{
							Required:            true,
							Description:         "Server Type ID\n  - example: PRODUCT-0iT9dNiLr4lVoYmjlY2Vgg",
							MarkdownDescription: "Server Type ID\n  - example: PRODUCT-0iT9dNiLr4lVoYmjlY2Vgg",
						},
						"state": schema.StringAttribute{
							Optional: true,
							Computed: true,
							Description: "Bare Metal Server state\n" +
								"  - example: RUNNING\n" +
								"  - pattern: RUNNING | STOPPED",
							MarkdownDescription: "Bare Metal Server state\n" +
								"  - example: RUNNING\n" +
								"  - pattern: RUNNING | STOPPED",
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
							Validators: []validator.String{
								stringvalidator.OneOf(common.RunningState, common.StoppedState),
							},
						},
						"subnet_ips": schema.MapNestedAttribute{
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"ip_address": schema.StringAttribute{
										Optional:            true,
										Computed:            true,
										Description:         "IP address. Auto-assigned if omitted.\n  - example: 192.168.2.4",
										MarkdownDescription: "IP address. Auto-assigned if omitted.\n  - example: 192.168.2.4",
										Validators: []validator.String{
											baremetalcommon.IpStringValidator{},
										},
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
									},
									"nat_enabled": schema.BoolAttribute{
										Optional:            true,
										Computed:            true,
										Description:         "Use Public NAT\n  - example: true",
										MarkdownDescription: "Use Public NAT\n  - example: true",
										PlanModifiers: []planmodifier.Bool{
											boolplanmodifier.UseStateForUnknown(),
										},
										Default: booldefault.StaticBool(false),
									},
									"nat_ip": schema.StringAttribute{
										Computed:            true,
										Description:         "Public NAT IP\n  - example: 192.170.2.10",
										MarkdownDescription: "Public NAT IP\n  - example: 192.170.2.10",
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
									},
									"public_ip_address_id": schema.StringAttribute{
										Optional:            true,
										Computed:            true,
										Description:         "public IP address id. Required when nat_enabled is true.\n  - example: a765a07e8d9b46f4918fd7d5ed004654",
										MarkdownDescription: "public IP address id. Required when nat_enabled is true.\n  - example: a765a07e8d9b46f4918fd7d5ed004654",
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseStateForUnknown(),
										},
										Default: stringdefault.StaticString(""),
									},
								},
							},
							Required: true,
							Description: "IP settings per subnet role. The map key is the subnet role type and the keys must match the keys of subnets.\n" +
								"  - example: {\"srv-v\" = {ip_address='192.168.2.4', nat_enabled=false}}",
							MarkdownDescription: "IP settings per subnet role. The map key is the subnet role type and the keys must match the keys of subnets.\n" +
								"  - example: {\"srv-v\" = {ip_address='192.168.2.4', nat_enabled=false}}",
							Validators: []validator.Map{
								mapvalidator.SizeAtLeast(1),
								mapvalidator.KeysAre(stringvalidator.OneOf(subnetRoleTypes...)),
							},
						},
						"zone": schema.StringAttribute{
							Required:            true,
							Description:         "Availability Zone\n  - example: kr-west1-a",
							MarkdownDescription: "Availability Zone\n  - example: kr-west1-a",
						},
					},
				},
				Required: true,
				Description: "Detailed settings for each server. The map key is the Bare Metal Server name. The name rules are different for Windows image types and linux image types.\n" +
					"  - example: {\"bmserver-001\" = {server_type_id='YOUR RESOURCE'S SERVER_TYPE_ID', zone='kr-west1-a', subnet_ips={\"srv-v\" = {}}}}\n" +
					"  - minLength(name): 3\n" +
					"  - maxLength(name, for window): 15\n" +
					"  - maxLength(name, for linux): 28\n" +
					"  - pattern(name, for window): ^[a-z][a-z0-9-]{1,13}[a-z0-9]$\n" +
					"  - pattern(name, for linux): ^[a-z][a-z0-9-]{1,26}[a-z0-9]$\n" +
					"  - maxItems: 20\n" +
					"  - minItems: 1\n",
				MarkdownDescription: "Detailed settings for each server. The map key is the Bare Metal Server name. The name rules are different for Windows image types and linux image types.\n" +
					"  - example: {\"bmserver-001\" = {server_type_id='YOUR RESOURCE'S SERVER_TYPE_ID', zone='kr-west1-a', subnet_ips={\"srv-v\" = {}}}}\n" +
					"  - minLength(name): 3\n" +
					"  - maxLength(name, for window): 15\n" +
					"  - maxLength(name, for linux): 28\n" +
					"  - pattern(name, for window): ^[a-z][a-z0-9-]{1,13}[a-z0-9]$\n" +
					"  - pattern(name, for linux): ^[a-z][a-z0-9-]{1,26}[a-z0-9]$\n" +
					"  - maxItems: 20\n" +
					"  - minItems: 1\n",
				Validators: []validator.Map{
					mapvalidator.SizeBetween(1, 20),
					mapvalidator.KeysAre(stringvalidator.LengthAtLeast(3)),
				},
			},
			"server_role": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Description:         "Server role\n  - example: bm_standard\n  - pattern: bm_standard | bm_sap_ps_scaleup | bm_sap_ps_scaleout",
				MarkdownDescription: "Server role\n  - example: bm_standard\n  - pattern: bm_standard | bm_sap_ps_scaleup | bm_sap_ps_scaleout",
				Default:             stringdefault.StaticString(string(scpbaremetal1d3.SERVERROLETYPE_STANDARD)),
				Validators: []validator.String{
					stringvalidator.OneOf(serverRoleTypes...),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"subnets": schema.MapAttribute{
				ElementType: types.StringType,
				Required:    true,
				Description: "Subnet ID per subnet role. The map key is the subnet role type and 'srv-v' is required.\n" +
					"  - example: {\"srv-v\" = \"ab313c43291e4b678f4bacffe10768ae\"}\n" +
					"  - key pattern: srv-v | admin-v | drrep-v | nas-v | lcsub-v | interconn-v | bak-v | iscsi-v | fnas-bak-v | pfs-v",
				MarkdownDescription: "Subnet ID per subnet role. The map key is the subnet role type and 'srv-v' is required.\n" +
					"  - example: {\"srv-v\" = \"ab313c43291e4b678f4bacffe10768ae\"}\n" +
					"  - key pattern: srv-v | admin-v | drrep-v | nas-v | lcsub-v | interconn-v | bak-v | iscsi-v | fnas-bak-v | pfs-v",
				Validators: []validator.Map{
					mapvalidator.SizeAtLeast(1),
					mapvalidator.KeysAre(stringvalidator.OneOf(subnetRoleTypes...)),
					mapvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"time_zone": schema.StringAttribute{
				Computed:            true,
				Description:         "Time Zone\n  - example: Asia/Seoul",
				MarkdownDescription: "Time Zone\n  - example: Asia/Seoul",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"use_placement_group": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Description:         "Use Placement Group\n  - example: false",
				MarkdownDescription: "Use Placement Group\n  - example: false",
				Default:             booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"vpc_id": schema.StringAttribute{
				Required:            true,
				Description:         "VPC ID\n  - example: e58348b1bc9148e5af86500fd4ef99ca",
				MarkdownDescription: "VPC ID\n  - example: e58348b1bc9148e5af86500fd4ef99ca",
			},
			"tags": tag.ResourceSchema(),
		},
		Blocks: map[string]schema.Block{
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Delete: true,
			}),
		},
	}
}

func (r *baremetalBaremetalResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// destroy
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan, state baremetal.BaremetalResource
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if plan.ServerDetails.IsUnknown() {
		return
	}

	var planServerDetails map[string]baremetal.ServerDetails
	diags = plan.ServerDetails.ElementsAs(ctx, &planServerDetails, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(planServerDetails) == 0 {
		resp.Diagnostics.AddError(
			"Error reading server details",
			"Server details should not be empty",
		)
		return
	}

	// create validate start
	if req.State.Raw.IsNull() {
		// validate placement group
		err := validatePlacementGroup(plan.UsePlacementGroup.ValueBool(), plan.PlacementGroupName.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Placement group value error", err.Error())
		}

		imageList, err := r.client.GetImageList(ctx)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error reading image",
				"Could not read image data, unexpected error: "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}

		osType, e := getImageInfo(imageList, plan.ImageId.ValueString())
		if e != nil {
			resp.Diagnostics.AddError("ImageId error", e.Error())
		}

		// validate os user id
		err = validateOsUserId(osType, plan.OsUserId.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("osUserId value error", err.Error())
		}

		// validate subnets (unknown subnets are validated by the server)
		var planSubnets map[string]string
		if !plan.Subnets.IsUnknown() {
			diags = plan.Subnets.ElementsAs(ctx, &planSubnets, false)
			resp.Diagnostics.Append(diags...)
			// check only the subnets diags, so that the errors above do not stop the validations below
			if diags.HasError() {
				return
			}

			if _, ok := planSubnets[string(scpbaremetal1d3.SUBNETROLETYPEENUM_SRV_V)]; !ok {
				resp.Diagnostics.AddError("subnets value error", "subnets must contain the 'srv-v' subnet role")
			}
		}

		// validate server info
		errList := validateServerDetailInfo(ctx, planServerDetails, planSubnets, osType)

		for _, e := range errList {
			resp.Diagnostics.AddError("server detail info error", e.Error())
		}

		return
	}
	// create validate end

	// update validate start
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var stateServerDetails map[string]baremetal.ServerDetails
	diags = state.ServerDetails.ElementsAs(ctx, &stateServerDetails, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	changeField := getChangeField(plan, state, planServerDetails, stateServerDetails)

	for _, field := range changeField {
		resp.Diagnostics.AddError("Cannot update value", "only State can be changed. "+field+" Cannot be changed")
	}
}

// Create create baremetal servers and sets the initial Terraform state.
func (r *baremetalBaremetalResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	// Retrieve values from plan and config
	var plan, draft baremetal.BaremetalResource
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	diags = req.Config.Get(ctx, &draft)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var planServerDetails map[string]baremetal.ServerDetails
	diags = plan.ServerDetails.ElementsAs(ctx, &planServerDetails, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, client.DefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create baremetal servers
	asyncResponse, err := r.client.CreateBaremetal(ctx, plan, draft)
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error creating Baremetal",
			"Could not create Baremetal, unexpected error: "+err.Error()+errorReasonSuffix+detail,
		)
		return
	}

	var baremetalIdList []string
	for baremetalId := range strings.SplitSeq(asyncResponse.ResourceId, ",") {
		if baremetalId = strings.TrimSpace(baremetalId); baremetalId != "" {
			baremetalIdList = append(baremetalIdList, baremetalId)
		}
	}

	// the create timeout applies to all servers, not to each server
	waitCtx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()
	for _, baremetalId := range baremetalIdList {
		err = waitForBaremetalStatus(waitCtx, r.client, baremetalId, []string{common.CreatingState}, []string{common.RunningState}, createTimeout)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error creating Baremetal",
				"Error waiting for baremetal("+baremetalId+") to become RUNNING: "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}
	}

	// match created servers to server_details by server name
	baremetalDetails := make(map[string]*scpbaremetal1d3.BaremetalShowResponseV1Dot3)
	for _, baremetalId := range baremetalIdList {
		baremetalShowResponse, _, err := r.client.GetBaremetal(ctx, baremetalId)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Reading Baremetal",
				"Could not read Baremetal ID "+baremetalId+": "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}

		if _, ok := planServerDetails[baremetalShowResponse.ServerName]; !ok {
			resp.Diagnostics.AddError(
				"Error Reading Baremetal",
				"Created Baremetal("+baremetalId+") name "+baremetalShowResponse.ServerName+" does not match any key of server_details",
			)
			return
		}
		baremetalDetails[baremetalShowResponse.ServerName] = baremetalShowResponse
	}

	if len(baremetalDetails) != len(planServerDetails) {
		resp.Diagnostics.AddError(
			"Error Reading Baremetal",
			fmt.Sprintf("Expected %d baremetal servers, but %d servers were created", len(planServerDetails), len(baremetalDetails)),
		)
		return
	}

	diags = setBaremetalToResource(ctx, &plan, planServerDetails, baremetalDetails)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Set state to fully populated data
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Read refreshes the Terraform state with the latest data.
func (r *baremetalBaremetalResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	// Get current state
	var state baremetal.BaremetalResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var stateServerDetails map[string]baremetal.ServerDetails
	diags = state.ServerDetails.ElementsAs(ctx, &stateServerDetails, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(stateServerDetails) == 0 {
		resp.Diagnostics.AddError(
			"Error reading server details",
			"Server details should not be empty",
		)
		return
	}

	// Get refreshed value from Baremetal
	baremetalDetails := make(map[string]*scpbaremetal1d3.BaremetalShowResponseV1Dot3)
	for serverName, serverDetail := range stateServerDetails {
		baremetalId := serverDetail.Id.ValueString()
		baremetalShowResponse, httpResponse, err := r.client.GetBaremetal(ctx, baremetalId)
		if err != nil {
			if httpResponse != nil {
				if httpResponse.StatusCode == http.StatusNotFound {
					resp.State.RemoveResource(ctx)
					return
				}
			}
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Reading Baremetal",
				"Could not read Baremetal ID "+baremetalId+": "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}
		baremetalDetails[serverName] = baremetalShowResponse
	}

	// Get Tags
	baremetalId := baremetalDetails[slices.Sorted(maps.Keys(baremetalDetails))[0]].Id
	tagsMap, err := tag.GetTags(r.clients, "baremetal", "baremetal", baremetalId, false)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Baremetal Tag", err.Error())
		return
	}
	tagsMap = common.NullTagCheck(tagsMap, state.Tags)
	state.Tags = tagsMap

	diags = setBaremetalToResource(ctx, &state, stateServerDetails, baremetalDetails)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Set refreshed state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Update updates the resource and sets the updated Terraform state on success.
// only start, stop can be executed by update
func (r *baremetalBaremetalResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan baremetal.BaremetalResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	diags = req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var planServerDetails, stateServerDetails map[string]baremetal.ServerDetails
	diags = plan.ServerDetails.ElementsAs(ctx, &planServerDetails, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = state.ServerDetails.ElementsAs(ctx, &stateServerDetails, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !hasSameServerNames(planServerDetails, stateServerDetails) {
		resp.Diagnostics.AddError("Error updating Baremetal", "Cannot add or delete serverDetail value.")
		return
	}

	var stopBaremetalIds, startBaremetalIds []string

	for serverName, planServer := range planServerDetails {
		stateServer := stateServerDetails[serverName]
		if !planServer.State.Equal(stateServer.State) {
			// RUNNING -> STOPPED
			if planServer.State.ValueString() == common.StoppedState {
				stopBaremetalIds = append(stopBaremetalIds, stateServer.Id.ValueString())
			} else {
				// STOPPED -> RUNNING
				startBaremetalIds = append(startBaremetalIds, stateServer.Id.ValueString())
			}
		}
	}

	if len(stopBaremetalIds) != 0 {
		err := r.client.StopBaremetals(ctx, stopBaremetalIds)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Stopping baremetal",
				"Could not stop baremetal, unexpected error: "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}
	}

	if len(startBaremetalIds) != 0 {
		err := r.client.StartBaremetals(ctx, startBaremetalIds)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Starting baremetal",
				"Could not start baremetal, unexpected error: "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}
	}

	for _, baremetalId := range stopBaremetalIds {
		err := waitForBaremetalStatus(ctx, r.client, baremetalId, []string{common.StoppingState}, []string{common.StoppedState}, client.DefaultTimeout)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Stopping baremetal",
				"Could not stop baremetal, unexpected error: "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}
	}

	for _, baremetalId := range startBaremetalIds {
		err := waitForBaremetalStatus(ctx, r.client, baremetalId, []string{common.StartingState}, []string{common.RunningState}, client.DefaultTimeout)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Starting baremetal",
				"Could not start baremetal, unexpected error: "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}
	}

	// Get refreshed value from Baremetal
	baremetalDetails := make(map[string]*scpbaremetal1d3.BaremetalShowResponseV1Dot3)
	for serverName, serverDetail := range stateServerDetails {
		baremetalShowResponse, _, err := r.client.GetBaremetal(ctx, serverDetail.Id.ValueString())
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Reading Baremetal",
				"Could not read Baremetal ID "+serverDetail.Id.ValueString()+": "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}
		baremetalDetails[serverName] = baremetalShowResponse
	}

	diags = setBaremetalToResource(ctx, &plan, planServerDetails, baremetalDetails)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// update tags
	tagElements := plan.Tags.Elements()
	for _, serverDetail := range stateServerDetails {
		tagsMap, err := tag.UpdateTags(r.clients, "baremetal", "baremetal", serverDetail.Id.ValueString(), tagElements, false)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error updating tags",
				err.Error(),
			)
			return
		}
		tagsMap = common.NullTagCheck(tagsMap, plan.Tags)
		plan.Tags = tagsMap
	}

	diags = resp.State.Set(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// Delete delete baremetal servers and removes the Terraform state on success.
func (r *baremetalBaremetalResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Retrieve values from state
	var state baremetal.BaremetalResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var serverDetails map[string]baremetal.ServerDetails
	diags = state.ServerDetails.ElementsAs(ctx, &serverDetails, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, client.DefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	baremetalIds := make([]string, 0)
	for _, serverDetail := range serverDetails {
		baremetalIds = append(baremetalIds, serverDetail.Id.ValueString())
	}

	// Delete baremetal servers
	err := r.client.DeleteBaremetal(ctx, baremetalIds)
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Deleting baremetal",
			"Could not delete baremetal, unexpected error: "+err.Error()+errorReasonSuffix+detail,
		)
		return
	}

	// the delete timeout applies to all servers, not to each server
	waitCtx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()
	for _, baremetalId := range baremetalIds {
		err = waitForBaremetalStatus(waitCtx, r.client, baremetalId, []string{common.TerminatingState}, []string{common.TerminatedState}, deleteTimeout)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Deleting Baremetal",
				"Could not delete baremetal("+baremetalId+") unexpected error: "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}
	}
}

func waitForBaremetalStatus(ctx context.Context, baremetalClient *baremetal.Client, id string, pendingStates []string, targetStates []string, timeout time.Duration) error {
	return client.WaitForStatus(ctx, nil, pendingStates, targetStates, func() (interface{}, string, error) {
		info, httpResponse, err := baremetalClient.GetBaremetal(ctx, id)
		if err != nil {
			if httpResponse != nil {
				if httpResponse.StatusCode == 404 {
					return "", common.TerminatedState, nil
				}
			}
			return nil, "", err
		}
		return info, info.State, nil
	}, timeout, -1, -1, -1)
}

func validatePlacementGroup(usePlacementGroup bool, placementGroupName string) error {
	if usePlacementGroup {
		if placementGroupName == "" {
			return errors.New("if usePlacementGroup value is true, the placementGroupName value should not be empty")
		} else if !regexp.MustCompile("^[a-z][a-z0-9-]{1,13}[a-z0-9]$").MatchString(placementGroupName) {
			return errors.New("placementGroupName value must begin with a lowercase letter and must be entered in 3-15 characters using lowercase letters, numbers, and -. (- does not end with.)")
		}
	} else {
		if placementGroupName != "" {
			return errors.New("if usePlacementGroup value is false, the placementGroupName value should be empty")
		}
	}

	return nil
}

func getImageInfo(imageList *scpbaremetal1d3.ImageListResponse, imageId string) (string, error) {
	var osType string

	for _, image := range imageList.Images {
		if image.Id == imageId {
			osType = image.OsDistro
			break
		}
	}

	if osType == "" {
		return "", errors.New("no image exists for imageId")
	}

	return osType, nil
}

func validateOsUserId(osType string, osUserId string) error {
	// the image was not found, which getImageInfo already reports
	if osType == "" {
		return nil
	}

	if osType == "WINDOWS" {
		if osUserId == "administrator" || osUserId == "sdscmpif" {
			return errors.New("for Windows type, osUserId cannot have 'sdscmpif' or 'administrator' values")
		} else if !regexp.MustCompile("^[a-z0-9]{5,20}$").MatchString(osUserId) {
			return errors.New("osUserId value must be entered in 5-20 characters using lowercase letters, numbers")
		}
	} else {
		if osUserId != "root" {
			return errors.New("osUserId of the " + osType + " image must be root")
		}
	}

	return nil
}

func validateServerName(osType string, serverNameList []string) error {
	// the image was not found, which getImageInfo already reports
	if osType == "" {
		return nil
	}

	for _, serverName := range serverNameList {
		if osType == "WINDOWS" {
			if !regexp.MustCompile("^[a-z][a-z0-9-]{1,13}[a-z0-9]$").MatchString(serverName) {
				return errors.New("WINDOWS type: serverName value must begin with a lowercase letter and must be entered in 3-15 characters using lowercase letters, numbers, and -. (- does not end with.)")
			}
		} else {
			if !regexp.MustCompile("^[a-z][a-z0-9-]{1,26}[a-z0-9]$").MatchString(serverName) {
				return errors.New(osType + " type: serverName value must begin with a lowercase letter and must be entered in 3-28 characters using lowercase letters, numbers, and -. (- does not end with.)")
			}
		}
	}

	return nil
}

func hasDuplicate(slice []string) bool {
	m := make(map[string]struct{})
	for _, v := range slice {
		if _, exists := m[v]; exists {
			return true
		}
		m[v] = struct{}{}
	}
	return false
}

// setBaremetalToResource sets the server details keyed by server name and the common data of the first server.
func setBaremetalToResource(ctx context.Context, baremetalResource *baremetal.BaremetalResource, prevServerDetails map[string]baremetal.ServerDetails, baremetalDetails map[string]*scpbaremetal1d3.BaremetalShowResponseV1Dot3) diag.Diagnostics {
	var diags diag.Diagnostics

	firstServerName := slices.Sorted(maps.Keys(baremetalDetails))[0]
	diags.Append(setBaremetalDetailToResource(ctx, baremetalDetails[firstServerName], baremetalResource)...)

	serverDetails := make(map[string]baremetal.ServerDetails)
	for serverName, baremetalDetail := range baremetalDetails {
		serverDetail, d := getServerDetailInfo(ctx, baremetalDetail, prevServerDetails[serverName])
		diags.Append(d...)
		serverDetails[serverName] = serverDetail
	}

	serverDetailsValue, d := types.MapValueFrom(ctx, types.ObjectType{
		AttrTypes: baremetal.ServerDetails{}.AttributeTypes(),
	}, serverDetails)
	diags.Append(d...)
	baremetalResource.ServerDetails = serverDetailsValue

	return diags
}

func setBaremetalDetailToResource(ctx context.Context, baremetalDetail *scpbaremetal1d3.BaremetalShowResponseV1Dot3, baremetalResource *baremetal.BaremetalResource) diag.Diagnostics {
	var diags diag.Diagnostics

	//basic info
	baremetalResource.AccountId = types.StringValue(baremetalDetail.AccountId)
	baremetalResource.ImageId = types.StringValue(baremetalDetail.ImageId)
	baremetalResource.ImageVersion = types.StringValue(baremetalDetail.ImageVersion)
	baremetalResource.OsType = types.StringValue(baremetalDetail.OsType)
	baremetalResource.RegionId = types.StringValue(baremetalDetail.RegionId)
	baremetalResource.RootAccount = types.StringValue(baremetalDetail.RootAccount)
	baremetalResource.OsUserId = types.StringValue(baremetalDetail.RootAccount)
	baremetalResource.TimeZone = types.StringValue(baremetalDetail.TimeZone)
	// an empty server role keeps the previous value
	if serverRole := baremetalDetail.ServerRole.Get(); serverRole != nil && *serverRole != "" {
		baremetalResource.ServerRole = types.StringValue(*serverRole)
	}

	// network info
	baremetalResource.VpcId = types.StringValue(baremetalDetail.VpcId)
	if subnets, ok := getSubnets(baremetalDetail); ok {
		subnetsValue, d := types.MapValueFrom(ctx, types.StringType, subnets)
		diags.Append(d...)
		baremetalResource.Subnets = subnetsValue
	}

	// additional info
	baremetalResource.PlacementGroupName = types.StringPointerValue(baremetalDetail.PlacementGroupName.Get())
	baremetalResource.InitScript = types.StringValue(baremetalDetail.InitScript)
	baremetalResource.LockEnabled = types.BoolPointerValue(baremetalDetail.LockEnabled)

	if baremetalDetail.PlacementGroupName.Get() == nil || *baremetalDetail.PlacementGroupName.Get() == "" {
		baremetalResource.UsePlacementGroup = types.BoolValue(false)
	} else {
		baremetalResource.UsePlacementGroup = types.BoolValue(true)
	}

	// metadata info
	baremetalResource.CreatedBy = types.StringValue(baremetalDetail.CreatedBy)
	baremetalResource.CreatedAt = types.StringValue(baremetalDetail.CreatedAt.String())
	baremetalResource.ModifiedBy = types.StringValue(baremetalDetail.ModifiedBy)
	baremetalResource.ModifiedAt = types.StringValue(baremetalDetail.ModifiedAt.String())

	return diags
}

// getSubnets returns subnet IDs keyed by subnet role. ok is false if any subnet has no role.
func getSubnets(baremetalDetail *scpbaremetal1d3.BaremetalShowResponseV1Dot3) (map[string]string, bool) {
	subnets := make(map[string]string)
	for _, subnetInfo := range baremetalDetail.SubnetInfo {
		role := subnetInfo.SubnetRoleType.Get()
		if role == nil || *role == "" {
			return nil, false
		}
		subnets[*role] = subnetInfo.SubnetId
	}

	for _, localSubnetInfo := range baremetalDetail.LocalSubnetInfo {
		role := localSubnetInfo.SubnetRoleType.Get()
		if role == nil || *role == "" {
			return nil, false
		}
		subnets[*role] = localSubnetInfo.LocalSubnetId
	}

	return subnets, len(subnets) > 0
}

// getServerDetailInfo builds the server detail from the server response.
// local disk values are not returned by the server, so they are kept from the previous value.
func getServerDetailInfo(ctx context.Context, baremetalDetail *scpbaremetal1d3.BaremetalShowResponseV1Dot3, prevServerDetail baremetal.ServerDetails) (baremetal.ServerDetails, diag.Diagnostics) {
	var diags diag.Diagnostics

	subnetIps := make(map[string]baremetal.SubnetIp)
	hasRole := true
	for _, subnetInfo := range baremetalDetail.SubnetInfo {
		role := subnetInfo.SubnetRoleType.Get()
		if role == nil || *role == "" {
			hasRole = false
			break
		}

		subnetIp := baremetal.SubnetIp{
			IpAddress:         types.StringValue(subnetInfo.IpAddress),
			NatEnabled:        types.BoolValue(false),
			NatIp:             types.StringValue(""),
			PublicIpAddressId: types.StringValue(""),
		}

		// nat info
		if subnetInfo.PublicNatInfo.IsSet() && subnetInfo.PublicNatInfo.Get() != nil {
			subnetIp.NatEnabled = types.BoolValue(true)
			subnetIp.NatIp = types.StringValue(subnetInfo.PublicNatInfo.Get().NatIp)
			subnetIp.PublicIpAddressId = types.StringValue(subnetInfo.PublicNatInfo.Get().NatIpId)
		}
		subnetIps[*role] = subnetIp
	}

	for _, localSubnetInfo := range baremetalDetail.LocalSubnetInfo {
		role := localSubnetInfo.SubnetRoleType.Get()
		if role == nil || *role == "" {
			hasRole = false
			break
		}

		subnetIps[*role] = baremetal.SubnetIp{
			IpAddress:         types.StringValue(localSubnetInfo.PolicyLocalSubnetIp),
			NatEnabled:        types.BoolValue(false),
			NatIp:             types.StringValue(""),
			PublicIpAddressId: types.StringValue(""),
		}
	}

	subnetIpsValue := prevServerDetail.SubnetIps
	if hasRole || subnetIpsValue.ElementType(ctx) == nil {
		var d diag.Diagnostics
		subnetIpsValue, d = types.MapValueFrom(ctx, types.ObjectType{
			AttrTypes: baremetal.SubnetIp{}.AttributeTypes(),
		}, subnetIps)
		diags.Append(d...)
	}

	localDiskPartitions := prevServerDetail.LocalDiskPartitions
	if localDiskPartitions.ElementType(ctx) == nil {
		localDiskPartitions = types.ListNull(types.ObjectType{
			AttrTypes: baremetal.LocalDiskPartition{}.AttributeTypes(),
		})
	}

	return baremetal.ServerDetails{
		Id:                  types.StringValue(baremetalDetail.Id),
		LocalDiskPartitions: localDiskPartitions,
		LocalDiskType:       prevServerDetail.LocalDiskType,
		ServerTypeId:        types.StringValue(baremetalDetail.ProductTypeId),
		State:               types.StringValue(baremetalDetail.State),
		SubnetIps:           subnetIpsValue,
		Zone:                types.StringPointerValue(baremetalDetail.Zone.Get()),
	}, diags
}

func validateServerDetailInfo(ctx context.Context, serverDetails map[string]baremetal.ServerDetails, subnets map[string]string, osType string) []error {

	var errorList []error
	var ipList, natIpList []string
	for serverName, serverDetail := range serverDetails {
		// validate state
		if !serverDetail.State.IsUnknown() && serverDetail.State.ValueString() != common.RunningState {
			errorList = append(errorList, errors.New("state value must be RUNNING, when server creation request is made"))
		}

		errorList = append(errorList, validateLocalDiskPartitions(ctx, serverName, serverDetail, osType)...)

		if serverDetail.SubnetIps.IsUnknown() {
			continue
		}

		var subnetIps map[string]baremetal.SubnetIp
		serverDetail.SubnetIps.ElementsAs(ctx, &subnetIps, false)

		// validate subnet roles
		if subnets != nil && !hasSameKeys(subnetIps, subnets) {
			errorList = append(errorList, errors.New("subnet_ips keys of server "+serverName+" must match subnets keys"))
		}

		subnetErrors, subnetIpList, subnetNatIpList := validateSubnetIps(serverName, subnetIps)
		errorList = append(errorList, subnetErrors...)
		ipList = append(ipList, subnetIpList...)
		natIpList = append(natIpList, subnetNatIpList...)
	}

	err := validateServerName(osType, slices.Collect(maps.Keys(serverDetails)))
	if err != nil {
		errorList = append(errorList, err)
	}

	// validate duplicate ipList
	if hasDuplicate(ipList) {
		errorList = append(errorList, errors.New("ip cannot be duplicated"))
	}

	if hasDuplicate(natIpList) {
		errorList = append(errorList, errors.New("publicIpAddressId cannot be duplicated"))
	}

	return errorList
}

// validateSubnetIps validates subnet_ips of a server and returns the errors, "role/ip" list and public IP id list.
func validateSubnetIps(serverName string, subnetIps map[string]baremetal.SubnetIp) ([]error, []string, []string) {
	var errorList []error
	var ipList, natIpList []string
	for role, subnetIp := range subnetIps {
		if ip := subnetIp.IpAddress.ValueString(); ip != "" {
			ipList = append(ipList, role+"/"+ip)
		}

		if err := validateSubnetIpNat(serverName, role, subnetIp); err != nil {
			errorList = append(errorList, err)
		} else if subnetIp.NatEnabled.ValueBool() {
			natIpList = append(natIpList, subnetIp.PublicIpAddressId.ValueString())
		}
	}

	return errorList, ipList, natIpList
}

func validateSubnetIpNat(serverName string, role string, subnetIp baremetal.SubnetIp) error {
	natEnabled := subnetIp.NatEnabled.ValueBool()
	publicIpAddressId := subnetIp.PublicIpAddressId.ValueString()

	// NAT fields are allowed only for the srv-v subnet role
	if role != string(scpbaremetal1d3.SUBNETROLETYPEENUM_SRV_V) {
		if natEnabled || publicIpAddressId != "" {
			return errors.New("NAT fields (nat_enabled, public_ip_address_id) are allowed only for subnet role [srv-v], not for [" + role + "] of server " + serverName)
		}
		return nil
	}

	if natEnabled && publicIpAddressId == "" {
		return errors.New("if natEnabled value is true, publicIpAddressId must exist(not empty)")
	}
	if !natEnabled && publicIpAddressId != "" {
		return errors.New("if natEnabled value is false, publicIpAddressId value must be empty")
	}
	return nil
}

// validateLocalDiskPartitions validates the rules across local disk partitions of a server.
// Single value rules (allowed values, size, length) are checked by the schema validators.
func validateLocalDiskPartitions(ctx context.Context, serverName string, serverDetail baremetal.ServerDetails, osType string) []error {
	if serverDetail.LocalDiskPartitions.IsNull() || serverDetail.LocalDiskPartitions.IsUnknown() {
		return nil
	}

	var partitions []baremetal.LocalDiskPartition
	serverDetail.LocalDiskPartitions.ElementsAs(ctx, &partitions, false)
	if len(partitions) == 0 {
		return nil
	}

	if strings.EqualFold(osType, "WINDOWS") {
		return []error{errors.New("local_disk_partitions cannot be set for Windows image (server " + serverName + ")")}
	}

	// unknown values are validated by the server
	if serverDetail.LocalDiskType.IsUnknown() || slices.ContainsFunc(partitions, hasUnknownPartitionValue) {
		return nil
	}

	var errorList []error
	diskType := serverDetail.LocalDiskType.ValueString()
	// the first non-swap partition is the root partition
	rootIndex := slices.IndexFunc(partitions, func(p baremetal.LocalDiskPartition) bool { return !isSwapPartition(p) })

	for i, partition := range partitions {
		prefix := fmt.Sprintf("local_disk_partitions[%d] of server %s: ", i, serverName)
		for _, err := range validatePartition(partition, diskType, osType, i == rootIndex) {
			errorList = append(errorList, errors.New(prefix+err.Error()))
		}
	}

	if rootIndex < 0 {
		errorList = append(errorList, errors.New("local_disk_partitions of server "+serverName+" must have a root partition ('"+rootMountPoint+"')"))
	}

	return append(errorList, validatePartitionDuplicates(serverName, diskType, partitions)...)
}

// validatePartition validates a partition against the disk type, the os type and its position.
func validatePartition(partition baremetal.LocalDiskPartition, diskType string, osType string, isRoot bool) []error {
	var errorList []error
	if err := validatePartitionName(diskType, partition); err != nil {
		errorList = append(errorList, err)
	}

	// btrfs is not supported by the RHEL family kernel
	isRhelFamily := slices.ContainsFunc(rhelFamilyOsTypes, func(t string) bool { return strings.EqualFold(osType, t) })
	if isRhelFamily && partition.PartitionType.ValueString() == partitionTypeBtrfs {
		errorList = append(errorList, errors.New("btrfs is not allowed for "+osType+" image"))
	}

	if err := validatePartitionMountPoint(partition, isRoot); err != nil {
		errorList = append(errorList, err)
	}
	return errorList
}

func validatePartitionName(diskType string, partition baremetal.LocalDiskPartition) error {
	partitionName := partition.PartitionName.ValueString()
	if diskType == localDiskTypeLvm && partitionName == "" {
		return errors.New("partition_name is required for local_disk_type lvm")
	}
	if diskType == localDiskTypeFlat && partitionName != "" {
		return errors.New("partition_name is allowed only for local_disk_type lvm")
	}
	return nil
}

func validatePartitionMountPoint(partition baremetal.LocalDiskPartition, isRoot bool) error {
	mountPoint := partition.MountPoint.ValueString()
	switch {
	case isSwapPartition(partition):
		if mountPoint != swapMountPoint {
			return errors.New("mount_point of swap partition must be '" + swapMountPoint + "'")
		}
	case isRoot:
		if mountPoint != rootMountPoint {
			return errors.New("mount_point of the first non-swap partition must be '" + rootMountPoint + "'")
		}
		if partition.PartitionSize.ValueInt32() < minRootPartitionGb {
			return fmt.Errorf("partition_size of root partition must be at least %dGB", minRootPartitionGb)
		}
	case mountPoint == rootMountPoint:
		return errors.New("root partition ('" + rootMountPoint + "') must be the first non-swap partition and only one is allowed")
	case !mountPointRegex.MatchString(mountPoint):
		return errors.New("mount_point must start with '/' and contain only letters, numbers, hyphens, underscores and '/'")
	}
	return nil
}

func validatePartitionDuplicates(serverName string, diskType string, partitions []baremetal.LocalDiskPartition) []error {
	var errorList []error
	var partitionNames, mountPoints []string
	for _, partition := range partitions {
		if name := partition.PartitionName.ValueString(); diskType == localDiskTypeLvm && name != "" {
			partitionNames = append(partitionNames, name)
		}
		// a second root mount point is reported by validatePartitionMountPoint
		if mountPoint := partition.MountPoint.ValueString(); !isSwapPartition(partition) && mountPoint != rootMountPoint {
			mountPoints = append(mountPoints, mountPoint)
		}
	}

	if hasDuplicate(partitionNames) {
		errorList = append(errorList, errors.New("partition_name of local_disk_partitions cannot be duplicated (server "+serverName+")"))
	}

	if hasDuplicate(mountPoints) {
		errorList = append(errorList, errors.New("mount_point of local_disk_partitions cannot be duplicated (server "+serverName+")"))
	}

	return errorList
}

func isSwapPartition(partition baremetal.LocalDiskPartition) bool {
	return partition.PartitionType.ValueString() == partitionTypeSwap
}

func hasUnknownPartitionValue(partition baremetal.LocalDiskPartition) bool {
	return partition.MountPoint.IsUnknown() || partition.PartitionName.IsUnknown() ||
		partition.PartitionSize.IsUnknown() || partition.PartitionType.IsUnknown()
}

func hasSameKeys[V1, V2 any](m1 map[string]V1, m2 map[string]V2) bool {
	if len(m1) != len(m2) {
		return false
	}
	for k := range m1 {
		if _, ok := m2[k]; !ok {
			return false
		}
	}
	return true
}

func hasSameServerNames(planServerDetails, stateServerDetails map[string]baremetal.ServerDetails) bool {
	return hasSameKeys(planServerDetails, stateServerDetails)
}

// getChangeField returns the fields that cannot be updated but are changed.
func getChangeField(plan, state baremetal.BaremetalResource, planServerDetails, stateServerDetails map[string]baremetal.ServerDetails) []string {
	var changedFields []string

	planValue := reflect.ValueOf(plan)
	stateValue := reflect.ValueOf(state)

	for i := 0; i < planValue.NumField(); i++ {
		fieldName := planValue.Type().Field(i).Name

		// tags and timeouts can be changed, server details are compared below
		if slices.Contains([]string{"ServerDetails", "Tags", "Timeouts", "ModifiedAt", "ModifiedBy"}, fieldName) {
			continue
		}

		if !reflect.DeepEqual(planValue.Field(i).Interface(), stateValue.Field(i).Interface()) {
			changedFields = append(changedFields, fieldName)
		}
	}

	if !hasSameServerNames(planServerDetails, stateServerDetails) {
		changedFields = append(changedFields, "ServerDetails")
		return changedFields
	}

	for serverName, planServerDetail := range planServerDetails {
		planServerDetailValue := reflect.ValueOf(planServerDetail)
		stateServerDetailValue := reflect.ValueOf(stateServerDetails[serverName])

		for i := 0; i < planServerDetailValue.NumField(); i++ {
			fieldName := planServerDetailValue.Type().Field(i).Name
			planField := planServerDetailValue.Field(i).Interface()
			stateField := stateServerDetailValue.Field(i).Interface()

			if fieldName == "State" {
				continue
			}

			// local disk values are not restored on import, so the configured value is accepted
			if stateAttr, ok := stateField.(attr.Value); ok && stateAttr.IsNull() && slices.Contains([]string{"LocalDiskType", "LocalDiskPartitions"}, fieldName) {
				continue
			}

			if !reflect.DeepEqual(planField, stateField) {
				changedFields = append(changedFields, "ServerDetails["+serverName+"]."+fieldName)
			}
		}
	}

	return changedFields
}

func (r *baremetalBaremetalResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	// import ID is a baremetal server ID or comma separated baremetal server IDs
	var baremetalIds []string
	for _, baremetalId := range strings.Split(req.ID, ",") {
		if baremetalId = strings.TrimSpace(baremetalId); baremetalId != "" {
			baremetalIds = append(baremetalIds, baremetalId)
		}
	}

	if len(baremetalIds) == 0 {
		resp.Diagnostics.AddError(
			"Invalid import identifier",
			"The import ID cannot be empty",
		)
		return
	}

	var state baremetal.BaremetalResource
	var diags diag.Diagnostics

	// populate default as new creation, be refreshed later in read phase
	serverDetails := make(map[string]baremetal.ServerDetails)
	for _, baremetalId := range baremetalIds {
		baremetalShowResponse, _, err := r.client.GetBaremetal(ctx, baremetalId)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				"Error Reading Baremetal",
				"Could not read Baremetal ID "+baremetalId+": "+err.Error()+errorReasonSuffix+detail,
			)
			return
		}

		serverDetails[baremetalShowResponse.ServerName] = baremetal.ServerDetails{
			Id: types.StringValue(baremetalId),
			LocalDiskPartitions: types.ListNull(types.ObjectType{
				AttrTypes: baremetal.LocalDiskPartition{}.AttributeTypes(),
			}),
			SubnetIps: types.MapNull(types.ObjectType{
				AttrTypes: baremetal.SubnetIp{}.AttributeTypes(),
			}),
		}
	}

	state.ServerDetails, diags = types.MapValueFrom(
		ctx,
		types.ObjectType{
			AttrTypes: baremetal.ServerDetails{}.AttributeTypes(),
		},
		serverDetails,
	)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	state.Subnets = types.MapNull(types.StringType)

	state.Tags, diags = types.MapValue(types.StringType, make(map[string]attr.Value, 0))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	state.Timeouts = timeouts.Value{
		Object: types.ObjectNull(map[string]attr.Type{
			"create": types.StringType,
			"delete": types.StringType,
		}),
	}

	// CLOSE: Update state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

// baremetalResourceSchemaV0 is the schema of version 0 (SDK v1.2).
// Only attribute types are used to read the prior state, so every attribute is declared as Optional.
func baremetalResourceSchemaV0(ctx context.Context) schema.Schema {
	return schema.Schema{
		Attributes: map[string]schema.Attribute{
			"account_id":           schema.StringAttribute{Optional: true},
			"created_at":           schema.StringAttribute{Optional: true},
			"created_by":           schema.StringAttribute{Optional: true},
			"image_id":             schema.StringAttribute{Optional: true},
			"image_version":        schema.StringAttribute{Optional: true},
			"init_script":          schema.StringAttribute{Optional: true},
			"lock_enabled":         schema.BoolAttribute{Optional: true},
			"modified_at":          schema.StringAttribute{Optional: true},
			"modified_by":          schema.StringAttribute{Optional: true},
			"network_id":           schema.StringAttribute{Optional: true},
			"os_type":              schema.StringAttribute{Optional: true},
			"os_user_id":           schema.StringAttribute{Optional: true},
			"os_user_password":     schema.StringAttribute{Optional: true, WriteOnly: true},
			"placement_group_name": schema.StringAttribute{Optional: true},
			"region_id":            schema.StringAttribute{Optional: true},
			"root_account":         schema.StringAttribute{Optional: true},
			"server_details": schema.ListNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"bare_metal_local_subnet_id":         schema.StringAttribute{Optional: true},
						"bare_metal_local_subnet_ip_address": schema.StringAttribute{Optional: true},
						"bare_metal_server_name":             schema.StringAttribute{Optional: true},
						"ip_address":                         schema.StringAttribute{Optional: true},
						"nat_enabled":                        schema.BoolAttribute{Optional: true},
						"public_ip_address_id":               schema.StringAttribute{Optional: true},
						"server_type_id":                     schema.StringAttribute{Optional: true},
						"zone":                               schema.StringAttribute{Optional: true},
						"id":                                 schema.StringAttribute{Optional: true},
						"state":                              schema.StringAttribute{Optional: true},
					},
				},
				Optional: true,
			},
			"subnet_id":           schema.StringAttribute{Optional: true},
			"time_zone":           schema.StringAttribute{Optional: true},
			"use_placement_group": schema.BoolAttribute{Optional: true},
			"vpc_id":              schema.StringAttribute{Optional: true},
			"tags":                tag.ResourceSchema(),
		},
		Blocks: map[string]schema.Block{
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Delete: true,
			}),
		},
	}
}

func (r *baremetalBaremetalResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	priorSchema := baremetalResourceSchemaV0(ctx)

	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: &priorSchema,
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				var prior baremetal.BaremetalResourceV0
				resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
				if resp.Diagnostics.HasError() {
					return
				}

				upgraded, diags := upgradeBaremetalResourceV0(ctx, prior)
				resp.Diagnostics.Append(diags...)
				if resp.Diagnostics.HasError() {
					return
				}

				resp.Diagnostics.Append(resp.State.Set(ctx, upgraded)...)
			},
		},
	}
}

// upgradeBaremetalResourceV0 converts the v0 state to the current state.
// subnet_id and server ip are moved to the 'srv-v' role and local subnet values are moved to the 'lcsub-v' role.
// values not in v0 are set to defaults and are refreshed by Read.
func upgradeBaremetalResourceV0(ctx context.Context, prior baremetal.BaremetalResourceV0) (baremetal.BaremetalResource, diag.Diagnostics) {
	var diags diag.Diagnostics

	var priorServerDetails []baremetal.ServerDetailsV0
	diags.Append(prior.ServerDetails.ElementsAs(ctx, &priorServerDetails, false)...)
	if diags.HasError() {
		return baremetal.BaremetalResource{}, diags
	}

	srvRole := string(scpbaremetal1d3.SUBNETROLETYPEENUM_SRV_V)
	localSubnetRole := string(scpbaremetal1d3.SUBNETROLETYPEENUM_LCSUB_V)

	subnets := map[string]string{srvRole: prior.SubnetId.ValueString()}
	serverDetails := make(map[string]baremetal.ServerDetails)
	for _, priorServerDetail := range priorServerDetails {
		serverName := priorServerDetail.BareMetalServerName.ValueString()
		if serverName == "" {
			diags.AddError("Error upgrading Baremetal state", "server name of baremetal("+priorServerDetail.Id.ValueString()+") is empty")
			return baremetal.BaremetalResource{}, diags
		}
		if _, ok := serverDetails[serverName]; ok {
			diags.AddError("Error upgrading Baremetal state", "server name "+serverName+" is duplicated")
			return baremetal.BaremetalResource{}, diags
		}

		subnetIps := map[string]baremetal.SubnetIp{
			srvRole: {
				IpAddress:         priorServerDetail.IpAddress,
				NatEnabled:        types.BoolValue(priorServerDetail.NatEnabled.ValueBool()),
				NatIp:             types.StringValue(""),
				PublicIpAddressId: types.StringValue(priorServerDetail.PublicIpAddressId.ValueString()),
			},
		}

		if localSubnetId := priorServerDetail.BareMetalLocalSubnetId.ValueString(); localSubnetId != "" {
			subnets[localSubnetRole] = localSubnetId
			subnetIps[localSubnetRole] = baremetal.SubnetIp{
				IpAddress:         priorServerDetail.BareMetalLocalSubnetIpAddress,
				NatEnabled:        types.BoolValue(false),
				NatIp:             types.StringValue(""),
				PublicIpAddressId: types.StringValue(""),
			}
		}

		subnetIpsValue, d := types.MapValueFrom(ctx, types.ObjectType{
			AttrTypes: baremetal.SubnetIp{}.AttributeTypes(),
		}, subnetIps)
		diags.Append(d...)

		serverDetails[serverName] = baremetal.ServerDetails{
			Id: priorServerDetail.Id,
			LocalDiskPartitions: types.ListNull(types.ObjectType{
				AttrTypes: baremetal.LocalDiskPartition{}.AttributeTypes(),
			}),
			LocalDiskType: types.StringNull(),
			ServerTypeId:  priorServerDetail.ServerTypeId,
			State:         priorServerDetail.State,
			SubnetIps:     subnetIpsValue,
			Zone:          priorServerDetail.Zone,
		}
	}

	serverDetailsValue, d := types.MapValueFrom(ctx, types.ObjectType{
		AttrTypes: baremetal.ServerDetails{}.AttributeTypes(),
	}, serverDetails)
	diags.Append(d...)

	subnetsValue, d := types.MapValueFrom(ctx, types.StringType, subnets)
	diags.Append(d...)

	return baremetal.BaremetalResource{
		AccountId:          prior.AccountId,
		CreatedAt:          prior.CreatedAt,
		CreatedBy:          prior.CreatedBy,
		ImageId:            prior.ImageId,
		ImageVersion:       prior.ImageVersion,
		InitScript:         prior.InitScript,
		LockEnabled:        prior.LockEnabled,
		ModifiedAt:         prior.ModifiedAt,
		ModifiedBy:         prior.ModifiedBy,
		OsType:             prior.OsType,
		OsUserId:           prior.OsUserId,
		OsUserPassword:     types.StringNull(),
		PlacementGroupName: prior.PlacementGroupName,
		RegionId:           prior.RegionId,
		RootAccount:        prior.RootAccount,
		ServerDetails:      serverDetailsValue,
		ServerRole:         types.StringValue(string(scpbaremetal1d3.SERVERROLETYPE_STANDARD)),
		Subnets:            subnetsValue,
		TimeZone:           prior.TimeZone,
		UsePlacementGroup:  prior.UsePlacementGroup,
		VpcId:              prior.VpcId,
		Tags:               prior.Tags,
		Timeouts:           prior.Timeouts,
	}, diags
}

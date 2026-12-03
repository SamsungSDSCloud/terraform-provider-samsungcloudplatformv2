package kms

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &kmsKeyDataSource{}
	_ datasource.DataSourceWithConfigure = &kmsKeyDataSource{}
)

func NewKmsKeyDataSource() datasource.DataSource {
	return &kmsKeyDataSource{}
}

type kmsKeyDataSource struct {
	client  *kms.Client
	clients *client.SCPClient
}

func (d *kmsKeyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_kms_key"
}

func (d *kmsKeyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves a user-managed Key Management Service key by its ID. Service-managed keys cannot currently be read by this data source because showKey returns their current_version as a string, which the pinned SDK cannot decode.",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("id"): schema.StringAttribute{
				Description: "Resource id of KMS key. \n",
				Required:    true,
			},
			common.ToSnakeCase("key"): schema.SingleNestedAttribute{
				Description: "Detailed information about the key.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					common.ToSnakeCase("accountId"): schema.StringAttribute{
						Description: "Account ID. \n" +
							"  - example : 3265ab469f0d406d83073da3e11e7a6c \n",
						Computed: true,
					},
					common.ToSnakeCase("aclCidr"): schema.StringAttribute{
						Description: "Acl cidr. \n",
						Computed:    true,
					},
					common.ToSnakeCase("autoRotate"): schema.StringAttribute{
						Description: "Auto rotate Y or N. \n" +
							"  - example : Y \n",
						Computed: true,
					},
					common.ToSnakeCase("createdAt"): schema.StringAttribute{
						Description: "Created At. \n" +
							"  - example : 2024-05-17T00:23:17Z \n",
						Computed: true,
					},
					common.ToSnakeCase("createdBy"): schema.StringAttribute{
						Description: "Created By. \n" +
							"  - example : 90dddfc2b1e04edba54ba2b41539a9ac \n",
						Computed: true,
					},
					common.ToSnakeCase("currentVersion"): schema.Int32Attribute{
						Description: "Current version of KMS key. \n" +
							"  - example : 7 \n",
						Computed: true,
					},
					common.ToSnakeCase("description"): schema.StringAttribute{
						Description: "Description of Key. \n" +
							"  - example : description1 \n",
						Computed: true,
					},
					common.ToSnakeCase("id"): schema.StringAttribute{
						Description: "ID. \n" +
							"  - example : 0fdd87aab8cb46f59b7c1f81ed03fb3e \n",
						Computed: true,
					},
					common.ToSnakeCase("keyType"): schema.StringAttribute{
						Description: "Key type. \n",
						Computed:    true,
					},
					common.ToSnakeCase("managedType"): schema.StringAttribute{
						Description: "Managed type. \n",
						Computed:    true,
					},
					common.ToSnakeCase("modifiedAt"): schema.StringAttribute{
						Description: "Modified At. \n" +
							"  - example : 2024-05-17T00:23:17Z \n",
						Computed: true,
					},
					common.ToSnakeCase("modifiedBy"): schema.StringAttribute{
						Description: "Modified By. \n" +
							"  - example : 90dddfc2b1e04edba54ba2b41539a9ac \n",
						Computed: true,
					},
					common.ToSnakeCase("name"): schema.StringAttribute{
						Description: "Name of key. \n" +
							"  - example : testkey \n",
						Computed: true,
					},
					common.ToSnakeCase("nextRotateAt"): schema.StringAttribute{
						Description: "Next rotate at. \n",
						Computed:    true,
					},
					common.ToSnakeCase("offering"): schema.StringAttribute{
						Description: "Name of offering. \n" +
							"  - example : dev2 \n",
						Computed: true,
					},
					common.ToSnakeCase("privateAclEnabled"): schema.BoolAttribute{
						Description: "Whether to enable Private ACL. \n" +
							"  - example : true \n",
						Computed: true,
					},
					common.ToSnakeCase("privateAclResourceIds"): schema.SetAttribute{
						Description: "Resource IDs allowed by the private ACL. \n",
						ElementType: types.StringType,
						Computed:    true,
					},
					common.ToSnakeCase("publicAclEnabled"): schema.BoolAttribute{
						Description: "Whether to enable Public ACL. \n" +
							"  - example : true \n",
						Computed: true,
					},
					common.ToSnakeCase("purpose"): schema.StringAttribute{
						Description: "Purpose of key. \n" +
							"  - example : rsa-2048 \n",
						Computed: true,
					},
					common.ToSnakeCase("region"): schema.StringAttribute{
						Description: "Name of region. \n" +
							"  - example : kr-west1 \n",
						Computed: true,
					},
					common.ToSnakeCase("rotateCycle"): schema.Int32Attribute{
						Description: "Rotation cycle. \n" +
							"  - example : 7 \n",
						Computed: true,
					},
					common.ToSnakeCase("state"): schema.StringAttribute{
						Description: "State. \n",
						Computed:    true,
					},
					common.ToSnakeCase("useCount"): schema.Int32Attribute{
						Description: "Use count of KMS key. \n" +
							"  - example : 1004 \n",
						Computed: true,
					},
				},
			},
		},
	}
}

func (d *kmsKeyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.Kms
	d.clients = inst.Client
}

func (d *kmsKeyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state kms.KeyDataSource
	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := d.client.GetKey(ctx, state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read KMS Key",
			err.Error(),
		)
		return
	}

	object := data.Key
	detail := kms.KeyDetail{}
	detail.AccountId = types.StringValue(object.AccountId)
	detail.AclCidr = types.StringPointerValue(object.AclCidr.Get())
	detail.AutoRotate = types.StringValue(object.AutoRotate)
	detail.CreatedAt = types.StringValue(object.CreatedAt.Format(time.RFC3339))
	detail.CreatedBy = types.StringValue(object.CreatedBy)
	detail.CurrentVersion = types.Int32Value(object.CurrentVersion)
	detail.Description = types.StringValue(object.Description)
	detail.Id = types.StringValue(object.Id)
	detail.KeyType = types.StringPointerValue(object.KeyType.Get())
	detail.ManagedType = types.StringPointerValue(object.ManagedType.Get())
	detail.ModifiedAt = types.StringValue(object.ModifiedAt.Format(time.RFC3339))
	detail.ModifiedBy = types.StringValue(object.ModifiedBy)
	detail.Name = types.StringValue(object.Name)
	if object.NextRotateAt.Get() != nil {
		detail.NextRotateAt = types.StringValue(object.NextRotateAt.Get().Format(time.RFC3339))
	} else {
		detail.NextRotateAt = types.StringNull()
	}
	detail.Offering = types.StringValue(object.Offering)
	detail.PrivateAclEnabled = types.BoolPointerValue(object.PrivateAclEnabled)
	detail.PrivateAclResourceIds = kms.FlattenPrivateAclResourceIds(ctx, object.PrivateAclResources, &resp.Diagnostics)
	detail.PublicAclEnabled = types.BoolPointerValue(object.PublicAclEnabled)
	detail.Purpose = types.StringValue(object.Purpose)
	detail.Region = types.StringValue(object.Region)
	detail.RotateCycle = types.Int32Value(object.RotateCycle)
	detail.State = types.StringPointerValue(object.State.Get())
	detail.UseCount = types.Int32Value(object.UseCount)
	if resp.Diagnostics.HasError() {
		return
	}

	objectValue, diags := types.ObjectValueFrom(ctx, detail.AttributeTypes(), detail)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Key = objectValue

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

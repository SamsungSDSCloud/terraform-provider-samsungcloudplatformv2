package kms

import (
	"context"
	"fmt"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &kmsKeysDataSource{}
	_ datasource.DataSourceWithConfigure = &kmsKeysDataSource{}
)

func NewKmsKeysDataSource() datasource.DataSource {
	return &kmsKeysDataSource{}
}

type kmsKeysDataSource struct {
	client  *kms.Client
	clients *client.SCPClient
}

func (d *kmsKeysDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_kms_keys"
}

func (d *kmsKeysDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Provides a list of Key Management Service keys. When page is not set, every page is read (size is then the page size of each request); with page, only that page is returned. name matches every key whose name contains the value, not only an equal name. Only user-managed keys are listed; keys that SCP services create (managed_type scp) are not. Keys scheduled for deletion (state To_Be_Terminated) are listed until they are deleted.",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("size"): schema.Int32Attribute{
				Description: "size. \n" +
					"  - example : 20 \n" +
					"  - minimum : 0 \n",
				Optional: true,
				Validators: []validator.Int32{
					int32validator.AtLeast(0),
				},
			},
			common.ToSnakeCase("page"): schema.Int32Attribute{
				Description: "page. \n" +
					"  - example : 0 \n" +
					"  - minimum : 0 \n",
				Optional: true,
				Validators: []validator.Int32{
					int32validator.AtLeast(0),
				},
			},
			common.ToSnakeCase("sort"): schema.StringAttribute{
				Description: "sort. \n" +
					"  - example : created_at:desc \n",
				Optional: true,
			},
			common.ToSnakeCase("name"): schema.StringAttribute{
				Description: "Name of key. \n" +
					"  - example : testkey \n",
				Optional: true,
			},
			common.ToSnakeCase("keys"): schema.ListNestedAttribute{
				Description: "List of keys.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						common.ToSnakeCase("accountId"): schema.StringAttribute{
							Description: "Account ID. \n" +
								"  - example : 3265ab469f0d406d83073da3e11e7a6c \n",
							Computed: true,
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
		},
	}
}

func (d *kmsKeysDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *kmsKeysDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state kms.KeysDataSource
	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Without page in the configuration, read every page; with it, only that page.
	request := state
	readAll := request.Page.IsNull()
	if readAll {
		request.Page = types.Int32Value(0)
		if request.Size.IsNull() || request.Size.IsUnknown() {
			request.Size = types.Int32Value(100)
		}
	}
	state.Keys = make([]kms.KeysItem, 0)
	for {
		data, err := d.client.ListKeys(ctx, request)
		if err != nil {
			resp.Diagnostics.AddError(
				"Unable to Read KMS Keys",
				err.Error(),
			)
			return
		}
		for _, object := range data.Keys {
			item := kms.KeysItem{}
			item.AccountId = types.StringValue(object.AccountId)
			item.AutoRotate = types.StringValue(object.AutoRotate)
			item.CreatedAt = types.StringValue(object.CreatedAt.Format(time.RFC3339))
			item.CreatedBy = types.StringValue(object.CreatedBy)
			item.CurrentVersion = types.Int32Value(object.CurrentVersion)
			item.Description = types.StringValue(object.Description)
			item.Id = types.StringValue(object.Id)
			item.KeyType = types.StringPointerValue(object.KeyType.Get())
			item.ManagedType = types.StringPointerValue(object.ManagedType.Get())
			item.ModifiedAt = types.StringValue(object.ModifiedAt.Format(time.RFC3339))
			item.ModifiedBy = types.StringValue(object.ModifiedBy)
			item.Name = types.StringValue(object.Name)
			if object.NextRotateAt.Get() != nil {
				item.NextRotateAt = types.StringValue(object.NextRotateAt.Get().Format(time.RFC3339))
			} else {
				item.NextRotateAt = types.StringNull()
			}
			item.Purpose = types.StringValue(object.Purpose)
			item.Region = types.StringValue(object.Region)
			item.RotateCycle = types.Int32Value(object.RotateCycle)
			item.State = types.StringPointerValue(object.State.Get())
			item.UseCount = types.Int32Value(object.UseCount)
			state.Keys = append(state.Keys, item)
		}
		if !readAll || len(data.Keys) == 0 || int64(len(state.Keys)) >= int64(data.Count) ||
			int64(len(data.Keys)) < int64(request.Size.ValueInt32()) {
			break
		}
		request.Page = types.Int32Value(request.Page.ValueInt32() + 1)
	}

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

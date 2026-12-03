package openapi

import (
	"context"
	"fmt"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &kmsCiphertextDataSource{}
	_ datasource.DataSourceWithConfigure = &kmsCiphertextDataSource{}
)

func NewKmsCiphertextDataSource() datasource.DataSource {
	return &kmsCiphertextDataSource{}
}

type kmsCiphertextDataSource struct {
	client *kms.Client
}

func (d *kmsCiphertextDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_kms_ciphertext"
}

func (d *kmsCiphertextDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Encrypts plaintext with a Key Management Service key every time Terraform reads the data source. " +
			"KMS can return a different ciphertext on every call (it does for aes256-gcm96 keys), so values derived from it may change on every plan; " +
			"persist the result in the consuming application if it must remain stable. " +
			"The plaintext and the ciphertext are stored in the state; protect the state accordingly.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "SHA-256 of the ciphertext. \n",
				Computed:    true,
			},
			"key_id": schema.StringAttribute{
				Description: "ID of the KMS key that encrypts the plaintext, an aes256-gcm96, rsa-2048 or aria key. The key must be Active: the data source encrypts on every plan, so stopping the key makes those plans fail. Key ACLs apply: through the public endpoint of the PP and PS offerings the host running Terraform must be allowed by the key's public_acl_enabled and acl_cidr, through the private endpoint by its private ACL. \n" +
					"  - example : 0fdd87aab8cb46f59b7c1f81ed03fb3e \n",
				Required:   true,
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"plaintext": schema.StringAttribute{
				Description: "Data to encrypt. The provider sends it to KMS base64-encoded. \n" +
					"  - example : my-database-password \n",
				Required:  true,
				Sensitive: true,
			},
			"ciphertext": schema.StringAttribute{
				Description: "Ciphertext returned by KMS. \n",
				Computed:    true,
			},
			"key_version": schema.Int32Attribute{
				Description: "Version of the KMS key that encrypted the plaintext. \n",
				Computed:    true,
			},
		},
	}
}

func (d *kmsCiphertextDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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
}

func (d *kmsCiphertextDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state ciphertextModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := checkCipherKey(ctx, d.client, state.KeyId.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error Encrypting with KMS Key", err.Error())
		return
	}
	data, err := d.client.Encrypt(ctx, state.KeyId.ValueString(), state.Plaintext.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Encrypting with KMS Key",
			"KMS encryption failed. Check the key state, purpose, access permissions, and service availability. Server error details are omitted because they may contain plaintext.",
		)
		return
	}

	state.Id = types.StringValue(ciphertextId(data.Ciphertext))
	state.Ciphertext = types.StringValue(data.Ciphertext)
	state.KeyVersion = types.Int32Value(data.KeyVersion)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

package openapi

import (
	"context"
	"fmt"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &kmsSecretsDataSource{}
	_ datasource.DataSourceWithConfigure = &kmsSecretsDataSource{}
)

func NewKmsSecretsDataSource() datasource.DataSource {
	return &kmsSecretsDataSource{}
}

type kmsSecretsDataSource struct {
	client *kms.Client
}

type secretsModel struct {
	Id        types.String  `tfsdk:"id"`
	Secret    []secretModel `tfsdk:"secret"`
	Plaintext types.Map     `tfsdk:"plaintext"`
}

type secretModel struct {
	Name       types.String `tfsdk:"name"`
	KeyId      types.String `tfsdk:"key_id"`
	Ciphertext types.String `tfsdk:"ciphertext"`
}

func (d *kmsSecretsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_kms_secrets"
}

func (d *kmsSecretsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Decrypts ciphertexts produced by Key Management Service and exposes the plaintexts by name. " +
			"Unlike aws_kms_secrets, every secret names its key_id because the SCP KMS decrypt API needs the key. " +
			"The plaintexts are stored in the state; protect the state accordingly.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Region of the provider. \n",
				Computed:    true,
			},
			"plaintext": schema.MapAttribute{
				Description: "Decrypted plaintexts keyed by secret name. \n",
				ElementType: types.StringType,
				Computed:    true,
				Sensitive:   true,
			},
		},
		Blocks: map[string]schema.Block{
			"secret": schema.SetNestedBlock{
				Description: "A ciphertext to decrypt. At least one secret block is required; repeat the block for each secret.",
				Validators:  []validator.Set{setvalidator.IsRequired(), setvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "Name of the secret in the plaintext map. \n" +
								"  - example : db_password \n",
							Required:   true,
							Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
						},
						"key_id": schema.StringAttribute{
							Description: "ID of the KMS key that encrypted the ciphertext, an aes256-gcm96, rsa-2048 or aria key. The key must be Active: the data source decrypts on every plan, so stopping the key makes those plans fail. Key ACLs apply: through the public endpoint of the PP and PS offerings the host running Terraform must be allowed by the key's public_acl_enabled and acl_cidr, through the private endpoint by its private ACL. \n" +
								"  - example : 0fdd87aab8cb46f59b7c1f81ed03fb3e \n",
							Required:   true,
							Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
						},
						"ciphertext": schema.StringAttribute{
							Description: "Ciphertext returned by KMS encryption. \n" +
								"  - example : vault:v1:YiUpW1bpF2fMY0VR33aQpik781Ul2gFPsfdwsypwouccHtPSfRaE40wTHHl4a5AK \n",
							Required:   true,
							Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
						},
					},
				},
			},
		},
	}
}

func (d *kmsSecretsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *kmsSecretsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state secretsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plaintexts := make(map[string]string, len(state.Secret))
	for _, secret := range state.Secret {
		name := secret.Name.ValueString()
		if _, ok := plaintexts[name]; ok {
			resp.Diagnostics.AddError("Duplicate Secret Name", "More than one secret block is named "+name+".")
			return
		}
		if err := checkCipherKey(ctx, d.client, secret.KeyId.ValueString()); err != nil {
			resp.Diagnostics.AddError("Error Decrypting with KMS Key", err.Error())
			return
		}
		plaintext, err := d.client.Decrypt(ctx, secret.KeyId.ValueString(), secret.Ciphertext.ValueString())
		if err != nil {
			resp.Diagnostics.AddError(
				"Error Decrypting with KMS Key",
				"KMS decryption failed. Check the key state, purpose, access permissions, ciphertext, and service availability. Server error details are omitted because they may contain plaintext.",
			)
			return
		}
		plaintexts[name] = plaintext
	}

	value, diags := types.MapValueFrom(ctx, types.StringType, plaintexts)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Id = types.StringValue(d.client.Config.DefaultRegion)
	state.Plaintext = value
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

package kms

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	kms1d5 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/kms/1.5"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ resource.Resource                = &kmsKey{}
	_ resource.ResourceWithConfigure   = &kmsKey{}
	_ resource.ResourceWithModifyPlan  = &kmsKey{}
	_ resource.ResourceWithImportState = &kmsKey{}
)

func NewKmsKeyResource() resource.Resource {
	return &kmsKey{}
}

type kmsKey struct {
	client  *kms.Client
	clients *client.SCPClient
}

func (r *kmsKey) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_kms_key"
}

func (r *kmsKey) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	tags := tag.StrictResourceSchema()
	tags.Description = "Up to 50 tags. Keys must contain 1-128 characters and cannot consist only of spaces; values allow up to 256 characters. Use ASCII letters, digits, Korean, spaces, and + - = . _ : / @."
	resp.Schema = schema.Schema{
		Description: "Creates and manages a user-managed KMS key. Supports tags, automatic rotation, ACL settings, and key state management. Deleting or replacing the resource permanently deletes the key and makes its ciphertexts undecryptable.",
		Attributes: map[string]schema.Attribute{
			"tags": tags,
			common.ToSnakeCase("id"): schema.StringAttribute{
				Description: "ID. \n" +
					"  - example : 0fdd87aab8cb46f59b7c1f81ed03fb3e \n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("autoRotate"): schema.StringAttribute{
				Description: "Whether to rotate the key automatically. For supported purposes, 'Y' requires rotate_cycle from 1 to 730 days and 'N' requires 0. ARIA and HMAC creation forces 'N' and rotate_cycle=0. \n" +
					"  - example : Y \n" +
					"  - pattern : '^[YN]$' \n",
				Required: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile("^[YN]$"), "must match pattern ^[YN]$"),
				},
			},
			common.ToSnakeCase("description"): schema.StringAttribute{
				Description: "Description of the key. Up to 100 characters. \n" +
					"  - example : description1 \n" +
					"  - maxLength : 100 \n",
				Required: true,
				Validators: []validator.String{
					stringvalidator.UTF8LengthAtMost(100),
				},
			},
			common.ToSnakeCase("name"): schema.StringAttribute{
				Description: "Key name. Use 3-63 lowercase alphanumeric characters. Names are unique in the account among keys that are not deleted, keys scheduled for deletion (To_Be_Terminated) included, so a replacement with create_before_destroy that keeps the name fails. Before it creates a key the provider looks for a user-managed key with the name and stops on a match; that check needs kms:ListKms and is skipped without it, and then the server rejects the name only after it has tagged the key it does not create. \n" +
					"  - example : testkey \n" +
					"  - maxLength : 63 \n" +
					"  - minLength : 3 \n" +
					"  - pattern : '^[a-z0-9]*$' \n",
				Required: true,
				Validators: []validator.String{
					stringvalidator.UTF8LengthBetween(3, 63),
					stringvalidator.RegexMatches(regexp.MustCompile("^[a-z0-9]*$"), "must match pattern ^[a-z0-9]*$"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			common.ToSnakeCase("purpose"): schema.StringAttribute{
				Description: "Key purpose. aes256-gcm96 encrypts and decrypts, rsa-2048 also signs and verifies, ecdsa-p256 only signs and verifies, aria encrypts and decrypts (not available in the PP and PS offerings), and hmac computes and verifies HMACs. Only aes256-gcm96, rsa-2048 and aria keys work with kms_ciphertext and kms_secrets. \n" +
					"  - example : rsa-2048 \n" +
					"  - enum : aes256-gcm96|rsa-2048|ecdsa-p256|aria|hmac \n",
				Required: true,
				Validators: []validator.String{
					stringvalidator.OneOf("aes256-gcm96", "rsa-2048", "ecdsa-p256", "aria", "hmac"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			common.ToSnakeCase("rotateCycle"): schema.Int32Attribute{
				Description: "Rotation cycle in days. Use 1-730 when auto_rotate is Y and 0 when it is N. aria and hmac keys do not rotate and need auto_rotate N and rotate_cycle 0. Rotation settings can be changed later only on advanced keys. \n" +
					"  - example : 7 \n" +
					"  - maximum : 730 \n" +
					"  - minimum : 0 \n",
				Required: true,
				Validators: []validator.Int32{
					int32validator.Between(0, 730),
				},
			},
			common.ToSnakeCase("aclCidr"): schema.StringAttribute{
				Description: "Public ACL CIDRs as KMS stores them, network addresses with a /24 or longer prefix joined by \", \" (for example 192.168.1.0/24, 10.0.0.0/28). Up to 10 entries are allowed. Set it together with public_acl_enabled = true; leave it empty when public_acl_enabled is false. Not available in the PG and PK offerings. \n",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("keyType"): schema.StringAttribute{
				Description: "basic or advanced. \n" +
					"  - example : advanced \n" +
					"  - enum : basic|advanced \n",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("advanced"),
				Validators: []validator.String{
					stringvalidator.OneOf("basic", "advanced"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			common.ToSnakeCase("privateAclEnabled"): schema.BoolAttribute{
				Description: "Whether the private endpoint accepts encrypt, decrypt, rewrap and datakey requests for this key, and then only from the IPs of private_acl_resource_ids. When false, those requests are refused when the endpoint marks them as private. Sign, verify, HMAC and public key export are not ACL-checked. \n" +
					"  - example : true \n",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("privateAclResourceIds"): schema.SetAttribute{
				Description: "Resource IDs allowed by the private ACL, Virtual Servers of the account. At least one is required when private_acl_enabled is true. KMS stores the server name and NAT IP when the ACL is set and does not follow later changes; after a server is deleted or gets a new NAT IP, change this list to set the ACL again. Servers that no longer exist are left out when the key is read and are removed on the next private ACL change; remove them from this list as well. \n",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     setdefault.StaticValue(types.SetValueMust(types.StringType, nil)),
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("publicAclEnabled"): schema.BoolAttribute{
				Description: "Whether the public endpoint accepts encrypt, decrypt, rewrap and datakey requests for this key, and then only from acl_cidr. When false, those requests are refused when the endpoint marks them as public. Sign, verify, HMAC and public key export are not ACL-checked. Must be true when acl_cidr is set and false when it is empty. The public ACL exists only in the PP and PS offerings; PG and PK reject public_acl_enabled = true and acl_cidr, and do not ACL-check public requests at all. \n" +
					"  - example : true \n",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("state"): schema.StringAttribute{
				Description: "Requested key state. Valid configurable values are Active and Stop. A stopped key accepts description changes as it is; for rotation and ACL changes the provider activates it and stops it again. When state is not configured, the key keeps its current state. A key deleted outside Terraform (for example in the console) stays To_Be_Terminated for 72 hours before KMS deletes it; while it is in the configuration, the next apply cancels the deletion and makes it Active, or Stop when state = Stop. \n" +
					"  - example : Active \n" +
					"  - pattern : '^(Active|Stop)$' \n",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile("^(Active|Stop)$"), "must match pattern ^(Active|Stop)$"),
				},
			},
			common.ToSnakeCase("accountId"): schema.StringAttribute{
				Description: "Account ID. \n" +
					"  - example : 3265ab469f0d406d83073da3e11e7a6c \n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("createdAt"): schema.StringAttribute{
				Description: "Created At. \n" +
					"  - example : 2024-05-17T00:23:17Z \n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("createdBy"): schema.StringAttribute{
				Description: "Created By. \n" +
					"  - example : 90dddfc2b1e04edba54ba2b41539a9ac \n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("currentVersion"): schema.Int32Attribute{
				Description: "Current version of KMS key. \n" +
					"  - example : 7 \n",
				Computed: true,
				PlanModifiers: []planmodifier.Int32{
					int32planmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("managedType"): schema.StringAttribute{
				Description: "Managed type. \n",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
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
			common.ToSnakeCase("nextRotateAt"): schema.StringAttribute{
				Description: "Next rotate at. \n",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("offering"): schema.StringAttribute{
				Description: "Name of offering. \n" +
					"  - example : dev2 \n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("region"): schema.StringAttribute{
				Description: "Name of region. \n" +
					"  - example : kr-west1 \n",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("useCount"): schema.Int32Attribute{
				Description: "Use count of KMS key. \n" +
					"  - example : 1004 \n",
				Computed: true,
				PlanModifiers: []planmodifier.Int32{
					int32planmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *kmsKey) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

	r.client = inst.Client.Kms
	r.clients = inst.Client
}

func (r *kmsKey) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan kms.KeyResource
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	r.beforeCreate(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := r.client.CreateKey(ctx, plan)
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error creating KMS Key",
			"Could not create KMS Key, unexpected error: "+err.Error()+keyErrorReason+detail,
		)
		return
	}

	plan.Id = types.StringValue(data.Key.Id)
	// The KMS Key exists remotely from here on. If a later step fails,
	// keep it in the state so Terraform still tracks it instead of orphaning it.
	defer func() {
		if resp.Diagnostics.HasError() {
			r.keepCreated(ctx, &resp.State, plan, &resp.Diagnostics)
		}
	}()

	err = waitForKeyStatus(ctx, r.client, plan.Id.ValueString(), []string{"Creating"}, []string{"Active"})
	if err != nil {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error creating KMS Key",
			"Could not create KMS Key, unexpected error: "+err.Error()+keyErrorReason+detail,
		)
		return
	}

	r.afterCreate(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	readReq := resource.ReadRequest{State: resp.State}
	readResp := &resource.ReadResponse{State: resp.State}
	r.Read(ctx, readReq, readResp)
	resp.Diagnostics.Append(readResp.Diagnostics...)
	resp.State = readResp.State
}

// keepCreated stores a created KMS Key whose later create steps failed.
// The identifier stays in the state and unknown values become null, because
// Terraform rejects unknown values after apply. Terraform marks it tainted.
func (r *kmsKey) keepCreated(ctx context.Context, state *tfsdk.State, plan kms.KeyResource, diagnostics *diag.Diagnostics) {
	if state.Raw.IsNull() {
		diagnostics.Append(state.Set(ctx, plan)...)
	}
	raw, err := tftypes.Transform(state.Raw, func(_ *tftypes.AttributePath, value tftypes.Value) (tftypes.Value, error) {
		if !value.IsKnown() {
			return tftypes.NewValue(value.Type(), nil), nil
		}
		return value, nil
	})
	if err != nil {
		diagnostics.AddError("Error saving created KMS Key", err.Error())
		return
	}
	state.Raw = raw
}

func (r *kmsKey) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state kms.KeyResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := r.client.GetKey(ctx, state.Id.ValueString())
	if err != nil {
		if kms.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		if r.readError(ctx, state.Id.ValueString(), err, &resp.Diagnostics) {
			return
		}
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Reading KMS Key",
			"Could not read KMS Key, unexpected error: "+err.Error()+keyErrorReason+detail,
		)
		return
	}
	object := data.Key

	state.Id = types.StringValue(object.Id)
	state.AutoRotate = types.StringValue(object.AutoRotate)
	state.Description = types.StringValue(object.Description)
	state.Name = types.StringValue(object.Name)
	state.Purpose = types.StringValue(object.Purpose)
	state.RotateCycle = types.Int32Value(object.RotateCycle)
	if object.AclCidr.Get() != nil {
		state.AclCidr = types.StringValue(*object.AclCidr.Get())
	} else {
		state.AclCidr = types.StringValue("")
	}
	if object.KeyType.Get() != nil {
		state.KeyType = types.StringValue(*object.KeyType.Get())
	} else {
		state.KeyType = types.StringValue("advanced")
	}
	if object.PrivateAclEnabled != nil {
		state.PrivateAclEnabled = types.BoolValue(*object.PrivateAclEnabled)
	} else {
		state.PrivateAclEnabled = types.BoolValue(false)
	}
	state.PrivateAclResourceIds = kms.FlattenPrivateAclResourceIds(ctx, object.PrivateAclResources, &resp.Diagnostics)
	if object.PublicAclEnabled != nil {
		state.PublicAclEnabled = types.BoolValue(*object.PublicAclEnabled)
	} else {
		state.PublicAclEnabled = types.BoolValue(false)
	}
	state.State = types.StringPointerValue(object.State.Get())
	state.AccountId = types.StringValue(object.AccountId)
	state.CreatedAt = types.StringValue(object.CreatedAt.Format(time.RFC3339))
	state.CreatedBy = types.StringValue(object.CreatedBy)
	state.CurrentVersion = types.Int32Value(object.CurrentVersion)
	state.ManagedType = types.StringPointerValue(object.ManagedType.Get())
	state.ModifiedAt = types.StringValue(object.ModifiedAt.Format(time.RFC3339))
	state.ModifiedBy = types.StringValue(object.ModifiedBy)
	if object.NextRotateAt.Get() != nil {
		state.NextRotateAt = types.StringValue(object.NextRotateAt.Get().Format(time.RFC3339))
	} else {
		state.NextRotateAt = types.StringNull()
	}
	state.Offering = types.StringValue(object.Offering)
	state.Region = types.StringValue(object.Region)
	state.UseCount = types.Int32Value(object.UseCount)

	// Always look the tags up: after import, or when tags were set outside Terraform, the state has none.
	// NullTagCheck keeps unset tags null while the resource has no tags.
	tagsMap, err := tag.GetTags(r.clients, "kms", "kms", state.Id.ValueString(), false)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading KMS Key Tags",
			err.Error(),
		)
		return
	}
	state.Tags = common.NullTagCheck(tagsMap, state.Tags)

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func (r *kmsKey) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state, plan kms.KeyResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	diags = req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	defer func() {
		if resp.Diagnostics.HasError() {
			r.updateFailed(ctx, &plan, &state, &resp.Diagnostics)
		}
	}()

	r.beforeUpdate(ctx, &plan, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	if !plan.Description.Equal(state.Description) {
		_, err := r.client.UpdateDescription(ctx, plan.Id.ValueString(), plan.Description.ValueString())
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				keyUpdateErrorTitle,
				keyUpdateErrorPrefix+err.Error()+keyErrorReason+detail,
			)
			return
		}
	}

	if !plan.AutoRotate.Equal(state.AutoRotate) || !plan.RotateCycle.Equal(state.RotateCycle) {
		_, err := r.client.UpdateRotateInfo(ctx, plan.Id.ValueString(), plan.AutoRotate.ValueString(), plan.RotateCycle.ValueInt32())
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				keyUpdateErrorTitle,
				keyUpdateErrorPrefix+err.Error()+keyErrorReason+detail,
			)
			return
		}
	}

	if !plan.AclCidr.Equal(state.AclCidr) || !plan.PublicAclEnabled.Equal(state.PublicAclEnabled) {
		_, err := r.client.UpdateAclCidr(ctx, plan.Id.ValueString(), plan.AclCidr.ValueString(), plan.PublicAclEnabled.ValueBool())
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				keyUpdateErrorTitle,
				keyUpdateErrorPrefix+err.Error()+keyErrorReason+detail,
			)
			return
		}
	}

	var removedPrivateAclIds []string
	if !plan.PrivateAclEnabled.Equal(state.PrivateAclEnabled) || !plan.PrivateAclResourceIds.Equal(state.PrivateAclResourceIds) {
		response, err := r.client.UpdatePrivateAcl(ctx, plan.Id.ValueString(), plan.PrivateAclEnabled.ValueBool(), plan.PrivateAclResourceIds)
		if err != nil {
			detail := client.GetDetailFromError(err)
			resp.Diagnostics.AddError(
				keyUpdateErrorTitle,
				keyUpdateErrorPrefix+err.Error()+keyErrorReason+detail,
			)
			return
		}
		removedPrivateAclIds = removedPrivateAclResourceIds(ctx, plan.PrivateAclResourceIds, response, &resp.Diagnostics)
	}

	if !plan.Tags.Equal(state.Tags) {
		tagsMap, err := tag.UpdateTags(r.clients, "kms", "kms", plan.Id.ValueString(), plan.Tags.Elements(), false)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error updating tags",
				err.Error(),
			)
			return
		}
		// Removing tags from the configuration plans null; keep it null rather than the empty map
		// UpdateTags returns, or the apply result differs from the plan.
		plan.Tags = common.NullTagCheck(tagsMap, plan.Tags)
	}

	r.afterUpdate(ctx, &plan, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	readReq := resource.ReadRequest{State: resp.State}
	readResp := &resource.ReadResponse{State: resp.State}
	r.Read(ctx, readReq, readResp)
	resp.Diagnostics.Append(readResp.Diagnostics...)
	resp.State = readResp.State
	// The server drops servers that no longer exist from the private ACL. The state now holds the
	// server result; report it so the configuration does not keep planning the deleted IDs.
	if len(removedPrivateAclIds) > 0 {
		resp.Diagnostics.AddAttributeError(path.Root("private_acl_resource_ids"), "Private ACL resources removed",
			fmt.Sprintf("The private ACL was saved without these servers because they no longer exist: %v. Remove them from private_acl_resource_ids.", removedPrivateAclIds))
	}
}

// removedPrivateAclResourceIds returns the planned IDs missing from the private ACL the server saved.
func removedPrivateAclResourceIds(ctx context.Context, planned types.Set, response *kms1d5.KeyShowResponseV1Dot4, diagnostics *diag.Diagnostics) []string {
	if response == nil {
		return nil
	}
	saved := map[string]bool{}
	for _, id := range setStrings(kms.FlattenPrivateAclResourceIds(ctx, response.Key.PrivateAclResources, diagnostics)) {
		saved[id] = true
	}
	var removed []string
	for _, id := range setStrings(planned) {
		if !saved[id] {
			removed = append(removed, id)
		}
	}
	sort.Strings(removed)
	return removed
}

// setStrings returns the string values of a set of strings, skipping null, unknown and non-string elements.
func setStrings(value types.Set) []string {
	var values []string
	for _, element := range value.Elements() {
		if id, ok := element.(types.String); ok && !id.IsNull() && !id.IsUnknown() {
			values = append(values, id.ValueString())
		}
	}
	return values
}

func (r *kmsKey) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state kms.KeyResource
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteKey(ctx, state.Id.ValueString())
	if err != nil && !kms.IsNotFound(err) {
		detail := client.GetDetailFromError(err)
		resp.Diagnostics.AddError(
			"Error Deleting KMS Key",
			"Could not delete KMS Key, unexpected error: "+err.Error()+keyErrorReason+detail,
		)
		return
	}
}

func (r *kmsKey) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *kmsKey) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan kms.KeyResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !req.State.Raw.IsNull() && !modifyExistingKeyPlan(ctx, req, resp, &plan) {
		return
	}

	validateRotationPlan(&plan, &resp.Diagnostics)
	validatePrivateAclPlan(&plan, &resp.Diagnostics)
	validatePublicAclPlan(&plan, &resp.Diagnostics)

	if known(plan.AclCidr) {
		validateAclCidr(plan.AclCidr.ValueString(), &resp.Diagnostics)
	}

	// Rotation and key usage change these on the server at any time, so an update
	// must not freeze them with the UseStateForUnknown generated for computed values.
	if !req.State.Raw.IsNull() && !req.Plan.Raw.Equal(req.State.Raw) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("current_version"), types.Int32Unknown())...)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("next_rotate_at"), types.StringUnknown())...)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("use_count"), types.Int32Unknown())...)
	}
}

func waitForKeyStatus(ctx context.Context, kmsClient *kms.Client, keyId string, pendingStates []string, targetStates []string) error {
	return client.WaitForStatus(ctx, nil, pendingStates, targetStates, func() (interface{}, string, error) {
		info, err := kmsClient.GetKey(ctx, keyId)
		if err != nil {
			return nil, "", err
		}
		state := info.Key.GetState()
		if state == "Error" {
			return info, state, fmt.Errorf("KMS Key %s entered %s state", keyId, state)
		}
		return info, state, nil
	}, -1, -1, -1, -1)
}

// beforeCreate rejects a name in use. Names are unique among the keys of the account that are not
// Deleted, To_Be_Terminated included, and the server checks it only after it has created the tags,
// which then stay on a key that never exists (scp-security transit_console_controller create_key).
// It runs at apply, not plan: a replacement plans its create without the old key, which still
// holds the name at plan time and is deleted before the create.
func (r *kmsKey) beforeCreate(ctx context.Context, plan *kms.KeyResource, diagnostics *diag.Diagnostics) {
	// Listing needs kms:ListKms, which createKey does not; on a normal listing error the
	// server's own duplicate check decides. An unexpected SDK panic must stop creation.
	existing, err := r.findKeyByName(ctx, plan.Name.ValueString())
	if errors.Is(err, errUnexpectedKeyLookupPanic) {
		diagnostics.AddError("Unexpected KMS key lookup failure", err.Error())
		return
	}
	if err == nil && existing != nil {
		diagnostics.AddAttributeError(path.Root("name"), "KMS key name in use",
			fmt.Sprintf("Key %s (state %s) already has the name %q. Names are unique in the account, also while a key is To_Be_Terminated, until it is deleted.",
				existing.Id, existing.GetState(), plan.Name.ValueString()))
	}
}

// afterCreate sets the tags again when the server did not store them, and stops a newly created
// key when the configuration asks for it. The server creates the key even when Resource Manager
// fails to tag it (scp-security transit_console_controller create_key only notifies the error).
func (r *kmsKey) afterCreate(ctx context.Context, plan *kms.KeyResource, diagnostics *diag.Diagnostics) {
	if known(plan.Tags) && len(plan.Tags.Elements()) > 0 {
		stored, err := getKeyTags(r.clients, plan.Id.ValueString())
		if err != nil {
			diagnostics.AddError("Error reading KMS Key tags", err.Error())
			return
		}
		if !stored.Equal(plan.Tags) {
			if err := setKeyTags(r.clients, plan.Id.ValueString(), plan.Tags); err != nil {
				diagnostics.AddError("Error tagging KMS Key",
					"The key was created but Resource Manager did not store its tags, and setting them again failed: "+err.Error())
				return
			}
			diagnostics.AddWarning("KMS Key tags set again", "Resource Manager did not store the tags when the key was created; the provider set them again.")
		}
	}
	if known(plan.State) && plan.State.ValueString() == keyStateStop {
		r.changeKeyState(ctx, plan.Id.ValueString(), keyStateActive, keyStateStop, diagnostics)
	}
}

// beforeUpdate first cancels a deletion scheduled outside Terraform (To_Be_Terminated to Stop), then
// activates a stopped key when the configuration asks for Active, or when the update changes
// rotation or ACLs: the server refuses those on a stopped key (scp-security kms_key_details_service
// check_kms_rotatable_state, Active only; check_kms_updatable_state, Active and To_Be_Terminated).
// A stopped key accepts description changes and deletion (measured on dev3, 2026-10-13).
func (r *kmsKey) beforeUpdate(ctx context.Context, plan, state *kms.KeyResource, diagnostics *diag.Diagnostics) {
	if state.State.ValueString() == keyStateToBeTerminated {
		// Cancel a deletion scheduled outside Terraform (see ModifyPlan): only Stop clears it.
		r.changeKeyState(ctx, state.Id.ValueString(), keyStateToBeTerminated, keyStateStop, diagnostics)
		if diagnostics.HasError() {
			return
		}
		state.State = types.StringValue(keyStateStop)
	}
	if state.State.ValueString() == keyStateStop && (wantedState(plan, state) == keyStateActive || needsActiveKey(plan, state)) {
		r.changeKeyState(ctx, state.Id.ValueString(), keyStateStop, keyStateActive, diagnostics)
	}
}

// afterUpdate stops the key last when it should end stopped: after a state change, or after
// beforeUpdate activated it for the other changes.
func (r *kmsKey) afterUpdate(ctx context.Context, plan, state *kms.KeyResource, diagnostics *diag.Diagnostics) {
	if wantedState(plan, state) != keyStateStop {
		return
	}
	if state.State.ValueString() != keyStateStop || needsActiveKey(plan, state) {
		r.changeKeyState(ctx, state.Id.ValueString(), keyStateActive, keyStateStop, diagnostics)
	}
}

// updateFailed stops the key again when beforeUpdate activated it only for rotation or ACL
// changes and a later call failed, so a failed apply never leaves a stopped key usable.
func (r *kmsKey) updateFailed(ctx context.Context, plan, state *kms.KeyResource, diagnostics *diag.Diagnostics) {
	if !reactivatedForUpdate(plan, state) {
		return
	}
	// The request may have activated the key before polling failed or the caller
	// canceled. Restore its configured Stop state within an independent bounded
	// context; retain context values needed by the SDK authentication.
	restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	current, err := r.client.GetKey(restoreCtx, state.Id.ValueString())
	if err == nil && current != nil && current.Key.GetState() == keyStateStop {
		return
	}
	// A failed lookup cannot establish that activation failed, so still attempt
	// Stop. A restoration failure is appended to the original diagnostic.
	r.changeKeyState(restoreCtx, state.Id.ValueString(), keyStateActive, keyStateStop, diagnostics)
}

func modifyExistingKeyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, plan *kms.KeyResource) bool {
	var state kms.KeyResource
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return false
	}
	// The server only accepts rotation changes for advanced keys.
	if basicRotationChange(plan, &state) {
		resp.Diagnostics.AddAttributeError(path.Root("auto_rotate"), "Rotation cannot change", "auto_rotate and rotate_cycle of a basic key cannot be changed; only advanced keys accept rotation changes.")
	}
	// SCP services create keys with managed_type scp. showKey returns them, but the server refuses
	// their deletion, state, rotation and ACL changes (scp-security transit_console_controller,
	// kms_validation_service validate_managed_type_is_user), so Terraform cannot manage them.
	if state.ManagedType.ValueString() == managedTypeScp {
		resp.Diagnostics.AddError("SCP-managed KMS key",
			fmt.Sprintf("Key %s is managed by an SCP service (managed_type = scp). The server refuses its deletion and its state, rotation and ACL changes, so Terraform cannot manage it. Remove it from the state with terraform state rm.", state.Id.ValueString()))
		return false
	}
	// The public ACL exists only in the PP and PS offerings; the server rejects it on PG and PK
	// (scp-security kms_key_details_service validate_public_acl_offering).
	if publicAclRefused(state.Offering.ValueString()) && (plan.PublicAclEnabled.ValueBool() || strings.TrimSpace(plan.AclCidr.ValueString()) != "") {
		resp.Diagnostics.AddAttributeError(path.Root("public_acl_enabled"), "Public ACL not available",
			fmt.Sprintf("The %s offering has no public ACL: keep public_acl_enabled = false and acl_cidr empty.", state.Offering.ValueString()))
	}
	planScheduledDeletionRecovery(ctx, req, resp, plan, &state)
	return true
}

func planScheduledDeletionRecovery(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, plan, state *kms.KeyResource) {
	// A key deleted outside Terraform (the console schedules the deletion) stays To_Be_Terminated
	// for 72 hours and is then deleted. It is still in the configuration, so cancel the deletion:
	// beforeUpdate moves it to Stop, the only change that clears the schedule (scp-security
	// kms_key_details_service _set_kms_state_data), and then to the configured state, Active by default.
	// A replacement (name, purpose or key_type change) creates a new key instead, and a state the
	// configuration sets from a value known only at apply must stay unknown in the plan.
	var configured types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("state"), &configured)...)
	inPlace := plan.Name.Equal(state.Name) && plan.Purpose.Equal(state.Purpose) && plan.KeyType.Equal(state.KeyType)
	if state.State.ValueString() == keyStateToBeTerminated && inPlace && !configured.IsUnknown() {
		target := keyStateActive
		if configured.ValueString() == keyStateStop {
			target = keyStateStop
		}
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("state"), types.StringValue(target))...)
		markServerUpdated(ctx, resp)
		resp.Diagnostics.AddWarning("KMS key scheduled for deletion",
			fmt.Sprintf("Key %s is To_Be_Terminated (deleted outside Terraform). Apply cancels the deletion and makes it %s.", state.Id.ValueString(), target))
	}
}

func validateRotationPlan(plan *kms.KeyResource, diagnostics *diag.Diagnostics) {
	// Rotation rules of the server (scp-security key_model.py validate_rotate_cycle). The server
	// silently stores aria and hmac keys as auto_rotate N, rotate_cycle 0, so any other value
	// would differ from the key after apply; reject it at plan time instead.
	if !known(plan.AutoRotate) || !known(plan.RotateCycle) {
		return
	}
	autoRotate := plan.AutoRotate.ValueString()
	rotateCycle := plan.RotateCycle.ValueInt32()
	if autoRotate == "Y" && (rotateCycle < 1 || rotateCycle > 730) {
		diagnostics.AddAttributeError(path.Root("rotate_cycle"), "Invalid rotation cycle", "rotate_cycle must be between 1 and 730 when auto_rotate is Y.")
	}
	if autoRotate == "N" && rotateCycle != 0 {
		diagnostics.AddAttributeError(path.Root("rotate_cycle"), "Invalid rotation cycle", "rotate_cycle must be 0 when auto_rotate is N.")
	}
	if known(plan.Purpose) && (plan.Purpose.ValueString() == "aria" || plan.Purpose.ValueString() == "hmac") &&
		(autoRotate != "N" || rotateCycle != 0) {
		diagnostics.AddError("Invalid rotation configuration", "aria and hmac keys require auto_rotate = N and rotate_cycle = 0.")
	}
}

func validatePrivateAclPlan(plan *kms.KeyResource, diagnostics *diag.Diagnostics) {
	// The server rejects private ACL resources without private_acl_enabled and the reverse
	// (scp-security key_model.py, private_acl_enabled checks).
	if !known(plan.PrivateAclEnabled) || !known(plan.PrivateAclResourceIds) {
		return
	}
	resourceCount := len(plan.PrivateAclResourceIds.Elements())
	if plan.PrivateAclEnabled.ValueBool() && resourceCount == 0 {
		diagnostics.AddAttributeError(path.Root("private_acl_resource_ids"), "Missing private ACL resources", "At least one private ACL resource ID is required when private_acl_enabled is true.")
	}
	if !plan.PrivateAclEnabled.ValueBool() && resourceCount > 0 {
		diagnostics.AddAttributeError(path.Root("private_acl_resource_ids"), "Unexpected private ACL resources", "private_acl_resource_ids must be empty when private_acl_enabled is false.")
	}
}

func validatePublicAclPlan(plan *kms.KeyResource, diagnostics *diag.Diagnostics) {
	// The server rejects acl_cidr without public_acl_enabled and the reverse
	// (scp-security key_model.py validate_public_acl).
	if !known(plan.AclCidr) || !known(plan.PublicAclEnabled) {
		return
	}
	hasCidr := strings.TrimSpace(plan.AclCidr.ValueString()) != ""
	if plan.PublicAclEnabled.ValueBool() && !hasCidr {
		diagnostics.AddAttributeError(path.Root("acl_cidr"), "Missing public ACL CIDRs", "acl_cidr is required when public_acl_enabled is true.")
	}
	if !plan.PublicAclEnabled.ValueBool() && hasCidr {
		diagnostics.AddAttributeError(path.Root("public_acl_enabled"), "Public ACL disabled", "public_acl_enabled must be true when acl_cidr is set.")
	}
}

// basicRotationChange reports whether the plan changes the rotation settings of an existing basic
// key in place. A change of name, purpose or key_type replaces the key (createKey), where the
// rule does not apply.
func basicRotationChange(plan, state *kms.KeyResource) bool {
	inPlace := plan.Name.Equal(state.Name) && plan.Purpose.Equal(state.Purpose) && plan.KeyType.Equal(state.KeyType)
	return inPlace && state.KeyType.ValueString() == "basic" && known(plan.AutoRotate) && known(plan.RotateCycle) &&
		(!plan.AutoRotate.Equal(state.AutoRotate) || !plan.RotateCycle.Equal(state.RotateCycle))
}

const (
	keyErrorReason         = "\nReason: "
	keyUpdateErrorTitle    = "Error updating KMS Key"
	keyUpdateErrorPrefix   = "Could not update KMS Key, unexpected error: "
	keyStateActive         = "Active"
	keyStateStop           = "Stop"
	keyStateToBeTerminated = "To_Be_Terminated"
	managedTypeScp         = "scp"
)

func (r *kmsKey) changeKeyState(ctx context.Context, keyId, from, to string, diagnostics *diag.Diagnostics) {
	if _, err := r.client.UpdateState(ctx, keyId, to); err != nil {
		detail := client.GetDetailFromError(err)
		diagnostics.AddError(
			keyUpdateErrorTitle,
			"Could not change KMS Key state to "+to+", unexpected error: "+err.Error()+keyErrorReason+detail,
		)
		return
	}
	if err := waitForKeyStatus(ctx, r.client, keyId, []string{from}, []string{to}); err != nil {
		detail := client.GetDetailFromError(err)
		diagnostics.AddError(
			keyUpdateErrorTitle,
			"Could not change KMS Key state to "+to+", unexpected error: "+err.Error()+keyErrorReason+detail,
		)
	}
}

// sdkCatalogRetryPanic matches a nil pointer runtime error raised directly in the SDK
// client/catalog.go Catalog.GetEndpoint frame. Source lines are not used because the pinned
// SDK follows development; any other panic kind or location stays an unexpected failure.
func sdkCatalogRetryPanic(p any, stack []byte) bool {
	problem, ok := p.(runtime.Error)
	if !ok || !strings.Contains(problem.Error(), "nil pointer dereference") {
		return false
	}
	text := string(stack)
	start := strings.Index(text, "\npanic(")
	if start < 0 {
		return false
	}
	lines := strings.Split(text[start+1:], "\n")
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if line == "" || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "runtime.") {
			continue
		}
		return strings.Contains(line, "/client.(*Catalog).GetEndpoint(") && i+1 < len(lines) &&
			strings.Contains(lines[i+1], "/client/catalog.go:")
	}
	return false
}

// findKeyByName returns the key with exactly this name. listKeys matches names by substring
// (scp-security kms_key_detail_repository, name.contains) and returns pages, so compare every page.
func (r *kmsKey) findKeyByName(ctx context.Context, name string) (found *kms1d5.KeyV1Dot2, err error) {
	// The merged SDK's Catalog.GetEndpoint dereferences a nil response when retries are exhausted.
	// Only that known catalog panic may fall back to the server's duplicate-name check.
	defer func() {
		if p := recover(); p != nil {
			if sdkCatalogRetryPanic(p, debug.Stack()) {
				found, err = nil, fmt.Errorf("KMS is not reachable: %v", p)
			} else {
				found, err = nil, fmt.Errorf("%w: %v", errUnexpectedKeyLookupPanic, p)
			}
		}
	}()
	request := kms.KeysDataSource{Name: types.StringValue(name), Size: types.Int32Value(100)}
	for page := int32(0); ; page++ {
		request.Page = types.Int32Value(page)
		data, err := r.client.ListKeys(ctx, request)
		if err != nil {
			return nil, err
		}
		for i := range data.Keys {
			if data.Keys[i].Name == name {
				return &data.Keys[i], nil
			}
		}
		if len(data.Keys) < 100 || int(page+1)*100 >= int(data.Count) {
			return nil, nil
		}
	}
}

func known(value interface {
	IsNull() bool
	IsUnknown() bool
}) bool {
	return !value.IsNull() && !value.IsUnknown()
}

// markServerUpdated marks what the server rewrites on any change as unknown, for plan changes made
// here: Terraform core marks them only when the configuration differs from the state.
func markServerUpdated(ctx context.Context, resp *resource.ModifyPlanResponse) {
	for _, name := range []string{"modified_at", "modified_by", "next_rotate_at"} {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(name), types.StringUnknown())...)
	}
	for _, name := range []string{"current_version", "use_count"} {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(name), types.Int32Unknown())...)
	}
}

// needsActiveKey reports whether the update calls an API that refuses a stopped key.
func needsActiveKey(plan, state *kms.KeyResource) bool {
	return !plan.AutoRotate.Equal(state.AutoRotate) || !plan.RotateCycle.Equal(state.RotateCycle) ||
		!plan.AclCidr.Equal(state.AclCidr) || !plan.PublicAclEnabled.Equal(state.PublicAclEnabled) ||
		!plan.PrivateAclEnabled.Equal(state.PrivateAclEnabled) || !plan.PrivateAclResourceIds.Equal(state.PrivateAclResourceIds)
}

// publicAclRefused reports whether the offering has no public ACL: PG and PK, which showKey
// returns as the codes g and k (scp-security enum.py Offering: PP e, PS s, PG g, PK k).
func publicAclRefused(offering string) bool {
	return offering == "g" || offering == "k"
}

// reactivatedForUpdate reports whether beforeUpdate activated a key that must end stopped.
func reactivatedForUpdate(plan, state *kms.KeyResource) bool {
	return state.State.ValueString() == keyStateStop && wantedState(plan, state) == keyStateStop && needsActiveKey(plan, state)
}

// validateAclCidr applies the KMS server rules (scp-security validator.py validate_kms_cidr, key_model.py validate_cidr)
// at plan time. The server stores each CIDR as its network address joined by
// ", ", so any other spelling would differ from the value read after apply.
func validateAclCidr(value string, diagnostics *diag.Diagnostics) {
	if value == "" {
		return
	}
	// The server trims the value and stores only spaces as no CIDR (scp-security key_model.py),
	// which reads back as "".
	if strings.TrimSpace(value) == "" {
		diagnostics.AddAttributeError(path.Root("acl_cidr"), "Blank acl_cidr", `acl_cidr of only spaces is stored as no CIDR; use "" instead.`)
		return
	}

	parts := strings.Split(value, ",")
	if len(parts) > 10 {
		diagnostics.AddAttributeError(path.Root("acl_cidr"), "Too many CIDRs", "acl_cidr allows at most 10 comma-separated entries.")
		return
	}
	canonical := make([]string, 0, len(parts))
	valid := true
	for _, part := range parts {
		cidr := strings.TrimSpace(part)
		_, network, err := net.ParseCIDR(cidr)
		if err != nil {
			diagnostics.AddAttributeError(path.Root("acl_cidr"), "Invalid CIDR", fmt.Sprintf("%q is not valid CIDR notation.", cidr))
			valid = false
			continue
		}
		if ones, _ := network.Mask.Size(); ones < 24 {
			diagnostics.AddAttributeError(path.Root("acl_cidr"), "CIDR prefix too short", fmt.Sprintf("%q must have a prefix length of /24 or longer.", cidr))
			valid = false
			continue
		}
		canonical = append(canonical, network.String())
	}
	if want := strings.Join(canonical, ", "); valid && want != value {
		diagnostics.AddAttributeError(path.Root("acl_cidr"), "Non-canonical CIDR list",
			fmt.Sprintf("KMS stores acl_cidr as %q. Use exactly that value so the configuration matches the key after apply.", want))
	}
}

var errUnexpectedKeyLookupPanic = errors.New("unexpected KMS key lookup panic")

// getKeyTags and setKeyTags are the Resource Manager calls of afterCreate; tests replace them.
var (
	getKeyTags = func(clients *client.SCPClient, keyId string) (types.Map, error) {
		return tag.GetTags(clients, "kms", "kms", keyId, false)
	}
	setKeyTags = func(clients *client.SCPClient, keyId string, tags types.Map) error {
		_, err := tag.UpdateTags(clients, "kms", "kms", keyId, tags.Elements(), false)
		return err
	}
)

// wantedState is the state the key must end in: the configured one, or the current one when
// state is not configured (the plan then has it unknown) so that a stopped key stays stopped.
func wantedState(plan, state *kms.KeyResource) string {
	if known(plan.State) {
		return plan.State.ValueString()
	}
	return state.State.ValueString()
}

package kms

import (
	"context"
	"reflect"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// TestModelMatchesSchema catches drift between the generated Terraform schema
// and its state model before Terraform reaches an apply or refresh.
func TestModelMatchesSchema(t *testing.T) {
	ctx := context.Background()
	var response resource.SchemaResponse
	(&kmsKey{}).Schema(ctx, resource.SchemaRequest{}, &response)
	if response.Diagnostics.HasError() {
		t.Fatalf("KMS key schema: %v", response.Diagnostics.Errors())
	}

	keys := make(map[string]bool)
	for name := range response.Schema.Attributes {
		keys[name] = true
	}
	for name := range response.Schema.Blocks {
		keys[name] = true
	}
	checkModelFields(t, kms.KeyResource{}, keys)

	for name, item := range map[string]struct {
		source datasource.DataSource
		model  any
	}{
		"kms_key":  {source: &kmsKeyDataSource{}, model: kms.KeyDataSource{}},
		"kms_keys": {source: &kmsKeysDataSource{}, model: kms.KeysDataSource{}},
	} {
		t.Run(name, func(t *testing.T) {
			var ds datasource.SchemaResponse
			item.source.Schema(ctx, datasource.SchemaRequest{}, &ds)
			if ds.Diagnostics.HasError() {
				t.Fatalf("data source schema: %v", ds.Diagnostics.Errors())
			}
			keys := make(map[string]bool)
			for attr := range ds.Schema.Attributes {
				keys[attr] = true
			}
			for block := range ds.Schema.Blocks {
				keys[block] = true
			}
			checkModelFields(t, item.model, keys)
		})
	}
}

func checkModelFields(t *testing.T, value any, schemaFields map[string]bool) {
	t.Helper()
	model := reflect.TypeOf(value)
	fields := make(map[string]bool, model.NumField())
	for i := 0; i < model.NumField(); i++ {
		name := model.Field(i).Tag.Get("tfsdk")
		if name == "" || name == "-" {
			t.Errorf("model field %s has no tfsdk name", model.Field(i).Name)
			continue
		}
		if fields[name] {
			t.Errorf("duplicate model field %q", name)
		}
		fields[name] = true
	}
	for name := range schemaFields {
		if !fields[name] {
			t.Errorf("schema attribute or block %q is absent from %s", name, model.Name())
		}
		delete(fields, name)
	}
	for name := range fields {
		t.Errorf("model field %q is absent from the %s schema", name, model.Name())
	}
}

func TestValidateAclCidr(t *testing.T) {
	cases := []struct {
		value string
		valid bool
	}{
		{"", true},
		{"   ", false}, // the server stores only spaces as no CIDR, read back as ""
		{"192.168.1.0/24", true},
		{"192.168.1.0/24, 10.0.0.0/28", true},
		{"192.168.1.0/24,10.0.0.0/28", false}, // server joins with ", "
		{"192.168.1.1/24", false},             // server stores the network address
		{"10.0.0.0/16", false},                // prefix must be /24 or longer
		{"not-a-cidr", false},
		{"10.0.0.1", false},
		{"1.0.0.0/24, 2.0.0.0/24, 3.0.0.0/24, 4.0.0.0/24, 5.0.0.0/24, 6.0.0.0/24, 7.0.0.0/24, 8.0.0.0/24, 9.0.0.0/24, 10.0.0.0/24, 11.0.0.0/24", false},
	}
	for _, c := range cases {
		var diagnostics diag.Diagnostics
		validateAclCidr(c.value, &diagnostics)
		if diagnostics.HasError() == c.valid {
			t.Errorf("validateAclCidr(%q) errors = %v; want valid %v", c.value, diagnostics.Errors(), c.valid)
		}
	}
}

// A create that fails after the key exists must still return a fully known state
// holding the key ID, or Terraform loses track of the key.
func TestKeepCreated(t *testing.T) {
	ctx := context.Background()
	r := &kmsKey{}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}

	plan := kms.KeyResource{
		Id:                    types.StringValue("key-1"),
		Name:                  types.StringValue("testkey"),
		AccountId:             types.StringUnknown(),
		CurrentVersion:        types.Int32Unknown(),
		PrivateAclResourceIds: types.SetUnknown(types.StringType),
		Tags:                  types.MapUnknown(types.StringType),
	}
	var diagnostics diag.Diagnostics
	r.keepCreated(ctx, &state, plan, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("keepCreated: %v", diagnostics.Errors())
	}
	if !state.Raw.IsFullyKnown() {
		t.Fatal("state still holds unknown values")
	}
	var id, accountID types.String
	state.GetAttribute(ctx, path.Root("id"), &id)
	state.GetAttribute(ctx, path.Root("account_id"), &accountID)
	if id.ValueString() != "key-1" || !accountID.IsNull() {
		t.Fatalf("id = %v, account_id = %v; want key-1 and null", id, accountID)
	}
}

// A stopped key accepts description changes but not rotation or ACL changes (scp-security
// check_kms_rotatable_state, check_kms_updatable_state), so only those need the key activated.
func TestNeedsActiveKey(t *testing.T) {
	base := kms.KeyResource{
		AutoRotate: types.StringValue("N"), RotateCycle: types.Int32Value(0), Description: types.StringValue("a"),
		AclCidr: types.StringValue(""), PublicAclEnabled: types.BoolValue(false), PrivateAclEnabled: types.BoolValue(false),
		PrivateAclResourceIds: types.SetValueMust(types.StringType, nil),
	}
	description := base
	description.Description = types.StringValue("b")
	if needsActiveKey(&description, &base) {
		t.Error("a description change must not activate a stopped key")
	}
	rotation := base
	rotation.AutoRotate, rotation.RotateCycle = types.StringValue("Y"), types.Int32Value(30)
	acl := base
	acl.AclCidr, acl.PublicAclEnabled = types.StringValue("10.0.0.0/24"), types.BoolValue(true)
	for name, plan := range map[string]kms.KeyResource{"rotation": rotation, "public ACL": acl} {
		if !needsActiveKey(&plan, &base) {
			t.Errorf("a %s change needs an active key", name)
		}
	}
}

// Without a configured state the plan has it unknown; a stopped key must end stopped.
func TestWantedState(t *testing.T) {
	stopped := kms.KeyResource{State: types.StringValue("Stop")}
	if got := wantedState(&kms.KeyResource{State: types.StringUnknown()}, &stopped); got != "Stop" {
		t.Errorf("unknown planned state: got %q, want Stop", got)
	}
	if got := wantedState(&kms.KeyResource{State: types.StringValue("Active")}, &stopped); got != "Active" {
		t.Errorf("configured state: got %q, want Active", got)
	}
}

// A failed update stops the key again only when beforeUpdate activated it for the other changes.
func TestReactivatedForUpdate(t *testing.T) {
	stopped := kms.KeyResource{State: types.StringValue("Stop"), AutoRotate: types.StringValue("N"), RotateCycle: types.Int32Value(0),
		AclCidr: types.StringValue(""), PublicAclEnabled: types.BoolValue(false), PrivateAclEnabled: types.BoolValue(false),
		PrivateAclResourceIds: types.SetValueMust(types.StringType, nil)}
	rotation := stopped
	rotation.State, rotation.AutoRotate, rotation.RotateCycle = types.StringUnknown(), types.StringValue("Y"), types.Int32Value(30)
	if !reactivatedForUpdate(&rotation, &stopped) {
		t.Error("a stopped key activated for a rotation change must be stopped again")
	}
	activate := rotation
	activate.State = types.StringValue("Active")
	if reactivatedForUpdate(&activate, &stopped) {
		t.Error("a key the configuration activates must stay active")
	}
}

// Only advanced keys accept rotation changes (scp-security set_kms_rotate_info).
func TestBasicRotationChange(t *testing.T) {
	basic := kms.KeyResource{Name: types.StringValue("k"), Purpose: types.StringValue("aes256-gcm96"), KeyType: types.StringValue("basic"),
		AutoRotate: types.StringValue("N"), RotateCycle: types.Int32Value(0)}
	change := basic
	change.AutoRotate, change.RotateCycle = types.StringValue("Y"), types.Int32Value(30)
	if !basicRotationChange(&change, &basic) {
		t.Error("a rotation change on a basic key must be rejected")
	}
	if basicRotationChange(&basic, &basic) {
		t.Error("an unchanged basic key must pass")
	}
	// The same rotation change on an advanced key, with key_type unchanged in the plan.
	advanced := basic
	advanced.KeyType = types.StringValue("advanced")
	advancedChange := change
	advancedChange.KeyType = advanced.KeyType
	if basicRotationChange(&advancedChange, &advanced) {
		t.Error("an advanced key accepts rotation changes")
	}
	// Changing key_type or name replaces the key, so the new key is created with the rotation settings.
	replaced := change
	replaced.KeyType = types.StringValue("advanced")
	renamed := change
	renamed.Name = types.StringValue("k2")
	for name, plan := range map[string]kms.KeyResource{"key_type": replaced, "name": renamed} {
		if basicRotationChange(&plan, &basic) {
			t.Errorf("a %s change replaces the key and must pass", name)
		}
	}
}

package virtualserver

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func runStringValidators(vs []validator.String, v types.String) bool {
	ctx := context.Background()
	for _, val := range vs {
		resp := &validator.StringResponse{}
		val.ValidateString(ctx, validator.StringRequest{Path: path.Root("x"), ConfigValue: v}, resp)
		if resp.Diagnostics.HasError() {
			return false
		}
	}
	return true
}

func runInt32Validators(vs []validator.Int32, v types.Int32) bool {
	ctx := context.Background()
	for _, val := range vs {
		resp := &validator.Int32Response{}
		val.ValidateInt32(ctx, validator.Int32Request{Path: path.Root("x"), ConfigValue: v}, resp)
		if resp.Diagnostics.HasError() {
			return false
		}
	}
	return true
}

func TestServerNameValidators(t *testing.T) {
	cases := map[string]bool{
		"my-server_01": true,
		"my server":    true,
		"a":            true,
		"":             false,
		"테스트서버":        false,
		"my.server":    false,
		"a23456789012345678901234567890123456789012345678901234567890123":  true,  // 63
		"a234567890123456789012345678901234567890123456789012345678901234": false, // 64
	}
	for in, want := range cases {
		if got := runStringValidators(serverNameValidators(), types.StringValue(in)); got != want {
			t.Errorf("name %q: got %v, want %v", in, got, want)
		}
	}
	if !runStringValidators(serverNameValidators(), types.StringUnknown()) {
		t.Error("unknown name must be skipped")
	}
}

func TestServerStateValidators(t *testing.T) {
	cases := map[string]bool{
		ServerStateActive:      true,
		ServerStateShutoff:     true,
		ServerStateDeallocated: true,
		"STOPPED":              false,
		"active":               false,
		"SHELVED_OFFLOADED":    false,
	}
	for in, want := range cases {
		if got := runStringValidators(serverStateValidators(), types.StringValue(in)); got != want {
			t.Errorf("state %q: got %v, want %v", in, got, want)
		}
	}
	if !runStringValidators(serverStateValidators(), types.StringNull()) {
		t.Error("null state must be allowed (Optional+Computed)")
	}
}

func TestVolumeSizeValidators(t *testing.T) {
	cases := map[int32]bool{
		8: true, 16: true, 104: true,
		0: false, -8: false, 4: false, 7: false, 9: false, 100: false,
	}
	for in, want := range cases {
		if got := runInt32Validators(volumeSizeValidators(), types.Int32Value(in)); got != want {
			t.Errorf("size %d: got %v, want %v", in, got, want)
		}
	}
	if !runInt32Validators(volumeSizeValidators(), types.Int32Unknown()) {
		t.Error("unknown size must be skipped")
	}
}

// schema 에 validator 가 실제로 붙어 있는지 확인한다.
func TestServerSchemaHasValidators(t *testing.T) {
	r := &virtualServerServerResource{}
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	attrs := resp.Schema.Attributes

	if len(attrs["name"].(schema.StringAttribute).Validators) == 0 {
		t.Error("name has no validators")
	}
	if len(attrs["state"].(schema.StringAttribute).Validators) == 0 {
		t.Error("state has no validators")
	}
	boot := attrs["boot_volume"].(schema.SingleNestedAttribute).Attributes
	if len(boot["size"].(schema.Int32Attribute).Validators) == 0 {
		t.Error("boot_volume.size has no validators")
	}
	extra := attrs["extra_volumes"].(schema.MapNestedAttribute).NestedObject.Attributes
	if len(extra["size"].(schema.Int32Attribute).Validators) == 0 {
		t.Error("extra_volumes.size has no validators")
	}
}

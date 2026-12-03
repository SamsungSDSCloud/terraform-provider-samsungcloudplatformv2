package kms

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Tests of the KMS rules in provider-gen tests/kms/rules.md that live in ModifyPlan.

func keyModel(name, state string) kms.KeyResource {
	return kms.KeyResource{
		Id: types.StringValue("key-1"), Name: types.StringValue(name), Purpose: types.StringValue("aes256-gcm96"),
		Description: types.StringValue("d"), AutoRotate: types.StringValue("N"), RotateCycle: types.Int32Value(0),
		AclCidr: types.StringValue(""), KeyType: types.StringValue("advanced"), PrivateAclEnabled: types.BoolValue(false),
		PrivateAclResourceIds: types.SetValueMust(types.StringType, nil), PublicAclEnabled: types.BoolValue(false),
		State: types.StringValue(state), AccountId: types.StringValue("acc"), CreatedAt: types.StringValue("2026-10-14T00:00:00Z"),
		CreatedBy: types.StringValue("u"), CurrentVersion: types.Int32Value(1), ManagedType: types.StringValue("user"),
		ModifiedAt: types.StringValue("2026-10-14T00:00:00Z"), ModifiedBy: types.StringValue("u"), NextRotateAt: types.StringNull(),
		Offering: types.StringValue("dev3"), Region: types.StringValue("kr-west1"), UseCount: types.Int32Value(0),
		Tags: types.MapNull(types.StringType),
	}
}

// modifyPlan runs ModifyPlan for an update (state set) or a create (state nil) and returns the planned
// model. The configuration is the plan with state configuredState (null: not configured).
func modifyPlan(t *testing.T, r *kmsKey, state *kms.KeyResource, plan kms.KeyResource, configuredState ...types.String) (kms.KeyResource, *resource.ModifyPlanResponse) {
	t.Helper()
	ctx := context.Background()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	req := resource.ModifyPlanRequest{
		Plan:  tfsdk.Plan{Schema: schemaResp.Schema},
		State: tfsdk.State{Schema: schemaResp.Schema},
	}
	if d := req.Plan.Set(ctx, plan); d.HasError() {
		t.Fatalf("plan: %v", d)
	}
	config := plan
	if len(configuredState) > 0 {
		config.State = configuredState[0]
	}
	raw := tfsdk.State{Schema: schemaResp.Schema}
	if d := raw.Set(ctx, config); d.HasError() {
		t.Fatalf("config: %v", d)
	}
	req.Config = tfsdk.Config{Schema: schemaResp.Schema, Raw: raw.Raw}
	if state == nil {
		req.State.Raw = tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)
	} else if d := req.State.Set(ctx, *state); d.HasError() {
		t.Fatalf("state: %v", d)
	}
	resp := &resource.ModifyPlanResponse{Plan: req.Plan}
	r.ModifyPlan(ctx, req, resp)
	var out kms.KeyResource
	resp.Plan.Get(ctx, &out)
	return out, resp
}

// KMS-020, KMS-021: a key deleted outside Terraform (To_Be_Terminated) is planned back to Active,
// or Stop when configured, with what the server rewrites marked unknown.
func TestModifyPlanRevivesScheduledDeletion(t *testing.T) {
	scheduled := keyModel("tftestkey", keyStateToBeTerminated)
	// "": state not configured and something else changes (unknown); "same": nothing changes, so the
	// plan still carries To_Be_Terminated from the state.
	for configured, want := range map[string]string{"": keyStateActive, "same": keyStateActive, keyStateActive: keyStateActive, keyStateStop: keyStateStop} {
		plan := scheduled
		config := types.StringNull()
		switch configured {
		case "":
			plan.State = types.StringUnknown()
		case "same":
		default:
			plan.State = types.StringValue(configured)
			config = plan.State
		}
		out, resp := modifyPlan(t, &kmsKey{}, &scheduled, plan, config)
		if resp.Diagnostics.HasError() {
			t.Fatalf("state %q: %v", configured, resp.Diagnostics.Errors())
		}
		if out.State.ValueString() != want {
			t.Errorf("configured state %q: planned %v, want %s", configured, out.State, want)
		}
		if !out.ModifiedAt.IsUnknown() || !out.CurrentVersion.IsUnknown() {
			t.Errorf("configured state %q: modified_at %v, current_version %v must be unknown", configured, out.ModifiedAt, out.CurrentVersion)
		}
		if len(resp.Diagnostics.Warnings()) != 1 {
			t.Errorf("configured state %q: want one warning, got %v", configured, resp.Diagnostics)
		}
	}
	active := keyModel("tftestkey", keyStateActive)
	if _, resp := modifyPlan(t, &kmsKey{}, &active, active); len(resp.Diagnostics) != 0 {
		t.Errorf("an Active key must plan without diagnostics: %v", resp.Diagnostics)
	}

	// A state configured from a value known only at apply stays unknown; beforeUpdate still revives.
	unknown := scheduled
	unknown.State = types.StringUnknown()
	if out, resp := modifyPlan(t, &kmsKey{}, &scheduled, unknown, types.StringUnknown()); !out.State.IsUnknown() || len(resp.Diagnostics) != 0 {
		t.Errorf("unknown configured state: planned %v, diagnostics %v; want unknown and none", out.State, resp.Diagnostics)
	}
	// A replacement creates a new key; there is nothing to revive.
	replaced := scheduled
	replaced.Purpose, replaced.State = types.StringValue("rsa-2048"), types.StringUnknown()
	if out, resp := modifyPlan(t, &kmsKey{}, &scheduled, replaced, types.StringNull()); !out.State.IsUnknown() || len(resp.Diagnostics) != 0 {
		t.Errorf("replacement: planned %v, diagnostics %v; want the state left unknown and no warning", out.State, resp.Diagnostics)
	}
}

// KMS-026: an SCP-managed key cannot be managed.
func TestModifyPlanRejectsScpManagedKey(t *testing.T) {
	managed := keyModel("tftestkey", keyStateActive)
	managed.ManagedType = types.StringValue(managedTypeScp)
	_, resp := modifyPlan(t, &kmsKey{}, &managed, managed)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "managed_type = scp") {
		t.Fatalf("want the SCP-managed error, got %v", resp.Diagnostics)
	}
}

// KMS-038: PG and PK have no public ACL; other offerings keep it. showKey returns the offering
// codes of scp-security enum.py Offering (PP e, PS s, PG g, PK k), or the configured name (dev3).
func TestModifyPlanRejectsPublicAclOnPgPk(t *testing.T) {
	for offering, rejected := range map[string]bool{"g": true, "k": true, "e": false, "s": false, "dev3": false} {
		state := keyModel("tftestkey", keyStateActive)
		state.Offering = types.StringValue(offering)
		plan := state
		plan.PublicAclEnabled, plan.AclCidr = types.BoolValue(true), types.StringValue("10.0.0.0/24")
		_, resp := modifyPlan(t, &kmsKey{}, &state, plan)
		if resp.Diagnostics.HasError() != rejected {
			t.Errorf("offering %s: error %v, want %v (%v)", offering, resp.Diagnostics.HasError(), rejected, resp.Diagnostics)
		}
	}
}

// listServer serves listKeys pages of the given names and records the requested pages.
func listServer(t *testing.T, names []string, pages *[]int) *kms.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/kms/transit" {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		size, _ := strconv.Atoi(r.URL.Query().Get("size"))
		if size == 0 {
			size = 20 // the server default (scp-security conf DEFAULT_LIMIT)
		}
		*pages = append(*pages, page)
		var keys []map[string]any
		for i := page * size; i < len(names) && i < (page+1)*size; i++ {
			keys = append(keys, map[string]any{
				"account_id": "acc", "auto_rotate": "N", "created_at": "2026-10-14T00:00:00Z", "created_by": "u",
				"current_version": 1, "delete_at": nil, "delete_target_yn": "N", "description": "d", "id": fmt.Sprintf("id-%d", i),
				"key_type": "advanced", "managed_type": "user", "modified_at": "2026-10-14T00:00:00Z", "modified_by": "u",
				"name": names[i], "next_rotate_at": nil, "order_ref": nil, "purpose": "aes256-gcm96", "region": "kr-west1",
				"rotate_cycle": 0, "secret_ref": nil, "state": "Active", "use_count": 0,
			})
		}
		if keys == nil {
			keys = []map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"count": len(names), "keys": keys, "page": page, "size": size})
	}))
	t.Cleanup(server.Close)
	return kms.NewClient(&scpsdk.Configuration{
		Endpoint: server.URL, AllowSDKVersion: []string{"v1.5"}, DisableVersionCheck: true,
		Credentials: &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"}, HTTPClient: server.Client(), DefaultHeader: map[string]string{},
	})
}

// KMS-028, KMS-002: listKeys matches names by substring and pages its result, so the name check
// must compare exact names on every page.
func TestFindKeyByName(t *testing.T) {
	names := make([]string, 0, 150)
	for i := 0; i < 149; i++ {
		names = append(names, fmt.Sprintf("tftestkeyx%03d", i)) // substring matches of tftestkey
	}
	names = append(names, "tftestkey") // the exact name, on the second page
	var pages []int
	r := &kmsKey{client: listServer(t, names, &pages)}
	found, err := r.findKeyByName(context.Background(), "tftestkey")
	if err != nil {
		t.Fatal(err)
	}
	if found == nil || found.Name != "tftestkey" || len(pages) != 2 {
		t.Fatalf("found %v after pages %v; want tftestkey on page 1", found, pages)
	}
	pages = nil
	if found, err := r.findKeyByName(context.Background(), "tftestkeyy"); err != nil || found != nil {
		t.Fatalf("a name no key has: found %v, err %v", found, err)
	}

	// The create rejects a name in use before it calls createKey.
	var diagnostics diag.Diagnostics
	plan := keyModel("tftestkey", keyStateActive)
	r.beforeCreate(context.Background(), &plan, &diagnostics)
	if !diagnostics.HasError() || !strings.Contains(diagnostics.Errors()[0].Detail(), "already has the name") {
		t.Fatalf("a create with a name in use must fail: %v", diagnostics)
	}
	diagnostics = nil
	plan.Name = types.StringValue("tftestfree")
	if r.beforeCreate(context.Background(), &plan, &diagnostics); diagnostics.HasError() {
		t.Fatalf("a free name must pass: %v", diagnostics)
	}
}

// KMS-029: without page, kms_keys reads every page; with page, only that page.
func TestKeysDataSourceReadsEveryPage(t *testing.T) {
	ctx := context.Background()
	names := make([]string, 0, 230)
	for i := 0; i < 230; i++ {
		names = append(names, fmt.Sprintf("tftestkey%03d", i))
	}
	var pages []int
	d := &kmsKeysDataSource{client: listServer(t, names, &pages)}
	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	read := func(page types.Int32) []kms.KeysItem {
		// tfsdk.Config has no setter; build the raw value through a state of the same schema.
		raw := tfsdk.State{Schema: schemaResp.Schema}
		if diags := raw.Set(ctx, kms.KeysDataSource{Size: types.Int32Null(), Page: page, Sort: types.StringNull(), Name: types.StringNull(), Keys: nil}); diags.HasError() {
			t.Fatalf("config: %v", diags)
		}
		config := tfsdk.Config{Schema: schemaResp.Schema, Raw: raw.Raw}
		resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
		d.Read(ctx, datasource.ReadRequest{Config: config}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("read: %v", resp.Diagnostics)
		}
		var state kms.KeysDataSource
		resp.State.Get(ctx, &state)
		if !state.Page.Equal(page) || !state.Size.IsNull() {
			t.Errorf("page %v, size %v must stay as configured", state.Page, state.Size)
		}
		return state.Keys
	}
	if keys := read(types.Int32Null()); len(keys) != 230 || len(pages) != 3 {
		t.Fatalf("without page: %d keys from pages %v, want 230 from 3 pages", len(keys), pages)
	}
	pages = nil
	if keys := read(types.Int32Value(1)); len(pages) != 1 || pages[0] != 1 || len(keys) != 20 {
		t.Fatalf("with page 1: %d keys from pages %v, want 20 keys (the server default size) from one request for page 1", len(keys), pages)
	}
}

// KMS-051: the server creates the key even when Resource Manager drops its tags, so afterCreate
// sets them again, and says so when that fails too.
func TestAfterCreateSetsTagsAgain(t *testing.T) {
	savedGet, savedSet := getKeyTags, setKeyTags
	t.Cleanup(func() { getKeyTags, setKeyTags = savedGet, savedSet })
	want := types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("kms")})
	none := types.MapValueMust(types.StringType, map[string]attr.Value{})
	cases := []struct {
		name    string
		stored  types.Map
		setErr  error
		sets    int
		warning bool
		errText string
	}{
		{"tags stored", want, nil, 0, false, ""},
		{"tags dropped, set again", none, nil, 1, true, ""},
		{"tags dropped, setting fails", none, fmt.Errorf("invalid tag"), 1, false, "did not store its tags"},
	}
	for _, c := range cases {
		sets := 0
		getKeyTags = func(*client.SCPClient, string) (types.Map, error) { return c.stored, nil }
		setKeyTags = func(_ *client.SCPClient, _ string, tags types.Map) error {
			sets++
			if !tags.Equal(want) {
				t.Errorf("%s: set %v, want the planned tags", c.name, tags)
			}
			return c.setErr
		}
		plan := keyModel("tftestkey", keyStateActive)
		plan.Tags = want
		var diagnostics diag.Diagnostics
		(&kmsKey{}).afterCreate(context.Background(), &plan, &diagnostics)
		if sets != c.sets || (len(diagnostics.Warnings()) > 0) != c.warning {
			t.Errorf("%s: %d set calls, diagnostics %v", c.name, sets, diagnostics)
		}
		if c.errText != "" && (!diagnostics.HasError() || !strings.Contains(diagnostics.Errors()[0].Detail(), c.errText)) {
			t.Errorf("%s: want an error with %q, got %v", c.name, c.errText, diagnostics)
		} else if c.errText == "" && diagnostics.HasError() {
			t.Errorf("%s: unexpected error %v", c.name, diagnostics)
		}
	}
}

// A programming panic in the optional name lookup must stop key creation.
func TestBeforeCreateRejectsUnexpectedLookupPanic(t *testing.T) {
	r := &kmsKey{}
	plan := keyModel("tftestpanic", keyStateActive)
	var diagnostics diag.Diagnostics
	r.beforeCreate(context.Background(), &plan, &diagnostics)
	if !diagnostics.HasError() || !strings.Contains(diagnostics.Errors()[0].Detail(), errUnexpectedKeyLookupPanic.Error()) {
		t.Fatalf("unexpected lookup panic must stop creation: %v", diagnostics)
	}
}

// Create must fall back to the server's duplicate-name check when the merged SDK exhausts
// catalog retries and panics at its nil response dereference.
func TestBeforeCreateCatalogRetryExhaustionFallsBack(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/endpoints" {
			t.Errorf("unexpected catalog path %s", r.URL.Path)
		}
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	r := &kmsKey{client: kms.NewClient(&scpsdk.Configuration{
		AuthUrl: server.URL, AllowSDKVersion: []string{"v1.5"}, DisableVersionCheck: true,
		Credentials: &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"},
		DefaultHeader: map[string]string{},
	})}
	plan := keyModel("tftestcatalog", keyStateActive)
	var diagnostics diag.Diagnostics
	r.beforeCreate(context.Background(), &plan, &diagnostics)
	if diagnostics.HasError() {
		t.Fatalf("catalog retry exhaustion must defer duplicate-name check: %v", diagnostics)
	}
	if got := attempts.Load(); got < 4 {
		t.Fatalf("catalog requests %d, want at least four retries", got)
	}
}

// Catalog source lines may move, but unrelated nil dereferences must remain fatal.
func TestSDKCatalogRetryPanicClassification(t *testing.T) {
 var nilPanic any
 func() {
  defer func() { nilPanic = recover() }()
  var value *int
  _ = *value
 }()
 catalog := "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client.(*Catalog).GetEndpoint(0x1)\n\t/sdk/client/catalog.go:267 +0x1\n"
 for _, tc := range []struct{name string; problem any; frame string; want bool}{
  {"current SDK line", nilPanic, catalog, true},
  {"moved SDK line", nilPanic, strings.ReplaceAll(catalog, ":267", ":999"), true},
  {"string panic", "nil pointer dereference", catalog, false},
  {"other origin before catalog caller", nilPanic, "example.com/provider.lookup()\n\t/provider/key.go:42 +0x1\n" + catalog, false},
  {"missing stack", nilPanic, "", false},
 } {
  t.Run(tc.name, func(t *testing.T) {
   stack := []byte("goroutine 1 [running]:\npanic({0x1, 0x2})\n\t/runtime/panic.go:1 +0x1\nruntime.panicmem()\n\t/runtime/panic.go:2 +0x1\n" + tc.frame)
   if got := sdkCatalogRetryPanic(tc.problem, stack); got != tc.want {
    t.Fatalf("catalog panic classification = %v, want %v", got, tc.want)
   }
  })
 }
}

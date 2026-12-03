package servicewatch

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	providerclient "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/servicewatch"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDashboardNameValidation(t *testing.T) {
	ctx := context.Background()
	var schemaResponse resource.SchemaResponse
	(&serviceWatchDashboardResource{}).Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
	name := schemaResponse.Schema.Attributes["name"].(resourceschema.StringAttribute)

	for _, tc := range []struct {
		name    string
		value   string
		invalid bool
	}{
		{name: "minimum length", value: "a_1"},
		{name: "maximum length", value: strings.Repeat("a", 40)},
		{name: "allowed characters", value: "Dash_123-test"},
		{name: "too short", value: "ab", invalid: true},
		{name: "too long", value: strings.Repeat("a", 41), invalid: true},
		{name: "space", value: "bad name", invalid: true},
		{name: "punctuation", value: "bad!name", invalid: true},
		{name: "non-ASCII", value: "dashboard한", invalid: true},
		{name: "trailing newline", value: "dashboard\n", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var response validator.StringResponse
			request := validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(tc.value)}
			for _, v := range name.Validators {
				v.ValidateString(ctx, request, &response)
			}
			if response.Diagnostics.HasError() != tc.invalid {
				t.Fatalf("validation errors for %q: %v", tc.value, response.Diagnostics)
			}
		})
	}
}

func TestDashboardListRead(t *testing.T) {
	for _, tc := range []struct {
		name       string
		dashboards string
		count      int
	}{
		{name: "empty array", dashboards: `[]`},
		{name: "null array", dashboards: `null`},
		{name: "one dashboard", dashboards: `[{"id":"dash-1","name":"dashboard_1","type":"CUSTOM","favorite_enabled":false,"created_at":"2026-11-20T00:00:00Z","modified_at":"2026-11-20T00:00:00Z"}]`, count: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/dashboards" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"count":%d,"page":0,"size":20,"dashboards":%s}`, tc.count, tc.dashboards)
			}))
			defer server.Close()

			ctx := context.Background()
			client := providerclient.NewClient(&scpsdk.Configuration{
				Endpoint: server.URL, Credentials: &scpsdk.Credentials{}, AllowSDKVersion: []string{"v1.6"},
				DisableVersionCheck: true, HTTPClient: server.Client(),
			})
			source := serviceWatchDashboardDataSources{client: client}
			var schemaResponse datasource.SchemaResponse
			source.Schema(ctx, datasource.SchemaRequest{}, &schemaResponse)
			config := providerclient.DashboardDataSources{
				Name: types.StringNull(), NameLike: types.StringNull(), FavoriteEnabled: types.BoolNull(),
				Type: types.StringNull(), ServiceCode: types.StringNull(), NamespaceCode: types.StringNull(),
				SourceAccountId: types.StringNull(),
				Dashboards:      types.ListNull(types.ObjectType{AttrTypes: providerclient.Dashboard{}.AttributeTypes()}),
			}
			configState := tfsdk.State{Schema: schemaResponse.Schema}
			if diags := configState.Set(ctx, config); diags.HasError() {
				t.Fatalf("set config: %v", diags)
			}
			request := datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResponse.Schema, Raw: configState.Raw}}
			response := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResponse.Schema}}
			source.Read(ctx, request, &response)
			if response.Diagnostics.HasError() {
				t.Fatalf("read dashboards: %v", response.Diagnostics)
			}
			var state providerclient.DashboardDataSources
			if diags := response.State.Get(ctx, &state); diags.HasError() {
				t.Fatalf("get state: %v", diags)
			}
			if state.Dashboards.IsNull() || state.Dashboards.IsUnknown() || len(state.Dashboards.Elements()) != tc.count {
				t.Fatalf("dashboards = %v, want a list of %d", state.Dashboards, tc.count)
			}
		})
	}
}

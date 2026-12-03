package servicewatch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDashboardListForwardsNamespaceAndSourceAccount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/dashboards" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("namespace_code"); got != "compute" {
			t.Errorf("namespace_code = %q", got)
		}
		if got := r.URL.Query().Get("source_account_id"); got != "source-1" {
			t.Errorf("source_account_id = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"count":1,"page":0,"size":20,"dashboards":[{"created_at":"2026-11-17T00:00:00Z","modified_at":"2026-11-17T00:00:00Z","favorite_enabled":false,"has_source_metrics":true,"id":"dash-1","name":"dashboard_1","service_code":"scp-compute","type":"CUSTOM"}]}`)
	}))
	t.Cleanup(server.Close)
	client := NewClient(&scpsdk.Configuration{
		Endpoint:            server.URL,
		Credentials:         &scpsdk.Credentials{},
		AllowSDKVersion:     []string{"v1.6"},
		DisableVersionCheck: true,
		HTTPClient:          server.Client(),
	})

	response, err := client.GetDashboardList(DashboardDataSources{
		Name: types.StringNull(), NameLike: types.StringNull(), FavoriteEnabled: types.BoolNull(),
		Type: types.StringNull(), ServiceCode: types.StringNull(),
		NamespaceCode: types.StringValue("compute"), SourceAccountId: types.StringValue("source-1"),
	})
	if err != nil {
		t.Fatalf("list dashboards: %v", err)
	}
	if len(response.Dashboards) != 1 || !response.Dashboards[0].GetHasSourceMetrics() || response.Dashboards[0].GetServiceCode() != "scp-compute" {
		t.Fatalf("unexpected dashboard response: %+v", response.Dashboards)
	}
}

func TestConvertMetricsPreservesSourceAccount(t *testing.T) {
	for _, tc := range []struct {
		name     string
		source   types.String
		wantSet  bool
		wantText string
	}{
		{name: "cross-account", source: types.StringValue("source-1"), wantSet: true, wantText: "source-1"},
		{name: "current account", source: types.StringNull()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dimensions := types.ListValueMust(types.ObjectType{AttrTypes: Dimension{}.AttributeTypes()}, []attr.Value{})
			metrics, diags := types.ListValueFrom(context.Background(), types.ObjectType{AttrTypes: Metric{}.AttributeTypes()}, []Metric{{
				AccountName: types.StringValue("Source Account"),
				Available:   types.BoolNull(),
				Name:        types.StringValue("cpu"), NamespaceName: types.StringValue("compute"),
				DisplayName: types.StringValue("CPU"), Color: types.StringValue("#ffffff"),
				Dimensions: dimensions, Period: types.Int32Value(60), StatisticType: types.StringValue("AVG"),
				SourceAccountId: tc.source,
			}})
			if diags.HasError() {
				t.Fatalf("build metrics: %v", diags)
			}
			converted := convertMetrics(metrics)
			if len(converted) != 1 {
				t.Fatalf("converted metrics = %+v", converted)
			}
			value, set := converted[0].GetSourceAccountIdOk()
			if set != tc.wantSet || (set && (value == nil || *value != tc.wantText)) {
				t.Fatalf("source account = %v, set = %v", value, set)
			}
			body, err := json.Marshal(converted[0])
			if err != nil {
				t.Fatalf("marshal request metric: %v", err)
			}
			var fields map[string]interface{}
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Fatalf("decode request metric: %v", err)
			}
			if _, ok := fields["account_name"]; ok {
				t.Fatal("response-only account_name must not be sent in the request")
			}
		})
	}
}

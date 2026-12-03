package servicewatch

import (
	"context"
	"testing"

	providerclient "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/servicewatch"
	sdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/servicewatch/1.6"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestDashboardResourceEmptyWidgets(t *testing.T) {
	null := types.ListNull(types.StringType)
	empty := types.ListValueMust(types.StringType, []attr.Value{})
	nonempty := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("widget")})
	for _, tc := range []struct {
		name       string
		configured types.List
		response   types.List
		want       types.List
	}{
		{name: "omitted and API empty", configured: null, response: empty, want: null},
		{name: "empty and API null", configured: empty, response: null, want: empty},
		{name: "widget removed", configured: nonempty, response: empty, want: empty},
		{name: "widget added", configured: null, response: nonempty, want: nonempty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := retainEmptyWidgetConfiguration(tc.configured, tc.response)
			if !got.Equal(tc.want) {
				t.Fatalf("widgets = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDashboardResponsePreservesEmptyLists(t *testing.T) {
	for _, tc := range []struct {
		name      string
		wantEmpty bool
	}{
		{name: "null"},
		{name: "empty", wantEmpty: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var widgets []sdk.WidgetDetailDtoV1Dot6
			var metrics []sdk.MetricDtoV1Dot6
			var dimensions []sdk.DimensionDTO
			if tc.wantEmpty {
				widgets = []sdk.WidgetDetailDtoV1Dot6{}
				metrics = []sdk.MetricDtoV1Dot6{}
				dimensions = []sdk.DimensionDTO{}
			}
			check := func(name string, value types.List, diags diag.Diagnostics) {
				t.Helper()
				if diags.HasError() || value.IsNull() == tc.wantEmpty || len(value.Elements()) != 0 {
					t.Fatalf("%s: value = %v, diagnostics = %v", name, value, diags)
				}
			}
			w, wd := convertWidget(context.Background(), widgets)
			check("widgets", w, wd)
			m, md := convertMetrics(context.Background(), metrics)
			check("metrics", m, md)
			d, dd := convertDimensions(context.Background(), dimensions)
			check("dimensions", d, dd)
		})
	}
}

func TestDashboardMetricResponseSourceAccount(t *testing.T) {
	for _, tc := range []struct {
		name        string
		source      string
		accountName string
		wantSet     bool
		nullName    bool
	}{
		{name: "cross-account", source: "source-1", accountName: "Source Account", wantSet: true},
		{name: "current account"},
		{name: "unavailable account name", source: "source-1", wantSet: true, nullName: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			metric := sdk.MetricDtoV1Dot6{
				Name: "cpu", NamespaceName: "compute", DisplayName: "CPU", Color: "#ffffff",
				Dimensions: []sdk.DimensionDTO{}, Period: 60, StatisticType: "AVG",
			}
			if tc.wantSet {
				metric.SetSourceAccountId(tc.source)
				metric.SetAvailable(false)
			}
			if tc.accountName != "" {
				metric.SetAccountName(tc.accountName)
			} else if tc.nullName {
				metric.SetAccountNameNil()
			}
			value, diags := convertMetrics(context.Background(), []sdk.MetricDtoV1Dot6{metric})
			if diags.HasError() {
				t.Fatalf("convert metrics: %v", diags)
			}
			var metrics []providerclient.Metric
			diags = value.ElementsAs(context.Background(), &metrics, false)
			if diags.HasError() || len(metrics) != 1 {
				t.Fatalf("read metrics: %v, %+v", diags, metrics)
			}
			if metrics[0].SourceAccountId.IsNull() == tc.wantSet || metrics[0].SourceAccountId.ValueString() != tc.source {
				t.Fatalf("source account = %v", metrics[0].SourceAccountId)
			}
			if metrics[0].AccountName.IsNull() != (tc.accountName == "") || metrics[0].AccountName.ValueString() != tc.accountName {
				t.Fatalf("account name = %v", metrics[0].AccountName)
			}
			if metrics[0].Available.IsNull() == tc.wantSet || (tc.wantSet && metrics[0].Available.ValueBool()) {
				t.Fatalf("available = %v", metrics[0].Available)
			}
		})
	}
}

func TestDashboardSchemasExposeV16Fields(t *testing.T) {
	var resourceResponse resource.SchemaResponse
	(&serviceWatchDashboardResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resourceResponse)
	widgets := resourceResponse.Schema.Attributes["widgets"].(resourceschema.ListNestedAttribute)
	properties := widgets.NestedObject.Attributes["properties"].(resourceschema.SingleNestedAttribute)
	metrics := properties.Attributes["metrics"].(resourceschema.ListNestedAttribute)
	source := metrics.NestedObject.Attributes["source_account_id"].(resourceschema.StringAttribute)
	if !source.Optional {
		t.Fatal("resource metric source_account_id must be optional")
	}
	if !metrics.NestedObject.Attributes["available"].(resourceschema.BoolAttribute).Computed {
		t.Fatal("resource metric available must be computed")
	}
	if !metrics.NestedObject.Attributes["account_name"].(resourceschema.StringAttribute).Computed {
		t.Fatal("resource metric account_name must be computed")
	}

	var detailResponse datasource.SchemaResponse
	(&serviceWatchDashboardDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, &detailResponse)
	detailWidgets := detailResponse.Schema.Attributes["widgets"].(datasourceschema.ListNestedAttribute)
	detailProperties := detailWidgets.NestedObject.Attributes["properties"].(datasourceschema.SingleNestedAttribute)
	detailMetrics := detailProperties.Attributes["metrics"].(datasourceschema.ListNestedAttribute)
	if !detailMetrics.NestedObject.Attributes["source_account_id"].(datasourceschema.StringAttribute).Computed {
		t.Fatal("data source metric source_account_id must be computed")
	}
	if !detailMetrics.NestedObject.Attributes["available"].(datasourceschema.BoolAttribute).Computed {
		t.Fatal("data source metric available must be computed")
	}
	if !detailMetrics.NestedObject.Attributes["account_name"].(datasourceschema.StringAttribute).Computed {
		t.Fatal("data source metric account_name must be computed")
	}

	var listResponse datasource.SchemaResponse
	(&serviceWatchDashboardDataSources{}).Schema(context.Background(), datasource.SchemaRequest{}, &listResponse)
	if !listResponse.Schema.Attributes["namespace_code"].(datasourceschema.StringAttribute).Optional {
		t.Fatal("namespace_code filter must be optional")
	}
	dashboards := listResponse.Schema.Attributes["dashboards"].(datasourceschema.ListNestedAttribute)
	if !dashboards.NestedObject.Attributes["has_source_metrics"].(datasourceschema.BoolAttribute).Computed ||
		!dashboards.NestedObject.Attributes["service_code"].(datasourceschema.StringAttribute).Computed {
		t.Fatal("dashboard list fields must be computed")
	}
}

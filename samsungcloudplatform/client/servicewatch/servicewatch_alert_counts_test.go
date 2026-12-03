package servicewatch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestAlertCountRequests(t *testing.T) {
	for _, tc := range []struct {
		name       string
		evaluation types.Int32
		violation  types.Int32
		wantEval   *float64
		wantViol   *float64
	}{
		{name: "unknown counts", evaluation: types.Int32Unknown(), violation: types.Int32Unknown()},
		{name: "null counts", evaluation: types.Int32Null(), violation: types.Int32Null()},
		{name: "one omitted", evaluation: types.Int32Value(3), violation: types.Int32Unknown(), wantEval: float64Pointer(3)},
		{name: "explicit counts", evaluation: types.Int32Value(3), violation: types.Int32Value(2), wantEval: float64Pointer(3), wantViol: float64Pointer(2)},
		{name: "explicit zero is not omitted", evaluation: types.Int32Value(0), violation: types.Int32Value(0), wantEval: float64Pointer(0), wantViol: float64Pointer(0)},
	} {
		for _, method := range []string{http.MethodPost, http.MethodPatch} {
			t.Run(tc.name+"/"+method, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					handleAlertCountRequest(t, w, r, method, tc.wantEval, tc.wantViol)
				}))
				defer server.Close()
				client := NewClient(&scpsdk.Configuration{
					Endpoint: server.URL, Credentials: &scpsdk.Credentials{}, AllowSDKVersion: []string{"v1.6"},
					DisableVersionCheck: true, HTTPClient: server.Client(),
				})
				request := AlertResource{
					Name: types.StringValue("alert_test"), Level: types.StringValue("HIGH"),
					NamespaceId: types.StringValue("namespace"), MetricId: types.StringValue("metric"),
					Dimensions: types.ListNull(types.StringType), Period: types.Int32Value(60),
					Statistic: types.StringValue("AVG"), Operator: types.StringValue("GT"),
					EvaluationCount: tc.evaluation, ViolationCount: tc.violation,
					MissingDataOption: types.StringValue("IGNORE"), RecipientIds: types.ListNull(types.StringType),
					Tags: types.MapNull(types.StringType),
				}
				var err error
				if method == http.MethodPost {
					_, err = client.CreateAlert(context.Background(), request)
				} else {
					_, err = client.UpdateAlert(context.Background(), "alert-1", request)
				}
				if err != nil {
					t.Fatalf("execute alert request: %v", err)
				}
			})
		}
	}
}

func handleAlertCountRequest(t *testing.T, w http.ResponseWriter, r *http.Request, method string, wantEval, wantViol *float64) {
	t.Helper()
	if r.Method != method {
		t.Errorf("method = %s, want %s", r.Method, method)
	}
	var body map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Errorf("decode request: %v", err)
		return
	}
	for name, want := range map[string]*float64{"evaluation_count": wantEval, "violation_count": wantViol} {
		got, present := body[name]
		if (want == nil && present) || (want != nil && (!present || got != *want)) {
			t.Errorf("%s = %v, present = %v, want %v", name, got, present, want)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if method == http.MethodPost {
		fmt.Fprint(w, `{"id":"alert-1","created_at":"2026-11-20T00:00:00Z","created_by":"test"}`)
	} else {
		fmt.Fprint(w, `{"id":"alert-1","namespace_id":"namespace","metric_id":"metric","dimension":{"key":"resource_id","value":"sample"},"individual_items":[],"dimensions":[],"period":60,"statistic":"AVG","operator":"GT","level":"HIGH","modified_at":"2026-11-20T00:00:00Z","name":"alert_test"}`)
	}
}

func float64Pointer(value float64) *float64 {
	return &value
}

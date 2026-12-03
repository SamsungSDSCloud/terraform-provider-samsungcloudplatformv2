package servicewatch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	sdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/servicewatch/1.6"
)

func TestGetMetricsForwardsRequestAndAuthentication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/metrics" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		for header, want := range map[string]string{
			"Scp-API-Version": "servicewatch 1.6",
			"X-Auth-Token":    "Bearer test-token",
			"X-User-Id":       "test-user",
			"X-Project-Id":    "test-project",
		} {
			if got := r.Header.Get(header); got != want {
				t.Errorf("%s = %q, want %q", header, got, want)
			}
		}
		var body struct {
			MetricName string `json:"metric_name"`
			Namespaces []struct {
				Name       string     `json:"name"`
				Dimensions [][]string `json:"dimensions"`
			} `json:"namespaces"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode metric request: %v", err)
		} else if body.MetricName != "cpu" || len(body.Namespaces) != 1 ||
			body.Namespaces[0].Name != "compute" ||
			!reflect.DeepEqual(body.Namespaces[0].Dimensions, [][]string{{"resource_id"}}) {
			t.Errorf("unexpected metric request: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"count":0,"namespaces":[]}`)
	}))
	t.Cleanup(server.Close)
	client := NewClient(&scpsdk.Configuration{
		Endpoint: server.URL, Credentials: &scpsdk.Credentials{}, AllowSDKVersion: []string{"v1.6"},
		DisableVersionCheck: true, HTTPClient: server.Client(),
	})
	ctx := context.WithValue(context.Background(), sdk.ContextAPIKeys, map[string]sdk.APIKey{
		"keystone-auth-token": {Key: "test-token", Prefix: "Bearer"},
		"user-id":             {Key: "test-user"},
		"project-id":          {Key: "test-project"},
	})
	result, err := client.GetMetrics(ctx, "compute", "cpu", [][]string{{"resource_id"}})
	if err != nil {
		t.Fatalf("get metrics: %v", err)
	}
	if result == nil || result.Count != 0 || len(result.Namespaces) != 0 {
		t.Fatalf("unexpected metric response: %+v", result)
	}
}

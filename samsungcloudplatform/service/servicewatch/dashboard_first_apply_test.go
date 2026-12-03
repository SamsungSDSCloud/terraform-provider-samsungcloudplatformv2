package servicewatch_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestDashboardDetailOutputsOnFirstApply(t *testing.T) {
	var mu sync.Mutex
	created := false
	const detail = `{"id":"dashboard-1","name":"test_dashboard","favorite_enabled":false,"created_by":"test","created_at":"2026-11-20T00:00:00Z","share_type":"PRIVATE","type":"CUSTOM","product_name":"","resource_type":"","resource_name":"","resource_id":"","srn":"srn:test:dashboard","widgets":[]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			fmt.Fprint(w, `{"versions":[{"id":"v1.6","status":"CURRENT"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/dashboards":
			created = true
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, detail)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/dashboards/dashboard-1":
			if !created {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"detail":"not found"}`)
				return
			}
			fmt.Fprint(w, detail)
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/dashboards":
			created = false
			fmt.Fprint(w, `{"dashboard_names":["test_dashboard"]}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	config := fmt.Sprintf(`
provider "samsungcloudplatformv2" {
  auth_url = %q
  endpoint_override = %q
  access_key = "test-access"
  secret_key = "test-secret"
  default_region = "test-region"
  skip_version_check = true
}
resource "samsungcloudplatformv2_servicewatch_dashboard" "test" {
  name = "test_dashboard"
}
data "samsungcloudplatformv2_servicewatch_dashboard" "detail" {
  id = samsungcloudplatformv2_servicewatch_dashboard.test.id
}
output "read_back_name" { value = data.samsungcloudplatformv2_servicewatch_dashboard.detail.name }
output "read_back_type" { value = data.samsungcloudplatformv2_servicewatch_dashboard.detail.type }
output "read_back_share_type" { value = data.samsungcloudplatformv2_servicewatch_dashboard.detail.share_type }
output "read_back_srn" { value = data.samsungcloudplatformv2_servicewatch_dashboard.detail.srn }
`, server.URL, server.URL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"samsungcloudplatformv2": providerserver.NewProtocol6WithError(samsungcloudplatform.NewProvider("test")),
		},
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckOutput("read_back_name", "test_dashboard"),
				resource.TestCheckOutput("read_back_type", "CUSTOM"),
				resource.TestCheckOutput("read_back_share_type", "PRIVATE"),
				resource.TestCheckOutput("read_back_srn", "srn:test:dashboard"),
			),
		}},
	})
}

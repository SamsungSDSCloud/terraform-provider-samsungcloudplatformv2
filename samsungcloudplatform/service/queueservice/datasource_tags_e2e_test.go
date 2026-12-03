package queueservice_test

// The data source nests the queue under "queue" and filters by the top-level "tags" input:
// every given tag must exist on the queue with exactly the same value.
// When no queue matches (unknown id, or tags that do not match), the read ends without an error
// and "queue" stays null, as the development guide requires for singular data sources.

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func dsTagConfig(fb *fakeBackend, resourceTags, dataTags string) string {
	return fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "src" {
  name                          = "e2e-dstag"
  message_size                  = 200
  message_retention_period      = 4
  message_retention_period_unit = "day"
  %s
}

data "samsungcloudplatformv2_queueservice_queue" "src" {
  id = samsungcloudplatformv2_queueservice_queue.src.id
  %s
}
`, resourceTags, dataTags))
}

func TestE2E_DataSourceTagFilterMatch(t *testing.T) {
	fb := newE2E(t)
	d := "data." + queueType + ".src"
	resource.UnitTest(t, fb.testCase(resource.TestStep{
		Config: dsTagConfig(fb, `tags = { env = "dev", team = "q" }`, `tags = { env = "dev" }`),
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr(d, "tags.%", "1"),
			resource.TestCheckResourceAttr(d, "queue.tags.%", "2"),
			resource.TestCheckResourceAttr(d, "queue.tags.env", "dev"),
			resource.TestCheckResourceAttr(d, "queue.tags.team", "q"),
		),
	}))
}

func TestE2E_DataSourceTagFilterMismatch(t *testing.T) {
	fb := newE2E(t)
	resource.UnitTest(t, fb.testCase(resource.TestStep{
		Config:            dsTagConfig(fb, `tags = { env = "dev", team = "q" }`, `tags = { env = "prod" }`),
		ConfigStateChecks: dsQueueNull(),
	}))
}

func TestE2E_DataSourceTagFilterCaseSensitive(t *testing.T) {
	fb := newE2E(t)
	resource.UnitTest(t, fb.testCase(resource.TestStep{
		Config:            dsTagConfig(fb, `tags = { env = "dev", team = "q" }`, `tags = { env = "DEV" }`),
		ConfigStateChecks: dsQueueNull(),
	}))
}

func TestE2E_DataSourceNotFound(t *testing.T) {
	fb := newE2E(t)
	resource.UnitTest(t, fb.testCase(resource.TestStep{
		Config: fb.cfg(`
data "samsungcloudplatformv2_queueservice_queue" "src" {
  id = "0123456789abcdef0123456789abcdef"
}
`),
		ConfigStateChecks: dsQueueNull(),
	}))
}

// dsQueueNull checks that the read found nothing: no error, and "queue" is null.
func dsQueueNull() []statecheck.StateCheck {
	return []statecheck.StateCheck{
		statecheck.ExpectKnownValue("data."+queueType+".src", tfjsonpath.New("queue"), knownvalue.Null()),
	}
}

func TestE2E_DataSourceNoTags(t *testing.T) {
	fb := newE2E(t)
	d := "data." + queueType + ".src"
	config := dsTagConfig(fb, ``, ``)
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: config,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(d, "queue.tags.%", "0"),
			),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(d, tfjsonpath.New("tags"), knownvalue.Null()),
			},
		},
		resource.TestStep{
			Config:             config,
			PlanOnly:           true,
			ExpectNonEmptyPlan: false,
		},
	))
}

// The id is checked against the OpenAPI pattern of queue_id (^[0-9a-f]{32}$) at plan time.
func TestE2E_DataSourceIdPattern(t *testing.T) {
	fb := newE2E(t)
	resource.UnitTest(t, fb.testCase(resource.TestStep{
		Config: fb.cfg(`
data "samsungcloudplatformv2_queueservice_queue" "src" {
  id = "Q-123"
}
`),
		PlanOnly:    true,
		ExpectError: regexp.MustCompile(`must\s+be\s+a\s+32-character\s+lowercase\s+hexadecimal`),
	}))
}

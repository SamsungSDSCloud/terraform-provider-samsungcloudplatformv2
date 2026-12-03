package queueservice_test

// Attribute-level validators taken from the OpenAPI spec. Out-of-range values must be rejected at
// plan time (no create call), and the boundary values themselves must still be accepted.

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestE2E_ValidatorRejects(t *testing.T) {
	requireTerraform(t)
	t.Parallel()
	enc := fmt.Sprintf("encryption = {\n    id   = %q\n    name = %q\n  }\n  data_key_reuse_period_unit = \"minute\"", fakeKmsKeyID, fakeKmsKeyName)
	cases := []struct {
		name  string
		qname string
		extra string
		re    string
	}{
		{"name_short", "ab", ``, `string length must be between 3 and 64`},
		{"name_65", strings.Repeat("a", 65), ``, `string length must be between 3 and 64`},
		{"name_pattern", "Bad_Name", ``, `must start with a lowercase letter`},
		{"description_long", "e2e-desc", fmt.Sprintf("description = %q", strings.Repeat("a", 101)), `string length must be at most 100`},
		{"message_size_0", "e2e-ms0", `message_size = 0`, `value must be between 1 and 256`},
		{"message_size_257", "e2e-ms257", `message_size = 257`, `value must be between 1 and 256`},
		{"retention_0", "e2e-ret0", `message_retention_period = 0`, `value must be between 1 and 1209600`},
		{"retention_1209601", "e2e-ret1", `message_retention_period = 1209601`, `value must be between 1 and 1209600`},
		{"data_key_1441", "e2e-dk1441", enc + "\n  data_key_reuse_period = 1441", `value must be between 1 and 1440`},
		{"visibility_minus1", "e2e-vtm", "visibility_timeout = -1\n  visibility_timeout_unit = \"second\"", `value must be between 0 and 43200`},
		{"delay_minus1", "e2e-delaym", "delivery_delay = -1\n  delivery_delay_unit = \"second\"", `value must be between 0 and 900`},
		{"wait_minus1", "e2e-waitm", `receive_message_wait_time_seconds = -1`, `value must be between 0 and 20`},
		{"max_receive_0", "e2e-mrc0", "redrive_policy = {\n    dead_letter_target_srn = \"srn:e2e::acct:region::queueservice:queue/dlq\"\n    max_receive_count      = 0\n  }", `value must be between 1 and 10`},
		{"data_key_0", "e2e-dk0", enc + "\n  data_key_reuse_period = 0", `value must be between 1 and 1440`},
		{"visibility_43201", "e2e-vt", "visibility_timeout = 43201\n  visibility_timeout_unit = \"second\"", `value must be between 0 and 43200`},
		{"delay_901", "e2e-delay", "delivery_delay = 901\n  delivery_delay_unit = \"second\"", `value must be between 0 and 900`},
		{"wait_21", "e2e-wait", `receive_message_wait_time_seconds = 21`, `value must be between 0 and 20`},
		{"max_receive_11", "e2e-mrc", "redrive_policy = {\n    dead_letter_target_srn = \"srn:e2e::acct:region::queueservice:queue/dlq\"\n    max_receive_count      = 11\n  }", `value must be between 1 and 10`},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fb := newFakeBackend(t)
			// Defaults first; a case's own line comes later and an overridden attribute is dropped from the defaults.
			size, ret := "message_size = 256", "message_retention_period = 4"
			if strings.HasPrefix(tc.extra, "message_size") {
				size = ""
			}
			if strings.HasPrefix(tc.extra, "message_retention_period") {
				ret = ""
			}
			resource.UnitTest(t, fb.testCase(
				resource.TestStep{
					Config: fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "bad" {
  name                          = %q
  %s
  %s
  message_retention_period_unit = "day"
  %s
}
`, tc.qname, size, ret, tc.extra)),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tc.re),
				},
			))
			if n := len(fb.callsSince(0, "POST", `^/v1/queues$`)); n != 0 {
				t.Errorf("%s: should be blocked at plan time, but create was called %d times", tc.name, n)
			}
		})
	}
}

func TestE2E_ValidatorBoundsAccepted(t *testing.T) {
	fb := newE2E(t)
	resource.UnitTest(t, fb.testCase(
		resource.TestStep{
			Config: fb.cfg(fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "edge" {
  name                              = "abc"
  message_size                      = 1
  message_retention_period          = 1209600
  message_retention_period_unit     = "second"
  visibility_timeout                = 0
  visibility_timeout_unit           = "second"
  delivery_delay                    = 0
  delivery_delay_unit               = "second"
  receive_message_wait_time_seconds = 20
}

resource "samsungcloudplatformv2_queueservice_queue" "edge_max" {
  name                              = %q
  message_size                      = 256
  message_retention_period          = 1
  message_retention_period_unit     = "minute"
  visibility_timeout                = 43200
  visibility_timeout_unit           = "second"
  delivery_delay                    = 900
  delivery_delay_unit               = "second"
  receive_message_wait_time_seconds = 0
}

resource "samsungcloudplatformv2_queueservice_queue" "edge_dk_min" {
  name                          = "e2e-dkmin"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  encryption = {
    id   = %q
    name = %q
  }
  data_key_reuse_period      = 1
  data_key_reuse_period_unit = "hour"
}

resource "samsungcloudplatformv2_queueservice_queue" "edge_dk_max" {
  name                          = "e2e-dkmax"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  encryption = {
    id   = %q
    name = %q
  }
  data_key_reuse_period      = 1440
  data_key_reuse_period_unit = "minute"
}

resource "samsungcloudplatformv2_queueservice_queue" "dlq" {
  name                          = "e2e-dlq"
  message_size                  = 256
  message_retention_period      = 14
  message_retention_period_unit = "day"
  redrive_allow_policy = {
    redrive_permission = "allowAll"
  }
}

resource "samsungcloudplatformv2_queueservice_queue" "edge_mrc_min" {
  name                          = "e2e-mrcmin"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  redrive_policy = {
    dead_letter_target_srn = samsungcloudplatformv2_queueservice_queue.dlq.queue_srn
    max_receive_count      = 1
  }
}

resource "samsungcloudplatformv2_queueservice_queue" "edge_mrc_max" {
  name                          = "e2e-mrcmax"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  redrive_policy = {
    dead_letter_target_srn = samsungcloudplatformv2_queueservice_queue.dlq.queue_srn
    max_receive_count      = 10
  }
}

resource "samsungcloudplatformv2_queueservice_queue" "edge_name64" {
  name                          = %q
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
}
`, strings.Repeat("b", 64), fakeKmsKeyID, fakeKmsKeyName, fakeKmsKeyID, fakeKmsKeyName, strings.Repeat("a", 64))),
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(addr("edge"), "name", "abc"),
				resource.TestCheckResourceAttr(addr("edge_max"), "name", strings.Repeat("b", 64)),
				resource.TestCheckResourceAttr(addr("edge_name64"), "name", strings.Repeat("a", 64)),
				resource.TestCheckResourceAttr(addr("edge_dk_min"), "data_key_reuse_period", "1"),
				resource.TestCheckResourceAttr(addr("edge_dk_max"), "data_key_reuse_period", "1440"),
				resource.TestCheckResourceAttr(addr("edge_mrc_min"), "redrive_policy.max_receive_count", "1"),
				resource.TestCheckResourceAttr(addr("edge_mrc_max"), "redrive_policy.max_receive_count", "10"),
				resource.TestCheckResourceAttr(addr("edge_max"), "visibility_timeout", "43200"),
				resource.TestCheckResourceAttr(addr("edge_max"), "delivery_delay", "900"),
			),
		},
	))
}

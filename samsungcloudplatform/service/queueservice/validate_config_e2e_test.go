package queueservice_test

// ValidateConfig rules that need more than one attribute or every element of a set. They follow the
// development guide: a constraint that can be judged from the input alone is rejected at plan time.
//   - Unit-dependent ranges: the bounds the API applies per unit.
//   - allow_ip_access: an IP or a CIDR, excluding the ranges the API does not accept.
//   - allow_ip_access = [] and an explicit denyAll redrive_allow_policy mean the same as omitting them.
//     The backend cannot tell them apart, so import could not restore them; they are rejected to keep
//     "import, then no changes".

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func validateConfigQueue(name, body string) string {
	return fmt.Sprintf(`
resource "samsungcloudplatformv2_queueservice_queue" "v" {
  name         = %q
  message_size = 256
  %s
}
`, name, body)
}

const dayRetention = "message_retention_period = 4\n  message_retention_period_unit = \"day\""

func TestE2E_ValidateConfigRejects(t *testing.T) {
	requireTerraform(t)
	t.Parallel()
	enc := fmt.Sprintf("encryption = {\n    id   = %q\n    name = %q\n  }", fakeKmsKeyID, fakeKmsKeyName)
	retention := func(v int, unit string) string {
		return fmt.Sprintf("message_retention_period = %d\n  message_retention_period_unit = %q", v, unit)
	}
	cases := []struct {
		name string
		body string
		re   string
	}{
		{"retention_59_second", retention(59, "second"), `between 60 and 1209600 when message_retention_period_unit is "second"`},
		{"retention_20161_minute", retention(20161, "minute"), `between 1 and 20160 when message_retention_period_unit is "minute"`},
		{"retention_337_hour", retention(337, "hour"), `between 1 and 336 when message_retention_period_unit is "hour"`},
		{"retention_15_day", retention(15, "day"), `between 1 and 14 when message_retention_period_unit is "day"`},
		{"visibility_721_minute", dayRetention + "\n  visibility_timeout = 721\n  visibility_timeout_unit = \"minute\"", `between 0 and 720 when visibility_timeout_unit is "minute"`},
		{"visibility_13_hour", dayRetention + "\n  visibility_timeout = 13\n  visibility_timeout_unit = \"hour\"", `between 0 and 12 when visibility_timeout_unit is "hour"`},
		{"delay_16_minute", dayRetention + "\n  delivery_delay = 16\n  delivery_delay_unit = \"minute\"", `between 0 and 15 when delivery_delay_unit is "minute"`},
		{"data_key_4_minute", dayRetention + "\n  " + enc + "\n  data_key_reuse_period = 4\n  data_key_reuse_period_unit = \"minute\"", `between 5 and 1440 when data_key_reuse_period_unit is "minute"`},
		{"data_key_25_hour", dayRetention + "\n  " + enc + "\n  data_key_reuse_period = 25\n  data_key_reuse_period_unit = \"hour\"", `between 1 and 24 when data_key_reuse_period_unit is "hour"`},
		{"acl_empty", dayRetention + "\n  allow_ip_access = []", `omit allow_ip_access`},
		{"acl_not_cidr", dayRetention + "\n  allow_ip_access = [\"10.0.0.1/33\"]", `not a valid IP address or CIDR`},
		{"acl_garbage", dayRetention + "\n  allow_ip_access = [\"not-an-ip\"]", `not a valid IP address or CIDR`},
		{"acl_all_v4", dayRetention + "\n  allow_ip_access = [\"0.0.0.0/0\"]", `is not allowed in allow_ip_access`},
		{"acl_all_v6", dayRetention + "\n  allow_ip_access = [\"::/0\"]", `is not allowed in allow_ip_access`},
		{"acl_loopback_ip", dayRetention + "\n  allow_ip_access = [\"127.0.0.1\"]", `is not allowed in allow_ip_access`},
		{"acl_loopback_32", dayRetention + "\n  allow_ip_access = [\"127.0.0.1/32\"]", `is not allowed in allow_ip_access`},
		{"acl_loopback_net", dayRetention + "\n  allow_ip_access = [\"127.0.0.0/8\"]", `is not allowed in allow_ip_access`},
		{"acl_contains_loopback", dayRetention + "\n  allow_ip_access = [\"64.0.0.0/2\"]", `is not allowed in allow_ip_access`},
		{"acl_loopback_v6", dayRetention + "\n  allow_ip_access = [\"::1\"]", `is not allowed in allow_ip_access`},
		{"acl_one_bad_among_good", dayRetention + "\n  allow_ip_access = [\"192.168.10.1/32\", \"127.0.0.1/32\"]", `is not allowed in allow_ip_access`},
		{"redrive_allow_deny_all", dayRetention + "\n  redrive_allow_policy = {\n    redrive_permission = \"denyAll\"\n  }", `omit redrive_allow_policy`},
	}
	// Queue names are neutral numbers: a word from the config (e.g. "allowed" in a name) would also appear
	// in terraform's plan output and make ExpectError match falsely.
	for i, tc := range cases {
		i, tc := i, tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fb := newFakeBackend(t)
			resource.UnitTest(t, fb.testCase(resource.TestStep{
				Config:   fb.cfg(validateConfigQueue(fmt.Sprintf("e2e-vc%02d", i), tc.body)),
				PlanOnly: true,
				// terraform wraps long diagnostics, so a space in the pattern matches any whitespace.
				ExpectError: regexp.MustCompile(strings.ReplaceAll(tc.re, " ", `\s+`)),
			}))
			if n := len(fb.callsSince(0, "POST", `^/v1/queues$`)); n != 0 {
				t.Errorf("%s: should be blocked at plan time, but create was called %d times", tc.name, n)
			}
		})
	}
}

// The boundary of every unit range and the IP forms the backend accepts must still be accepted.
func TestE2E_ValidateConfigBoundsAccepted(t *testing.T) {
	requireTerraform(t)
	t.Parallel()
	enc := fmt.Sprintf("encryption = {\n    id   = %q\n    name = %q\n  }", fakeKmsKeyID, fakeKmsKeyName)
	cases := []struct{ name, body string }{
		{"retention_60_second", "message_retention_period = 60\n  message_retention_period_unit = \"second\""},
		{"retention_20160_minute", "message_retention_period = 20160\n  message_retention_period_unit = \"minute\""},
		{"retention_336_hour", "message_retention_period = 336\n  message_retention_period_unit = \"hour\""},
		{"retention_14_day", "message_retention_period = 14\n  message_retention_period_unit = \"day\""},
		{"visibility_720_minute", dayRetention + "\n  visibility_timeout = 720\n  visibility_timeout_unit = \"minute\""},
		{"visibility_12_hour", dayRetention + "\n  visibility_timeout = 12\n  visibility_timeout_unit = \"hour\""},
		{"delay_15_minute", dayRetention + "\n  delivery_delay = 15\n  delivery_delay_unit = \"minute\""},
		{"data_key_5_minute", dayRetention + "\n  " + enc + "\n  data_key_reuse_period = 5\n  data_key_reuse_period_unit = \"minute\""},
		{"data_key_24_hour", dayRetention + "\n  " + enc + "\n  data_key_reuse_period = 24\n  data_key_reuse_period_unit = \"hour\""},
		// Plain IP (read as a single host), host bits in a CIDR, another address in 127.0.0.0/8, IPv6.
		{"acl_forms", dayRetention + "\n  allow_ip_access = [\"192.168.10.1\", \"10.0.0.5/24\", \"127.0.0.2/32\", \"2001:db8::/32\"]"},
		// The backend checks that every source SRN is a queue in this account and region, so the source is a real queue.
		{"redrive_allow_by_queue", dayRetention + "\n  redrive_allow_policy = {\n    redrive_permission = \"byQueue\"\n    source_queue_srns  = [samsungcloudplatformv2_queueservice_queue.src.queue_srn]\n  }"},
	}
	// Another resource a case refers to, appended to its config.
	extra := map[string]string{
		"redrive_allow_by_queue": `
resource "samsungcloudplatformv2_queueservice_queue" "src" {
  name                          = "e2e-src"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
}
`,
	}
	for i, tc := range cases {
		i, tc := i, tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fb := newFakeBackend(t)
			// Applied, not just planned: the development guide keeps ExpectNonEmptyPlan for drift tests only,
			// and the apply also checks that the plan right after it is empty.
			resource.UnitTest(t, fb.testCase(resource.TestStep{
				Config: fb.cfg(validateConfigQueue(fmt.Sprintf("e2e-ok%02d", i), tc.body) + extra[tc.name]),
			}))
		})
	}
}

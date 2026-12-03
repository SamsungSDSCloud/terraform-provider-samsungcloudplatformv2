package queueservice_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const deleteTagsConfig = `
resource "samsungcloudplatformv2_queueservice_queue" "dt" {
  name                          = "e2e-deltags"
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  tags = {
    env  = "dt"
    team = "queue"
  }
}
`

// Destroy deletes the queue's tags in ResourceManager before the queue itself.
func TestE2E_DeleteRemovesTags(t *testing.T) {
	fb := newE2E(t)
	a := addr("dt")
	var id string
	tc := fb.testCase(resource.TestStep{
		Config: fb.cfg(deleteTagsConfig),
		Check: func(s *terraform.State) error {
			id = s.RootModule().Resources[a].Primary.ID
			return fb.checkTags("e2e-deltags", map[string]string{"env": "dt", "team": "queue"})(s)
		},
	})
	tc.CheckDestroy = func(s *terraform.State) error {
		if err := fb.checkNoQueues(s); err != nil {
			return err
		}
		tagDeletes := fb.callsSince(0, http.MethodDelete, "^/v1/tags/")
		if len(tagDeletes) != 1 {
			return fmt.Errorf("tag DELETE calls = %d, want 1", len(tagDeletes))
		}
		if got := fb.tagsOf(id); len(got) != 0 {
			return fmt.Errorf("tags remain after destroy: %v", got)
		}
		fb.mu.Lock()
		defer fb.mu.Unlock()
		tagIdx, queueIdx := -1, -1
		for i, c := range fb.calls {
			if c.method != http.MethodDelete {
				continue
			}
			if tagIdx < 0 && len(c.path) >= 9 && c.path[:9] == "/v1/tags/" {
				tagIdx = i
			}
			if queueIdx < 0 && len(c.path) >= 11 && c.path[:11] == "/v1/queues/" {
				queueIdx = i
			}
		}
		if tagIdx < 0 || queueIdx < 0 || tagIdx > queueIdx {
			return fmt.Errorf("tag DELETE (call %d) must come before queue DELETE (call %d)", tagIdx, queueIdx)
		}
		return nil
	}
	resource.UnitTest(t, tc)
}

// A failed tag deletion only warns; the queue is still deleted and destroy succeeds.
func TestE2E_DeleteSucceedsWhenTagDeleteFails(t *testing.T) {
	fb := newE2E(t)
	fb.set(func(fb *fakeBackend) { fb.failTagDelete = http.StatusInternalServerError })
	tc := fb.testCase(resource.TestStep{Config: fb.cfg(deleteTagsConfig)})
	inner := tc.CheckDestroy
	tc.CheckDestroy = func(s *terraform.State) error {
		if err := inner(s); err != nil {
			return err
		}
		if n := len(fb.callsSince(0, http.MethodDelete, "^/v1/queues/")); n != 1 {
			return fmt.Errorf("queue DELETE calls = %d, want 1", n)
		}
		if n := len(fb.callsSince(0, http.MethodDelete, "^/v1/tags/")); n != 1 {
			return fmt.Errorf("tag DELETE calls = %d, want 1", n)
		}
		return nil
	}
	resource.UnitTest(t, tc)
}

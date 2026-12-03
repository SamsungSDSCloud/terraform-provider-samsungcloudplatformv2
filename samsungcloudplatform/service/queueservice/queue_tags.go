package queueservice

import (
	"context"
	"fmt"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Seams over the shared tag helpers. Tests replace them; production uses the shared ones.
var (
	getTagsFn    = tag.GetTags
	updateTagsFn = tag.UpdateTags
	tagSRNFn     = tag.GetSRN
	deleteTagsFn = func(ctx context.Context, clients *client.SCPClient, srn string) error {
		return clients.ResourceManager.DeleteResourceTags(ctx, srn)
	}
)

// The shared tag.GetTags iterates the ResourceManager response before checking the error,
// so a 5xx, timeout or 403 dereferences a nil response and
// panics the provider. The shared helper is left unchanged here; recoverTagPanic turns
// such a panic into an error so callers can report a diagnostic instead of crashing.
func recoverTagPanic(op, queueId string, err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("%s tags of queue %s in ResourceManager failed (shared tag helper panicked): %v", op, queueId, r)
	}
}

// getQueueTags reads the queue's tags from ResourceManager.
func getQueueTags(clients *client.SCPClient, queueId string) (tags types.Map, err error) {
	defer recoverTagPanic("reading", queueId, &err)
	tags, err = getTagsFn(clients, tagServiceName, tagResourceType, queueId, false)
	if err != nil {
		return types.Map{}, fmt.Errorf("reading tags of queue %s from ResourceManager: %w", queueId, err)
	}
	return tags, nil
}

// updateQueueTags replaces the queue's tags in ResourceManager.
func updateQueueTags(clients *client.SCPClient, queueId string, elements map[string]attr.Value) (err error) {
	defer recoverTagPanic("updating", queueId, &err)
	if _, err = updateTagsFn(clients, tagServiceName, tagResourceType, queueId, elements, false); err != nil {
		return fmt.Errorf("updating tags of queue %s in ResourceManager: %w", queueId, err)
	}
	return nil
}

// deleteQueueTags removes the queue's tags from ResourceManager. A 404 means there is nothing
// to delete and counts as success. The shared ResourceManager client returns no HTTP status, so the
// development guide's check is used: the SDK error text starts with the status line (e.g. "404 Not Found").
func deleteQueueTags(ctx context.Context, clients *client.SCPClient, queueId string) (err error) {
	defer recoverTagPanic("deleting", queueId, &err)
	srn, err := tagSRNFn(clients, tagServiceName, tagResourceType, queueId, false)
	if err != nil {
		return fmt.Errorf("building the tag SRN of queue %s: %w", queueId, err)
	}
	if err = deleteTagsFn(ctx, clients, srn); err != nil {
		if strings.HasPrefix(err.Error(), "404") {
			return nil
		}
		return fmt.Errorf("deleting tags of queue %s in ResourceManager: %w", queueId, err)
	}
	return nil
}

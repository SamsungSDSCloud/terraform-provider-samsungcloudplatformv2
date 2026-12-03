package kms

import "context"

// IsManagedKey verifies the key with the structured managed-key endpoint when
// the transit response cannot decode an SCP-managed key's current_version.
func (client *Client) IsManagedKey(ctx context.Context, keyID string) bool {
	key, _, err := client.sdkClient1d5.KmsV1ManagedKmsTransitConsoleApiAPI.ShowManagedKey(ctx, keyID).Execute()
	return err == nil && key != nil && key.GetKey().Id == keyID
}

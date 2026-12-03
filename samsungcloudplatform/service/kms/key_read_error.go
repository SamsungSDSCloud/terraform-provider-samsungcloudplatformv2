package kms

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// readError handles KMS responses that need a second, structured lookup before
// reporting the error. It returns true only when it added a diagnostic.
func (r *kmsKey) readError(ctx context.Context, keyID string, err error, diagnostics *diag.Diagnostics) bool {
	if !isManagedKeyDecodeError(err) || !r.client.IsManagedKey(ctx, keyID) {
		return false
	}
	diagnostics.AddError("SCP-managed KMS key",
		fmt.Sprintf("Key %s is managed by an SCP service (managed_type = scp). Terraform cannot manage or import it.", keyID))
	return true
}

func isManagedKeyDecodeError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "cannot unmarshal string into Go struct field") &&
		strings.Contains(err.Error(), "current_version")
}

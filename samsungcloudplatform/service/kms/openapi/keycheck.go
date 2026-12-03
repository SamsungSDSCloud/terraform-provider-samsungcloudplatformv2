package openapi

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
)

// cipherPurposes are the key purposes whose keys encrypt and decrypt. The server limits data
// plane calls by purpose: ecdsa-p256 keys only sign and verify, hmac keys only compute and verify HMACs
// (scp-security kms_openapi_service, purpose checks of encrypt and decrypt).
var cipherPurposes = map[string]bool{"aes256-gcm96": true, "rsa-2048": true, "aria": true}

// errKeyNotFound marks a key_id that KMS does not know (deleted, or never existed).
var errKeyNotFound = errors.New("KMS key not found")
var errCatalogUnavailable = errors.New("KMS endpoint catalog unavailable")
var errUnexpectedKeyLookupPanic = errors.New("unexpected KMS key lookup panic")

// checkCipherKey reports, before an encrypt or decrypt call, why the key cannot serve it. The
// server answers a key that is not Active with 404 "No active key" and a wrong purpose with 400,
// neither of which names the cause (scp-security kms_key_detail_repository
// get_entity_by_id_state_active_query, kms_openapi_service). Reading the key needs kms:ShowKms,
// which encrypt and decrypt do not (scp-security transit_console_controller show_key,
// kms_openapi_controller): when showKey fails for another reason than a missing key, the check is
// skipped and the call goes to the server as it is. An unexpected SDK panic is an error.
func checkCipherKey(ctx context.Context, c *kms.Client, keyId string) error {
	state, purpose, err := safeKeySnapshot(ctx, c, keyId)
	if err != nil {
		if errors.Is(err, errUnexpectedKeyLookupPanic) {
			return err
		}
		if kms.IsNotFound(err) {
			return fmt.Errorf("%w: %s", errKeyNotFound, keyId)
		}
		return nil
	}
	return cipherKeyProblem(keyId, state, purpose)
}

func cipherKeyProblem(keyId, state, purpose string) error {
	if state != "Active" {
		return fmt.Errorf("KMS key %s is %s; encryption and decryption need an Active key", keyId, state)
	}
	if !cipherPurposes[purpose] {
		return fmt.Errorf("KMS key %s has purpose %s, which cannot encrypt or decrypt; use an aes256-gcm96, rsa-2048 or aria key", keyId, purpose)
	}
	return nil
}

// safeKeySnapshot handles the merged SDK nil-response panic in Catalog.GetEndpoint after
// exhausted endpoint retries. Other panics remain errors so they cannot silently bypass validation.
func safeKeySnapshot(ctx context.Context, c *kms.Client, keyId string) (state, purpose string, err error) {
	defer func() {
		if p := recover(); p != nil {
			if catalogRetryPanic(p, debug.Stack()) {
				err = fmt.Errorf("%w: %v", errCatalogUnavailable, p)
			} else {
				err = fmt.Errorf("%w: %v", errUnexpectedKeyLookupPanic, p)
			}
		}
	}()
	data, err := c.GetKey(ctx, keyId)
	if err != nil {
		return "", "", err
	}
	return data.Key.GetState(), data.Key.Purpose, nil
}

// catalogRetryPanic matches the SDK dereference of a nil response after exhausted retries:
// a nil pointer runtime error raised directly in the SDK client/catalog.go Catalog.GetEndpoint
// frame. Source lines are not used because the pinned SDK follows development. Any other
// panic kind or location still fails the lookup so it cannot bypass plan validation.
func catalogRetryPanic(p any, stack []byte) bool {
	problem, ok := p.(runtime.Error)
	if !ok || !strings.Contains(problem.Error(), "nil pointer dereference") {
		return false
	}
	text := string(stack)
	start := strings.Index(text, "\npanic(")
	if start < 0 {
		return false
	}
	lines := strings.Split(text[start+1:], "\n")
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if line == "" || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "runtime.") {
			continue
		}
		// The first non-runtime frame after panic is where the dereference happened.
		return strings.Contains(line, "/client.(*Catalog).GetEndpoint(") && i+1 < len(lines) &&
			strings.Contains(lines[i+1], "/client/catalog.go:")
	}
	return false
}

package openapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
)

// KMS-024, KMS-054: encryption and decryption need an Active key of a purpose that encrypts.
func TestCipherKeyProblem(t *testing.T) {
	cases := []struct {
		state, purpose, want string
	}{
		{"Active", "aes256-gcm96", ""},
		{"Active", "rsa-2048", ""},
		{"Active", "aria", ""},
		{"Stop", "aes256-gcm96", "is Stop"},
		{"To_Be_Terminated", "aes256-gcm96", "is To_Be_Terminated"},
		{"Active", "hmac", "purpose hmac"},
		{"Active", "ecdsa-p256", "purpose ecdsa-p256"},
	}
	for _, c := range cases {
		err := cipherKeyProblem("key-1", c.state, c.purpose)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s %s: unexpected error %v", c.state, c.purpose, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s %s: error %v, want %q", c.state, c.purpose, err, c.want)
		}
	}
}

// The pre-check needs kms:ShowKms, which encrypt and decrypt do not: a refused showKey must not
// block the call, even if its error text mentions 404; a real HTTP 404 is reported.
func TestCheckCipherKeyWithoutShowPermission(t *testing.T) {
	for status, wantErr := range map[int]bool{http.StatusForbidden: false, http.StatusNotFound: true, http.StatusInternalServerError: false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"errors":[{"code":"x","detail":"refused (unrelated 404 marker)"}]}`))
		}))
		c := kms.NewClient(&scpsdk.Configuration{
			Endpoint: server.URL, AllowSDKVersion: []string{"v1.5"}, DisableVersionCheck: true,
			Credentials: &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"}, HTTPClient: server.Client(), DefaultHeader: map[string]string{},
		})
		err := checkCipherKey(context.Background(), c, "key-1")
		server.Close()
		if (err != nil) != wantErr || (wantErr && !errors.Is(err, errKeyNotFound)) {
			t.Errorf("showKey %d: error %v, want error %v", status, err, wantErr)
		}
	}
}

// Only a nil dereference raised in the SDK Catalog.GetEndpoint frame may skip the plan lookup.
func TestCatalogRetryPanic(t *testing.T) {
	nilDeref := func() (p any) {
		defer func() { p = recover() }()
		var m map[string]*int
		_ = *m["x"]
		return nil
	}()
	frame := func(fn, file string) []byte {
		return []byte("goroutine 1 [running]:\nruntime/debug.Stack()\n\t/go/src/runtime/debug/stack.go:26 +0x5e\n" +
			"panic({0x1, 0x2})\n\t/go/src/runtime/panic.go:791 +0x132\nruntime.panicmem(...)\n" +
			"\t/go/src/runtime/panic.go:262\nruntime.sigpanic()\n\t/go/src/runtime/signal_unix.go:925 +0x359\n" +
			fn + "\n\t" + file + " +0x1\n")
	}
	sdk := "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client.(*Catalog).GetEndpoint(0x1, {0x2, 0x3})"
	if !catalogRetryPanic(nilDeref, frame(sdk, "/sdk/client/catalog.go:272")) {
		t.Fatal("SDK catalog retry nil dereference must be treated as unreachable")
	}
	for name, c := range map[string]struct {
		p     any
		stack []byte
	}{
		"other kind":     {errors.New("boom"), frame(sdk, "/sdk/client/catalog.go:272")},
		"other function": {nilDeref, frame("github.com/x/client.(*Catalog).GetEndpointList(0x1)", "/sdk/client/catalog.go:180")},
		"other file":     {nilDeref, frame(sdk, "/sdk/client/other.go:272")},
		"provider frame": {nilDeref, frame("github.com/x/samsungcloudplatform/client/kms.(*Client).GetKey(0x0)", "/p/kms.go:10")},
		"no panic frame": {nilDeref, []byte("client.(*Catalog).GetEndpoint\n/client/catalog.go:272 +0x1")},
	} {
		if catalogRetryPanic(c.p, c.stack) {
			t.Fatalf("%s: unexpected panic incorrectly skipped", name)
		}
	}
}

// An unexpected GetKey panic must fail the lookup rather than bypass purpose validation.
func TestCheckCipherKeyReportsUnexpectedPanic(t *testing.T) {
	problem := checkCipherKey(context.Background(), nil, "key-1")
	if !errors.Is(problem, errUnexpectedKeyLookupPanic) {
		t.Fatalf("unexpected panic: problem = %v", problem)
	}
}

// The merged SDK returns a nil response after four 503 catalog attempts and panics while
// reading its status. The optional lookup must recover at the actual SDK call boundary.
func TestCatalogRetryExhaustionFallsBack(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/endpoints" {
			t.Errorf("unexpected catalog path %s", r.URL.Path)
		}
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	c := kms.NewClient(&scpsdk.Configuration{
		AuthUrl: server.URL, AllowSDKVersion: []string{"v1.5"}, DisableVersionCheck: true,
		Credentials:   &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"},
		DefaultHeader: map[string]string{},
	})
	if _, _, err := safeKeySnapshot(context.Background(), c, "key-1"); !errors.Is(err, errCatalogUnavailable) {
		t.Fatalf("catalog retry exhaustion: got %v, want catalog unavailable", err)
	}
	if err := checkCipherKey(context.Background(), c, "key-1"); err != nil {
		t.Fatalf("apply pre-check must defer to encrypt endpoint: %v", err)
	}
	if got := attempts.Load(); got < 8 {
		t.Fatalf("catalog requests %d, want at least 8 across two exhausted retries", got)
	}
}

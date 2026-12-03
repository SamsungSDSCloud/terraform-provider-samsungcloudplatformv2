package kms

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
)

// Encrypt sends the plaintext base64-encoded, and Decrypt decodes the plaintext KMS returns.
func TestEncryptDecryptBase64(t *testing.T) {
	const plaintext = "비밀 password"
	var sent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/kms/openapi/encrypt/key-1":
			sent = body["plaintext"]
			_, _ = w.Write([]byte(`{"ciphertext":"vault:v1:abc","key_version":3}`))
		case "/v1/kms/openapi/decrypt/key-1":
			if body["ciphertext"] != "vault:v1:abc" {
				t.Errorf("decrypt got ciphertext %q", body["ciphertext"])
			}
			_, _ = w.Write([]byte(`{"plaintext":"` + base64.StdEncoding.EncodeToString([]byte(plaintext)) + `"}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := NewClient(&scpsdk.Configuration{
		Endpoint:            server.URL,
		AllowSDKVersion:     []string{"v1.5"},
		DisableVersionCheck: true,
		Credentials:         &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"},
		HTTPClient:          server.Client(),
		DefaultHeader:       map[string]string{},
	})

	encrypted, err := client.Encrypt(context.Background(), "key-1", plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if sent != base64.StdEncoding.EncodeToString([]byte(plaintext)) {
		t.Fatalf("encrypt sent %q, want the base64 of the plaintext", sent)
	}
	if encrypted.Ciphertext != "vault:v1:abc" || encrypted.KeyVersion != 3 {
		t.Fatalf("unexpected encrypt response: %#v", encrypted)
	}

	decrypted, err := client.Decrypt(context.Background(), "key-1", encrypted.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	if decrypted != plaintext {
		t.Fatalf("decrypt returned %q, want %q", decrypted, plaintext)
	}
}

func TestEncryptDecryptErrorsDoNotExposeSecretMaterial(t *testing.T) {
	const secret = "plaintext-must-not-appear-in-diagnostics"
	for _, status := range []int{http.StatusForbidden, http.StatusOK} {
		for _, operation := range []string{"encrypt", "decrypt"} {
			t.Run(operation+"/"+http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if status == http.StatusOK {
					// A successful HTTP response can still fail SDK decoding.
					_, _ = w.Write([]byte(`{"unexpected":"` + secret + `"`))
				} else {
					_, _ = w.Write([]byte(`{"errors":[{"detail":"` + secret + `"}]}`))
				}
			}))
			defer server.Close()

			client := NewClient(&scpsdk.Configuration{
				Endpoint: server.URL, AllowSDKVersion: []string{"v1.5"}, DisableVersionCheck: true,
				Credentials: &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"},
				HTTPClient: server.Client(), DefaultHeader: map[string]string{},
			})
			var err error
			if operation == "encrypt" {
				_, err = client.Encrypt(context.Background(), "key-1", secret)
			} else {
				_, err = client.Decrypt(context.Background(), "key-1", secret)
			}
			if err == nil {
				t.Fatal("expected SDK failure")
			}
			safe, ok := err.(*OpenAPIRequestError)
			if !ok {
				t.Fatalf("error must be sanitized: %T", err)
			}
			// The SDK may return no HTTP response when decoding a malformed 200 body.
			// A non-2xx response must retain its status; neither path may echo input.
			if (status != http.StatusOK && safe.StatusCode != status) ||
				(status == http.StatusOK && safe.StatusCode != 0 && safe.StatusCode != status) ||
				strings.Contains(safe.Error(), secret) {
				t.Fatalf("error must retain available status without secret material: %T %v", err, err)
			}
		})
		}
	}
}

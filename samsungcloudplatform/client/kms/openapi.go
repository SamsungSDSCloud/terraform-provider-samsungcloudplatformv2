package kms

// KMS OpenAPI (data plane) calls used by the kms_ciphertext and kms_secrets types.
// Owned by the KMS extension bundle: provider-gen writes this file from the bundle and
// records its checksum and the Client.Encrypt/Client.Decrypt declarations in
// samsungcloudplatform/service/kms/.provider-gen.lock. Edit the bundle source, not this file.

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"

	kms1d5 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/kms/1.5"
)

// Encrypt encrypts plaintext with the current version of the key. The API takes
// base64, so the plaintext is encoded here.
func (client *Client) Encrypt(ctx context.Context, keyId string, plaintext string) (*kms1d5.EncryptResponse, error) {
	req := client.sdkClient1d5.KmsV1KmsOpenApiAPI.EncryptData(ctx, keyId)

	req = req.EncryptRequest(kms1d5.EncryptRequest{
		Plaintext: base64.StdEncoding.EncodeToString([]byte(plaintext)),
	})

	response, httpResponse, err := req.Execute()
	if err != nil {
		return nil, openAPIError("EncryptData", httpResponse, err)
	}
	if response == nil {
		return nil, &OpenAPIRequestError{Operation: "EncryptData"}
	}
	return response, nil
}

// Decrypt decrypts ciphertext produced by Encrypt with the same key and returns
// the plaintext decoded from the API's base64.
func (client *Client) Decrypt(ctx context.Context, keyId string, ciphertext string) (string, error) {
	req := client.sdkClient1d5.KmsV1KmsOpenApiAPI.DecryptData(ctx, keyId)

	req = req.DecryptRequest(kms1d5.DecryptRequest{
		Ciphertext: ciphertext,
	})

	response, httpResponse, err := req.Execute()
	if err != nil {
		return "", openAPIError("DecryptData", httpResponse, err)
	}
	if response == nil {
		return "", &OpenAPIRequestError{Operation: "DecryptData"}
	}
	plaintext, err := base64.StdEncoding.DecodeString(response.Plaintext)
	if err != nil {
		return "", openAPIError("DecryptData", httpResponse, err)
	}
	return string(plaintext), nil
}

// OpenAPIRequestError never exposes request/response bodies or key material.
type OpenAPIRequestError struct {
	Operation      string
	StatusCode     int
	ResponseDecode bool
}

func (e *OpenAPIRequestError) Error() string {
	if e.ResponseDecode {
		return fmt.Sprintf("KMS %s SDK could not decode successful HTTP %d response (body suppressed)", e.Operation, e.StatusCode)
	}
	if e.StatusCode != 0 {
		return fmt.Sprintf("KMS %s request failed (HTTP %d)", e.Operation, e.StatusCode)
	}
	return fmt.Sprintf("KMS %s request failed before a valid response", e.Operation)
}
func openAPIError(operation string, response *http.Response, err error) error {
	if err == nil {
		return nil
	}
	code := 0
	if response != nil {
		code = response.StatusCode
	}
	return &OpenAPIRequestError{Operation: operation, StatusCode: code, ResponseDecode: code >= 200 && code < 300}
}

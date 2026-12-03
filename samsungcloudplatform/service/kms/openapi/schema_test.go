package openapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	kms1d5 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/kms/1.5"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestOpenAPIModelsMatchSchema(t *testing.T) {
	ctx := context.Background()

	for name, source := range map[string]datasource.DataSource{
		"kms_ciphertext": NewKmsCiphertextDataSource(),
		"kms_secrets":    NewKmsSecretsDataSource(),
	} {
		t.Run(name, func(t *testing.T) {
			var response datasource.SchemaResponse
			source.Schema(ctx, datasource.SchemaRequest{}, &response)
			if response.Diagnostics.HasError() {
				t.Fatalf("data source schema: %v", response.Diagnostics.Errors())
			}
			fields := make(map[string]bool)
			for key := range response.Schema.Attributes {
				fields[key] = true
			}
			for key := range response.Schema.Blocks {
				fields[key] = true
			}
			if name == "kms_ciphertext" {
				checkOpenAPIModel(t, ciphertextModel{}, fields)
				return
			}
			checkOpenAPIModel(t, secretsModel{}, fields)
			block, ok := response.Schema.Blocks["secret"].(dschema.SetNestedBlock)
			if !ok {
				t.Fatal("secret must be a set nested block")
			}
			checkOpenAPIModel(t, secretModel{}, attributeNames(block.NestedObject.Attributes))
		})
	}
}

func attributeNames[T any](attributes map[string]T) map[string]bool {
	fields := make(map[string]bool, len(attributes))
	for name := range attributes {
		fields[name] = true
	}
	return fields
}

func checkOpenAPIModel(t *testing.T, value any, schemaFields map[string]bool) {
	t.Helper()
	model := reflect.TypeOf(value)
	for i := 0; i < model.NumField(); i++ {
		name := model.Field(i).Tag.Get("tfsdk")
		if !schemaFields[name] {
			t.Errorf("%s.%s maps to missing schema field %q", model.Name(), model.Field(i).Name, name)
		}
		delete(schemaFields, name)
	}
	for name := range schemaFields {
		t.Errorf("schema field %q is absent from %s", name, model.Name())
	}
}

// KMS-056: plaintexts never show in plans or outputs.
func TestPlaintextIsSensitive(t *testing.T) {
	ctx := context.Background()

	for name, d := range map[string]datasource.DataSource{"kms_ciphertext": NewKmsCiphertextDataSource(), "kms_secrets": NewKmsSecretsDataSource()} {
		var ds datasource.SchemaResponse
		d.Schema(ctx, datasource.SchemaRequest{}, &ds)
		if !ds.Schema.Attributes["plaintext"].IsSensitive() {
			t.Errorf("%s data source plaintext is not sensitive", name)
		}
	}
}

// The KMS backend may echo submitted material in an error detail. A Sensitive
// schema attribute does not suppress text emitted by Provider diagnostics.
func TestCipherDiagnosticsDoNotEchoServerDetails(t *testing.T) {
	const canary = "server-echoed-secret-material"
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusForbidden) // The optional key pre-check defers to the data operation.
			_, _ = w.Write([]byte(`{"errors":[{"code":"denied","detail":"show denied"}]}`))
			return
		}
		requests++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errors":[{"code":"bad_input","detail":"` + canary + `"}]}`))
	}))
	defer server.Close()
	config := &scpsdk.Configuration{
		Endpoint: server.URL, AllowSDKVersion: []string{"v1.5"}, DisableVersionCheck: true,
		Credentials: &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"},
		HTTPClient: server.Client(), DefaultHeader: map[string]string{},
	}
	c := kms.NewClient(config)
	sdkClient := kms1d5.NewAPIClient(config)
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		read func(*datasource.ReadResponse, tfsdk.Config)
		model any
		operation func() (*http.Response, error)
	}{
		{
			name: "encrypt",
			read: func(resp *datasource.ReadResponse, config tfsdk.Config) {
				(&kmsCiphertextDataSource{client: c}).Read(ctx, datasource.ReadRequest{Config: config}, resp)
			},
			model: ciphertextModel{Id: types.StringNull(), KeyId: types.StringValue("key-1"), Plaintext: types.StringValue(canary), Ciphertext: types.StringNull(), KeyVersion: types.Int32Null()},
			operation: func() (*http.Response, error) {
				_, response, err := sdkClient.KmsV1KmsOpenApiAPI.EncryptData(ctx, "key-1").EncryptRequest(kms1d5.EncryptRequest{Plaintext: canary}).Execute()
				return response, err
			},
		},
		{
			name: "decrypt",
			read: func(resp *datasource.ReadResponse, config tfsdk.Config) {
				(&kmsSecretsDataSource{client: c}).Read(ctx, datasource.ReadRequest{Config: config}, resp)
			},
			model: secretsModel{Id: types.StringNull(), Secret: []secretModel{{Name: types.StringValue("secret"), KeyId: types.StringValue("key-1"), Ciphertext: types.StringValue("vault:v1:opaque")}}, Plaintext: types.MapNull(types.StringType)},
			operation: func() (*http.Response, error) {
				_, response, err := sdkClient.KmsV1KmsOpenApiAPI.DecryptData(ctx, "key-1").DecryptRequest(kms1d5.DecryptRequest{Ciphertext: "vault:v1:opaque"}).Execute()
				return response, err
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response, err := tc.operation()
			var sdkError interface{ Body() []byte }
			if response == nil || response.StatusCode != http.StatusBadRequest || !errors.As(err, &sdkError) || !strings.Contains(string(sdkError.Body()), canary) {
				t.Fatal("SDK rejection must retain HTTP status and server canary")
			}
			var schemaResp datasource.SchemaResponse
			if tc.name == "encrypt" {
				(&kmsCiphertextDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
			} else {
				(&kmsSecretsDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
			}
			raw := tfsdk.State{Schema: schemaResp.Schema}
			if diags := raw.Set(ctx, tc.model); diags.HasError() {
				t.Fatalf("config: %v", diags)
			}
			resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
			tc.read(resp, tfsdk.Config{Schema: schemaResp.Schema, Raw: raw.Raw})
			if !resp.Diagnostics.HasError() {
				t.Fatal("KMS rejection must fail the data source")
			}
			for _, diag := range resp.Diagnostics.Errors() {
				if strings.Contains(diag.Summary()+diag.Detail(), canary) {
					t.Fatal("KMS diagnostic echoed server secret material")
				}
			}
		})
	}
	if requests != 4 {
		t.Fatalf("got %d data operation requests, want two SDK probes and two Provider reads", requests)
	}
}

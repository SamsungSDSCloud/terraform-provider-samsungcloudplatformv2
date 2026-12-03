package kms_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Only a complete, timestamped test-run prefix may select keys for deletion: the
// quality gate run prefix (tftestq<MMDDhhmmss>, shared by its acceptance, terraform
// test and drive names) or an acc.sh QG_NAME_PREFIX (tftesta/tftestacc<MMDDhhmmss>).
// The quality gate sets KMS_SWEEP_PREFIX itself after a live round leaves its own keys.
var kmsSweepPrefix = regexp.MustCompile(`^tftest(?:a|acc|q)[0-9]{10}$`)

func TestMain(m *testing.M) {
	resource.TestMain(m)
}

func init() {
	resource.AddTestSweepers("samsungcloudplatformv2_kms_key", &resource.Sweeper{
		Name: "samsungcloudplatformv2_kms_key",
		F:    sweepKMSKeys,
	})
}

func sweepKMSKeys(_ string) error {
	prefix := os.Getenv("KMS_SWEEP_PREFIX")
	if !kmsSweepPrefix.MatchString(prefix) {
		return fmt.Errorf("KMS_SWEEP_PREFIX must be the exact timestamped prefix of one acceptance run")
	}
	for _, name := range []string{"SCP_TF_AUTH_URL", "SCP_TF_ACCESS_KEY", "SCP_TF_SECRET_KEY"} {
		if os.Getenv(name) == "" {
			return fmt.Errorf("%s is required for the KMS sweeper", name)
		}
	}
	providerConfig := &config.ProviderConfig{
		AuthUrl:          types.StringValue(os.Getenv("SCP_TF_AUTH_URL")),
		DefaultRegion:    types.StringValue(os.Getenv("SCP_TF_DEFAULT_REGION")),
		AccessKey:        types.StringValue(os.Getenv("SCP_TF_ACCESS_KEY")),
		SecretKey:        types.StringValue(os.Getenv("SCP_TF_SECRET_KEY")),
		EndpointOverride: types.StringValue(os.Getenv("SCP_TF_ENDPOINT_OVERRIDE")),
		AuthToken:        types.StringValue(""),
	}
	api := kms.NewClient(client.NewDefaultConfig(providerConfig, kms.ServiceType))
	ctx := context.Background()
	ids := make([]string, 0)
	const pageSize = int32(100)
	for page := int32(0); page < 100; page++ {
		data, err := api.ListKeys(ctx, kms.KeysDataSource{
			Page: types.Int32Value(page), Size: types.Int32Value(pageSize),
			Name: types.StringValue(prefix), Sort: types.StringNull(),
		})
		if err != nil {
			return fmt.Errorf("list KMS test keys: %w", err)
		}
		for _, key := range data.GetKeys() {
			if strings.HasPrefix(key.Name, prefix) && key.ManagedType.Get() != nil &&
				*key.ManagedType.Get() == "user" {
				ids = append(ids, key.Id)
			}
		}
		if len(data.GetKeys()) < int(pageSize) {
			for _, id := range ids {
				if err := api.DeleteKey(ctx, id); err != nil {
					return fmt.Errorf("delete KMS test key %s: %w", id, err)
				}
			}
			return nil
		}
	}
	return fmt.Errorf("KMS test key search exceeded 100 pages; no keys were deleted")
}

func TestKMSSweepPrefix(t *testing.T) {
	for _, prefix := range []string{"tftesta1016153000", "tftestacc1016153000", "tftestq1103081557"} {
		if !kmsSweepPrefix.MatchString(prefix) {
			t.Errorf("valid test-run prefix %q was rejected", prefix)
		}
	}
	for _, prefix := range []string{"", "tftest", "tftesta", "tftestq", "tftestq110308155", "tftestq1103081557a",
		"production", "tftesta1016153000other"} {
		if kmsSweepPrefix.MatchString(prefix) {
			t.Errorf("unsafe sweep prefix %q was accepted", prefix)
		}
	}
}

package queueservice_test

import (
	"fmt"
	sysuser "os/user"
	"path/filepath"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestMain lets -sweep run the sweepers registered in this package instead of the tests.
func TestMain(m *testing.M) {
	resource.TestMain(m)
}

// SharedClientForRegion builds a client from ~/.scpconf only (no environment variables), the same
// files the acceptance tests read, so the tests and the sweepers see the same account.
func SharedClientForRegion(region string) (client.Instance, error) {
	providerConfig := config.ProviderConfig{}
	user, err := sysuser.Current()
	if err != nil {
		return client.Instance{}, err
	}
	config.LoadServiceConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.ServiceConfigFile), &providerConfig)
	config.LoadCredentialsConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.CredentialConfigFile), &providerConfig)
	scpClient, err := client.NewSCPClient(&providerConfig)
	if err != nil {
		return client.Instance{}, fmt.Errorf("error creating SCP client: %w", err)
	}
	inst := client.Instance{Client: scpClient}
	inst.Client.Queueservice.Config.Region = region
	return inst, nil
}

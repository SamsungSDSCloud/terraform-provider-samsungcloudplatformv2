package organization_test

import (
	"fmt"
	sysuser "os/user"
	"path/filepath"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestMain(m *testing.M) {
	resource.TestMain(m)
}

func SharedClientForRegion(region string) (client.Instance, error) {
	providerConfig := config.ProviderConfig{}
	user, err := sysuser.Current()
	if err != nil {
		return client.Instance{}, fmt.Errorf("error getting the current user for ~/.scpconf: %w", err)
	}

	config.LoadServiceConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.ServiceConfigFile), &providerConfig)
	config.LoadCredentialsConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.CredentialConfigFile), &providerConfig)

	scpClient, err := client.NewSCPClient(&providerConfig)
	if err != nil {
		return client.Instance{}, fmt.Errorf("error creating SCP client: %w", err)
	}

	inst := client.Instance{
		Client: scpClient,
	}

	inst.Client.Organization.Config.Region = region

	return inst, nil
}

package iam

import (
	"fmt"
	sysuser "os/user"
	"path/filepath"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
)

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

	inst.Client.Iam.Config.Region = region

	return inst, nil
}

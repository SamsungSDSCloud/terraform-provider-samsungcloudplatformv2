package vpcv1d4

import (
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpvpc "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/vpc/1.4"
)

// Client struct definition.
type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *scpvpc.APIClient
}

// NewClient initializes the VPC client.
func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: scpvpc.NewAPIClient(config),
	}
}

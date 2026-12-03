package vpcv1d4

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/vpc/1.4"
)

func (client *Client) GetVpcEndpointConnectableResourceList(ctx context.Context, request VpcEndpointConnectableResourceList) (*vpc.VpcEndpointConnectableResourceListResponse, error) {
	req := client.sdkClient.VpcV1VpcEndpointApiAPI.ListVpcEndpointConnectableResources(ctx)
	if !request.VpcId.IsNull() {
		req = req.VpcId(request.VpcId.ValueString())
	}
	if !request.ResourceType.IsNull() {
		req = req.ResourceType(vpc.VpcEndpointResourceType(request.ResourceType.ValueString()))
	}
	resp, _, err := req.Execute()
	return resp, err
}

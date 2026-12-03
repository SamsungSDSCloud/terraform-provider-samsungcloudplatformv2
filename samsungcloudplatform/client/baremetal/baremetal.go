package baremetal

import (
	"context"
	"maps"
	"math"
	"net/http"
	"slices"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpbaremetal1d3 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/baremetal/1.3"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *scpbaremetal1d3.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: scpbaremetal1d3.NewAPIClient(config),
	}
}

func (client *Client) GetBaremetalList(ctx context.Context, ip types.String, serverName types.String, state types.String, vpcId types.String) (*scpbaremetal1d3.BaremetalListResponseV1Dot2, error) {
	req := client.sdkClient.BaremetalV1BaremetalsAPIsAPI.ListBaremetals(ctx)
	req = req.Size(math.MaxInt32)

	if !ip.IsNull() {
		req = req.Ip(ip.ValueString())
	}
	if !serverName.IsNull() {
		req = req.ServerName(serverName.ValueString())
	}
	if !state.IsNull() {
		req = req.State(state.ValueString())
	}
	if !vpcId.IsNull() {
		req = req.VpcId(vpcId.ValueString())
	}

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetBaremetal(ctx context.Context, baremetalId string) (*scpbaremetal1d3.BaremetalShowResponseV1Dot3, *http.Response, error) {
	req := client.sdkClient.BaremetalV1BaremetalsAPIsAPI.ShowBaremetal(ctx, baremetalId)

	resp, httpResponse, err := req.Execute()
	return resp, httpResponse, err
}

func (client *Client) CreateBaremetal(ctx context.Context, request BaremetalResource, draft BaremetalResource) (*scpbaremetal1d3.AsyncResponse, error) {
	req := client.sdkClient.BaremetalV1BaremetalsAPIsAPI.CreateBaremetals(ctx)

	tags := make([]scpbaremetal1d3.TagRequest, 0)
	for k, v := range request.Tags.Elements() {
		tag := scpbaremetal1d3.TagRequest{}

		tag.Key = k

		if tagValue, ok := v.(types.String); ok {
			value := scpbaremetal1d3.NullableString{}
			value.Set(tagValue.ValueStringPointer())
			tag.Value = value
		}
		tags = append(tags, tag)
	}

	initScript := scpbaremetal1d3.NullableString{}
	initScript.Set(request.InitScript.ValueStringPointer())

	placementGroupName := scpbaremetal1d3.NullableString{}
	placementGroupName.Set(request.PlacementGroupName.ValueStringPointer())

	var requestSubnets map[string]string
	request.Subnets.ElementsAs(ctx, &requestSubnets, false)

	subnets := make([]scpbaremetal1d3.SubnetRequest, 0)
	for _, role := range slices.Sorted(maps.Keys(requestSubnets)) {
		subnets = append(subnets, scpbaremetal1d3.SubnetRequest{
			SubnetId:       requestSubnets[role],
			SubnetRoleType: scpbaremetal1d3.SubnetRoleTypeEnum(role),
		})
	}

	var requestServerDetails map[string]ServerDetails
	request.ServerDetails.ElementsAs(ctx, &requestServerDetails, false)

	serverDetails := make([]scpbaremetal1d3.ServerDetailsRequestV1Dot3, 0)
	for _, serverName := range slices.Sorted(maps.Keys(requestServerDetails)) {
		requestServerDetail := requestServerDetails[serverName]

		var requestSubnetIps map[string]SubnetIp
		requestServerDetail.SubnetIps.ElementsAs(ctx, &requestSubnetIps, false)

		subnetIps := make([]scpbaremetal1d3.SubnetIpRequest, 0)
		for _, role := range slices.Sorted(maps.Keys(requestSubnetIps)) {
			requestSubnetIp := requestSubnetIps[role]

			ipAddress := scpbaremetal1d3.NullableString{}
			if requestSubnetIp.IpAddress.ValueString() != "" {
				ipAddress.Set(requestSubnetIp.IpAddress.ValueStringPointer())
			}

			// NAT fields are allowed only for the srv-v subnet role (the API rejects them, even false, for other roles)
			var natEnabled *bool
			publicIpAddressId := scpbaremetal1d3.NullableString{}
			if role == string(scpbaremetal1d3.SUBNETROLETYPEENUM_SRV_V) {
				natEnabled = requestSubnetIp.NatEnabled.ValueBoolPointer()
				if requestSubnetIp.PublicIpAddressId.ValueString() != "" {
					publicIpAddressId.Set(requestSubnetIp.PublicIpAddressId.ValueStringPointer())
				}
			}

			subnetIps = append(subnetIps, scpbaremetal1d3.SubnetIpRequest{
				IpAddress:         ipAddress,
				NatEnabled:        natEnabled,
				PublicIpAddressId: publicIpAddressId,
				SubnetRoleType:    scpbaremetal1d3.SubnetRoleTypeEnum(role),
			})
		}

		localDiskType := scpbaremetal1d3.NullableString{}
		if !requestServerDetail.LocalDiskType.IsNull() && !requestServerDetail.LocalDiskType.IsUnknown() {
			localDiskType.Set(requestServerDetail.LocalDiskType.ValueStringPointer())
		}

		var requestLocalDiskPartitions []LocalDiskPartition
		requestServerDetail.LocalDiskPartitions.ElementsAs(ctx, &requestLocalDiskPartitions, false)

		localDiskPartitions := make([]scpbaremetal1d3.LocalDiskPartitionsRequest, 0)
		for _, requestLocalDiskPartition := range requestLocalDiskPartitions {
			partitionName := scpbaremetal1d3.NullableString{}
			if !requestLocalDiskPartition.PartitionName.IsNull() && !requestLocalDiskPartition.PartitionName.IsUnknown() {
				partitionName.Set(requestLocalDiskPartition.PartitionName.ValueStringPointer())
			}

			localDiskPartitions = append(localDiskPartitions, scpbaremetal1d3.LocalDiskPartitionsRequest{
				MountPoint:    requestLocalDiskPartition.MountPoint.ValueString(),
				PartitionName: partitionName,
				PartitionSize: requestLocalDiskPartition.PartitionSize.ValueInt32(),
				PartitionType: requestLocalDiskPartition.PartitionType.ValueString(),
			})
		}

		serverDetails = append(serverDetails, scpbaremetal1d3.ServerDetailsRequestV1Dot3{
			BareMetalServerName: serverName,
			LocalDiskPartitions: localDiskPartitions,
			LocalDiskType:       localDiskType,
			ServerTypeId:        requestServerDetail.ServerTypeId.ValueString(),
			SubnetIps:           subnetIps,
			Zone:                requestServerDetail.Zone.ValueString(),
		})
	}

	serverRole := scpbaremetal1d3.ServerRoleType(request.ServerRole.ValueString())

	req = req.BaremetalCreateRequestV1Dot3(scpbaremetal1d3.BaremetalCreateRequestV1Dot3{
		ImageId:            request.ImageId.ValueString(),
		InitScript:         initScript,
		LockEnabled:        request.LockEnabled.ValueBoolPointer(),
		OsUserId:           request.OsUserId.ValueString(),
		OsUserPassword:     draft.OsUserPassword.ValueString(),
		PlacementGroupName: placementGroupName,
		RegionId:           request.RegionId.ValueString(),
		ServerDetails:      serverDetails,
		ServerRole:         &serverRole,
		Subnets:            subnets,
		Tags:               tags,
		UsePlacementGroup:  request.UsePlacementGroup.ValueBoolPointer(),
		VpcId:              request.VpcId.ValueString(),
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) DeleteBaremetal(ctx context.Context, baremetalIds []string) error {
	req := client.sdkClient.BaremetalV1BaremetalsAPIsAPI.DeleteBaremetals(ctx)

	baremetalIdList := make([]interface{}, 0)
	for _, baremetalId := range baremetalIds {
		baremetalIdList = append(baremetalIdList, baremetalId)
	}
	req = req.BaremetalTerminateRequest(scpbaremetal1d3.BaremetalTerminateRequest{BaremetalIdList: baremetalIdList})

	_, _, err := req.Execute()
	return err
}

func (client *Client) GetImageList(ctx context.Context) (*scpbaremetal1d3.ImageListResponse, error) {
	req := client.sdkClient.BaremetalV1BMImageAPIsAPI.ListBaremetalImages(ctx)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) StopBaremetals(ctx context.Context, baremetalIds []string) error {
	req := client.sdkClient.BaremetalV1BaremetalsAPIsAPI.StopBaremetals(ctx)

	baremetalIdList := make([]interface{}, 0)
	for _, baremetalId := range baremetalIds {
		baremetalIdList = append(baremetalIdList, baremetalId)
	}

	req = req.BaremetalsOperationRequest(scpbaremetal1d3.BaremetalsOperationRequest{BareMetalServerIds: baremetalIdList})

	_, _, err := req.Execute()
	return err
}

func (client *Client) StartBaremetals(ctx context.Context, baremetalIds []string) error {
	req := client.sdkClient.BaremetalV1BaremetalsAPIsAPI.StartBaremetals(ctx)

	baremetalIdList := make([]interface{}, 0)
	for _, baremetalId := range baremetalIds {
		baremetalIdList = append(baremetalIdList, baremetalId)
	}

	req = req.BaremetalsOperationRequest(scpbaremetal1d3.BaremetalsOperationRequest{BareMetalServerIds: baremetalIdList})

	_, _, err := req.Execute()
	return err
}

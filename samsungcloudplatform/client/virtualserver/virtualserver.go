package virtualserver

import (
	"context"
	"math"
	"net/http"

	virtualservercommon "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/virtualserver"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpvirtualserver "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/virtualserver/1.6"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *scpvirtualserver.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: scpvirtualserver.NewAPIClient(config),
	}
}

// -------------------- Volume -------------------- //
func (client *Client) GetVolumeList() (*scpvirtualserver.VolumeListResponseV1Dot4, error) {
	ctx := context.Background()
	req := client.sdkClient.VirtualserverV1VolumesApiAPI.ListVolumes(ctx)
	resp, _, err := req.Execute()
	return resp, err
}
func (client *Client) GetVolumeListWithParam(Name types.String, State types.String, Bootable types.Bool, Zone types.String) (*scpvirtualserver.VolumeListResponseV1Dot4, error) {
	return client.listVolumesPaged(context.Background(), func(req listVolumesRequest) listVolumesRequest {
		if !Name.IsNull() {
			req = req.Name(Name.ValueString())
		}
		if !State.IsNull() {
			req = req.State(State.ValueString())
		}
		if !Bootable.IsNull() {
			req = req.Bootable(Bootable.ValueBool())
		}
		if !Zone.IsNull() {
			req = req.Zone(Zone.ValueString())
		}
		return req
	})
}

// volumeListPageSize 는 ListVolumes 가 허용하는 최대 limit 이다.
const volumeListPageSize int32 = 1000

// listVolumesRequest 는 ListVolumes 요청 빌더 타입의 별칭이다. (이름이 길어서)
type listVolumesRequest = scpvirtualserver.VirtualserverV1VolumesApiAPIListVolumesRequest

// listVolumesPaged 는 marker 페이징으로 조건에 맞는 볼륨을 전부 모아서 돌려준다.
// ListVolumes 는 한 번에 최대 1000건만 주기 때문에, 볼륨이 1000건을 넘으면
// 단발 호출로는 뒤쪽 볼륨(서버에 붙은 boot volume 등)을 못 찾는다.
// marker 는 직전 응답 마지막 항목의 ID 다.
func (client *Client) listVolumesPaged(ctx context.Context, withParams func(listVolumesRequest) listVolumesRequest) (*scpvirtualserver.VolumeListResponseV1Dot4, error) {
	var volumes []scpvirtualserver.VolumeShowResponseV1Dot4
	marker := ""

	for {
		req := client.sdkClient.VirtualserverV1VolumesApiAPI.ListVolumes(ctx)
		if withParams != nil {
			req = withParams(req)
		}
		req = req.Limit(volumeListPageSize)
		if marker != "" {
			req = req.Marker(marker)
		}

		resp, _, err := req.Execute()
		if err != nil {
			return nil, err
		}
		if resp == nil || len(resp.Volumes) == 0 {
			break
		}

		volumes = append(volumes, resp.Volumes...)

		// 마지막 페이지.
		if int32(len(resp.Volumes)) < volumeListPageSize {
			break
		}

		next := resp.Volumes[len(resp.Volumes)-1].Id
		// 서버가 marker 를 무시하면 같은 페이지가 계속 돌아온다. 무한 루프를 막는다.
		if next == "" || next == marker {
			break
		}
		marker = next
	}

	count := int32(len(volumes))
	return &scpvirtualserver.VolumeListResponseV1Dot4{
		Count:   *scpvirtualserver.NewNullableInt32(&count),
		Volumes: volumes,
	}, nil
}

// GetVolumeListAll 은 필터 없이 전체 볼륨을 페이징으로 모아서 돌려준다.
func (client *Client) GetVolumeListAll(ctx context.Context) (*scpvirtualserver.VolumeListResponseV1Dot4, error) {
	return client.listVolumesPaged(ctx, nil)
}

func (client *Client) CreateVolume(ctx context.Context, request VolumeResource) (*scpvirtualserver.VolumeShowResponseV1Dot4, error) {
	req := client.sdkClient.VirtualserverV1VolumesApiAPI.CreateVolume(ctx)

	//Tags
	var TagsObject []scpvirtualserver.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := scpvirtualserver.Tag{
			Key:   k,
			Value: *scpvirtualserver.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	// Volume iops
	maxIops := request.MaxIops.ValueInt32Pointer()
	if request.MaxIops.IsNull() || request.MaxIops.IsUnknown() {
		maxIops = nil
	}
	maxThroughput := request.MaxThroughput.ValueInt32Pointer()
	if request.MaxThroughput.IsNull() || request.MaxThroughput.IsUnknown() {
		maxThroughput = nil
	}

	req = req.VolumeCreateRequestV1Dot4(scpvirtualserver.VolumeCreateRequestV1Dot4{
		Name:          request.Name.ValueString(),
		Size:          request.Size.ValueInt32(),
		VolumeType:    *scpvirtualserver.NewNullableString(request.VolumeType.ValueStringPointer()),
		MaxIops:       *scpvirtualserver.NewNullableInt32(maxIops),
		MaxThroughput: *scpvirtualserver.NewNullableInt32(maxThroughput),
		Tags:          TagsObject,
		Zone:          request.Zone.ValueString(),
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetVolume(ctx context.Context, volumeId string) (*scpvirtualserver.VolumeShowResponseV1Dot4, error) {
	req := client.sdkClient.VirtualserverV1VolumesApiAPI.ShowVolume(ctx, volumeId)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetDefaultVolumeType(ctx context.Context) (*scpvirtualserver.VolumeTypeDetailResponse, error) {
	req := client.sdkClient.VirtualserverV1VolumeTypeApiAPI.ShowDefaultVolumeType(ctx)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) UpdateVolume(ctx context.Context, volumeId string, request VolumeResource) (*scpvirtualserver.VolumeShowResponseV1Dot4, error) {
	req := client.sdkClient.VirtualserverV1VolumesApiAPI.UpdateVolume(ctx, volumeId)

	req = req.VolumeUpdateRequest(scpvirtualserver.VolumeUpdateRequest{
		Name: *scpvirtualserver.NewNullableString(request.Name.ValueStringPointer()),
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) ExtendVolume(ctx context.Context, volumeId string, request VolumeResource) (*scpvirtualserver.VolumeShowResponseV1Dot4, error) {
	req := client.sdkClient.VirtualserverV1VolumesApiAPI.ExtendVolume(ctx, volumeId)

	req = req.VolumeExtendRequest(scpvirtualserver.VolumeExtendRequest{
		Size: request.Size.ValueInt32(),
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) DeleteVolume(ctx context.Context, volumeId string) error {
	req := client.sdkClient.VirtualserverV1VolumesApiAPI.DeleteVolume(ctx, volumeId)

	_, err := req.Execute()
	return err
}

func (client *Client) AttachVolume(ctx context.Context, volumeId string, serverId string) (*scpvirtualserver.VolumeServerAttachResponse, error) {
	req := client.sdkClient.VirtualserverV1VolumeServersApiAPI.AttachVolumeToVirtualServer(ctx, volumeId)

	req = req.VolumeServerAttachRequest(scpvirtualserver.VolumeServerAttachRequest{
		ServerId: serverId,
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) DetachVolume(ctx context.Context, volumeId string, serverId string) error {
	req := client.sdkClient.VirtualserverV1VolumeServersApiAPI.DetachVolumeFromVirtualServer(ctx, volumeId, serverId)

	_, err := req.Execute()
	return err
}

func (client *Client) UpdateVolumeQos(ctx context.Context, volumeId string, request VolumeResource) error {
	req := client.sdkClient.VirtualserverV1VolumesApiAPI.SetVolumeQos(ctx, volumeId)

	if (request.MaxThroughput.IsNull() || request.MaxThroughput.IsUnknown()) && (request.MaxIops.IsNull() || request.MaxIops.IsUnknown()) {
		return nil
	}

	// Volume iops
	maxIops := request.MaxIops.ValueInt32Pointer()
	if request.MaxIops.IsNull() || request.MaxIops.IsUnknown() {
		maxIops = nil
	}
	maxThroughput := request.MaxThroughput.ValueInt32Pointer()
	if request.MaxThroughput.IsNull() || request.MaxThroughput.IsUnknown() {
		maxThroughput = nil
	}

	req = req.VolumeSetQosRequest(scpvirtualserver.VolumeSetQosRequest{
		MaxIops:       *scpvirtualserver.NewNullableInt32(maxIops),
		MaxThroughput: *scpvirtualserver.NewNullableInt32(maxThroughput),
	})

	_, err := req.Execute()
	return err
}

// -------------------- Keypair -------------------- //

func (client *Client) GetKeypairList() (*scpvirtualserver.KeypairListResponse, error) {
	ctx := context.Background()

	req := client.sdkClient.VirtualserverV1KeypairsAPI.ListKeypairs(ctx)
	req = req.Limit(math.MaxInt32)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateKeypair(ctx context.Context, request KeypairResource) (*scpvirtualserver.KeypairCreateResponse, error) {
	req := client.sdkClient.VirtualserverV1KeypairsAPI.CreateKeypair(ctx)

	if request.PublicKey.ValueString() == "" {
		request.PublicKey = types.StringNull()
	}

	//Tags
	var TagsObject []scpvirtualserver.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := scpvirtualserver.Tag{
			Key:   k,
			Value: *scpvirtualserver.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.KeypairCreateRequest(scpvirtualserver.KeypairCreateRequest{
		Name:      request.Name.ValueString(),
		PublicKey: *scpvirtualserver.NewNullableString(request.PublicKey.ValueStringPointer()),
		Tags:      TagsObject,
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetKeypair(ctx context.Context, keypairName string) (*scpvirtualserver.KeypairShowResponse, error) {
	req := client.sdkClient.VirtualserverV1KeypairsAPI.ShowKeypair(ctx, keypairName)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) DeleteKeypair(ctx context.Context, keypairName string) error {
	req := client.sdkClient.VirtualserverV1KeypairsAPI.DeleteKeypair(ctx, keypairName)
	_, err := req.Execute()
	return err
}

// -------------------- Server -------------------- //

func (client *Client) GetServerList(Name types.String, Ip types.String, State types.String,
	ProductCategory types.String, ProductOffering types.String, VpcId types.String, ServerTypeId types.String,
	AutoScalingGroupId types.String, Zone types.String) (*scpvirtualserver.ServerListResponseV1Dot6, error) {
	ctx := context.Background()

	req := client.sdkClient.VirtualserverV1ServersAPI.ListVirtualServers(ctx)
	req = req.Limit(math.MaxInt32)

	if !Name.IsNull() {
		req = req.Name(Name.ValueString())
	}
	if !Ip.IsNull() {
		req = req.Ip(Ip.ValueString())
	}
	if !State.IsNull() {
		req = req.State(State.ValueString())
	}
	if !ProductCategory.IsNull() {
		req = req.ProductCategory(scpvirtualserver.ServerProductCategory(ProductCategory.ValueString()))
	}
	if !ProductOffering.IsNull() {
		req = req.ProductOffering(scpvirtualserver.ProductOffering{
			ServerProductOffering:        scpvirtualserver.ServerProductOffering(ProductOffering.ValueString()).Ptr(),
			ArrayOfServerProductOffering: nil,
		})
	}
	if !VpcId.IsNull() {
		req = req.VpcId(VpcId.ValueString())
	}
	if !ServerTypeId.IsNull() {
		req = req.ServerTypeId(ServerTypeId.ValueString())
	}
	if !AutoScalingGroupId.IsNull() {
		req = req.AutoScalingGroupId(AutoScalingGroupId.ValueString())
	}
	if !Zone.IsNull() {
		req = req.Zone(Zone.ValueString())
	}

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetServerInterfaceList(ctx context.Context, serverId string) (*scpvirtualserver.ServerInterfaceListResponseV1Dot2, error) {
	req := client.sdkClient.VirtualserverV1ServersAPI.ListServerInterfaces(ctx, serverId)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetServerSecurityGroupList(ctx context.Context, serverId string) (*scpvirtualserver.ServerSecurityGroupListResponse, error) {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.ListVirtualServerSecurityGroups(ctx, serverId)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetServerVolumeList(ctx context.Context, serverId string) (*scpvirtualserver.ServerVolumesResponse, error) {
	req := client.sdkClient.VirtualserverV1ServersAPI.ListServerVolumes(ctx, serverId)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateServer(ctx context.Context, request ServerResource) (*scpvirtualserver.ServerCreateResponse, error) {
	req := client.sdkClient.VirtualserverV1ServersAPI.CreateVirtualServer(ctx)

	//MaxCount
	var defaultMaxCount int32 = 1
	var maxCount = *scpvirtualserver.NewNullableInt32(&defaultMaxCount)

	// Metadata 는 Computed 전용이라 config 로 받을 수 없다. 그래서 생성 요청에 싣지 않는다.
	// (플랫폼이 HA_Enabled 등을 스스로 채우고, 그 결과를 Read 에서 state 로 가져온다.)

	//Networks
	var networks []scpvirtualserver.Network
	var networkMap map[string]ServerResourceNetwork
	request.Networks.ElementsAs(ctx, &networkMap, false)

	for _, network := range networkMap {
		networkState := &scpvirtualserver.Network{
			FixedIp:    *scpvirtualserver.NewNullableString(network.FixedIp.ValueStringPointer()),
			PortId:     *scpvirtualserver.NewNullableString(network.PortId.ValueStringPointer()),
			PublicIpId: *scpvirtualserver.NewNullableString(network.PublicIpId.ValueStringPointer()),
			SubnetId:   *scpvirtualserver.NewNullableString(network.SubnetId.ValueStringPointer()),
		}
		virtualservercommon.UnsetNilFields(networkState)
		networks = append(networks, *networkState)
	}

	//ProductCategory
	var productCategory scpvirtualserver.NullableServerProductCategory
	if !request.ProductCategory.IsNull() {
		serverProductCategory, _ := scpvirtualserver.NewServerProductCategoryFromValue(request.ProductCategory.ValueString())
		productCategory.Set(serverProductCategory)
	}

	//ProductOffering
	var productOffering scpvirtualserver.NullableServerProductOffering
	if !request.ProductOffering.IsNull() {
		serverProductOffering, _ := scpvirtualserver.NewServerProductOfferingFromValue(request.ProductOffering.ValueString())
		productOffering.Set(serverProductOffering)
	}

	//SecurityGroups
	var securityGroups []string
	for _, securityGroup := range request.SecurityGroups.Elements() {
		securityGroups = append(securityGroups, securityGroup.(types.String).ValueString())
	}

	//Tags
	var TagsObject []scpvirtualserver.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := scpvirtualserver.Tag{
			Key:   k,
			Value: *scpvirtualserver.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	//Volumes
	var volumes []scpvirtualserver.VolumeV1Dot2
	imageSourceType, _ := scpvirtualserver.NewVolumeSourceTypeFromValue("image")
	blankSourceType, _ := scpvirtualserver.NewVolumeSourceTypeFromValue("blank")

	defaultVolumeType, _ := client.GetDefaultVolumeType(ctx)

	// Convert BootVolume from types.Object to ServerResourceVolume
	var bootVolume ServerResourceVolume
	if !request.BootVolume.IsNull() && !request.BootVolume.IsUnknown() {
		attrs := request.BootVolume.Attributes()
		if v, ok := attrs["type"]; ok {
			bootVolume.Type = v.(types.String)
		}
		if v, ok := attrs["delete_on_termination"]; ok {
			bootVolume.DeleteOnTermination = v.(types.Bool)
		}
		if v, ok := attrs["size"]; ok {
			bootVolume.Size = v.(types.Int32)
		}
		if v, ok := attrs["max_iops"]; ok {
			bootVolume.MaxIops = v.(types.Int32)
		}
		if v, ok := attrs["max_throughput"]; ok {
			bootVolume.MaxThroughput = v.(types.Int32)
		}
	}

	volumeType := bootVolume.Type.ValueStringPointer()
	if bootVolume.Type.IsNull() || bootVolume.Type.IsUnknown() {
		volumeType = defaultVolumeType.Name.Get()
	}
	deleteOnTermination := bootVolume.DeleteOnTermination.ValueBoolPointer()
	if bootVolume.DeleteOnTermination.IsNull() || bootVolume.DeleteOnTermination.IsUnknown() {
		deleteOnTermination = nil
	}

	bootVolumeMaxIops := bootVolume.MaxIops.ValueInt32Pointer()
	if bootVolume.MaxIops.IsNull() || bootVolume.MaxIops.IsUnknown() {
		bootVolumeMaxIops = nil
	}
	bootVolumeMaxThroughput := bootVolume.MaxThroughput.ValueInt32Pointer()
	if bootVolume.MaxThroughput.IsNull() || bootVolume.MaxThroughput.IsUnknown() {
		bootVolumeMaxThroughput = nil
	}
	volumeState := scpvirtualserver.VolumeV1Dot2{
		BootIndex:           0,
		DeleteOnTermination: *scpvirtualserver.NewNullableBool(deleteOnTermination),
		MaxIops:             *scpvirtualserver.NewNullableInt32(bootVolumeMaxIops),
		MaxThroughput:       *scpvirtualserver.NewNullableInt32(bootVolumeMaxThroughput),
		Size:                bootVolume.Size.ValueInt32(),
		SourceType:          *scpvirtualserver.NewNullableVolumeSourceType(imageSourceType),
		Type:                *scpvirtualserver.NewNullableString(volumeType),
	}
	volumes = append(volumes, volumeState)

	var extraVolumeMap map[string]ServerResourceVolume
	request.ExtraVolumes.ElementsAs(ctx, &extraVolumeMap, false)
	for _, volume := range extraVolumeMap {
		volumeType := volume.Type.ValueStringPointer()
		if volume.Type.IsNull() || volume.Type.IsUnknown() {
			volumeType = defaultVolumeType.Name.Get()
		}
		deleteOnTermination := volume.DeleteOnTermination.ValueBoolPointer()
		if volume.DeleteOnTermination.IsNull() || volume.DeleteOnTermination.IsUnknown() {
			deleteOnTermination = nil
		}
		maxIops := volume.MaxIops.ValueInt32Pointer()
		if volume.MaxIops.IsNull() || volume.MaxIops.IsUnknown() {
			maxIops = nil
		}
		maxThroughput := volume.MaxThroughput.ValueInt32Pointer()
		if volume.MaxThroughput.IsNull() || volume.MaxThroughput.IsUnknown() {
			maxThroughput = nil
		}
		volumeState := scpvirtualserver.VolumeV1Dot2{
			BootIndex:           -1,
			DeleteOnTermination: *scpvirtualserver.NewNullableBool(deleteOnTermination),
			MaxIops:             *scpvirtualserver.NewNullableInt32(maxIops),
			MaxThroughput:       *scpvirtualserver.NewNullableInt32(maxThroughput),
			Size:                volume.Size.ValueInt32(),
			SourceType:          *scpvirtualserver.NewNullableVolumeSourceType(blankSourceType),
			Type:                *scpvirtualserver.NewNullableString(volumeType),
		}
		volumes = append(volumes, volumeState)
	}

	// Partition Number
	var partitionNumber = *scpvirtualserver.NewNullableInt32(request.PartitionNumber.ValueInt32Pointer())
	if request.PartitionNumber.IsUnknown() || request.PartitionNumber.IsNull() {
		partitionNumber.Unset()
	}

	reqState := &scpvirtualserver.ServerCreateRequestV1Dot5{
		ImageId:         request.ImageId.ValueString(),
		KeypairName:     request.KeypairName.ValueString(),
		Lock:            *scpvirtualserver.NewNullableBool(request.Lock.ValueBoolPointer()),
		MaxCount:        maxCount,
		Name:            request.Name.ValueString(),
		Networks:        networks,
		ProductCategory: productCategory,
		ProductOffering: productOffering,
		SecurityGroups:  securityGroups,
		ServerGroupId:   *scpvirtualserver.NewNullableString(request.ServerGroupId.ValueStringPointer()),
		ServerTypeId:    request.ServerTypeId.ValueString(),
		Tags:            TagsObject,
		UserData:        *scpvirtualserver.NewNullableString(request.UserData.ValueStringPointer()),
		Volumes:         volumes,
		PartitionNumber: partitionNumber,
		Zone:            request.Zone.ValueString(),
	}

	virtualservercommon.UnsetNilFields(reqState)

	req = req.ServerCreateRequestV1Dot5(*reqState)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateServerInterface(ctx context.Context, serverId string, request ServerResourceNetwork) (*scpvirtualserver.InterfaceResponse, error) {
	req := client.sdkClient.VirtualserverV1ServersAPI.CreateServerInterface(ctx, serverId)

	// Fixed IPs
	var fixedIps []scpvirtualserver.InterfaceAttachmentFixedIp
	if !request.FixedIp.IsNull() && !request.FixedIp.IsUnknown() {
		fixedIpState := scpvirtualserver.InterfaceAttachmentFixedIp{
			IpAddress: request.FixedIp.ValueString(),
		}
		fixedIps = append(fixedIps, fixedIpState)
	}

	var portId, subnetId *string
	if !request.PortId.IsNull() && !request.PortId.IsUnknown() {
		portId = request.PortId.ValueStringPointer()
	} else {
		portId = nil
	}

	if !request.SubnetId.IsNull() && !request.SubnetId.IsUnknown() {
		subnetId = request.SubnetId.ValueStringPointer()
	} else {
		subnetId = nil
	}

	reqState := &scpvirtualserver.ServerInterfaceCreateRequestV1Dot4{
		FixedIps: fixedIps,
		PortId:   *scpvirtualserver.NewNullableString(portId),
		SubnetId: *scpvirtualserver.NewNullableString(subnetId),
	}
	req = req.ServerInterfaceCreateRequestV1Dot4(*reqState)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateServerInterfaceNat(ctx context.Context, serverId string, portId string, publicIpId string) (*http.Response, error) {
	req := client.sdkClient.VirtualserverV1ServersAPI.CreateServerInterfaceNat(ctx, serverId, portId)

	reqState := &scpvirtualserver.ServerStaticNatCreateRequest{
		PublicipId: publicIpId,
	}
	req = req.ServerStaticNatCreateRequest(*reqState)
	_, resp, err := req.Execute()
	return resp, err
}

func (client *Client) GetServer(ctx context.Context, serverId string) (*scpvirtualserver.ServerShowResponseV1Dot6, error) {
	req := client.sdkClient.VirtualserverV1ServersAPI.ShowVirtualServer(ctx, serverId)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetServerInterface(ctx context.Context, serverId string, portId string) (*scpvirtualserver.ServerInterfaceListResponseV1Dot2, error) {
	req := client.sdkClient.VirtualserverV1ServersAPI.ShowServerInterface(ctx, serverId, portId)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) UpdateServer(ctx context.Context, request ServerResource) (*scpvirtualserver.ServerShowResponseV1Dot6, error) {
	req := client.sdkClient.VirtualserverV1ServersAPI.UpdateVirtualServer(ctx, request.Id.ValueString())

	reqState := &scpvirtualserver.ServerUpdateRequest{
		Name: request.Name.ValueString(),
	}

	req = req.ServerUpdateRequest(*reqState)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) UpdateServerLock(ctx context.Context, serverId string) error {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.LockVirtualServer(ctx, serverId)
	_, err := req.Execute()
	return err
}

func (client *Client) UpdateServerUnlock(ctx context.Context, serverId string) error {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.UnlockVirtualServer(ctx, serverId)
	_, err := req.Execute()
	return err
}

func (client *Client) UpdateServerType(ctx context.Context, request ServerResource) error {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.SetVirtualServerType(ctx, request.Id.ValueString())
	reqState := &scpvirtualserver.ServerSetServerTypeRequestBody{
		ServerType: request.ServerTypeId.ValueString(),
	}
	req = req.ServerSetServerTypeRequestBody(*reqState)
	_, err := req.Execute()
	return err
}

func (client *Client) UpdateServerVolume(ctx context.Context, serverId string, volumeId string, deleteOnTermination bool) error {
	req := client.sdkClient.VirtualserverV1ServersAPI.UpdateServerVolume(ctx, serverId, volumeId)
	reqState := &scpvirtualserver.ServerVolumesUpdateRequest{
		DeleteOnTermination: *scpvirtualserver.NewNullableBool(&deleteOnTermination),
		VolumeId:            volumeId,
	}
	req = req.ServerVolumesUpdateRequest(*reqState)
	_, err := req.Execute()
	return err
}

func (client *Client) StopServer(ctx context.Context, serverId string) error {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.StopVirtualServer(ctx, serverId)
	_, err := req.Execute()
	return err
}

func (client *Client) StartServer(ctx context.Context, serverId string) error {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.StartVirtualServer(ctx, serverId)
	_, err := req.Execute()
	return err
}

func (client *Client) DeallocateServer(ctx context.Context, serverId string) error {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.DeallocateVirtualServer(ctx, serverId)
	_, err := req.Execute()
	return err
}

func (client *Client) ReallocateServer(ctx context.Context, serverId string) error {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.ReallocateVirtualServer(ctx, serverId)
	_, err := req.Execute()
	return err
}

func (client *Client) DeleteServer(ctx context.Context, serverId string) error {
	req := client.sdkClient.VirtualserverV1ServersAPI.DeleteVirtualServer(ctx, serverId)
	_, err := req.Execute()
	return err
}

func (client *Client) DeleteServerInterface(ctx context.Context, serverId string, portId string) error {
	req := client.sdkClient.VirtualserverV1ServersAPI.DeleteServerInterface(ctx, serverId, portId)
	_, err := req.Execute()
	return err
}

func (client *Client) DeleteServerInterfaceNat(ctx context.Context, serverId string, portId string, natId string) error {
	req := client.sdkClient.VirtualserverV1ServersAPI.DeleteServerInterfaceNat(ctx, serverId, portId, natId)
	_, err := req.Execute()
	return err
}

// -------------------- Image -------------------- //

func (client *Client) GetImageList(ScpImageType types.String, ScpOriginalImageType types.String, Name types.String,
	OsDistro types.String, Status types.String, Visibility types.String) (*scpvirtualserver.ImageListResponseV1Dot6, error) {
	ctx := context.Background()

	req := client.sdkClient.VirtualserverV1VirtualserverV1ImagesAPI.ListImages(ctx)
	req = req.Limit(1000) // image api 최대 제약

	if !ScpImageType.IsNull() {
		req = req.ScpImageType(ScpImageType.ValueString())
	}
	if !ScpOriginalImageType.IsNull() {
		req = req.ScpOriginalImageType(ScpOriginalImageType.ValueString())
	}
	if !Name.IsNull() {
		req = req.Name(Name.ValueString())
	}
	if !OsDistro.IsNull() {
		req = req.OsDistro(OsDistro.ValueString())
	}
	if !Status.IsNull() {
		req = req.Status(Status.ValueString())
	}
	if !Visibility.IsNull() {
		req = req.Visibility(scpvirtualserver.ImageVisibilityEnum(Visibility.ValueString()))
	}

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateImage(ctx context.Context, request ImageResource) (*scpvirtualserver.ImageShowResponseV1Dot6, error) {
	req := client.sdkClient.VirtualserverV1VirtualserverV1ImagesAPI.CreateImage(ctx)

	//Tags
	var TagsObject []scpvirtualserver.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := scpvirtualserver.Tag{
			Key:   k,
			Value: *scpvirtualserver.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	reqState := &scpvirtualserver.ImageCreateRequest{
		ContainerFormat: request.ContainerFormat.ValueStringPointer(),
		DiskFormat:      request.DiskFormat.ValueStringPointer(),
		MinDisk:         request.MinDisk.ValueInt32Pointer(),
		MinRam:          request.MinRam.ValueInt32Pointer(),
		Name:            request.Name.ValueString(),
		OsDistro:        scpvirtualserver.ImageOsDistroEnum(request.OsDistro.ValueString()),
		Protected:       request.Protected.ValueBoolPointer(),
		Url:             request.Url.ValueString(),
		Visibility:      request.Visibility.ValueStringPointer(),
		Tags:            TagsObject,
	}

	req = req.ImageCreateRequest(*reqState)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateImageFromServer(ctx context.Context, request ImageResource) (*scpvirtualserver.ServerCreateImageResponse, error) {
	req := client.sdkClient.VirtualserverV1ServerActionAPI.CreateVirtualServerCustomImage(ctx, request.InstanceId.ValueString())

	reqState := &scpvirtualserver.ServerCreateImageRequestBody{
		ImageName: request.Name.ValueString(),
	}

	req = req.ServerCreateImageRequestBody(*reqState)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetImage(ctx context.Context, imageId string) (*scpvirtualserver.ImageShowResponseV1Dot6, error) {
	req := client.sdkClient.VirtualserverV1VirtualserverV1ImagesAPI.ShowImage(ctx, imageId)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) DeleteImage(ctx context.Context, imageId string) error {
	req := client.sdkClient.VirtualserverV1VirtualserverV1ImagesAPI.DeleteImage(ctx, imageId)
	_, err := req.Execute()
	return err
}

func (client *Client) UpdateImage(ctx context.Context, imageId string, request ImageResource) (*scpvirtualserver.ImageShowResponseV1Dot6, error) {
	req := client.sdkClient.VirtualserverV1VirtualserverV1ImagesAPI.UpdateImage(ctx, imageId)

	reqState := &scpvirtualserver.ImageSetRequest{
		MinDisk:    *scpvirtualserver.NewNullableInt32(request.MinDisk.ValueInt32Pointer()),
		MinRam:     *scpvirtualserver.NewNullableInt32(request.MinRam.ValueInt32Pointer()),
		Protected:  *scpvirtualserver.NewNullableBool(request.Protected.ValueBoolPointer()),
		Visibility: *scpvirtualserver.NewNullableString(request.Visibility.ValueStringPointer()),
	}

	req = req.ImageSetRequest(*reqState)

	resp, _, err := req.Execute()
	return resp, err
}

// -------------------- Server Group -------------------- //

func (client *Client) GetServerGroupList() (*scpvirtualserver.ServerGroupListResponse, error) {
	ctx := context.Background()

	req := client.sdkClient.VirtualserverV1ServerGroupsAPI.ListServerGroups(ctx)
	req = req.Limit(math.MaxInt32)

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateServerGroup(ctx context.Context, request ServerGroupResource) (*scpvirtualserver.ServerGroup, error) {
	req := client.sdkClient.VirtualserverV1ServerGroupsAPI.CreateServerGroup(ctx)

	//Tags
	var TagsObject []scpvirtualserver.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := scpvirtualserver.Tag{
			Key:   k,
			Value: *scpvirtualserver.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.ServerGroupCreateRequest(scpvirtualserver.ServerGroupCreateRequest{
		Name:   request.Name.ValueString(),
		Policy: request.Policy.ValueString(),
		Tags:   TagsObject,
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetServerGroup(ctx context.Context, serverGroupId string) (*scpvirtualserver.ServerGroup, error) {
	req := client.sdkClient.VirtualserverV1ServerGroupsAPI.ShowServerGroup(ctx, serverGroupId)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) DeleteServerGroup(ctx context.Context, serverGroupId string) error {
	req := client.sdkClient.VirtualserverV1ServerGroupsAPI.DeleteServerGroup(ctx, serverGroupId)
	_, err := req.Execute()
	return err
}

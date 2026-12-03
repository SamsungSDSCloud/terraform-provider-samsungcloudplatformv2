package epas

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	epas "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/epas/1.4"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *epas.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: epas.NewAPIClient(config),
	}
}

// clusterlist (ctx, ClusterDataSource) - (RdbClusterPageResponse)
func (client *Client) GetClusterList(ctx context.Context, request ClusterDataSource) (*epas.RdbClusterPageResponse, error) {
	req := client.sdkClient.EpasV1EpasClustersApiAPI.EpasListClusters(ctx)
	if !request.Size.IsNull() {
		req = req.Size(request.Size.ValueInt32())
	}
	if !request.Page.IsNull() {
		req = req.Page(request.Page.ValueInt32())
	}
	if !request.Sort.IsNull() {
		req = req.Sort(request.Sort.ValueString())
	}
	if !request.Name.IsNull() {
		req = req.Name(request.Name.ValueString())
	}
	if !request.ServiceState.IsNull() {
		req = req.ServiceState(request.ServiceState.ValueString())
	}
	if !request.DatabaseName.IsNull() {
		req = req.DatabaseName(request.DatabaseName.ValueString())
	}

	resp, _, err := req.Execute()
	return resp, err
}

// engine version
// 비어있지 않은 필터만 쿼리 파라미터로 전달한다.
// eosIncluded가 nil이면 파라미터를 생략하여 서버 기본값을 따른다.
func (client *Client) GetEngineVersionList(ctx context.Context, id string, productImageType string, eosIncluded *bool) (*epas.EngineListResponse, error) {
	req := client.sdkClient.EpasV1EpasMasterDataApiAPI.EpasListEngineVersions(ctx)
	if id != "" {
		req = req.Id(id)
	}
	if productImageType != "" {
		req = req.ProductImageType(epas.ProductImageType(productImageType))
	}
	if eosIncluded != nil {
		req = req.EosIncluded(*eosIncluded)
	}

	resp, _, err := req.Execute()
	return resp, err
}

// create (ctx, clusterResource) - (asyncResponse)
// instance
// 클러스터 내 특정 인스턴스의 상세 정보를 조회한다.
func (client *Client) GetInstance(ctx context.Context, clusterId string, instanceName string) (*epas.InstanceDetailResponse, error) {
	req := client.sdkClient.EpasV1EpasInstancesApiAPI.EpasShowInstance(ctx, clusterId, instanceName)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateCluster(ctx context.Context, request ClusterResource) (*epas.AsyncResponse, error) {
	req := client.sdkClient.EpasV1EpasClustersApiAPI.EpasCreateCluster(ctx)

	// AllowableIpAddresses
	var allowableIpAddresses []string

	if request.AllowableIpAddresses.IsNull() || request.AllowableIpAddresses.IsUnknown() {
		allowableIpAddresses = []string{}
	} else {
		for _, elem := range request.AllowableIpAddresses.Elements() {
			strVal := elem.(types.String)
			allowableIpAddresses = append(allowableIpAddresses, strVal.ValueString())
		}
	}

	// InitConfigOption
	var initConfigOption = request.InitConfigOption
	var convertedBackupOption = &epas.EpasBackupOption{}

	if client.CheckBackupConfig(initConfigOption) {
		convertedBackupOption = nil
	} else {
		convertedBackupOption = &epas.EpasBackupOption{
			ArchiveFrequencyMinute: *epas.NewNullableString(initConfigOption.BackupOption.ArchiveFrequencyMinute.ValueStringPointer()),
			RetentionPeriodDay:     *epas.NewNullableString(initConfigOption.BackupOption.RetentionPeriodDay.ValueStringPointer()),
			StartingTimeHour:       *epas.NewNullableString(initConfigOption.BackupOption.StartingTimeHour.ValueStringPointer()),
		}
	}

	var convertedInitConfigOption = epas.EpasInitConfigOptionRequest{
		AuditEnabled:         initConfigOption.AuditEnabled.ValueBoolPointer(),
		BackupOption:         *epas.NewNullableEpasBackupOption(convertedBackupOption),
		DatabaseEncoding:     *epas.NewNullableString(initConfigOption.DatabaseEncoding.ValueStringPointer()),
		DatabaseLocale:       *epas.NewNullableString(initConfigOption.DatabaseLocale.ValueStringPointer()),
		DatabaseName:         initConfigOption.DatabaseName.ValueString(),
		DatabasePort:         *epas.NewNullableInt32(initConfigOption.DatabasePort.ValueInt32Pointer()),
		DatabaseUserName:     initConfigOption.DatabaseUserName.ValueString(),
		DatabaseUserPassword: initConfigOption.DatabaseUserPassword.ValueString(),
	}

	// InstanceGroups
	var convertedInstanceGroups []epas.RdbInstanceGroupRequestV1Dot4
	var igVals []database.InstanceGroup
	request.InstanceGroups.ElementsAs(context.Background(), &igVals, false)
	for _, instanceGroup := range igVals {
		var convertedBlockStorage []epas.RdbBlockStorageGroupRequestWithQos
		var bsVals []database.BlockStorageGroup
		instanceGroup.BlockStorageGroups.ElementsAs(context.Background(), &bsVals, false)
		for _, blockStorage := range bsVals {
			convertedBlockStorage = append(convertedBlockStorage, epas.RdbBlockStorageGroupRequestWithQos{
				RoleType:      epas.BlockStorageGroupRoleType(blockStorage.RoleType.ValueString()),
				SizeGb:        blockStorage.SizeGb.ValueInt32(),
				VolumeType:    epas.VolumeType(blockStorage.VolumeType.ValueString()).Ptr(),
				MaxIops:       *epas.NewNullableInt32(blockStorage.MaxIops.ValueInt32Pointer()),
				MaxThroughput: *epas.NewNullableInt32(blockStorage.MaxThroughput.ValueInt32Pointer()),
			})
		}

		var convertedInstance []epas.RdbInstanceRequestV1Dot4
		var instVals []database.Instance
		instanceGroup.Instances.ElementsAs(context.Background(), &instVals, false)
		for _, instance := range instVals {
			convertedInstance = append(convertedInstance, epas.RdbInstanceRequestV1Dot4{
				RoleType:         epas.RdbInstanceRoleType(instance.RoleType.ValueString()),
				ServiceIpAddress: *epas.NewNullableString(instance.ServiceIpAddress.ValueStringPointer()),
				PublicIpId:       *epas.NewNullableString(instance.PublicIpId.ValueStringPointer()),
				ZoneName:         *epas.NewNullableString(instance.ZoneName.ValueStringPointer()),
				LocalIpAddress:   *epas.NewNullableString(instance.LocalIpAddress.ValueStringPointer()),
			})
		}

		convertedInstanceGroups = append(convertedInstanceGroups, epas.RdbInstanceGroupRequestV1Dot4{
			BlockStorageGroups: convertedBlockStorage,
			Instances:          convertedInstance,
			RoleType:           epas.RdbInstanceGroupRoleType(instanceGroup.RoleType.ValueString()),
			ServerTypeName:     instanceGroup.ServerTypeName.ValueString(),
		})
	}

	// MaintenanceOption
	var maintenanceOption = request.MaintenanceOption
	var convertedMaintenanceOption = &epas.MaintenanceOption{}

	if client.CheckMaintenanceOption(maintenanceOption) {
		convertedMaintenanceOption = nil
	} else {
		var startingDayOfWeek, _ = epas.NewDayOfWeekFromValue(maintenanceOption.StartingDayOfWeek.ValueString())
		convertedMaintenanceOption = &epas.MaintenanceOption{
			PeriodHour:        maintenanceOption.PeriodHour.ValueStringPointer(),
			StartingTime:      maintenanceOption.StartingTime.ValueStringPointer(),
			StartingDayOfWeek: startingDayOfWeek,
		}
	}

	//Tags
	var TagsObject []epas.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := epas.Tag{
			Key:   &k,
			Value: *epas.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.EpasClusterCreateRequestV1Dot4(epas.EpasClusterCreateRequestV1Dot4{
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      request.DbaasEngineVersionId.ValueString(),
		NatEnabled:                request.NatEnabled.ValueBoolPointer(),
		HaEnabled:                 request.HaEnabled.ValueBoolPointer(),
		InitConfigOption:          convertedInitConfigOption,
		InstanceGroups:            convertedInstanceGroups,
		InstanceNamePrefix:        request.InstanceNamePrefix.ValueString(),
		LocalSubnetId:             *epas.NewNullableString(request.LocalSubnetId.ValueStringPointer()),
		Name:                      request.Name.ValueString(),
		OriginClusterId:           *epas.NewNullableString(request.OriginClusterId.ValueStringPointer()),
		SubnetId:                  request.SubnetId.ValueString(),
		Timezone:                  request.Timezone.ValueString(),
		MaintenanceOption:         *epas.NewNullableMaintenanceOption(convertedMaintenanceOption),
		Tags:                      TagsObject,
		VipPublicIpId:             *epas.NewNullableString(request.VipPublicIpId.ValueStringPointer()),
		VirtualIpAddress:          *epas.NewNullableString(request.VirtualIpAddress.ValueStringPointer()),
		ServiceWatchLogCollection: *epas.NewNullableBool(request.ServiceWatchLogCollection.ValueBoolPointer()),
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CheckBackupConfig(initConfigOption *InitConfigOption) bool {
	return initConfigOption.BackupOption.StartingTimeHour.IsNull() && initConfigOption.BackupOption.RetentionPeriodDay.IsNull() && initConfigOption.BackupOption.ArchiveFrequencyMinute.IsNull()

}

func (client *Client) CheckMaintenanceOption(maintenanceOption *MaintenanceOption) bool {
	return !maintenanceOption.UseMaintenanceOption.ValueBool() || (maintenanceOption.StartingDayOfWeek.IsNull() && maintenanceOption.StartingTime.IsNull() && maintenanceOption.PeriodHour.IsNull())
}

func (client *Client) GetCluster(ctx context.Context, clusterId string) (*epas.EpasClusterDetailResponseV1Dot4, int, error) {
	req := client.sdkClient.EpasV1EpasClustersApiAPI.EpasShowCluster(ctx, clusterId)
	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

func (client *Client) DeleteCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.EpasV1EpasClustersApiAPI.EpasDeleteCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StopCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.EpasV1EpasClustersApiAPI.EpasStopCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StartCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.EpasV1EpasClustersApiAPI.EpasStartCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBackup(ctx context.Context, clusterId string, archiveFrequencyMinute string, startingTimeHour string, retentionPeriodDay string) error {
	req := client.sdkClient.EpasV1EpasBackupApiAPI.EpasSetBackup(ctx, clusterId)

	req = req.BackupSettingRequest(epas.BackupSettingRequest{
		ArchiveFrequencyMinute: archiveFrequencyMinute,
		RetentionPeriodDay:     retentionPeriodDay,
		StartingTimeHour:       startingTimeHour,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UnSetBackup(ctx context.Context, clusterId string) error {
	req := client.sdkClient.EpasV1EpasBackupApiAPI.EpasUnsetBackup(ctx, clusterId)

	// OTP 미사용이므로 session_id 는 명시적 null 로 전송한다.
	req = req.OtpSessionIdRequest(epas.OtpSessionIdRequest{
		SessionId: *epas.NewNullableString(nil),
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetSecurityGroupRules(ctx context.Context, clusterId string, addedIPs []string, removedIps []string) error {
	req := client.sdkClient.EpasV1EpasInstancesApiAPI.EpasSetSecurityGroupRules(ctx, clusterId)

	req = req.UpdateSecurityGroupRulesRequest(epas.UpdateSecurityGroupRulesRequest{
		AddIpAddresses: addedIPs,
		DelIpAddresses: removedIps,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetServerType(ctx context.Context, instanceGroupId string, serverTypeName string) error {
	req := client.sdkClient.EpasV1EpasInstancesApiAPI.EpasSetServerType(ctx, instanceGroupId)
	reqState := &epas.InstanceGroupResizeRequest{ServerTypeName: serverTypeName}
	req = req.InstanceGroupResizeRequest(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) ResizeBlockStorage(ctx context.Context, blockStorageGroupId string, sizeGb int32, maxIops *int32, maxThroughput *int32) error {
	req := client.sdkClient.EpasV1EpasInstancesApiAPI.EpasSetBlockStorageSize(ctx, blockStorageGroupId)
	reqState := &epas.EpasResizeBlockStorageGroupRequestV1Dot4{SizeGb: sizeGb}
	if maxIops != nil {
		reqState.MaxIops = *epas.NewNullableInt32(maxIops)
	}
	if maxThroughput != nil {
		reqState.MaxThroughput = *epas.NewNullableInt32(maxThroughput)
	}
	req = req.EpasResizeBlockStorageGroupRequestV1Dot4(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) AddBlockStorages(ctx context.Context, instanceGroupId string, roleType string, sizeGb int32, volumeType string, maxIops *int32, maxThroughput *int32) error {
	req := client.sdkClient.EpasV1EpasInstancesApiAPI.EpasAddBlockStorages(ctx, instanceGroupId)
	reqState := &epas.EpasAddBlockStoragesRequestV1Dot4{
		RoleType:   epas.ExtraBlockStorageGroupRoleType(roleType),
		SizeGb:     sizeGb,
		VolumeType: epas.VolumeType(volumeType).Ptr(),
	}
	if maxIops != nil {
		reqState.MaxIops = *epas.NewNullableInt32(maxIops)
	}
	if maxThroughput != nil {
		reqState.MaxThroughput = *epas.NewNullableInt32(maxThroughput)
	}
	req = req.EpasAddBlockStoragesRequestV1Dot4(*reqState)
	_, _, err := req.Execute()
	return err
}

func MapInstanceGroupResponses(sdkResp []epas.InstanceGroupResponseWithLocalIp) []database.InstanceGroupResponse {
	if sdkResp == nil {
		return nil
	}

	result := make([]database.InstanceGroupResponse, len(sdkResp))
	for i, ig := range sdkResp {
		bsGroups := make([]database.BlockStorageGroupResponse, len(ig.BlockStorageGroups))
		for j, bs := range ig.BlockStorageGroups {
			var maxIops, maxThroughput int32
			if v := bs.MaxIops.Get(); v != nil {
				maxIops = *v
			}
			if v := bs.MaxThroughput.Get(); v != nil {
				maxThroughput = *v
			}
			bsGroups[j] = database.BlockStorageGroupResponse{
				Id:            bs.Id,
				Name:          bs.Name,
				RoleType:      string(bs.RoleType),
				SizeGb:        bs.SizeGb,
				VolumeType:    string(bs.VolumeType),
				MaxIops:       maxIops,
				MaxThroughput: maxThroughput,
			}
		}

		instances := make([]database.InstanceResponse, len(ig.Instances))
		for j, it := range ig.Instances {
			var pubIP, serviceIP, pubAddr, zoneName, localIP string
			if it.ServiceIpAddress.Get() != nil {
				serviceIP = *it.ServiceIpAddress.Get()
			}
			if it.PublicIpId.Get() != nil {
				pubIP = *it.PublicIpId.Get()
			}
			if it.PublicIpAddress.Get() != nil {
				pubAddr = *it.PublicIpAddress.Get()
			}
			if it.Zone.Get() != nil {
				zoneName = *it.Zone.Get()
			}
			if it.LocalIpAddress.Get() != nil {
				localIP = *it.LocalIpAddress.Get()
			}

			instances[j] = database.InstanceResponse{
				Name:             it.Name,
				PublicIpId:       pubIP,
				PublicIpAddress:  pubAddr,
				RoleType:         string(it.RoleType),
				ServiceIpAddress: serviceIP,
				ZoneName:         zoneName,
				LocalIpAddress:   localIP,
			}
		}

		result[i] = database.InstanceGroupResponse{
			BlockStorageGroups: bsGroups,
			Id:                 ig.Id,
			Instances:          instances,
			RoleType:           string(ig.RoleType),
			ServerTypeName:     ig.ServerTypeName,
		}
	}

	return result
}

// SetMaintenance sets or updates the weekly maintenance window. startHour and
// startMinute are the HH and mm of the HHMM start time.
func (client *Client) SetMaintenance(ctx context.Context, clusterId string, startDayOfWeek string, startHour string, startMinute string, termHour string) error {
	day, err := epas.NewDayOfWeekFromValue(startDayOfWeek)
	if err != nil {
		return err
	}
	req := client.sdkClient.EpasV1EpasMaintenanceApiAPI.EpasSetMaintenance(ctx, clusterId)
	req = req.MaintenanceRequest(epas.MaintenanceRequest{
		StartDayOfWeek: *day,
		StartTime:      startHour,
		StartMinute:    startMinute,
		TermHour:       termHour,
	})
	_, _, err = req.Execute()
	return err
}

// UnsetMaintenance removes the weekly maintenance window.
func (client *Client) UnsetMaintenance(ctx context.Context, clusterId string) error {
	_, _, err := client.sdkClient.EpasV1EpasMaintenanceApiAPI.EpasUnsetMaintenance(ctx, clusterId).Execute()
	return err
}

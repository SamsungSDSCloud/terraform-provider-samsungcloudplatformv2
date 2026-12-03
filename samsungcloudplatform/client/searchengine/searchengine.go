package searchengine

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	searchengine "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/searchengine/1.3"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *searchengine.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: searchengine.NewAPIClient(config),
	}
}

// clusterlist (ctx, ClusterDataSource) - (RdbClusterPageResponse)
func (client *Client) GetClusterList(ctx context.Context, request ClusterDataSource) (*searchengine.ClusterPageResponse, error) {
	req := client.sdkClient.SearchengineV1SearchEngineClustersApiAPI.SearchengineListClusters(ctx)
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

	resp, _, err := req.Execute()
	return resp, err
}

// engine version
// 비어있지 않은 필터만 쿼리 파라미터로 전달한다.
// eosIncluded가 nil이면 파라미터를 생략하여 서버 기본값을 따른다.
func (client *Client) GetEngineVersionList(ctx context.Context, id string, productImageType string, eosIncluded *bool) (*searchengine.EngineListResponse, error) {
	req := client.sdkClient.SearchengineV1SearchEngineMasterDataApiAPI.SearchengineListEngineVersions(ctx)
	if id != "" {
		req = req.Id(id)
	}
	if productImageType != "" {
		req = req.ProductImageType(searchengine.ProductImageType(productImageType))
	}
	if eosIncluded != nil {
		req = req.EosIncluded(*eosIncluded)
	}

	resp, _, err := req.Execute()
	return resp, err
}

// create (ctx, clusterResource) - (asyncResponse)
func (client *Client) CreateCluster(ctx context.Context, request ClusterResource) (*searchengine.AsyncResponse, error) {
	req := client.sdkClient.SearchengineV1SearchEngineClustersApiAPI.SearchengineCreateCluster(ctx)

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

	//for _, allowableIpAddress := range request.AllowableIpAddresses {
	//	allowableIpAddresses = append(allowableIpAddresses, allowableIpAddress.ValueString())
	//}

	// InitConfigOption
	var initConfigOption = request.InitConfigOption
	var convertedBackupOption = &searchengine.BackupSettingExcludingArchiveRequest{}

	if client.CheckBackupConfig(initConfigOption) {
		convertedBackupOption = nil
	} else {
		convertedBackupOption = &searchengine.BackupSettingExcludingArchiveRequest{
			RetentionPeriodDay: initConfigOption.BackupOption.RetentionPeriodDay.ValueString(),
			StartingTimeHour:   initConfigOption.BackupOption.StartingTimeHour.ValueString(),
		}
	}

	var convertedInitConfigOption = searchengine.SearchEngineInitConfigOptionRequest{}

	if initConfigOption.DatabasePort.IsUnknown() {
		convertedInitConfigOption = searchengine.SearchEngineInitConfigOptionRequest{
			BackupOption:         *searchengine.NewNullableBackupSettingExcludingArchiveRequest(convertedBackupOption),
			DatabaseUserName:     initConfigOption.DatabaseUserName.ValueString(),
			DatabaseUserPassword: initConfigOption.DatabaseUserPassword.ValueString(),
		}
	} else {
		convertedInitConfigOption = searchengine.SearchEngineInitConfigOptionRequest{
			BackupOption:         *searchengine.NewNullableBackupSettingExcludingArchiveRequest(convertedBackupOption),
			DatabasePort:         *searchengine.NewNullableInt32(initConfigOption.DatabasePort.ValueInt32Pointer()),
			DatabaseUserName:     initConfigOption.DatabaseUserName.ValueString(),
			DatabaseUserPassword: initConfigOption.DatabaseUserPassword.ValueString(),
		}
	}

	// InstanceGroups
	var convertedInstanceGroups []searchengine.SearchEngineInstanceGroupRequestV1Dot3
	var igVals []database.InstanceGroup
	request.InstanceGroups.ElementsAs(ctx, &igVals, false)
	for _, instanceGroup := range igVals {
		var convertedBlockStorage []searchengine.SearchEngineBlockStorageGroupRequestWithQos
		var bsVals []database.BlockStorageGroup
		instanceGroup.BlockStorageGroups.ElementsAs(ctx, &bsVals, false)
		for _, blockStorage := range bsVals {
			convertedBlockStorage = append(convertedBlockStorage, searchengine.SearchEngineBlockStorageGroupRequestWithQos{
				RoleType:      searchengine.OsDataBackupBlockStorageGroupRoleType(blockStorage.RoleType.ValueString()),
				SizeGb:        blockStorage.SizeGb.ValueInt32(),
				VolumeType:    searchengine.VolumeType(blockStorage.VolumeType.ValueString()).Ptr(),
				MaxIops:       *searchengine.NewNullableInt32(blockStorage.MaxIops.ValueInt32Pointer()),
				MaxThroughput: *searchengine.NewNullableInt32(blockStorage.MaxThroughput.ValueInt32Pointer()),
			})
		}

		var convertedInstance []searchengine.SearchEngineInstanceRequestV1Dot3
		var instVals []database.Instance
		instanceGroup.Instances.ElementsAs(ctx, &instVals, false)
		for _, instance := range instVals {
			convertedInstance = append(convertedInstance, searchengine.SearchEngineInstanceRequestV1Dot3{
				RoleType:         searchengine.SearchEngineInstanceRoleType(instance.RoleType.ValueString()),
				ServiceIpAddress: *searchengine.NewNullableString(instance.ServiceIpAddress.ValueStringPointer()),
				PublicIpId:       *searchengine.NewNullableString(instance.PublicIpId.ValueStringPointer()),
				ZoneName:         *searchengine.NewNullableString(instance.ZoneName.ValueStringPointer()),
			})
		}

		convertedInstanceGroups = append(convertedInstanceGroups, searchengine.SearchEngineInstanceGroupRequestV1Dot3{
			BlockStorageGroups: convertedBlockStorage,
			Instances:          convertedInstance,
			RoleType:           searchengine.SearchEngineInstanceGroupRoleType(instanceGroup.RoleType.ValueString()),
			ServerTypeName:     instanceGroup.ServerTypeName.ValueString(),
		})
	}

	// MaintenanceOption
	var maintenanceOption = request.MaintenanceOption
	var convertedMaintenanceOption = &searchengine.MaintenanceOption{}

	if client.CheckMaintenanceOption(maintenanceOption) {
		convertedMaintenanceOption = nil
	} else {
		var startingDayOfWeek, _ = searchengine.NewDayOfWeekFromValue(maintenanceOption.StartingDayOfWeek.ValueString())
		convertedMaintenanceOption = &searchengine.MaintenanceOption{
			PeriodHour:        maintenanceOption.PeriodHour.ValueStringPointer(),
			StartingTime:      maintenanceOption.StartingTime.ValueStringPointer(),
			StartingDayOfWeek: startingDayOfWeek,
		}
	}

	//Tags
	var TagsObject []searchengine.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := searchengine.Tag{
			Key:   &k,
			Value: *searchengine.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.SearchEngineClusterCreateRequestV1Dot3(searchengine.SearchEngineClusterCreateRequestV1Dot3{
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      request.DbaasEngineVersionId.ValueString(),
		InitConfigOption:          convertedInitConfigOption,
		InstanceGroups:            convertedInstanceGroups,
		InstanceNamePrefix:        request.InstanceNamePrefix.ValueString(),
		IsCombined:                request.IsCombined.ValueBoolPointer(),
		NatEnabled:                request.NatEnabled.ValueBoolPointer(),
		Name:                      request.Name.ValueString(),
		SubnetId:                  request.SubnetId.ValueString(),
		Timezone:                  request.Timezone.ValueString(),
		MaintenanceOption:         *searchengine.NewNullableMaintenanceOption(convertedMaintenanceOption),
		Tags:                      TagsObject,
		License:                   *searchengine.NewNullableString(request.License.ValueStringPointer()),
		ServiceWatchLogCollection: *searchengine.NewNullableBool(request.ServiceWatchLogCollection.ValueBoolPointer()),
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CheckBackupConfig(initConfigOption *InitConfigOption) bool {
	return initConfigOption.BackupOption.StartingTimeHour.IsNull() && initConfigOption.BackupOption.RetentionPeriodDay.IsNull()

}

func (client *Client) CheckMaintenanceOption(maintenanceOption *MaintenanceOption) bool {
	return !maintenanceOption.UseMaintenanceOption.ValueBool() || (maintenanceOption.StartingDayOfWeek.IsNull() && maintenanceOption.StartingTime.IsNull() && maintenanceOption.PeriodHour.IsNull())
}

func (client *Client) GetCluster(ctx context.Context, clusterId string) (*searchengine.SearchEngineClusterDetailResponseV1Dot3, int, error) {
	req := client.sdkClient.SearchengineV1SearchEngineClustersApiAPI.SearchengineShowCluster(ctx, clusterId)
	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

func (client *Client) DeleteCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.SearchengineV1SearchEngineClustersApiAPI.SearchengineDeleteCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StopCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.SearchengineV1SearchEngineClustersApiAPI.SearchengineStopCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StartCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.SearchengineV1SearchEngineClustersApiAPI.SearchengineStartCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBackup(ctx context.Context, clusterId string, startingTimeHour string, retentionPeriodDay string) error {
	req := client.sdkClient.SearchengineV1SearchEngineBackupApiAPI.SearchengineSetBackup(ctx, clusterId)

	req = req.BackupSettingExcludingArchiveRequest(searchengine.BackupSettingExcludingArchiveRequest{
		RetentionPeriodDay: retentionPeriodDay,
		StartingTimeHour:   startingTimeHour,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UnSetBackup(ctx context.Context, clusterId string) error {
	req := client.sdkClient.SearchengineV1SearchEngineBackupApiAPI.SearchengineUnsetBackup(ctx, clusterId)

	// OTP 미사용이므로 session_id 는 명시적 null 로 전송한다.
	req = req.OtpSessionIdRequest(searchengine.OtpSessionIdRequest{
		SessionId: *searchengine.NewNullableString(nil),
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetSecurityGroupRules(ctx context.Context, clusterId string, addedIPs []string, removedIps []string) error {
	req := client.sdkClient.SearchengineV1SearchEngineInstancesApiAPI.SearchengineSetSecurityGroupRules(ctx, clusterId)

	req = req.UpdateSecurityGroupRulesRequest(searchengine.UpdateSecurityGroupRulesRequest{
		AddIpAddresses: addedIPs,
		DelIpAddresses: removedIps,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetServerType(ctx context.Context, instanceGroupId string, serverTypeName string) error {
	req := client.sdkClient.SearchengineV1SearchEngineInstancesApiAPI.SearchengineSetServerType(ctx, instanceGroupId)
	reqState := &searchengine.InstanceGroupResizeRequest{ServerTypeName: serverTypeName}
	req = req.InstanceGroupResizeRequest(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBlockStorageSize(ctx context.Context, blockStorageGroupId string, sizeGb int32, maxIops int32, maxThroughput int32) error {
	req := client.sdkClient.SearchengineV1SearchEngineInstancesApiAPI.SearchengineSetBlockStorageSize(ctx, blockStorageGroupId)
	reqState := &searchengine.SearchEngineResizeBlockStorageGroupRequestV1Dot3{SizeGb: sizeGb}
	if maxIops != 0 {
		reqState.MaxIops = *searchengine.NewNullableInt32(&maxIops)
	}
	if maxThroughput != 0 {
		reqState.MaxThroughput = *searchengine.NewNullableInt32(&maxThroughput)
	}
	req = req.SearchEngineResizeBlockStorageGroupRequestV1Dot3(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) AddBlockStorages(ctx context.Context, instanceGroupId string, roleType string, sizeGb int32, volumeType string, maxIops int32, maxThroughput int32) error {
	req := client.sdkClient.SearchengineV1SearchEngineInstancesApiAPI.SearchengineAddBlockStorages(ctx, instanceGroupId)
	reqState := &searchengine.SearchEngineAddBlockStoragesRequestV1Dot3{
		RoleType:   searchengine.ExtraBlockStorageGroupRoleType(roleType),
		SizeGb:     sizeGb,
		VolumeType: searchengine.VolumeType(volumeType).Ptr(),
	}
	if maxIops != 0 {
		reqState.MaxIops = *searchengine.NewNullableInt32(&maxIops)
	}
	if maxThroughput != 0 {
		reqState.MaxThroughput = *searchengine.NewNullableInt32(&maxThroughput)
	}
	req = req.SearchEngineAddBlockStoragesRequestV1Dot3(*reqState)
	_, _, err := req.Execute()
	return err
}

func MapInstanceGroupResponses(sdkResp []searchengine.InstanceGroupResponseWithZone) []database.InstanceGroupResponse {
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
			var pubIP, serviceIP, zoneName string
			if it.ServiceIpAddress.Get() != nil {
				serviceIP = *it.ServiceIpAddress.Get()
			}
			if it.PublicIpId.Get() != nil {
				pubIP = *it.PublicIpId.Get()
			}
			if it.Zone.Get() != nil {
				zoneName = *it.Zone.Get()
			}

			instances[j] = database.InstanceResponse{
				Name:             it.Name,
				PublicIpId:       pubIP,
				RoleType:         string(it.RoleType),
				ServiceIpAddress: serviceIP,
				ZoneName:         zoneName,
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

func (client *Client) AddInstances(ctx context.Context, clusterId string, instanceCount int32, serviceIPAddresses []string) error {
	req := client.sdkClient.SearchengineV1SearchEngineClustersApiAPI.SearchengineAddInstances(ctx, clusterId)
	reqState := &searchengine.SearchEngineClusterAddInstancesRequest{
		InstanceCount:      instanceCount,
		ServiceIpAddresses: serviceIPAddresses,
	}
	req = req.SearchEngineClusterAddInstancesRequest(*reqState)
	_, _, err := req.Execute()
	return err
}

// instance
// 클러스터 내 특정 인스턴스의 상세 정보를 조회한다.
func (client *Client) GetInstance(ctx context.Context, clusterId string, instanceName string) (*searchengine.InstanceDetailResponse, error) {
	req := client.sdkClient.SearchengineV1SearchEngineInstancesApiAPI.SearchengineShowInstance(ctx, clusterId, instanceName)
	resp, _, err := req.Execute()
	return resp, err
}

// SetMaintenance sets or updates the weekly maintenance window. startHour and
// startMinute are the HH and mm of the HHMM start time.
func (client *Client) SetMaintenance(ctx context.Context, clusterId string, startDayOfWeek string, startHour string, startMinute string, termHour string) error {
	day, err := searchengine.NewDayOfWeekFromValue(startDayOfWeek)
	if err != nil {
		return err
	}
	req := client.sdkClient.SearchengineV1SearchEngineMaintenanceApiAPI.SearchengineSetMaintenance(ctx, clusterId)
	req = req.MaintenanceRequest(searchengine.MaintenanceRequest{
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
	_, _, err := client.sdkClient.SearchengineV1SearchEngineMaintenanceApiAPI.SearchengineUnsetMaintenance(ctx, clusterId).Execute()
	return err
}

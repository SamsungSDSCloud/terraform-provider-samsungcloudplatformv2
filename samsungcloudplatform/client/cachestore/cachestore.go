package cachestore

import (
	"context"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	cachestore "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/cachestore/1.3"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *cachestore.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: cachestore.NewAPIClient(config),
	}
}

// clusterlist (ctx, ClusterDataSource) - (ClusterPageResponse)
func (client *Client) GetClusterList(ctx context.Context, request ClusterDataSource) (*cachestore.ClusterPageResponse, error) {
	req := client.sdkClient.CachestoreV1CacheStoreClustersApiAPI.CachestoreListClusters(ctx)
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
func (client *Client) GetEngineVersionList(ctx context.Context, id string, productImageType string, eosIncluded *bool) (*cachestore.EngineListResponse, error) {
	req := client.sdkClient.CachestoreV1CacheStoreMasterDataApiAPI.CachestoreListEngineVersions(ctx)
	if id != "" {
		req = req.Id(id)
	}
	if productImageType != "" {
		req = req.ProductImageType(cachestore.ProductImageType(productImageType))
	}
	if eosIncluded != nil {
		req = req.EosIncluded(*eosIncluded)
	}
	resp, _, err := req.Execute()
	return resp, err
}

// create (ctx, clusterResource) - (asyncResponse)
func (client *Client) CreateCluster(ctx context.Context, request ClusterResource) (*cachestore.AsyncResponse, error) {
	req := client.sdkClient.CachestoreV1CacheStoreClustersApiAPI.CachestoreCreateCluster(ctx)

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
	var convertedBackupOption = &cachestore.BackupOption{}

	if client.CheckBackupConfig(initConfigOption) {
		convertedBackupOption = nil
	} else {
		convertedBackupOption = &cachestore.BackupOption{
			RetentionPeriodDay: *cachestore.NewNullableString(initConfigOption.BackupOption.RetentionPeriodDay.ValueStringPointer()),
			StartingTimeHour:   *cachestore.NewNullableString(initConfigOption.BackupOption.StartingTimeHour.ValueStringPointer()),
		}
	}

	var convertedInitConfigOption = cachestore.RedisInitConfigOption{
		BackupOption:         *cachestore.NewNullableBackupOption(convertedBackupOption),
		DatabasePort:         *cachestore.NewNullableInt32(initConfigOption.DatabasePort.ValueInt32Pointer()),
		DatabaseUserPassword: initConfigOption.DatabaseUserPassword.ValueString(),
	}

	// InstanceGroups
	var convertedInstanceGroups []cachestore.RedisInstanceGroupRequestV1Dot3
	var igVals []database.InstanceGroup
	request.InstanceGroups.ElementsAs(context.Background(), &igVals, false)
	for _, instanceGroup := range igVals {
		var convertedBlockStorage []cachestore.RedisBlockStorageGroupRequestWithQos
		var bsVals []database.BlockStorageGroup
		instanceGroup.BlockStorageGroups.ElementsAs(context.Background(), &bsVals, false)
		for _, blockStorage := range bsVals {
			convertedBlockStorage = append(convertedBlockStorage, cachestore.RedisBlockStorageGroupRequestWithQos{
				RoleType:      cachestore.OsDataBlockStorageGroupRoleType(blockStorage.RoleType.ValueString()),
				SizeGb:        blockStorage.SizeGb.ValueInt32(),
				VolumeType:    cachestore.VolumeType(blockStorage.VolumeType.ValueString()).Ptr(),
				MaxIops:       *cachestore.NewNullableInt32(blockStorage.MaxIops.ValueInt32Pointer()),
				MaxThroughput: *cachestore.NewNullableInt32(blockStorage.MaxThroughput.ValueInt32Pointer()),
			})
		}

		var convertedInstance []cachestore.CachestoreInstanceRequestV1Dot3
		var instVals []database.Instance
		instanceGroup.Instances.ElementsAs(context.Background(), &instVals, false)
		for _, instance := range instVals {
			convertedInstance = append(convertedInstance, cachestore.CachestoreInstanceRequestV1Dot3{
				RoleType:         cachestore.CacheStoreInstanceRoleType(instance.RoleType.ValueString()),
				ServiceIpAddress: *cachestore.NewNullableString(instance.ServiceIpAddress.ValueStringPointer()),
				PublicIpId:       *cachestore.NewNullableString(instance.PublicIpId.ValueStringPointer()),
				ZoneName:         *cachestore.NewNullableString(instance.ZoneName.ValueStringPointer()),
			})
		}

		convertedInstanceGroups = append(convertedInstanceGroups, cachestore.RedisInstanceGroupRequestV1Dot3{
			BlockStorageGroups: convertedBlockStorage,
			Instances:          convertedInstance,
			RoleType:           cachestore.CacheStoreInstanceGroupRoleType(instanceGroup.RoleType.ValueString()),
			ServerTypeName:     instanceGroup.ServerTypeName.ValueString(),
		})
	}

	// MaintenanceOption
	var maintenanceOption = request.MaintenanceOption
	var convertedMaintenanceOption = &cachestore.MaintenanceOption{}

	if client.CheckMaintenanceOption(maintenanceOption) {
		convertedMaintenanceOption = nil
	} else {
		var startingDayOfWeek, _ = cachestore.NewDayOfWeekFromValue(maintenanceOption.StartingDayOfWeek.ValueString())
		convertedMaintenanceOption = &cachestore.MaintenanceOption{
			PeriodHour:        maintenanceOption.PeriodHour.ValueStringPointer(),
			StartingTime:      maintenanceOption.StartingTime.ValueStringPointer(),
			StartingDayOfWeek: startingDayOfWeek,
		}
	}

	//Tags
	var TagsObject []cachestore.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := cachestore.Tag{
			Key:   &k,
			Value: *cachestore.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.RedisClusterCreateRequestV1Dot3(cachestore.RedisClusterCreateRequestV1Dot3{
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      request.DbaasEngineVersionId.ValueString(),
		HaEnabled:                 request.HaEnabled.ValueBoolPointer(),
		InitConfigOption:          convertedInitConfigOption,
		InstanceGroups:            convertedInstanceGroups,
		InstanceNamePrefix:        request.InstanceNamePrefix.ValueString(),
		Name:                      request.Name.ValueString(),
		NatEnabled:                request.NatEnabled.ValueBoolPointer(),
		ReplicaCount:              request.ReplicaCount.ValueInt32Pointer(),
		SubnetId:                  request.SubnetId.ValueString(),
		Timezone:                  request.Timezone.ValueString(),
		MaintenanceOption:         *cachestore.NewNullableMaintenanceOption(convertedMaintenanceOption),
		Tags:                      TagsObject,
		ServiceWatchLogCollection: *cachestore.NewNullableBool(request.ServiceWatchLogCollection.ValueBoolPointer()),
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

func (client *Client) GetCluster(ctx context.Context, clusterId string) (*cachestore.RedisClusterDetailResponseV1Dot3, int, error) {
	req := client.sdkClient.CachestoreV1CacheStoreClustersApiAPI.CachestoreShowCluster(ctx, clusterId)
	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

func (client *Client) DeleteCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.CachestoreV1CacheStoreClustersApiAPI.CachestoreDeleteCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StopCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.CachestoreV1CacheStoreClustersApiAPI.CachestoreStopCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StartCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.CachestoreV1CacheStoreClustersApiAPI.CachestoreStartCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBackup(ctx context.Context, clusterId string, startingTimeHour string, retentionPeriodDay string) error {
	req := client.sdkClient.CachestoreV1CacheStoreBackupApiAPI.CachestoreSetBackup(ctx, clusterId)

	req = req.BackupSettingExcludingArchiveRequest(cachestore.BackupSettingExcludingArchiveRequest{
		RetentionPeriodDay: retentionPeriodDay,
		StartingTimeHour:   startingTimeHour,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UnSetBackup(ctx context.Context, clusterId string) error {
	req := client.sdkClient.CachestoreV1CacheStoreBackupApiAPI.CachestoreUnsetBackup(ctx, clusterId)

	// OTP 미사용이므로 session_id 는 명시적 null 로 전송한다.
	req = req.OtpSessionIdRequest(cachestore.OtpSessionIdRequest{
		SessionId: *cachestore.NewNullableString(nil),
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetSecurityGroupRules(ctx context.Context, clusterId string, addedIPs []string, removedIps []string) error {
	req := client.sdkClient.CachestoreV1CacheStoreInstancesApiAPI.CachestoreSetSecurityGroupRules(ctx, clusterId)

	req = req.UpdateSecurityGroupRulesRequest(cachestore.UpdateSecurityGroupRulesRequest{
		AddIpAddresses: addedIPs,
		DelIpAddresses: removedIps,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetServerType(ctx context.Context, instanceGroupId string, serverTypeName string) error {
	req := client.sdkClient.CachestoreV1CacheStoreInstancesApiAPI.CachestoreSetServerType(ctx, instanceGroupId)
	reqState := &cachestore.InstanceGroupResizeRequest{ServerTypeName: serverTypeName}
	req = req.InstanceGroupResizeRequest(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) ResizeBlockStorage(ctx context.Context, blockStorageGroupId string, sizeGb int32, maxIops int32, maxThroughput int32) error {
	req := client.sdkClient.CachestoreV1CacheStoreInstancesApiAPI.CachestoreSetBlockStorageSize(ctx, blockStorageGroupId)
	reqState := &cachestore.RedisResizeBlockStorageGroupRequestV1Dot3{SizeGb: sizeGb}
	if maxIops != 0 {
		reqState.MaxIops = *cachestore.NewNullableInt32(&maxIops)
	}
	if maxThroughput != 0 {
		reqState.MaxThroughput = *cachestore.NewNullableInt32(&maxThroughput)
	}
	req = req.RedisResizeBlockStorageGroupRequestV1Dot3(*reqState)
	_, _, err := req.Execute()
	return err
}

func MapInstanceGroupResponses(sdkResp []cachestore.RedisInstanceGroupResponseWithZone) []database.InstanceGroupResponse {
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

// instance
// 클러스터 내 특정 인스턴스의 상세 정보를 조회한다.
func (client *Client) GetInstance(ctx context.Context, clusterId string, instanceName string) (*cachestore.InstanceDetailResponse, error) {
	req := client.sdkClient.CachestoreV1CacheStoreInstancesApiAPI.CachestoreShowInstance(ctx, clusterId, instanceName)
	resp, _, err := req.Execute()
	return resp, err
}

// SetMaintenance sets or updates the weekly maintenance window. startHour and
// startMinute are the HH and mm of the HHMM start time.
func (client *Client) SetMaintenance(ctx context.Context, clusterId string, startDayOfWeek string, startHour string, startMinute string, termHour string) error {
	day, err := cachestore.NewDayOfWeekFromValue(startDayOfWeek)
	if err != nil {
		return err
	}
	req := client.sdkClient.CachestoreV1CacheStoreMaintenanceApiAPI.CachestoreSetMaintenance(ctx, clusterId)
	req = req.MaintenanceRequest(cachestore.MaintenanceRequest{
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
	_, _, err := client.sdkClient.CachestoreV1CacheStoreMaintenanceApiAPI.CachestoreUnsetMaintenance(ctx, clusterId).Execute()
	return err
}

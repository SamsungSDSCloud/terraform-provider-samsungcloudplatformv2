package vertica

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	vertica "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/vertica/1.3"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *vertica.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: vertica.NewAPIClient(config),
	}
}

// clusterlist (ctx, ClusterDataSource) - (ClusterPageResponse)
func (client *Client) GetClusterList(ctx context.Context, request ClusterDataSource) (*vertica.VerticaClusterPageResponse, error) {
	req := client.sdkClient.VerticaV1VerticaClustersApiAPI.VerticaListClusters(ctx)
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
func (client *Client) GetEngineVersionList(ctx context.Context, id string, productImageType string, eosIncluded *bool) (*vertica.EngineListResponse, error) {
	req := client.sdkClient.VerticaV1VerticaMasterDataApiAPI.VerticaListEngineVersions(ctx)
	if id != "" {
		req = req.Id(id)
	}
	if productImageType != "" {
		req = req.ProductImageType(vertica.ProductImageType(productImageType))
	}
	if eosIncluded != nil {
		req = req.EosIncluded(*eosIncluded)
	}

	resp, _, err := req.Execute()
	return resp, err
}

// create (ctx, clusterResource) - (asyncResponse)
func (client *Client) CreateCluster(ctx context.Context, request ClusterResource) (*vertica.AsyncResponse, error) {
	req := client.sdkClient.VerticaV1VerticaClustersApiAPI.VerticaCreateCluster(ctx)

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
	var convertedBackupOption = &vertica.BackupSettingExcludingArchiveRequest{}

	if client.CheckBackupConfig(initConfigOption) {
		convertedBackupOption = nil
	} else {
		convertedBackupOption = &vertica.BackupSettingExcludingArchiveRequest{
			RetentionPeriodDay: initConfigOption.BackupOption.RetentionPeriodDay.ValueString(),
			StartingTimeHour:   initConfigOption.BackupOption.StartingTimeHour.ValueString(),
		}
	}

	var convertedInitConfigOption = vertica.VerticaInitConfigOptionRequest{
		BackupOption:         *vertica.NewNullableBackupSettingExcludingArchiveRequest(convertedBackupOption),
		DatabaseLocale:       *vertica.NewNullableString(initConfigOption.DatabaseLocale.ValueStringPointer()),
		DatabaseName:         initConfigOption.DatabaseName.ValueString(),
		DatabaseUserName:     initConfigOption.DatabaseUserName.ValueString(),
		DatabaseUserPassword: initConfigOption.DatabaseUserPassword.ValueString(),
	}

	// InstanceGroups
	var convertedInstanceGroups []vertica.VerticaInstanceGroupRequestV1Dot3
	var igVals []database.InstanceGroup
	request.InstanceGroups.ElementsAs(ctx, &igVals, false)
	for _, instanceGroup := range igVals {
		var convertedBlockStorage []vertica.VerticaBlockStorageGroupRequestWithQos
		var bsVals []database.BlockStorageGroup
		instanceGroup.BlockStorageGroups.ElementsAs(ctx, &bsVals, false)
		for _, blockStorage := range bsVals {
			convertedBlockStorage = append(convertedBlockStorage, vertica.VerticaBlockStorageGroupRequestWithQos{
				RoleType:      vertica.OsDataBlockStorageGroupRoleType(blockStorage.RoleType.ValueString()),
				SizeGb:        blockStorage.SizeGb.ValueInt32(),
				VolumeType:    vertica.VolumeType(blockStorage.VolumeType.ValueString()).Ptr(),
				MaxIops:       *vertica.NewNullableInt32(blockStorage.MaxIops.ValueInt32Pointer()),
				MaxThroughput: *vertica.NewNullableInt32(blockStorage.MaxThroughput.ValueInt32Pointer()),
			})
		}

		var convertedInstance []vertica.VerticaInstanceRequestV1Dot3
		var instVals []database.Instance
		instanceGroup.Instances.ElementsAs(ctx, &instVals, false)
		for _, instance := range instVals {
			convertedInstance = append(convertedInstance, vertica.VerticaInstanceRequestV1Dot3{
				RoleType:         vertica.VerticaInstanceRoleType(instance.RoleType.ValueString()),
				ServiceIpAddress: *vertica.NewNullableString(instance.ServiceIpAddress.ValueStringPointer()),
				PublicIpId:       *vertica.NewNullableString(instance.PublicIpId.ValueStringPointer()),
				ZoneName:         *vertica.NewNullableString(instance.ZoneName.ValueStringPointer()),
				LocalIpAddress:   *vertica.NewNullableString(instance.LocalIpAddress.ValueStringPointer()),
			})
		}

		convertedInstanceGroups = append(convertedInstanceGroups, vertica.VerticaInstanceGroupRequestV1Dot3{
			BlockStorageGroups: convertedBlockStorage,
			Instances:          convertedInstance,
			RoleType:           vertica.VerticaInstanceGroupRoleType(instanceGroup.RoleType.ValueString()),
			ServerTypeName:     instanceGroup.ServerTypeName.ValueString(),
		})
	}

	// MaintenanceOption
	var maintenanceOption = request.MaintenanceOption
	var convertedMaintenanceOption = &vertica.MaintenanceOption{}

	if client.CheckMaintenanceOption(maintenanceOption) {
		convertedMaintenanceOption = nil
	} else {
		var startingDayOfWeek, _ = vertica.NewDayOfWeekFromValue(maintenanceOption.StartingDayOfWeek.ValueString())
		convertedMaintenanceOption = &vertica.MaintenanceOption{
			PeriodHour:        maintenanceOption.PeriodHour.ValueStringPointer(),
			StartingTime:      maintenanceOption.StartingTime.ValueStringPointer(),
			StartingDayOfWeek: startingDayOfWeek,
		}
	}

	//Tags
	var TagsObject []vertica.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := vertica.Tag{
			Key:   &k,
			Value: *vertica.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.VerticaClusterCreateRequestV1Dot3(vertica.VerticaClusterCreateRequestV1Dot3{
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      request.DbaasEngineVersionId.ValueString(),
		InitConfigOption:          convertedInitConfigOption,
		InstanceGroups:            convertedInstanceGroups,
		InstanceNamePrefix:        request.InstanceNamePrefix.ValueString(),
		Name:                      request.Name.ValueString(),
		NatEnabled:                *vertica.NewNullableBool(request.NatEnabled.ValueBoolPointer()),
		SubnetId:                  request.SubnetId.ValueString(),
		LocalSubnetId:             *vertica.NewNullableString(request.LocalSubnetId.ValueStringPointer()),
		Timezone:                  request.Timezone.ValueString(),
		MaintenanceOption:         *vertica.NewNullableMaintenanceOption(convertedMaintenanceOption),
		Tags:                      TagsObject,
		License:                   request.License.ValueStringPointer(),
		ServiceWatchLogCollection: *vertica.NewNullableBool(request.ServiceWatchLogCollection.ValueBoolPointer()),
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

func (client *Client) GetCluster(ctx context.Context, clusterId string) (*vertica.VerticaClusterDetailResponseV1Dot3, int, error) {
	req := client.sdkClient.VerticaV1VerticaClustersApiAPI.VerticaShowCluster(ctx, clusterId)
	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

func (client *Client) DeleteCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.VerticaV1VerticaClustersApiAPI.VerticaDeleteCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StopCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.VerticaV1VerticaClustersApiAPI.VerticaStopCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StartCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.VerticaV1VerticaClustersApiAPI.VerticaStartCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBackup(ctx context.Context, clusterId string, startingTimeHour string, retentionPeriodDay string) error {
	req := client.sdkClient.VerticaV1VerticaBackupApiAPI.VerticaSetBackup(ctx, clusterId)

	req = req.BackupSettingExcludingArchiveRequest(vertica.BackupSettingExcludingArchiveRequest{
		RetentionPeriodDay: retentionPeriodDay,
		StartingTimeHour:   startingTimeHour,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UnSetBackup(ctx context.Context, clusterId string) error {
	req := client.sdkClient.VerticaV1VerticaBackupApiAPI.VerticaUnsetBackup(ctx, clusterId)

	// OTP 미사용이므로 session_id 는 명시적 null 로 전송한다.
	req = req.OtpSessionIdRequest(vertica.OtpSessionIdRequest{
		SessionId: *vertica.NewNullableString(nil),
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetSecurityGroupRules(ctx context.Context, clusterId string, addedIPs []string, removedIps []string) error {
	req := client.sdkClient.VerticaV1VerticaInstancesApiAPI.VerticaSetSecurityGroupRules(ctx, clusterId)

	req = req.UpdateSecurityGroupRulesRequest(vertica.UpdateSecurityGroupRulesRequest{
		AddIpAddresses: addedIPs,
		DelIpAddresses: removedIps,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetServerType(ctx context.Context, instanceGroupId string, serverTypeName string) error {
	req := client.sdkClient.VerticaV1VerticaInstancesApiAPI.VerticaSetServerType(ctx, instanceGroupId)
	reqState := &vertica.InstanceGroupResizeRequest{ServerTypeName: serverTypeName}
	req = req.InstanceGroupResizeRequest(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBlockStorageSize(ctx context.Context, blockStorageGroupId string, sizeGb int32, maxIops int32, maxThroughput int32) error {
	req := client.sdkClient.VerticaV1VerticaInstancesApiAPI.VerticaSetBlockStorageSize(ctx, blockStorageGroupId)
	reqState := &vertica.VerticaResizeBlockStorageGroupRequestV1Dot3{SizeGb: sizeGb}
	if maxIops != 0 {
		reqState.MaxIops = *vertica.NewNullableInt32(&maxIops)
	}
	if maxThroughput != 0 {
		reqState.MaxThroughput = *vertica.NewNullableInt32(&maxThroughput)
	}
	req = req.VerticaResizeBlockStorageGroupRequestV1Dot3(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) AddBlockStorages(ctx context.Context, instanceGroupId string, roleType string, sizeGb int32, volumeType string, maxIops int32, maxThroughput int32) error {
	req := client.sdkClient.VerticaV1VerticaInstancesApiAPI.VerticaAddBlockStorages(ctx, instanceGroupId)
	reqState := &vertica.VerticaAddBlockStoragesRequestV1Dot3{
		RoleType:   vertica.ExtraBlockStorageGroupRoleType(roleType),
		SizeGb:     sizeGb,
		VolumeType: vertica.VolumeType(volumeType).Ptr(),
	}
	if maxIops != 0 {
		reqState.MaxIops = *vertica.NewNullableInt32(&maxIops)
	}
	if maxThroughput != 0 {
		reqState.MaxThroughput = *vertica.NewNullableInt32(&maxThroughput)
	}
	req = req.VerticaAddBlockStoragesRequestV1Dot3(*reqState)
	_, _, err := req.Execute()
	return err
}

func MapInstanceGroupResponses(sdkResp []vertica.InstanceGroupResponseWithLocalIp) []database.InstanceGroupResponse {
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
			var pubIP, serviceIP, zoneName, localIP string
			if it.ServiceIpAddress.Get() != nil {
				serviceIP = *it.ServiceIpAddress.Get()
			}
			if it.PublicIpId.Get() != nil {
				pubIP = *it.PublicIpId.Get()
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

// instance
// 클러스터 내 특정 인스턴스의 상세 정보를 조회한다.
func (client *Client) GetInstance(ctx context.Context, clusterId string, instanceName string) (*vertica.InstanceDetailResponse, error) {
	req := client.sdkClient.VerticaV1VerticaInstancesApiAPI.VerticaShowInstance(ctx, clusterId, instanceName)
	resp, _, err := req.Execute()
	return resp, err
}

// SetMaintenance sets or updates the weekly maintenance window. startHour and
// startMinute are the HH and mm of the HHMM start time.
func (client *Client) SetMaintenance(ctx context.Context, clusterId string, startDayOfWeek string, startHour string, startMinute string, termHour string) error {
	day, err := vertica.NewDayOfWeekFromValue(startDayOfWeek)
	if err != nil {
		return err
	}
	req := client.sdkClient.VerticaV1VerticaMaintenanceApiAPI.VerticaSetMaintenance(ctx, clusterId)
	req = req.MaintenanceRequest(vertica.MaintenanceRequest{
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
	_, _, err := client.sdkClient.VerticaV1VerticaMaintenanceApiAPI.VerticaUnsetMaintenance(ctx, clusterId).Execute()
	return err
}

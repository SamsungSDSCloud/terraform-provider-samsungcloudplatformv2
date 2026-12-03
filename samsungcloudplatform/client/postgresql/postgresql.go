package postgresql

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	postgresql "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/postgresql/1.4"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *postgresql.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: postgresql.NewAPIClient(config),
	}
}

// clusterlist (ctx, ClusterDataSource) - (RdbClusterPageResponse)
func (client *Client) GetClusterList(ctx context.Context, request ClusterDataSource) (*postgresql.RdbClusterPageResponse, error) {
	req := client.sdkClient.PostgresqlV1PostgresqlClustersApiAPI.PostgresqlListClusters(ctx)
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
func (client *Client) GetEngineVersionList(ctx context.Context, id string, productImageType string, eosIncluded *bool) (*postgresql.EngineListResponse, error) {
	req := client.sdkClient.PostgresqlV1PostgresqlMasterDataApiAPI.PostgresqlListEngineVersions(ctx)
	if id != "" {
		req = req.Id(id)
	}
	if productImageType != "" {
		req = req.ProductImageType(postgresql.ProductImageType(productImageType))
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
func (client *Client) GetInstance(ctx context.Context, clusterId string, instanceName string) (*postgresql.InstanceDetailResponse, error) {
	req := client.sdkClient.PostgresqlV1PostgresqlInstancesApiAPI.PostgresqlShowInstance(ctx, clusterId, instanceName)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateCluster(ctx context.Context, request ClusterResource) (*postgresql.AsyncResponse, error) {
	req := client.sdkClient.PostgresqlV1PostgresqlClustersApiAPI.PostgresqlCreateCluster(ctx)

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
	var convertedBackupOption = &postgresql.PostgresqlBackupOption{}

	if client.CheckBackupConfig(initConfigOption) {
		convertedBackupOption = nil
	} else {
		convertedBackupOption = &postgresql.PostgresqlBackupOption{
			ArchiveFrequencyMinute: *postgresql.NewNullableString(initConfigOption.BackupOption.ArchiveFrequencyMinute.ValueStringPointer()),
			RetentionPeriodDay:     *postgresql.NewNullableString(initConfigOption.BackupOption.RetentionPeriodDay.ValueStringPointer()),
			StartingTimeHour:       *postgresql.NewNullableString(initConfigOption.BackupOption.StartingTimeHour.ValueStringPointer()),
		}
	}

	var convertedInitConfigOption = postgresql.PostgresqlInitConfigOptionRequest{
		AuditEnabled:         initConfigOption.AuditEnabled.ValueBoolPointer(),
		BackupOption:         *postgresql.NewNullablePostgresqlBackupOption(convertedBackupOption),
		DatabaseEncoding:     *postgresql.NewNullableString(initConfigOption.DatabaseEncoding.ValueStringPointer()),
		DatabaseLocale:       *postgresql.NewNullableString(initConfigOption.DatabaseLocale.ValueStringPointer()),
		DatabaseName:         initConfigOption.DatabaseName.ValueString(),
		DatabasePort:         *postgresql.NewNullableInt32(initConfigOption.DatabasePort.ValueInt32Pointer()),
		DatabaseUserName:     initConfigOption.DatabaseUserName.ValueString(),
		DatabaseUserPassword: initConfigOption.DatabaseUserPassword.ValueString(),
	}

	// InstanceGroups
	var convertedInstanceGroups []postgresql.RdbInstanceGroupRequestV1Dot4
	var igVals []database.InstanceGroup
	request.InstanceGroups.ElementsAs(ctx, &igVals, false)
	for _, instanceGroup := range igVals {
		var convertedBlockStorage []postgresql.RdbBlockStorageGroupRequestWithQos
		var bsVals []database.BlockStorageGroup
		instanceGroup.BlockStorageGroups.ElementsAs(ctx, &bsVals, false)
		for _, blockStorage := range bsVals {
			convertedBlockStorage = append(convertedBlockStorage, postgresql.RdbBlockStorageGroupRequestWithQos{
				MaxIops:       *postgresql.NewNullableInt32(blockStorage.MaxIops.ValueInt32Pointer()),
				MaxThroughput: *postgresql.NewNullableInt32(blockStorage.MaxThroughput.ValueInt32Pointer()),
				RoleType:      postgresql.BlockStorageGroupRoleType(blockStorage.RoleType.ValueString()),
				SizeGb:        blockStorage.SizeGb.ValueInt32(),
				VolumeType:    postgresql.VolumeType(blockStorage.VolumeType.ValueString()).Ptr(),
			})
		}

		var convertedInstance []postgresql.RdbInstanceRequestV1Dot4
		var instVals []database.Instance
		instanceGroup.Instances.ElementsAs(ctx, &instVals, false)
		for _, instance := range instVals {
			convertedInstance = append(convertedInstance, postgresql.RdbInstanceRequestV1Dot4{
				RoleType:         postgresql.RdbInstanceRoleType(instance.RoleType.ValueString()),
				ServiceIpAddress: *postgresql.NewNullableString(instance.ServiceIpAddress.ValueStringPointer()),
				PublicIpId:       *postgresql.NewNullableString(instance.PublicIpId.ValueStringPointer()),
				ZoneName:         *postgresql.NewNullableString(instance.ZoneName.ValueStringPointer()),
				LocalIpAddress:   *postgresql.NewNullableString(instance.LocalIpAddress.ValueStringPointer()),
			})
		}

		convertedInstanceGroups = append(convertedInstanceGroups, postgresql.RdbInstanceGroupRequestV1Dot4{
			BlockStorageGroups: convertedBlockStorage,
			Instances:          convertedInstance,
			RoleType:           postgresql.RdbInstanceGroupRoleType(instanceGroup.RoleType.ValueString()),
			ServerTypeName:     instanceGroup.ServerTypeName.ValueString(),
		})
	}

	// MaintenanceOption
	var maintenanceOption = request.MaintenanceOption
	var convertedMaintenanceOption = &postgresql.MaintenanceOption{}

	if client.CheckMaintenanceOption(maintenanceOption) {
		convertedMaintenanceOption = nil
	} else {
		var startingDayOfWeek, _ = postgresql.NewDayOfWeekFromValue(maintenanceOption.StartingDayOfWeek.ValueString())
		convertedMaintenanceOption = &postgresql.MaintenanceOption{
			PeriodHour:        maintenanceOption.PeriodHour.ValueStringPointer(),
			StartingTime:      maintenanceOption.StartingTime.ValueStringPointer(),
			StartingDayOfWeek: startingDayOfWeek,
		}
	}

	//Tags
	var TagsObject []postgresql.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := postgresql.Tag{
			Key:   &k,
			Value: *postgresql.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.PostgresqlClusterCreateRequestV1Dot4(postgresql.PostgresqlClusterCreateRequestV1Dot4{
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      request.DbaasEngineVersionId.ValueString(),
		NatEnabled:                request.NatEnabled.ValueBoolPointer(),
		HaEnabled:                 request.HaEnabled.ValueBoolPointer(),
		InitConfigOption:          convertedInitConfigOption,
		InstanceGroups:            convertedInstanceGroups,
		InstanceNamePrefix:        request.InstanceNamePrefix.ValueString(),
		Name:                      request.Name.ValueString(),
		OriginClusterId:           *postgresql.NewNullableString(request.OriginClusterId.ValueStringPointer()),
		SubnetId:                  request.SubnetId.ValueString(),
		LocalSubnetId:             *postgresql.NewNullableString(request.LocalSubnetId.ValueStringPointer()),
		Timezone:                  request.Timezone.ValueString(),
		MaintenanceOption:         *postgresql.NewNullableMaintenanceOption(convertedMaintenanceOption),
		Tags:                      TagsObject,
		VipPublicIpId:             *postgresql.NewNullableString(request.VipPublicIpId.ValueStringPointer()),
		VirtualIpAddress:          *postgresql.NewNullableString(request.VirtualIpAddress.ValueStringPointer()),
		ServiceWatchLogCollection: *postgresql.NewNullableBool(request.ServiceWatchLogCollection.ValueBoolPointer()),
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

func (client *Client) GetCluster(ctx context.Context, clusterId string) (*postgresql.PostgresqlClusterDetailResponseV1Dot4, int, error) {
	req := client.sdkClient.PostgresqlV1PostgresqlClustersApiAPI.PostgresqlShowCluster(ctx, clusterId)
	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

func (client *Client) DeleteCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.PostgresqlV1PostgresqlClustersApiAPI.PostgresqlDeleteCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StopCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.PostgresqlV1PostgresqlClustersApiAPI.PostgresqlStopCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StartCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.PostgresqlV1PostgresqlClustersApiAPI.PostgresqlStartCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBackup(ctx context.Context, clusterId string, archiveFrequencyMinute string, startingTimeHour string, retentionPeriodDay string) error {
	req := client.sdkClient.PostgresqlV1PostgresqlBackupApiAPI.PostgresqlSetBackup(ctx, clusterId)

	req = req.BackupSettingRequest(postgresql.BackupSettingRequest{
		ArchiveFrequencyMinute: archiveFrequencyMinute,
		RetentionPeriodDay:     retentionPeriodDay,
		StartingTimeHour:       startingTimeHour,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UnSetBackup(ctx context.Context, clusterId string) error {
	req := client.sdkClient.PostgresqlV1PostgresqlBackupApiAPI.PostgresqlUnsetBackup(ctx, clusterId)

	// OTP 미사용이므로 session_id 는 명시적 null 로 전송한다.
	req = req.OtpSessionIdRequest(postgresql.OtpSessionIdRequest{
		SessionId: *postgresql.NewNullableString(nil),
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetSecurityGroupRules(ctx context.Context, clusterId string, addedIPs []string, removedIps []string) error {
	req := client.sdkClient.PostgresqlV1PostgresqlInstancesApiAPI.PostgresqlSetSecurityGroupRules(ctx, clusterId)

	req = req.UpdateSecurityGroupRulesRequest(postgresql.UpdateSecurityGroupRulesRequest{
		AddIpAddresses: addedIPs,
		DelIpAddresses: removedIps,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetServerType(ctx context.Context, instanceGroupId string, serverTypeName string) error {
	req := client.sdkClient.PostgresqlV1PostgresqlInstancesApiAPI.PostgresqlSetServerType(ctx, instanceGroupId)
	reqState := &postgresql.InstanceGroupResizeRequest{ServerTypeName: serverTypeName}
	req = req.InstanceGroupResizeRequest(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBlockStorageSize(ctx context.Context, blockStorageGroupId string, sizeGb int32, maxIops *int32, maxThroughput *int32) error {
	req := client.sdkClient.PostgresqlV1PostgresqlInstancesApiAPI.PostgresqlSetBlockStorageSize(ctx, blockStorageGroupId)
	reqState := &postgresql.PostgresqlResizeBlockStorageGroupRequestV1Dot4{
		SizeGb:        sizeGb,
		MaxIops:       *postgresql.NewNullableInt32(maxIops),
		MaxThroughput: *postgresql.NewNullableInt32(maxThroughput),
	}
	req = req.PostgresqlResizeBlockStorageGroupRequestV1Dot4(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) AddBlockStorages(ctx context.Context, instanceGroupId string, roleType string, sizeGb int32, volumeType string, maxIops *int32, maxThroughput *int32) error {
	req := client.sdkClient.PostgresqlV1PostgresqlInstancesApiAPI.PostgresqlAddBlockStorages(ctx, instanceGroupId)
	reqState := &postgresql.PostgresqlAddBlockStoragesRequestV1Dot4{
		RoleType:      postgresql.ExtraBlockStorageGroupRoleType(roleType),
		SizeGb:        sizeGb,
		VolumeType:    postgresql.VolumeType(volumeType).Ptr(),
		MaxIops:       *postgresql.NewNullableInt32(maxIops),
		MaxThroughput: *postgresql.NewNullableInt32(maxThroughput),
	}
	req = req.PostgresqlAddBlockStoragesRequestV1Dot4(*reqState)
	_, _, err := req.Execute()
	return err
}

func MapInstanceGroupResponses(sdkResp []postgresql.InstanceGroupResponseWithLocalIp) []database.InstanceGroupResponse {
	if sdkResp == nil {
		return nil
	}

	result := make([]database.InstanceGroupResponse, len(sdkResp))
	for i, ig := range sdkResp {
		bsGroups := make([]database.BlockStorageGroupResponse, len(ig.BlockStorageGroups))
		for j, bs := range ig.BlockStorageGroups {
			bsGroups[j] = database.BlockStorageGroupResponse{
				Id:            bs.Id,
				Name:          bs.Name,
				RoleType:      string(bs.RoleType),
				SizeGb:        bs.SizeGb,
				VolumeType:    string(bs.VolumeType),
				MaxIops:       bs.GetMaxIops(),
				MaxThroughput: bs.GetMaxThroughput(),
			}
		}

		instances := make([]database.InstanceResponse, len(ig.Instances))
		for j, it := range ig.Instances {
			var pubIP, serviceIP, zone, localIP string
			if it.ServiceIpAddress.Get() != nil {
				serviceIP = *it.ServiceIpAddress.Get()
			}
			if it.PublicIpId.Get() != nil {
				pubIP = *it.PublicIpId.Get()
			}
			if it.Zone.Get() != nil {
				zone = *it.Zone.Get()
			}
			if it.LocalIpAddress.Get() != nil {
				localIP = *it.LocalIpAddress.Get()
			}

			instances[j] = database.InstanceResponse{
				Name:             it.Name,
				PublicIpId:       pubIP,
				RoleType:         string(it.RoleType),
				ServiceIpAddress: serviceIP,
				ZoneName:         zone,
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
	day, err := postgresql.NewDayOfWeekFromValue(startDayOfWeek)
	if err != nil {
		return err
	}
	req := client.sdkClient.PostgresqlV1PostgresqlMaintenanceApiAPI.PostgresqlSetMaintenance(ctx, clusterId)
	req = req.MaintenanceRequest(postgresql.MaintenanceRequest{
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
	_, _, err := client.sdkClient.PostgresqlV1PostgresqlMaintenanceApiAPI.PostgresqlUnsetMaintenance(ctx, clusterId).Execute()
	return err
}

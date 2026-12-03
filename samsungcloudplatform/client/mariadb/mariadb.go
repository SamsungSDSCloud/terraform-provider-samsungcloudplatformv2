package mariadb

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	mariadb "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/mariadb/1.4"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *mariadb.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: mariadb.NewAPIClient(config),
	}
}

func (client *Client) GetClusterList(ctx context.Context, request ClusterDataSource) (*mariadb.RdbClusterPageResponse, error) {
	req := client.sdkClient.MariadbV1MariadbClustersApiAPI.MariadbListClusters(ctx)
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
func (client *Client) GetEngineVersionList(ctx context.Context, id string, productImageType string, eosIncluded *bool) (*mariadb.EngineListResponse, error) {
	req := client.sdkClient.MariadbV1MariadbMasterDataApiAPI.MariadbListEngineVersions(ctx)
	if id != "" {
		req = req.Id(id)
	}
	if productImageType != "" {
		req = req.ProductImageType(mariadb.ProductImageType(productImageType))
	}
	if eosIncluded != nil {
		req = req.EosIncluded(*eosIncluded)
	}

	resp, _, err := req.Execute()
	return resp, err
}

// instance
// 클러스터 내 특정 인스턴스의 상세 정보를 조회한다.
func (client *Client) GetInstance(ctx context.Context, clusterId string, instanceName string) (*mariadb.InstanceDetailResponse, error) {
	req := client.sdkClient.MariadbV1MariadbInstancesApiAPI.MariadbShowInstance(ctx, clusterId, instanceName)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateCluster(ctx context.Context, request ClusterResource) (*mariadb.AsyncResponse, error) {
	req := client.sdkClient.MariadbV1MariadbClustersApiAPI.MariadbCreateCluster(ctx)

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
	var convertedBackupOption = &mariadb.MariadbBackupOption{}

	if client.CheckBackupConfig(initConfigOption) {
		convertedBackupOption = nil
	} else {
		convertedBackupOption = &mariadb.MariadbBackupOption{
			ArchiveFrequencyMinute: *mariadb.NewNullableString(initConfigOption.BackupOption.ArchiveFrequencyMinute.ValueStringPointer()),
			RetentionPeriodDay:     *mariadb.NewNullableString(initConfigOption.BackupOption.RetentionPeriodDay.ValueStringPointer()),
			StartingTimeHour:       *mariadb.NewNullableString(initConfigOption.BackupOption.StartingTimeHour.ValueStringPointer()),
		}
	}

	var convertedInitConfigOption = mariadb.MariadbInitConfigOptionRequest{
		AuditEnabled:         initConfigOption.AuditEnabled.ValueBoolPointer(),
		DatabaseName:         initConfigOption.DatabaseName.ValueString(),
		DatabaseUserName:     initConfigOption.DatabaseUserName.ValueString(),
		DatabaseUserPassword: initConfigOption.DatabaseUserPassword.ValueString(),
		DatabasePort:         *mariadb.NewNullableInt32(initConfigOption.DatabasePort.ValueInt32Pointer()),
		DatabaseCharacterSet: *mariadb.NewNullableString(initConfigOption.DatabaseCharacterSet.ValueStringPointer()),
		BackupOption:         *mariadb.NewNullableMariadbBackupOption(convertedBackupOption),
	}

	// InstanceGroups
	var convertedInstanceGroups []mariadb.RdbInstanceGroupRequestV1Dot4
	var igVals []database.InstanceGroup
	request.InstanceGroups.ElementsAs(ctx, &igVals, false)
	for _, instanceGroup := range igVals {
		var convertedBlockStorage []mariadb.RdbBlockStorageGroupRequestWithQos
		var bsVals []database.BlockStorageGroup
		instanceGroup.BlockStorageGroups.ElementsAs(ctx, &bsVals, false)
		for _, blockStorage := range bsVals {
			convertedBlockStorage = append(convertedBlockStorage, mariadb.RdbBlockStorageGroupRequestWithQos{
				RoleType:      mariadb.BlockStorageGroupRoleType(blockStorage.RoleType.ValueString()),
				SizeGb:        blockStorage.SizeGb.ValueInt32(),
				VolumeType:    mariadb.VolumeType(blockStorage.VolumeType.ValueString()).Ptr(),
				MaxIops:       *mariadb.NewNullableInt32(blockStorage.MaxIops.ValueInt32Pointer()),
				MaxThroughput: *mariadb.NewNullableInt32(blockStorage.MaxThroughput.ValueInt32Pointer()),
			})
		}

		var convertedInstance []mariadb.RdbInstanceRequestV1Dot4
		var instVals []database.Instance
		instanceGroup.Instances.ElementsAs(ctx, &instVals, false)
		for _, instance := range instVals {
			convertedInstance = append(convertedInstance, mariadb.RdbInstanceRequestV1Dot4{
				RoleType:         mariadb.RdbInstanceRoleType(instance.RoleType.ValueString()),
				ServiceIpAddress: *mariadb.NewNullableString(instance.ServiceIpAddress.ValueStringPointer()),
				PublicIpId:       *mariadb.NewNullableString(instance.PublicIpId.ValueStringPointer()),
				ZoneName:         *mariadb.NewNullableString(instance.ZoneName.ValueStringPointer()),
				LocalIpAddress:   *mariadb.NewNullableString(instance.LocalIpAddress.ValueStringPointer()),
			})
		}

		convertedInstanceGroups = append(convertedInstanceGroups, mariadb.RdbInstanceGroupRequestV1Dot4{
			BlockStorageGroups: convertedBlockStorage,
			Instances:          convertedInstance,
			RoleType:           mariadb.RdbInstanceGroupRoleType(instanceGroup.RoleType.ValueString()),
			ServerTypeName:     instanceGroup.ServerTypeName.ValueString(),
		})
	}

	// MaintenanceOption
	var maintenanceOption = request.MaintenanceOption
	var convertedMaintenanceOption = &mariadb.MaintenanceOption{}

	if client.CheckMaintenanceOption(maintenanceOption) {
		convertedMaintenanceOption = nil
	} else {
		var startingDayOfWeek, _ = mariadb.NewDayOfWeekFromValue(maintenanceOption.StartingDayOfWeek.ValueString())
		convertedMaintenanceOption = &mariadb.MaintenanceOption{
			PeriodHour:        maintenanceOption.PeriodHour.ValueStringPointer(),
			StartingTime:      maintenanceOption.StartingTime.ValueStringPointer(),
			StartingDayOfWeek: startingDayOfWeek,
		}
	}

	//Tags
	var TagsObject []mariadb.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := mariadb.Tag{
			Key:   &k,
			Value: *mariadb.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.MariadbClusterCreateRequestV1Dot4(mariadb.MariadbClusterCreateRequestV1Dot4{
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      request.DbaasEngineVersionId.ValueString(),
		NatEnabled:                request.NatEnabled.ValueBoolPointer(),
		HaEnabled:                 request.HaEnabled.ValueBoolPointer(),
		InitConfigOption:          convertedInitConfigOption,
		InstanceGroups:            convertedInstanceGroups,
		InstanceNamePrefix:        request.InstanceNamePrefix.ValueString(),
		LocalSubnetId:             *mariadb.NewNullableString(request.LocalSubnetId.ValueStringPointer()),
		Name:                      request.Name.ValueString(),
		OriginClusterId:           *mariadb.NewNullableString(request.OriginClusterId.ValueStringPointer()),
		SubnetId:                  request.SubnetId.ValueString(),
		Timezone:                  request.Timezone.ValueString(),
		MaintenanceOption:         *mariadb.NewNullableMaintenanceOption(convertedMaintenanceOption),
		Tags:                      TagsObject,
		VipPublicIpId:             *mariadb.NewNullableString(request.VipPublicIpId.ValueStringPointer()),
		VirtualIpAddress:          *mariadb.NewNullableString(request.VirtualIpAddress.ValueStringPointer()),
		ServiceWatchLogCollection: *mariadb.NewNullableBool(request.ServiceWatchLogCollection.ValueBoolPointer()),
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

func (client *Client) GetCluster(ctx context.Context, clusterId string) (*mariadb.MariadbClusterDetailResponseV1Dot4, int, error) {
	req := client.sdkClient.MariadbV1MariadbClustersApiAPI.MariadbShowCluster(ctx, clusterId)
	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

func (client *Client) DeleteCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.MariadbV1MariadbClustersApiAPI.MariadbDeleteCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StopCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.MariadbV1MariadbClustersApiAPI.MariadbStopCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StartCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.MariadbV1MariadbClustersApiAPI.MariadbStartCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetServerType(ctx context.Context, instanceGroupId string, serverTypeName string) error {
	req := client.sdkClient.MariadbV1MariadbInstancesApiAPI.MariadbSetServerType(ctx, instanceGroupId)
	reqState := &mariadb.InstanceGroupResizeRequest{ServerTypeName: serverTypeName}
	req = req.InstanceGroupResizeRequest(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBlockStorageSize(ctx context.Context, blockStorageGroupId string, sizeGb int32, maxIops *int32, maxThroughput *int32) error {
	req := client.sdkClient.MariadbV1MariadbInstancesApiAPI.MariadbSetBlockStorageSize(ctx, blockStorageGroupId)
	reqState := &mariadb.MariadbResizeBlockStorageGroupRequestV1Dot4{
		SizeGb:        sizeGb,
		MaxIops:       *mariadb.NewNullableInt32(maxIops),
		MaxThroughput: *mariadb.NewNullableInt32(maxThroughput),
	}
	req = req.MariadbResizeBlockStorageGroupRequestV1Dot4(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) AddBlockStorages(ctx context.Context, instanceGroupId string, roleType string, sizeGb int32, volumeType string, maxIops *int32, maxThroughput *int32) error {
	req := client.sdkClient.MariadbV1MariadbInstancesApiAPI.MariadbAddBlockStorages(ctx, instanceGroupId)
	reqState := &mariadb.MariadbAddBlockStoragesRequestV1Dot4{
		RoleType:      mariadb.ExtraBlockStorageGroupRoleType(roleType),
		SizeGb:        sizeGb,
		VolumeType:    mariadb.VolumeType(volumeType).Ptr(),
		MaxIops:       *mariadb.NewNullableInt32(maxIops),
		MaxThroughput: *mariadb.NewNullableInt32(maxThroughput),
	}
	req = req.MariadbAddBlockStoragesRequestV1Dot4(*reqState)
	_, _, err := req.Execute()
	return err
}

func MapInstanceGroupResponses(sdkResp []mariadb.InstanceGroupResponseWithLocalIp) []database.InstanceGroupResponse {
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

func (client *Client) SetBackup(ctx context.Context, clusterId string, archiveFrequencyMinute string, startingTimeHour string, retentionPeriodDay string) error {
	req := client.sdkClient.MariadbV1MariadbBackupApiAPI.MariadbSetBackup(ctx, clusterId)

	req = req.BackupSettingRequest(mariadb.BackupSettingRequest{
		ArchiveFrequencyMinute: archiveFrequencyMinute,
		RetentionPeriodDay:     retentionPeriodDay,
		StartingTimeHour:       startingTimeHour,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UnSetBackup(ctx context.Context, clusterId string) error {
	req := client.sdkClient.MariadbV1MariadbBackupApiAPI.MariadbUnsetBackup(ctx, clusterId)

	// OTP 미사용이므로 session_id 는 명시적 null 로 전송한다.
	req = req.OtpSessionIdRequest(mariadb.OtpSessionIdRequest{
		SessionId: *mariadb.NewNullableString(nil),
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetSecurityGroupRules(ctx context.Context, clusterId string, addedIPs []string, removedIps []string) error {
	req := client.sdkClient.MariadbV1MariadbInstancesApiAPI.MariadbSetSecurityGroupRules(ctx, clusterId)

	req = req.UpdateSecurityGroupRulesRequest(mariadb.UpdateSecurityGroupRulesRequest{
		AddIpAddresses: addedIPs,
		DelIpAddresses: removedIps,
	})

	_, _, err := req.Execute()
	return err
}

// SetMaintenance sets or updates the weekly maintenance window. startHour and
// startMinute are the HH and mm of the HHMM start time.
func (client *Client) SetMaintenance(ctx context.Context, clusterId string, startDayOfWeek string, startHour string, startMinute string, termHour string) error {
	day, err := mariadb.NewDayOfWeekFromValue(startDayOfWeek)
	if err != nil {
		return err
	}
	req := client.sdkClient.MariadbV1MariadbMaintenanceApiAPI.MariadbSetMaintenance(ctx, clusterId)
	req = req.MaintenanceRequest(mariadb.MaintenanceRequest{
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
	_, _, err := client.sdkClient.MariadbV1MariadbMaintenanceApiAPI.MariadbUnsetMaintenance(ctx, clusterId).Execute()
	return err
}

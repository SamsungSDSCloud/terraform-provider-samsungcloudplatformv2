package mysql

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	mysql "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/mysql/1.4"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *mysql.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: mysql.NewAPIClient(config),
	}
}

func (client *Client) GetClusterList(ctx context.Context, request ClusterDataSource) (*mysql.RdbClusterPageResponse, error) {
	req := client.sdkClient.MysqlV1MysqlClustersApiAPI.MysqlListClusters(ctx)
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
func (client *Client) GetEngineVersionList(ctx context.Context, id string, productImageType string, eosIncluded *bool) (*mysql.EngineListResponse, error) {
	req := client.sdkClient.MysqlV1MysqlMasterDataApiAPI.MysqlListEngineVersions(ctx)
	if id != "" {
		req = req.Id(id)
	}
	if productImageType != "" {
		req = req.ProductImageType(mysql.ProductImageType(productImageType))
	}
	if eosIncluded != nil {
		req = req.EosIncluded(*eosIncluded)
	}

	resp, _, err := req.Execute()
	return resp, err
}

// instance
// 클러스터 내 특정 인스턴스의 상세 정보를 조회한다.
func (client *Client) GetInstance(ctx context.Context, clusterId string, instanceName string) (*mysql.InstanceDetailResponse, error) {
	req := client.sdkClient.MysqlV1MysqlInstancesApiAPI.MysqlShowInstance(ctx, clusterId, instanceName)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateCluster(ctx context.Context, request ClusterResource) (*mysql.AsyncResponse, error) {
	req := client.sdkClient.MysqlV1MysqlClustersApiAPI.MysqlCreateCluster(ctx)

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
	var convertedBackupOption = &mysql.MysqlBackupOption{}

	if client.CheckBackupConfig(initConfigOption) {
		convertedBackupOption = nil
	} else {
		convertedBackupOption = &mysql.MysqlBackupOption{
			ArchiveFrequencyMinute: *mysql.NewNullableString(initConfigOption.BackupOption.ArchiveFrequencyMinute.ValueStringPointer()),
			RetentionPeriodDay:     *mysql.NewNullableString(initConfigOption.BackupOption.RetentionPeriodDay.ValueStringPointer()),
			StartingTimeHour:       *mysql.NewNullableString(initConfigOption.BackupOption.StartingTimeHour.ValueStringPointer()),
		}
	}

	var convertedInitConfigOption = mysql.MysqlInitConfigOptionRequest{
		DatabaseName:          initConfigOption.DatabaseName.ValueString(),
		DatabaseUserName:      initConfigOption.DatabaseUserName.ValueString(),
		DatabaseUserPassword:  initConfigOption.DatabaseUserPassword.ValueString(),
		DatabasePort:          *mysql.NewNullableInt32(initConfigOption.DatabasePort.ValueInt32Pointer()),
		DatabaseCharacterSet:  *mysql.NewNullableString(initConfigOption.DatabaseCharacterSet.ValueStringPointer()),
		DatabaseCaseSensitive: initConfigOption.DatabaseCaseSensitive.ValueBoolPointer(),
		BackupOption:          *mysql.NewNullableMysqlBackupOption(convertedBackupOption),
	}

	// InstanceGroups
	var convertedInstanceGroups []mysql.RdbInstanceGroupRequestV1Dot4
	var igVals []database.InstanceGroup
	request.InstanceGroups.ElementsAs(ctx, &igVals, false)
	for _, instanceGroup := range igVals {
		var convertedBlockStorage []mysql.RdbBlockStorageGroupRequestWithQos
		var bsVals []database.BlockStorageGroup
		instanceGroup.BlockStorageGroups.ElementsAs(ctx, &bsVals, false)
		for _, blockStorage := range bsVals {
			convertedBlockStorage = append(convertedBlockStorage, mysql.RdbBlockStorageGroupRequestWithQos{
				RoleType:      mysql.BlockStorageGroupRoleType(blockStorage.RoleType.ValueString()),
				SizeGb:        blockStorage.SizeGb.ValueInt32(),
				VolumeType:    mysql.VolumeType(blockStorage.VolumeType.ValueString()).Ptr(),
				MaxIops:       *mysql.NewNullableInt32(blockStorage.MaxIops.ValueInt32Pointer()),
				MaxThroughput: *mysql.NewNullableInt32(blockStorage.MaxThroughput.ValueInt32Pointer()),
			})
		}

		var convertedInstance []mysql.RdbInstanceRequestV1Dot4
		var instVals []database.Instance
		instanceGroup.Instances.ElementsAs(ctx, &instVals, false)
		for _, instance := range instVals {
			convertedInstance = append(convertedInstance, mysql.RdbInstanceRequestV1Dot4{
				RoleType:         mysql.RdbInstanceRoleType(instance.RoleType.ValueString()),
				ServiceIpAddress: *mysql.NewNullableString(instance.ServiceIpAddress.ValueStringPointer()),
				PublicIpId:       *mysql.NewNullableString(instance.PublicIpId.ValueStringPointer()),
				ZoneName:         *mysql.NewNullableString(instance.ZoneName.ValueStringPointer()),
				LocalIpAddress:   *mysql.NewNullableString(instance.LocalIpAddress.ValueStringPointer()),
			})
		}

		convertedInstanceGroups = append(convertedInstanceGroups, mysql.RdbInstanceGroupRequestV1Dot4{
			BlockStorageGroups: convertedBlockStorage,
			Instances:          convertedInstance,
			RoleType:           mysql.RdbInstanceGroupRoleType(instanceGroup.RoleType.ValueString()),
			ServerTypeName:     instanceGroup.ServerTypeName.ValueString(),
		})
	}

	// MaintenanceOption
	var maintenanceOption = request.MaintenanceOption
	var convertedMaintenanceOption = &mysql.MaintenanceOption{}

	if client.CheckMaintenanceOption(maintenanceOption) {
		convertedMaintenanceOption = nil
	} else {
		var startingDayOfWeek, _ = mysql.NewDayOfWeekFromValue(maintenanceOption.StartingDayOfWeek.ValueString())
		convertedMaintenanceOption = &mysql.MaintenanceOption{
			PeriodHour:        maintenanceOption.PeriodHour.ValueStringPointer(),
			StartingTime:      maintenanceOption.StartingTime.ValueStringPointer(),
			StartingDayOfWeek: startingDayOfWeek,
		}
	}

	//Tags
	var TagsObject []mysql.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := mysql.Tag{
			Key:   &k,
			Value: *mysql.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObject = append(TagsObject, tagObject)
	}

	req = req.MysqlClusterCreateRequestV1Dot4(mysql.MysqlClusterCreateRequestV1Dot4{
		AllowableIpAddresses:      allowableIpAddresses,
		DbaasEngineVersionId:      request.DbaasEngineVersionId.ValueString(),
		NatEnabled:                request.NatEnabled.ValueBoolPointer(),
		HaEnabled:                 request.HaEnabled.ValueBoolPointer(),
		InitConfigOption:          convertedInitConfigOption,
		InstanceGroups:            convertedInstanceGroups,
		InstanceNamePrefix:        request.InstanceNamePrefix.ValueString(),
		Name:                      request.Name.ValueString(),
		OriginClusterId:           *mysql.NewNullableString(request.OriginClusterId.ValueStringPointer()),
		SubnetId:                  request.SubnetId.ValueString(),
		LocalSubnetId:             *mysql.NewNullableString(request.LocalSubnetId.ValueStringPointer()),
		Timezone:                  request.Timezone.ValueString(),
		MaintenanceOption:         *mysql.NewNullableMaintenanceOption(convertedMaintenanceOption),
		Tags:                      TagsObject,
		VipPublicIpId:             *mysql.NewNullableString(request.VipPublicIpId.ValueStringPointer()),
		VirtualIpAddress:          *mysql.NewNullableString(request.VirtualIpAddress.ValueStringPointer()),
		ServiceWatchLogCollection: *mysql.NewNullableBool(request.ServiceWatchLogCollection.ValueBoolPointer()),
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

func (client *Client) GetCluster(ctx context.Context, clusterId string) (*mysql.MysqlClusterDetailResponseV1Dot4, int, error) {
	req := client.sdkClient.MysqlV1MysqlClustersApiAPI.MysqlShowCluster(ctx, clusterId)
	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

func (client *Client) DeleteCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.MysqlV1MysqlClustersApiAPI.MysqlDeleteCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StopCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.MysqlV1MysqlClustersApiAPI.MysqlStopCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) StartCluster(ctx context.Context, clusterId string) error {
	req := client.sdkClient.MysqlV1MysqlClustersApiAPI.MysqlStartCluster(ctx, clusterId)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetServerType(ctx context.Context, instanceGroupId string, serverTypeName string) error {
	req := client.sdkClient.MysqlV1MysqlInstancesApiAPI.MysqlSetServerType(ctx, instanceGroupId)
	reqState := &mysql.InstanceGroupResizeRequest{ServerTypeName: serverTypeName}
	req = req.InstanceGroupResizeRequest(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) SetBlockStorageSize(ctx context.Context, blockStorageGroupId string, sizeGb int32, maxIops int32, maxThroughput int32) error {
	req := client.sdkClient.MysqlV1MysqlInstancesApiAPI.MysqlSetBlockStorageSize(ctx, blockStorageGroupId)
	reqState := &mysql.MysqlResizeBlockStorageGroupRequestV1Dot4{SizeGb: sizeGb}
	if maxIops != 0 {
		reqState.MaxIops = *mysql.NewNullableInt32(&maxIops)
	}
	if maxThroughput != 0 {
		reqState.MaxThroughput = *mysql.NewNullableInt32(&maxThroughput)
	}
	req = req.MysqlResizeBlockStorageGroupRequestV1Dot4(*reqState)
	_, _, err := req.Execute()
	return err
}

func (client *Client) AddBlockStorages(ctx context.Context, instanceGroupId string, roleType string, sizeGb int32, volumeType string, maxIops int32, maxThroughput int32) error {
	req := client.sdkClient.MysqlV1MysqlInstancesApiAPI.MysqlAddBlockStorages(ctx, instanceGroupId)
	reqState := &mysql.MysqlAddBlockStoragesRequestV1Dot4{
		RoleType:   mysql.ExtraBlockStorageGroupRoleType(roleType),
		SizeGb:     sizeGb,
		VolumeType: mysql.VolumeType(volumeType).Ptr(),
	}
	if maxIops != 0 {
		reqState.MaxIops = *mysql.NewNullableInt32(&maxIops)
	}
	if maxThroughput != 0 {
		reqState.MaxThroughput = *mysql.NewNullableInt32(&maxThroughput)
	}
	req = req.MysqlAddBlockStoragesRequestV1Dot4(*reqState)
	_, _, err := req.Execute()
	return err
}

func MapInstanceGroupResponses(sdkResp []mysql.InstanceGroupResponseWithLocalIp) []database.InstanceGroupResponse {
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
	req := client.sdkClient.MysqlV1MysqlBackupApiAPI.MysqlSetBackup(ctx, clusterId)

	req = req.BackupSettingRequest(mysql.BackupSettingRequest{
		ArchiveFrequencyMinute: archiveFrequencyMinute,
		RetentionPeriodDay:     retentionPeriodDay,
		StartingTimeHour:       startingTimeHour,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UnSetBackup(ctx context.Context, clusterId string) error {
	req := client.sdkClient.MysqlV1MysqlBackupApiAPI.MysqlUnsetBackup(ctx, clusterId)

	// OTP 미사용이므로 session_id 는 명시적 null 로 전송한다.
	req = req.OtpSessionIdRequest(mysql.OtpSessionIdRequest{
		SessionId: *mysql.NewNullableString(nil),
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) SetSecurityGroupRules(ctx context.Context, clusterId string, addedIPs []string, removedIps []string) error {
	req := client.sdkClient.MysqlV1MysqlInstancesApiAPI.MysqlSetSecurityGroupRules(ctx, clusterId)

	req = req.UpdateSecurityGroupRulesRequest(mysql.UpdateSecurityGroupRulesRequest{
		AddIpAddresses: addedIPs,
		DelIpAddresses: removedIps,
	})

	_, _, err := req.Execute()
	return err
}

// SetMaintenance sets or updates the weekly maintenance window. startHour and
// startMinute are the HH and mm of the HHMM start time.
func (client *Client) SetMaintenance(ctx context.Context, clusterId string, startDayOfWeek string, startHour string, startMinute string, termHour string) error {
	day, err := mysql.NewDayOfWeekFromValue(startDayOfWeek)
	if err != nil {
		return err
	}
	req := client.sdkClient.MysqlV1MysqlMaintenanceApiAPI.MysqlSetMaintenance(ctx, clusterId)
	req = req.MaintenanceRequest(mysql.MaintenanceRequest{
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
	_, _, err := client.sdkClient.MysqlV1MysqlMaintenanceApiAPI.MysqlUnsetMaintenance(ctx, clusterId).Execute()
	return err
}

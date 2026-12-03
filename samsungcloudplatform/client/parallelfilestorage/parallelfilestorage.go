package parallelfilestorage

import (
	"context"
	"fmt"
	"strings"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpparallelfilestorage "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/parallelfilestorage/1.2"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *scpparallelfilestorage.APIClient // 서비스의 client 를 구조체에 추가한다.
}

func NewClient(config *scpsdk.Configuration) *Client { // client 생성 함수를 추가한다.
	return &Client{
		Config:    config,
		sdkClient: scpparallelfilestorage.NewAPIClient(config),
	}
}

// Parallel FileStorage
func (client *Client) GetVolumeList(ctx context.Context, request VolumeDataSourceIds) (*scpparallelfilestorage.VolumeListResponseV1Dot1, error) {
	req := client.sdkClient.ParallelFilestorageV1VolumesAPIsAPI.ListVolumes(ctx)
	if !request.Offset.IsNull() {
		req = req.Offset(request.Offset.ValueInt32())
	}
	if !request.Limit.IsNull() {
		req = req.Limit(request.Limit.ValueInt32())
	}
	if !request.Sort.IsNull() {
		req = req.Sort(request.Sort.ValueString())
	}
	if !request.Name.IsNull() {
		req = req.Name(request.Name.ValueString())
	}
	if !request.TypeName.IsNull() {
		req = req.TypeName(request.TypeName.ValueString())
	}
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) CreateVolume(ctx context.Context, request VolumeResource) (*scpparallelfilestorage.VolumeV1Dot1, error) {
	req := client.sdkClient.ParallelFilestorageV1VolumesAPIsAPI.CreateVolume(ctx)

	if request.Id.ValueString() == "" {
		request.Id = types.StringNull()
	}

	// Tags
	var TagsObjects []scpparallelfilestorage.Tag
	for k, v := range request.Tags.Elements() {
		tagObject := scpparallelfilestorage.Tag{
			Key:   k,
			Value: *scpparallelfilestorage.NewNullableString(v.(types.String).ValueStringPointer()),
		}
		TagsObjects = append(TagsObjects, tagObject)
	}

	req = req.VolumeCreateRequestV1Dot1(scpparallelfilestorage.VolumeCreateRequestV1Dot1{
		Name:       request.Name.ValueString(),
		CapacityTb: request.CapacityTb.ValueInt32(),
		Tags:       TagsObjects,
		TypeName:   request.TypeName.ValueString(),
		Zone:       request.Zone.ValueString(),
	})

	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) GetVolume(ctx context.Context, id string) (*scpparallelfilestorage.VolumeShowResponseV1Dot1, error) {
	req := client.sdkClient.ParallelFilestorageV1VolumesAPIsAPI.ShowVolume(ctx, id)
	resp, _, err := req.Execute()
	return resp, err
}

func (client *Client) UpdateVolumeCapacityTb(ctx context.Context, id string, request VolumeResource) error {
	req := client.sdkClient.ParallelFilestorageV1VolumesAPIsAPI.SetVolumeCapacity(ctx, id)

	req = req.VolumeCapacityRequest(scpparallelfilestorage.VolumeCapacityRequest{
		CapacityTb: request.CapacityTb.ValueInt32(),
	})

	_, err := req.Execute()
	return err
}

func (client *Client) DeleteVolume(ctx context.Context, id string) error {
	req := client.sdkClient.ParallelFilestorageV1VolumesAPIsAPI.DeleteVolume(ctx, id)

	_, err := req.Execute()
	return err
}

// AccessRules
func (client *Client) GetVolumeAccessRules(ctx context.Context, id string) (*scpparallelfilestorage.AccessRuleListResponse, error) {
	req := client.sdkClient.ParallelFilestorageV1AccessRulesAPIsAPI.ListAccessRule(ctx, id)
	resp, _, err := req.Execute()
	return resp, err
}

// UpdateVolumeAccessRule adds or removes a single access rule (API v1.2 accepts one rule per request).
func (client *Client) UpdateVolumeAccessRule(ctx context.Context, id string, request AccessRuleResource, action string) error {
	req := client.sdkClient.ParallelFilestorageV1AccessRulesAPIsAPI.SetAccessRule(ctx, id)

	req = req.AccessRuleUpdateRequest(scpparallelfilestorage.AccessRuleUpdateRequest{
		Action:     action,
		ObjectId:   request.ObjectId.ValueString(),
		ObjectType: request.ObjectType.ValueString(),
	})
	_, _, err := req.Execute()
	return err
}

func BuildAccessRuleResourceID(volumeId, objectType, objectId string) string {
	return fmt.Sprintf("%s:%s:%s", volumeId, objectType, objectId)
}

func ParseAccessRuleResourceID(id string) (string, string, string, error) {
	parts := strings.Split(id, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", fmt.Errorf("unexpected import id format: %s", id)
	}
	return parts[0], parts[1], parts[2], nil
}

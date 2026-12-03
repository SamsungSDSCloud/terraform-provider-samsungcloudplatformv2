package kms

import (
	"context"
	"errors"
	"net/http"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	kms1d5 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/kms/1.5"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type Client struct {
	Config       *scpsdk.Configuration
	sdkClient1d5 *kms1d5.APIClient
}

// HTTPStatusError preserves a missing-resource response without relying on
// digits that may also appear in an unrelated error message.
type HTTPStatusError struct {
	Err        error
	StatusCode int
}

func (e *HTTPStatusError) Error() string { return e.Err.Error() }
func (e *HTTPStatusError) Unwrap() error { return e.Err }

func IsNotFound(err error) bool {
	var statusErr *HTTPStatusError
	return errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusNotFound
}

func preserveNotFound(err error, response *http.Response) error {
	if err != nil && response != nil && response.StatusCode == http.StatusNotFound {
		return &HTTPStatusError{Err: err, StatusCode: response.StatusCode}
	}
	return err
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:       config,
		sdkClient1d5: kms1d5.NewAPIClient(config),
	}
}

func (client *Client) CreateKey(ctx context.Context, request KeyResource) (*kms1d5.KeyShowResponseV1Dot4, error) {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.CreateKey(ctx)

	tags := make([]kms1d5.Tag, 0)
	for k, v := range request.Tags.Elements() {
		tagValue, ok := v.(types.String)
		if !ok {
			continue
		}
		tag := kms1d5.Tag{}
		tag.Key = k
		tag.Value = tagValue.ValueString()
		tags = append(tags, tag)
	}

	requestBody := kms1d5.KeyCreateMasterKeyRequestV1Dot4{
		AutoRotate:  request.AutoRotate.ValueString(),
		Description: request.Description.ValueString(),
		Name:        request.Name.ValueString(),
		Purpose:     request.Purpose.ValueString(),
		RotateCycle: request.RotateCycle.ValueInt32(),
		Tags:        tags,
	}

	if !request.AclCidr.IsNull() && !request.AclCidr.IsUnknown() && request.AclCidr.ValueString() != "" {
		requestBody.AclCidr = *kms1d5.NewNullableString(request.AclCidr.ValueStringPointer())
	}

	if !request.KeyType.IsNull() && !request.KeyType.IsUnknown() && request.KeyType.ValueString() != "" {
		keyType, _ := kms1d5.NewKmsKeyTypeEnumFromValue(request.KeyType.ValueString())
		requestBody.KeyType = keyType
	}

	if !request.PrivateAclEnabled.IsNull() && !request.PrivateAclEnabled.IsUnknown() {
		requestBody.PrivateAclEnabled = request.PrivateAclEnabled.ValueBoolPointer()
	}

	if !request.PrivateAclResourceIds.IsNull() && !request.PrivateAclResourceIds.IsUnknown() {
		requestBody.PrivateAclResources = ExpandPrivateAclResourceIds(request.PrivateAclResourceIds)
	}

	if !request.PublicAclEnabled.IsNull() && !request.PublicAclEnabled.IsUnknown() {
		requestBody.PublicAclEnabled = request.PublicAclEnabled.ValueBoolPointer()
	}

	req = req.KeyCreateMasterKeyRequestV1Dot4(requestBody)

	response, httpResponse, err := req.Execute()
	return response, preserveNotFound(err, httpResponse)
}

func (client *Client) GetKey(ctx context.Context, keyId string) (*kms1d5.KeyShowResponseIncludePrivateAclAndSrnV1Dot4, error) {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.ShowKey(ctx, keyId)

	response, httpResponse, err := req.Execute()
	return response, preserveNotFound(err, httpResponse)
}

func (client *Client) DeleteKey(ctx context.Context, keyId string) error {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.DeleteKey(ctx, keyId)
	req = req.IsDirectly(true)

	httpResponse, err := req.Execute()
	return preserveNotFound(err, httpResponse)
}

func (client *Client) UpdateDescription(ctx context.Context, keyId string, description string) (*kms1d5.KeyShowResponse, error) {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.UpdateDescription(ctx, keyId)

	req = req.KeyDescriptionRequest(kms1d5.KeyDescriptionRequest{
		Description: description,
	})

	response, httpResponse, err := req.Execute()
	return response, preserveNotFound(err, httpResponse)
}

func (client *Client) UpdateRotateInfo(ctx context.Context, keyId string, autoRotate string, rotateCycle int32) (*kms1d5.KeyShowResponse, error) {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.ChangeRotateInfo(ctx, keyId)

	req = req.KeyRotateInfoRequest(kms1d5.KeyRotateInfoRequest{
		AutoRotate:  autoRotate,
		RotateCycle: *kms1d5.NewNullableInt32(&rotateCycle),
	})

	response, httpResponse, err := req.Execute()
	return response, preserveNotFound(err, httpResponse)
}

func (client *Client) UpdateAclCidr(ctx context.Context, keyId string, aclCidr string, publicAclEnabled bool) (*kms1d5.KeyShowResponseV1Dot4, error) {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.KmsSetAclCidr(ctx, keyId)

	req = req.KeySetAclCidrRequest(kms1d5.KeySetAclCidrRequest{
		AclCidr:          *kms1d5.NewNullableString(&aclCidr),
		PublicAclEnabled: &publicAclEnabled,
	})

	response, httpResponse, err := req.Execute()
	return response, preserveNotFound(err, httpResponse)
}

func (client *Client) UpdatePrivateAcl(ctx context.Context, keyId string, privateAclEnabled bool, privateAclResourceIds types.Set) (*kms1d5.KeyShowResponseV1Dot4, error) {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.KmsSetPrivateAcl(ctx, keyId)

	req = req.KeySetPrivateAclRequest(kms1d5.KeySetPrivateAclRequest{
		PrivateAclEnabled:   &privateAclEnabled,
		PrivateAclResources: ExpandPrivateAclResourceIds(privateAclResourceIds),
	})

	response, httpResponse, err := req.Execute()
	return response, preserveNotFound(err, httpResponse)
}

func (client *Client) UpdateState(ctx context.Context, keyId string, state string) (*kms1d5.KeyShowResponse, error) {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.ChangeStateKey(ctx, keyId)

	req = req.KeyStateRequest(kms1d5.KeyStateRequest{
		State: state,
	})

	response, httpResponse, err := req.Execute()
	return response, preserveNotFound(err, httpResponse)
}

func (client *Client) ListKeys(ctx context.Context, request KeysDataSource) (*kms1d5.KeyPageResponseV1Dot2, error) {
	req := client.sdkClient1d5.KmsV1TransitConsoleApiAPI.ListKeys(ctx)
	if !request.Size.IsNull() && !request.Size.IsUnknown() {
		req = req.Size(request.Size.ValueInt32())
	}
	if !request.Page.IsNull() && !request.Page.IsUnknown() {
		req = req.Page(request.Page.ValueInt32())
	}
	if !request.Sort.IsNull() && !request.Sort.IsUnknown() {
		req = req.Sort(request.Sort.ValueString())
	}
	if !request.Name.IsNull() && !request.Name.IsUnknown() {
		req = req.Name(request.Name.ValueString())
	}

	response, httpResponse, err := req.Execute()
	return response, preserveNotFound(err, httpResponse)
}

// ExpandPrivateAclResourceIds converts the private_acl_resource_ids set to the request's resource list.
func ExpandPrivateAclResourceIds(value types.Set) *kms1d5.PrivateAclResources {
	resources := make([]kms1d5.PrivateAclResourceId, 0, len(value.Elements()))
	for _, element := range value.Elements() {
		str, ok := element.(types.String)
		if !ok {
			continue
		}
		resourceId := str.ValueString()
		resources = append(resources, kms1d5.PrivateAclResourceId{ResourceId: &resourceId})
	}
	return &kms1d5.PrivateAclResources{ArrayOfPrivateAclResourceId: &resources}
}

// FlattenPrivateAclResourceIds keeps only the resource IDs of the response's private ACL resources.
func FlattenPrivateAclResourceIds(ctx context.Context, value *kms1d5.PrivateAclResources1, diagnostics *diag.Diagnostics) types.Set {
	ids := []string{}
	if value != nil && value.ArrayOfPrivateAclResource != nil {
		for _, resource := range *value.ArrayOfPrivateAclResource {
			if resource.ResourceId != nil {
				ids = append(ids, *resource.ResourceId)
			}
		}
	}
	set, d := types.SetValueFrom(ctx, types.StringType, ids)
	diagnostics.Append(d...)
	return set
}

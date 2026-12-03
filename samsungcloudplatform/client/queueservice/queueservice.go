package queueservice

import (
	"context"
	"fmt"
	"math"
	"sort"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpqueueservice "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/queueservice/1.3"
)

type Client struct {
	Config    *scpsdk.Configuration
	sdkClient *scpqueueservice.APIClient
}

func NewClient(config *scpsdk.Configuration) *Client {
	return &Client{
		Config:    config,
		sdkClient: scpqueueservice.NewAPIClient(config),
	}
}

//------------------- Queue -------------------//

func (client *Client) CreateQueue(ctx context.Context, request QueueCreateParams) (*scpqueueservice.QueueCreateResponse, error) {
	body, err := toCreateRequest(request)
	if err != nil {
		return nil, err
	}

	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.CreateQueue(ctx)
	req = req.QueueCreateRequestV13(*body)

	resp, _, err := req.Execute()
	return resp, err
}

// GetQueue returns the queue detail and the HTTP status (0 when no response was received).
// Callers detect a deleted queue by comparing this status with http.StatusNotFound rather than by the
// error text (strings.HasPrefix(err.Error(), "404") in the development guide): the status code is exact
// and does not depend on the format of the SDK error message.
func (client *Client) GetQueue(ctx context.Context, queueId string) (*scpqueueservice.QueueShowResponseV13, int, error) {
	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.ShowQueue(ctx, queueId)
	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

// GetQueueAttributes requests attributes=All. The "name" query is required by the API model
// but not used by the backend; the queue name is sent, falling back to queueId when empty.
func (client *Client) GetQueueAttributes(ctx context.Context, queueId string, name string) (*scpqueueservice.GetAttributesResponseV13, int, error) {
	if name == "" {
		name = queueId
	}
	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.GetQueueAttributes(ctx, queueId)
	req = req.Attributes("All").Name(name)

	resp, httpResponse, err := req.Execute()
	if httpResponse == nil {
		return nil, 0, err
	}
	return resp, httpResponse.StatusCode, err
}

func (client *Client) UpdateQueueConfig(ctx context.Context, queueId string, request QueueConfigParams) error {
	body, err := toConfigRequest(request)
	if err != nil {
		return err
	}

	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.UpdateQueueConfig(ctx, queueId)
	req = req.ConfigSetRequestV13(*body)

	_, _, err = req.Execute()
	return err
}

func (client *Client) UpdateQueueDescription(ctx context.Context, queueId string, description string) error {
	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.UpdateQueueDescription(ctx, queueId)
	req = req.DescriptionSetRequest(scpqueueservice.DescriptionSetRequest{
		Description: description,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UpdateQueueDeduplication(ctx context.Context, queueId string, contentBased bool) error {
	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.UpdateQueueDeduplication(ctx, queueId)
	req = req.DeduplicationSetRequest(scpqueueservice.DeduplicationSetRequest{
		ContentBasedDeduplication: contentBased,
	})

	_, _, err := req.Execute()
	return err
}

func (client *Client) UpdateQueueDeduplicationScope(ctx context.Context, queueId string, scope string) error {
	scopeEnum, err := scpqueueservice.NewDeduplicationScopeEnumFromValue(scope)
	if err != nil {
		return fmt.Errorf("deduplication_scope: %w", err)
	}

	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.UpdateQueueDeduplicationScope(ctx, queueId)
	req = req.DeduplicationScopeSetRequest(scpqueueservice.DeduplicationScopeSetRequest{
		DeduplicationScope: *scopeEnum,
	})

	_, _, err = req.Execute()
	return err
}

// AddQueueAcl adds IPs to the allow list (delta). An empty list sends no request.
func (client *Client) AddQueueAcl(ctx context.Context, queueId string, ips []string) error {
	if len(ips) == 0 {
		return nil
	}
	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.SetAcl(ctx, queueId)
	req = req.AclRequest(scpqueueservice.AclRequest{IpAddress: ips})

	_, _, err := req.Execute()
	return err
}

// RemoveQueueAcl removes IPs from the allow list (delta). An empty list sends no request.
func (client *Client) RemoveQueueAcl(ctx context.Context, queueId string, ips []string) error {
	if len(ips) == 0 {
		return nil
	}
	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.DeleteAcl(ctx, queueId)
	req = req.AclRequest(scpqueueservice.AclRequest{IpAddress: ips})

	_, _, err := req.Execute()
	return err
}

// DeleteQueue returns the HTTP status (0 when no response was received) so callers can treat 404 as success.
func (client *Client) DeleteQueue(ctx context.Context, queueId string) (int, error) {
	req := client.sdkClient.QueueserviceV1QueueAPIsAPI.DeleteQueue(ctx, queueId)
	httpResponse, err := req.Execute()
	if httpResponse == nil {
		return 0, err
	}
	return httpResponse.StatusCode, err
}

//------------------- Request conversion -------------------//

func toCreateRequest(p QueueCreateParams) (*scpqueueservice.QueueCreateRequestV13, error) {
	common, err := toCommonFields(commonParams{
		MessageSize:                   p.MessageSize,
		MessageRetentionPeriod:        p.MessageRetentionPeriod,
		MessageRetentionPeriodUnit:    p.MessageRetentionPeriodUnit,
		Encryption:                    p.Encryption,
		DataKeyReusePeriod:            p.DataKeyReusePeriod,
		DataKeyReusePeriodUnit:        p.DataKeyReusePeriodUnit,
		VisibilityTimeout:             p.VisibilityTimeout,
		VisibilityTimeoutUnit:         p.VisibilityTimeoutUnit,
		DeliveryDelay:                 p.DeliveryDelay,
		DeliveryDelayUnit:             p.DeliveryDelayUnit,
		ReceiveMessageWaitTimeSeconds: p.ReceiveMessageWaitTimeSeconds,
		RedrivePolicy:                 p.RedrivePolicy,
		RedriveAllowPolicy:            p.RedriveAllowPolicy,
	})
	if err != nil {
		return nil, err
	}

	body := &scpqueueservice.QueueCreateRequestV13{
		Name:                          p.Name,
		MessageSize:                   common.messageSize,
		MessageRetentionPeriod:        common.messageRetentionPeriod,
		MessageRetentionPeriodUnit:    common.messageRetentionPeriodUnit,
		Encryption:                    common.encryption,
		DataKeyReusePeriod:            common.dataKeyReusePeriod,
		DataKeyReusePeriodUnit:        common.dataKeyReusePeriodUnit,
		VisibilityTimeout:             common.visibilityTimeout,
		VisibilityTimeoutUnit:         common.visibilityTimeoutUnit,
		DeliveryDelay:                 common.deliveryDelay,
		DeliveryDelayUnit:             common.deliveryDelayUnit,
		ReceiveMessageWaitTimeSeconds: common.receiveMessageWaitTimeSeconds,
		RedrivePolicy:                 common.redrivePolicy,
		RedriveAllowPolicy:            common.redriveAllowPolicy,
	}

	if p.Description != nil {
		body.SetDescription(*p.Description)
	}
	if p.ContentBasedDeduplication != nil {
		body.SetContentBasedDeduplication(*p.ContentBasedDeduplication)
	}
	if p.DeduplicationScope != nil {
		v, err := scpqueueservice.NewDeduplicationScopeEnumFromValue(*p.DeduplicationScope)
		if err != nil {
			return nil, fmt.Errorf("deduplication_scope: %w", err)
		}
		body.SetDeduplicationScope(*v)
	}
	if p.Tags != nil {
		keys := make([]string, 0, len(p.Tags))
		for k := range p.Tags {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		tags := make([]scpqueueservice.Tag, 0, len(keys))
		for _, k := range keys {
			v := p.Tags[k]
			tags = append(tags, scpqueueservice.Tag{
				Key:   k,
				Value: *scpqueueservice.NewNullableString(&v),
			})
		}
		body.Tags = tags
	}
	return body, nil
}

func toConfigRequest(p QueueConfigParams) (*scpqueueservice.ConfigSetRequestV13, error) {
	if p.ClearRedrivePolicy && p.RedrivePolicy != nil {
		return nil, fmt.Errorf("redrive_policy: ClearRedrivePolicy and RedrivePolicy are mutually exclusive")
	}

	common, err := toCommonFields(commonParams{
		MessageSize:                   p.MessageSize,
		MessageRetentionPeriod:        p.MessageRetentionPeriod,
		MessageRetentionPeriodUnit:    p.MessageRetentionPeriodUnit,
		Encryption:                    p.Encryption,
		DataKeyReusePeriod:            p.DataKeyReusePeriod,
		DataKeyReusePeriodUnit:        p.DataKeyReusePeriodUnit,
		VisibilityTimeout:             p.VisibilityTimeout,
		VisibilityTimeoutUnit:         p.VisibilityTimeoutUnit,
		DeliveryDelay:                 p.DeliveryDelay,
		DeliveryDelayUnit:             p.DeliveryDelayUnit,
		ReceiveMessageWaitTimeSeconds: p.ReceiveMessageWaitTimeSeconds,
		RedrivePolicy:                 p.RedrivePolicy,
		RedriveAllowPolicy:            p.RedriveAllowPolicy,
	})
	if err != nil {
		return nil, err
	}

	body := &scpqueueservice.ConfigSetRequestV13{
		MessageSize:                   common.messageSize,
		MessageRetentionPeriod:        common.messageRetentionPeriod,
		MessageRetentionPeriodUnit:    common.messageRetentionPeriodUnit,
		Encryption:                    common.encryption,
		DataKeyReusePeriod:            common.dataKeyReusePeriod,
		DataKeyReusePeriodUnit:        common.dataKeyReusePeriodUnit,
		VisibilityTimeout:             common.visibilityTimeout,
		VisibilityTimeoutUnit:         common.visibilityTimeoutUnit,
		DeliveryDelay:                 common.deliveryDelay,
		DeliveryDelayUnit:             common.deliveryDelayUnit,
		ReceiveMessageWaitTimeSeconds: common.receiveMessageWaitTimeSeconds,
		RedrivePolicy:                 common.redrivePolicy,
		RedriveAllowPolicy:            common.redriveAllowPolicy,
	}

	// The DLQ is cleared only by an explicit JSON null. Set(nil) keeps isSet=true,
	// so ToMap serializes "redrive_policy": null instead of dropping the key.
	if p.ClearRedrivePolicy {
		body.SetRedrivePolicyNil()
	}
	return body, nil
}

// commonParams are the fields shared by the create and config request bodies.
type commonParams struct {
	MessageSize                   int64
	MessageRetentionPeriod        int64
	MessageRetentionPeriodUnit    string
	Encryption                    *QueueEncryptionParams
	DataKeyReusePeriod            *int64
	DataKeyReusePeriodUnit        *string
	VisibilityTimeout             *int64
	VisibilityTimeoutUnit         *string
	DeliveryDelay                 *int64
	DeliveryDelayUnit             *string
	ReceiveMessageWaitTimeSeconds *int64
	RedrivePolicy                 *QueueRedrivePolicyParams
	RedriveAllowPolicy            *QueueRedriveAllowPolicyParams
}

// commonFields are the SDK-typed values. Unset Nullable* (zero value) means the key is omitted.
type commonFields struct {
	messageSize                   int32
	messageRetentionPeriod        int32
	messageRetentionPeriodUnit    scpqueueservice.MessageRetentionPeriodUnitEnum
	encryption                    scpqueueservice.NullableEncryption
	dataKeyReusePeriod            scpqueueservice.NullableInt32
	dataKeyReusePeriodUnit        scpqueueservice.NullableDataKeyReusePeriodUnitEnum
	visibilityTimeout             scpqueueservice.NullableInt32
	visibilityTimeoutUnit         scpqueueservice.NullableVisibilityTimeoutUnitEnum
	deliveryDelay                 scpqueueservice.NullableInt32
	deliveryDelayUnit             scpqueueservice.NullableDeliveryDelayUnitEnum
	receiveMessageWaitTimeSeconds scpqueueservice.NullableInt32
	redrivePolicy                 scpqueueservice.NullableRedrivePolicy
	redriveAllowPolicy            scpqueueservice.NullableRedriveAllowPolicy
}

func toCommonFields(p commonParams) (*commonFields, error) {
	var (
		f   commonFields
		err error
	)

	if f.messageSize, err = toInt32("message_size", p.MessageSize); err != nil {
		return nil, err
	}
	if f.messageRetentionPeriod, err = toInt32("message_retention_period", p.MessageRetentionPeriod); err != nil {
		return nil, err
	}
	unit, err := scpqueueservice.NewMessageRetentionPeriodUnitEnumFromValue(p.MessageRetentionPeriodUnit)
	if err != nil {
		return nil, fmt.Errorf("message_retention_period_unit: %w", err)
	}
	f.messageRetentionPeriodUnit = *unit

	if p.Encryption != nil {
		id, name := p.Encryption.Id, p.Encryption.Name
		f.encryption.Set(&scpqueueservice.Encryption{
			Id:   *scpqueueservice.NewNullableString(&id),
			Name: *scpqueueservice.NewNullableString(&name),
		})
	}

	if f.dataKeyReusePeriod, err = toNullableInt32("data_key_reuse_period", p.DataKeyReusePeriod); err != nil {
		return nil, err
	}
	if p.DataKeyReusePeriodUnit != nil {
		v, err := scpqueueservice.NewDataKeyReusePeriodUnitEnumFromValue(*p.DataKeyReusePeriodUnit)
		if err != nil {
			return nil, fmt.Errorf("data_key_reuse_period_unit: %w", err)
		}
		f.dataKeyReusePeriodUnit.Set(v)
	}

	if f.visibilityTimeout, err = toNullableInt32("visibility_timeout", p.VisibilityTimeout); err != nil {
		return nil, err
	}
	if p.VisibilityTimeoutUnit != nil {
		v, err := scpqueueservice.NewVisibilityTimeoutUnitEnumFromValue(*p.VisibilityTimeoutUnit)
		if err != nil {
			return nil, fmt.Errorf("visibility_timeout_unit: %w", err)
		}
		f.visibilityTimeoutUnit.Set(v)
	}

	if f.deliveryDelay, err = toNullableInt32("delivery_delay", p.DeliveryDelay); err != nil {
		return nil, err
	}
	if p.DeliveryDelayUnit != nil {
		v, err := scpqueueservice.NewDeliveryDelayUnitEnumFromValue(*p.DeliveryDelayUnit)
		if err != nil {
			return nil, fmt.Errorf("delivery_delay_unit: %w", err)
		}
		f.deliveryDelayUnit.Set(v)
	}

	if f.receiveMessageWaitTimeSeconds, err = toNullableInt32("receive_message_wait_time_seconds", p.ReceiveMessageWaitTimeSeconds); err != nil {
		return nil, err
	}

	if p.RedrivePolicy != nil {
		srn := p.RedrivePolicy.DeadLetterTargetSrn
		policy := scpqueueservice.RedrivePolicy{
			DeadLetterTargetSrn: *scpqueueservice.NewNullableString(&srn),
		}
		if policy.MaxReceiveCount, err = toNullableInt32("redrive_policy.max_receive_count", p.RedrivePolicy.MaxReceiveCount); err != nil {
			return nil, err
		}
		f.redrivePolicy.Set(&policy)
	}

	if p.RedriveAllowPolicy != nil {
		permission, err := scpqueueservice.NewRedrivePermissionEnumFromValue(p.RedriveAllowPolicy.RedrivePermission)
		if err != nil {
			return nil, fmt.Errorf("redrive_allow_policy.redrive_permission: %w", err)
		}
		f.redriveAllowPolicy.Set(&scpqueueservice.RedriveAllowPolicy{
			RedrivePermission: *scpqueueservice.NewNullableRedrivePermissionEnum(permission),
			SourceQueueSrns:   p.RedriveAllowPolicy.SourceQueueSrns,
		})
	}

	return &f, nil
}

// toInt32 converts a Terraform int64 to the SDK's int32, rejecting values that would truncate.
func toInt32(field string, v int64) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("%s: value %d is out of int32 range", field, v)
	}
	return int32(v), nil
}

// toNullableInt32 returns an unset (omitted) NullableInt32 for nil.
func toNullableInt32(field string, v *int64) (scpqueueservice.NullableInt32, error) {
	var out scpqueueservice.NullableInt32
	if v == nil {
		return out, nil
	}
	i, err := toInt32(field, *v)
	if err != nil {
		return out, err
	}
	out.Set(&i)
	return out, nil
}

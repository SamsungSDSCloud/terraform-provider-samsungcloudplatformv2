package queueservice

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ServiceType = "scp-queueservice"

//------------------- Queue -------------------//

// QueueResource is the state/plan model of samsungcloudplatformv2_queueservice_queue.
// Nested blocks (encryption, redrive_policy, redrive_allow_policy) are types.Object so
// that null/unknown are representable; build them with the AttributeTypes() below.
type QueueResource struct {
	Id                            types.String `tfsdk:"id"`
	Name                          types.String `tfsdk:"name"`
	Description                   types.String `tfsdk:"description"`
	MessageSize                   types.Int64  `tfsdk:"message_size"`
	MessageRetentionPeriod        types.Int64  `tfsdk:"message_retention_period"`
	MessageRetentionPeriodUnit    types.String `tfsdk:"message_retention_period_unit"`
	Encryption                    types.Object `tfsdk:"encryption"`
	DataKeyReusePeriod            types.Int64  `tfsdk:"data_key_reuse_period"`
	DataKeyReusePeriodUnit        types.String `tfsdk:"data_key_reuse_period_unit"`
	Type                          types.String `tfsdk:"type"`
	ContentBasedDeduplication     types.Bool   `tfsdk:"content_based_deduplication"`
	DeduplicationScope            types.String `tfsdk:"deduplication_scope"`
	VisibilityTimeout             types.Int64  `tfsdk:"visibility_timeout"`
	VisibilityTimeoutUnit         types.String `tfsdk:"visibility_timeout_unit"`
	DeliveryDelay                 types.Int64  `tfsdk:"delivery_delay"`
	DeliveryDelayUnit             types.String `tfsdk:"delivery_delay_unit"`
	ReceiveMessageWaitTimeSeconds types.Int64  `tfsdk:"receive_message_wait_time_seconds"`
	RedrivePolicy                 types.Object `tfsdk:"redrive_policy"`
	RedriveAllowPolicy            types.Object `tfsdk:"redrive_allow_policy"`
	AllowIpAccess                 types.Set    `tfsdk:"allow_ip_access"`
	Tags                          types.Map    `tfsdk:"tags"`
	State                         types.String `tfsdk:"state"`
	AccountId                     types.String `tfsdk:"account_id"`
	QueueSrn                      types.String `tfsdk:"queue_srn"`
	QueueUrl                      types.String `tfsdk:"queue_url"`
	PrivatelinkServiceId          types.String `tfsdk:"privatelink_service_id"`
	CreatedAt                     types.String `tfsdk:"created_at"`
	ModifiedAt                    types.String `tfsdk:"modified_at"`
}

// QueueDataSource is the model of the single data source samsungcloudplatformv2_queueservice_queue.
// Tags is the optional filter input; Queue holds the response, including the queue's real tags.
type QueueDataSource struct {
	Id    types.String `tfsdk:"id"`
	Tags  types.Map    `tfsdk:"tags"`
	Queue types.Object `tfsdk:"queue"`
}

// QueueDataSourceQueue is the response object nested under "queue".
// Same attributes as QueueResource plus number_wait_messages.
type QueueDataSourceQueue struct {
	Id                            types.String `tfsdk:"id"`
	Name                          types.String `tfsdk:"name"`
	Description                   types.String `tfsdk:"description"`
	MessageSize                   types.Int64  `tfsdk:"message_size"`
	MessageRetentionPeriod        types.Int64  `tfsdk:"message_retention_period"`
	MessageRetentionPeriodUnit    types.String `tfsdk:"message_retention_period_unit"`
	Encryption                    types.Object `tfsdk:"encryption"`
	DataKeyReusePeriod            types.Int64  `tfsdk:"data_key_reuse_period"`
	DataKeyReusePeriodUnit        types.String `tfsdk:"data_key_reuse_period_unit"`
	Type                          types.String `tfsdk:"type"`
	ContentBasedDeduplication     types.Bool   `tfsdk:"content_based_deduplication"`
	DeduplicationScope            types.String `tfsdk:"deduplication_scope"`
	VisibilityTimeout             types.Int64  `tfsdk:"visibility_timeout"`
	VisibilityTimeoutUnit         types.String `tfsdk:"visibility_timeout_unit"`
	DeliveryDelay                 types.Int64  `tfsdk:"delivery_delay"`
	DeliveryDelayUnit             types.String `tfsdk:"delivery_delay_unit"`
	ReceiveMessageWaitTimeSeconds types.Int64  `tfsdk:"receive_message_wait_time_seconds"`
	RedrivePolicy                 types.Object `tfsdk:"redrive_policy"`
	RedriveAllowPolicy            types.Object `tfsdk:"redrive_allow_policy"`
	AllowIpAccess                 types.Set    `tfsdk:"allow_ip_access"`
	Tags                          types.Map    `tfsdk:"tags"`
	State                         types.String `tfsdk:"state"`
	AccountId                     types.String `tfsdk:"account_id"`
	QueueSrn                      types.String `tfsdk:"queue_srn"`
	QueueUrl                      types.String `tfsdk:"queue_url"`
	PrivatelinkServiceId          types.String `tfsdk:"privatelink_service_id"`
	CreatedAt                     types.String `tfsdk:"created_at"`
	ModifiedAt                    types.String `tfsdk:"modified_at"`
	NumberWaitMessages            types.Int64  `tfsdk:"number_wait_messages"`
}

func (m QueueDataSourceQueue) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"id":                                types.StringType,
		"name":                              types.StringType,
		"description":                       types.StringType,
		"message_size":                      types.Int64Type,
		"message_retention_period":          types.Int64Type,
		"message_retention_period_unit":     types.StringType,
		"encryption":                        types.ObjectType{AttrTypes: QueueEncryption{}.AttributeTypes()},
		"data_key_reuse_period":             types.Int64Type,
		"data_key_reuse_period_unit":        types.StringType,
		"type":                              types.StringType,
		"content_based_deduplication":       types.BoolType,
		"deduplication_scope":               types.StringType,
		"visibility_timeout":                types.Int64Type,
		"visibility_timeout_unit":           types.StringType,
		"delivery_delay":                    types.Int64Type,
		"delivery_delay_unit":               types.StringType,
		"receive_message_wait_time_seconds": types.Int64Type,
		"redrive_policy":                    types.ObjectType{AttrTypes: QueueRedrivePolicy{}.AttributeTypes()},
		"redrive_allow_policy":              types.ObjectType{AttrTypes: QueueRedriveAllowPolicy{}.AttributeTypes()},
		"allow_ip_access":                   types.SetType{ElemType: types.StringType},
		"tags":                              types.MapType{ElemType: types.StringType},
		"state":                             types.StringType,
		"account_id":                        types.StringType,
		"queue_srn":                         types.StringType,
		"queue_url":                         types.StringType,
		"privatelink_service_id":            types.StringType,
		"created_at":                        types.StringType,
		"modified_at":                       types.StringType,
		"number_wait_messages":              types.Int64Type,
	}
}

type QueueEncryption struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

func (m QueueEncryption) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"id":   types.StringType,
		"name": types.StringType,
	}
}

type QueueRedrivePolicy struct {
	DeadLetterTargetSrn types.String `tfsdk:"dead_letter_target_srn"`
	MaxReceiveCount     types.Int64  `tfsdk:"max_receive_count"`
}

func (m QueueRedrivePolicy) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"dead_letter_target_srn": types.StringType,
		"max_receive_count":      types.Int64Type,
	}
}

type QueueRedriveAllowPolicy struct {
	RedrivePermission types.String `tfsdk:"redrive_permission"`
	SourceQueueSrns   types.Set    `tfsdk:"source_queue_srns"`
}

func (m QueueRedriveAllowPolicy) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"redrive_permission": types.StringType,
		"source_queue_srns":  types.SetType{ElemType: types.StringType},
	}
}

//------------------- Wrapper parameters -------------------//
// Go primitive/pointer types only. nil pointer = omit the field from the request body.

type QueueEncryptionParams struct {
	Id   string
	Name string
}

type QueueRedrivePolicyParams struct {
	DeadLetterTargetSrn string
	MaxReceiveCount     *int64 // nil = omit (backend default 3)
}

type QueueRedriveAllowPolicyParams struct {
	RedrivePermission string
	SourceQueueSrns   []string // nil = omit
}

type QueueCreateParams struct {
	Name                          string
	Description                   *string
	MessageSize                   int64
	MessageRetentionPeriod        int64
	MessageRetentionPeriodUnit    string
	Encryption                    *QueueEncryptionParams
	DataKeyReusePeriod            *int64
	DataKeyReusePeriodUnit        *string
	ContentBasedDeduplication     *bool
	DeduplicationScope            *string
	VisibilityTimeout             *int64
	VisibilityTimeoutUnit         *string
	DeliveryDelay                 *int64
	DeliveryDelayUnit             *string
	ReceiveMessageWaitTimeSeconds *int64
	RedrivePolicy                 *QueueRedrivePolicyParams
	RedriveAllowPolicy            *QueueRedriveAllowPolicyParams
	Tags                          map[string]string // nil = omit
}

// QueueConfigParams is the body of PUT /v1/queues/{id}/config.
// Backend semantics (PUT /config): message_size/retention/unit required, encryption
// omitted = KMS cleared, everything else omitted = kept. To clear the DLQ set
// ClearRedrivePolicy, which sends "redrive_policy": null; it must not be combined with RedrivePolicy.
type QueueConfigParams struct {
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
	ClearRedrivePolicy            bool
	RedriveAllowPolicy            *QueueRedriveAllowPolicyParams
}

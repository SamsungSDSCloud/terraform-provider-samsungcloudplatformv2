package queueservice

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/queueservice"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &queueserviceQueueResource{}
	_ resource.ResourceWithConfigure      = &queueserviceQueueResource{}
	_ resource.ResourceWithImportState    = &queueserviceQueueResource{}
	_ resource.ResourceWithValidateConfig = &queueserviceQueueResource{}
	_ resource.ResourceWithModifyPlan     = &queueserviceQueueResource{}
)

// Tags live in ResourceManager, not in the Queue Service API.
// SRN: srn:<offering>::<account>:<region>::queueservice:queue/<queue_id>.
const (
	tagServiceName  = "queueservice"
	tagResourceType = "queue"
	fifoSuffix      = ".fifo"
)

func NewQueueserviceQueueResource() resource.Resource {
	return &queueserviceQueueResource{}
}

type queueserviceQueueResource struct {
	client  *queueservice.Client
	clients *client.SCPClient
}

func (r *queueserviceQueueResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_queueservice_queue"
}

func (r *queueserviceQueueResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keepString := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	keepInt64 := []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}

	resp.Schema = schema.Schema{
		Description: "Queue Service queue.\n\n" +
			"A name ending with \".fifo\" creates a FIFO queue; the name cannot be changed, so changing it replaces the queue. " +
			"A dead letter queue set in redrive_policy must exist first, must be the same queue type as the source queue, " +
			"and its redrive_allow_policy must allow the source (allowAll, or byQueue with the source queue_srn); " +
			"omitting redrive_allow_policy means denyAll.\n\n" +
			"A queue accepts at most 150 allow_ip_access entries. When a change would exceed the limit, remove entries in one apply " +
			"and add the new ones in the next.\n\n" +
			"For encryption, the platform managed KMS key (\"scp/queueservice\") can be used only after a queue has been " +
			"created once through the console; a customer managed key can be used at any time.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:         "Identifier of the queue.\n  - example : '0123456789abcdef0123456789abcdef'",
				MarkdownDescription: "Identifier of the queue.\n  - example : '0123456789abcdef0123456789abcdef'",
				Computed:            true,
				PlanModifiers:       keepString,
			},
			common.ToSnakeCase("Name"): schema.StringAttribute{
				Description:         "Queue name. A name ending with '.fifo' creates a FIFO queue. Cannot be changed.\n  - example : 'my-queue'\n  - minLength : 3\n  - maxLength : 64\n  - pattern : '^[a-z][a-z0-9-]*$|^[a-z][a-z0-9-]*\\.fifo$'",
				MarkdownDescription: "Queue name. A name ending with '.fifo' creates a FIFO queue. Cannot be changed.\n  - example : 'my-queue'\n  - minLength : 3\n  - maxLength : 64\n  - pattern : '^[a-z][a-z0-9-]*$|^[a-z][a-z0-9-]*\\.fifo$'",
				Validators: []validator.String{
					stringvalidator.LengthBetween(3, 64),
					stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z][a-z0-9-]*$|^[a-z][a-z0-9-]*\.fifo$`), "must start with a lowercase letter and contain only lowercase letters, digits and hyphens, optionally ending with .fifo"),
				},
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			common.ToSnakeCase("Description"): schema.StringAttribute{
				Description:         "Description of the queue. Omitted is the same as \"\".\n  - maxLength : 100",
				MarkdownDescription: "Description of the queue. Omitted is the same as \"\".\n  - maxLength : 100",
				Validators: []validator.String{
					stringvalidator.LengthAtMost(100),
				},
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString(""),
				PlanModifiers: keepString,
			},
			common.ToSnakeCase("MessageSize"): schema.Int64Attribute{
				Description:         "Maximum message size in KB.\n  - example : 256\n  - minimum : 1\n  - maximum : 256",
				MarkdownDescription: "Maximum message size in KB.\n  - example : 256\n  - minimum : 1\n  - maximum : 256",
				Validators: []validator.Int64{
					int64validator.Between(1, 256),
				},
				Required: true,
			},
			common.ToSnakeCase("MessageRetentionPeriod"): schema.Int64Attribute{
				Description:         "Message retention period, in message_retention_period_unit.\n  - example : 4\n  - minimum : 1\n  - maximum : 1209600\n  - range by unit : second 60-1209600, minute 1-20160, hour 1-336, day 1-14",
				MarkdownDescription: "Message retention period, in message_retention_period_unit.\n  - example : 4\n  - minimum : 1\n  - maximum : 1209600\n  - range by unit : second 60-1209600, minute 1-20160, hour 1-336, day 1-14",
				Validators: []validator.Int64{
					int64validator.Between(1, 1209600),
				},
				Required: true,
			},
			common.ToSnakeCase("MessageRetentionPeriodUnit"): schema.StringAttribute{
				Description:         "Unit of message_retention_period.\n  - enum : 'second', 'minute', 'hour', 'day'",
				MarkdownDescription: "Unit of message_retention_period.\n  - enum : 'second', 'minute', 'hour', 'day'",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.OneOf("second", "minute", "hour", "day"),
				},
			},
			common.ToSnakeCase("Encryption"): schema.SingleNestedAttribute{
				Description: "KMS encryption. Use a customer managed key, or the platform managed key named \"scp/queueservice\". " +
					"The platform managed key can be used only after a queue has been created once through the console. " +
					"Removing the block disables encryption.",
				MarkdownDescription: "KMS encryption. Use a customer managed key, or the platform managed key named \"scp/queueservice\". " +
					"The platform managed key can be used only after a queue has been created once through the console. " +
					"Removing the block disables encryption.",
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Description:         "KMS key ID.",
						MarkdownDescription: "KMS key ID.",
						Required:            true,
					},
					"name": schema.StringAttribute{
						Description:         "KMS key name. Must match the name of the key; the platform managed key is named \"scp/queueservice\".",
						MarkdownDescription: "KMS key name. Must match the name of the key; the platform managed key is named \"scp/queueservice\".",
						Required:            true,
					},
				},
			},
			common.ToSnakeCase("DataKeyReusePeriod"): schema.Int64Attribute{
				Description:         "Data key reuse period, in data_key_reuse_period_unit. Required with encryption.\n  - minimum : 1\n  - maximum : 1440\n  - range by unit : minute 5-1440, hour 1-24",
				MarkdownDescription: "Data key reuse period, in data_key_reuse_period_unit. Required with encryption.\n  - minimum : 1\n  - maximum : 1440\n  - range by unit : minute 5-1440, hour 1-24",
				Validators: []validator.Int64{
					int64validator.Between(1, 1440),
				},
				Optional: true,
			},
			common.ToSnakeCase("DataKeyReusePeriodUnit"): schema.StringAttribute{
				Description:         "Unit of data_key_reuse_period.\n  - enum : 'minute', 'hour'",
				MarkdownDescription: "Unit of data_key_reuse_period.\n  - enum : 'minute', 'hour'",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.OneOf("minute", "hour"),
				},
			},
			common.ToSnakeCase("Type"): schema.StringAttribute{
				Description:         "Queue type.\n  - enum : 'Basic', 'FIFO'",
				MarkdownDescription: "Queue type.\n  - enum : 'Basic', 'FIFO'",
				Computed:            true,
				PlanModifiers:       keepString,
			},
			common.ToSnakeCase("ContentBasedDeduplication"): schema.BoolAttribute{
				Description:         "Content based deduplication. FIFO queues only.",
				MarkdownDescription: "Content based deduplication. FIFO queues only.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			common.ToSnakeCase("DeduplicationScope"): schema.StringAttribute{
				Description:         "Deduplication scope. Required for FIFO queues, not allowed for Standard queues.\n  - enum : 'Queue', 'MessageGroup'",
				MarkdownDescription: "Deduplication scope. Required for FIFO queues, not allowed for Standard queues.\n  - enum : 'Queue', 'MessageGroup'",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       keepString,
				Validators: []validator.String{
					stringvalidator.OneOf("Queue", "MessageGroup"),
				},
			},
			common.ToSnakeCase("VisibilityTimeout"): schema.Int64Attribute{
				Description:         "Visibility timeout, in visibility_timeout_unit. Omitted keeps the current value.\n  - minimum : 0\n  - maximum : 43200\n  - range by unit : second 0-43200, minute 0-720, hour 0-12",
				MarkdownDescription: "Visibility timeout, in visibility_timeout_unit. Omitted keeps the current value.\n  - minimum : 0\n  - maximum : 43200\n  - range by unit : second 0-43200, minute 0-720, hour 0-12",
				Validators: []validator.Int64{
					int64validator.Between(0, 43200),
				},
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepInt64,
			},
			common.ToSnakeCase("VisibilityTimeoutUnit"): schema.StringAttribute{
				Description:         "Unit of visibility_timeout.\n  - enum : 'second', 'minute', 'hour'",
				MarkdownDescription: "Unit of visibility_timeout.\n  - enum : 'second', 'minute', 'hour'",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       keepString,
				Validators: []validator.String{
					stringvalidator.OneOf("second", "minute", "hour"),
				},
			},
			common.ToSnakeCase("DeliveryDelay"): schema.Int64Attribute{
				Description:         "Delivery delay, in delivery_delay_unit. Standard queues only.\n  - minimum : 0\n  - maximum : 900\n  - range by unit : second 0-900, minute 0-15",
				MarkdownDescription: "Delivery delay, in delivery_delay_unit. Standard queues only.\n  - minimum : 0\n  - maximum : 900\n  - range by unit : second 0-900, minute 0-15",
				Validators: []validator.Int64{
					int64validator.Between(0, 900),
				},
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepInt64,
			},
			common.ToSnakeCase("DeliveryDelayUnit"): schema.StringAttribute{
				Description:         "Unit of delivery_delay.\n  - enum : 'second', 'minute'",
				MarkdownDescription: "Unit of delivery_delay.\n  - enum : 'second', 'minute'",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       keepString,
				Validators: []validator.String{
					stringvalidator.OneOf("second", "minute"),
				},
			},
			common.ToSnakeCase("ReceiveMessageWaitTimeSeconds"): schema.Int64Attribute{
				Description:         "Long polling wait time in seconds.\n  - minimum : 0\n  - maximum : 20",
				MarkdownDescription: "Long polling wait time in seconds.\n  - minimum : 0\n  - maximum : 20",
				Validators: []validator.Int64{
					int64validator.Between(0, 20),
				},
				Optional:      true,
				Computed:      true,
				PlanModifiers: keepInt64,
			},
			common.ToSnakeCase("RedrivePolicy"): schema.SingleNestedAttribute{
				Description:         "Dead letter queue policy. Removing the block detaches the dead letter queue.",
				MarkdownDescription: "Dead letter queue policy. Removing the block detaches the dead letter queue.",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"dead_letter_target_srn": schema.StringAttribute{
						Description:         "SRN of the dead letter queue (queue_srn of the target queue).",
						MarkdownDescription: "SRN of the dead letter queue (queue_srn of the target queue).",
						Required:            true,
					},
					"max_receive_count": schema.Int64Attribute{
						Description:         "Receive count before a message moves to the dead letter queue. Server default 3.\n  - minimum : 1\n  - maximum : 10",
						MarkdownDescription: "Receive count before a message moves to the dead letter queue. Server default 3.\n  - minimum : 1\n  - maximum : 10",
						Validators: []validator.Int64{
							int64validator.Between(1, 10),
						},
						Optional: true,
						Computed: true,
						// Not UseStateForUnknown: when the block is re-added after removal the prior
						// nested value is null, which would plan null while the backend fills 3.
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.UseNonNullStateForUnknown(),
						},
					},
				},
			},
			common.ToSnakeCase("RedriveAllowPolicy"): schema.SingleNestedAttribute{
				Description:         "Which source queues may use this queue as a dead letter queue. Removing the block sets denyAll.",
				MarkdownDescription: "Which source queues may use this queue as a dead letter queue. Removing the block sets denyAll.",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"redrive_permission": schema.StringAttribute{
						Description:         "Redrive permission. denyAll is the default: omit redrive_allow_policy instead of setting it.\n  - enum : 'allowAll', 'denyAll', 'byQueue'",
						MarkdownDescription: "Redrive permission. denyAll is the default: omit redrive_allow_policy instead of setting it.\n  - enum : 'allowAll', 'denyAll', 'byQueue'",
						Required:            true,
						Validators: []validator.String{
							stringvalidator.OneOf("allowAll", "denyAll", "byQueue"),
						},
					},
					"source_queue_srns": schema.SetAttribute{
						Description:         "Source queue SRNs allowed when redrive_permission is byQueue.",
						MarkdownDescription: "Source queue SRNs allowed when redrive_permission is byQueue.",
						Optional:            true,
						ElementType:         types.StringType,
					},
				},
			},
			common.ToSnakeCase("AllowIpAccess"): schema.SetAttribute{
				Description:         "IP addresses or CIDRs allowed to access the queue. When omitted, access from every IP address is denied. An empty set is not allowed; omit the attribute instead.\n  - example : [\"192.168.10.1/32\"]",
				MarkdownDescription: "IP addresses or CIDRs allowed to access the queue. When omitted, access from every IP address is denied. An empty set is not allowed; omit the attribute instead.\n  - example : [\"192.168.10.1/32\"]",
				Optional:            true,
				ElementType:         types.StringType,
			},
			"tags": tag.ResourceSchema(),
			common.ToSnakeCase("State"): schema.StringAttribute{
				Description:         "Queue state.\n  - example : 'ACTIVE'",
				MarkdownDescription: "Queue state.\n  - example : 'ACTIVE'",
				Computed:            true,
			},
			common.ToSnakeCase("AccountId"): schema.StringAttribute{
				Description:         "Account ID.",
				MarkdownDescription: "Account ID.",
				Computed:            true,
				PlanModifiers:       keepString,
			},
			common.ToSnakeCase("QueueSrn"): schema.StringAttribute{
				Description:         "SRN of the queue.",
				MarkdownDescription: "SRN of the queue.",
				Computed:            true,
				PlanModifiers:       keepString,
			},
			common.ToSnakeCase("QueueUrl"): schema.StringAttribute{
				Description:         "URL of the queue.",
				MarkdownDescription: "URL of the queue.",
				Computed:            true,
				PlanModifiers:       keepString,
			},
			common.ToSnakeCase("PrivatelinkServiceId"): schema.StringAttribute{
				Description:         "PrivateLink service ID.",
				MarkdownDescription: "PrivateLink service ID.",
				Computed:            true,
				PlanModifiers:       keepString,
			},
			common.ToSnakeCase("CreatedAt"): schema.StringAttribute{
				Description:         "Created time (RFC3339).",
				MarkdownDescription: "Created time (RFC3339).",
				Computed:            true,
				PlanModifiers:       keepString,
			},
			common.ToSnakeCase("ModifiedAt"): schema.StringAttribute{
				Description:         "Modified time (RFC3339).",
				MarkdownDescription: "Modified time (RFC3339).",
				Computed:            true,
			},
		},
	}
}

func (r *queueserviceQueueResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	inst, ok := req.ProviderData.(client.Instance)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Instance, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = inst.Client.Queueservice
	r.clients = inst.Client
}

// ValidateConfig checks structural invariants only. Single-attribute ranges from the OpenAPI
// spec are enforced by the schema validators; only limits that depend on a unit are left to
// the backend. Unknown values are skipped.
func (r *queueserviceQueueResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg queueservice.QueueResource
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	validateQueueType(cfg, &resp.Diagnostics)
	validateUnitPairs(cfg, &resp.Diagnostics)
	validateUnitRanges(cfg, &resp.Diagnostics)
	validateAllowIpAccess(cfg, &resp.Diagnostics)
	validateRedriveAllowPolicy(cfg, &resp.Diagnostics)
	validateEncryption(cfg, &resp.Diagnostics)
}

func isSet(v interface{ IsNull() bool }) bool      { return !v.IsNull() }
func isKnown(v interface{ IsUnknown() bool }) bool { return !v.IsUnknown() }

// validateQueueType checks the attributes that depend on the queue type (name ending with ".fifo").
func validateQueueType(cfg queueservice.QueueResource, diags *diag.Diagnostics) {
	if !isKnown(cfg.Name) || !isSet(cfg.Name) {
		return
	}
	if !strings.HasSuffix(cfg.Name.ValueString(), fifoSuffix) {
		// Standard queue rejects content_based_deduplication / deduplication_scope.
		if isKnown(cfg.ContentBasedDeduplication) && isSet(cfg.ContentBasedDeduplication) {
			diags.AddAttributeError(path.Root("content_based_deduplication"), "Invalid attribute for Standard queue",
				"content_based_deduplication is only allowed for FIFO queues (name ending with \".fifo\").")
		}
		if isKnown(cfg.DeduplicationScope) && isSet(cfg.DeduplicationScope) {
			diags.AddAttributeError(path.Root("deduplication_scope"), "Invalid attribute for Standard queue",
				"deduplication_scope is only allowed for FIFO queues (name ending with \".fifo\").")
		}
		return
	}
	// FIFO queue requires deduplication_scope on create.
	if isKnown(cfg.DeduplicationScope) && !isSet(cfg.DeduplicationScope) {
		diags.AddAttributeError(path.Root("deduplication_scope"), "Missing attribute for FIFO queue",
			"deduplication_scope is required for FIFO queues.")
	}
	// delivery_delay is Standard only.
	if (isKnown(cfg.DeliveryDelay) && isSet(cfg.DeliveryDelay)) || (isKnown(cfg.DeliveryDelayUnit) && isSet(cfg.DeliveryDelayUnit)) {
		diags.AddAttributeError(path.Root("delivery_delay"), "Invalid attribute for FIFO queue",
			"delivery_delay is only supported for Standard queues.")
	}
}

// validateUnitPairs checks that a value and its unit are set together.
func validateUnitPairs(cfg queueservice.QueueResource, diags *diag.Diagnostics) {
	type attrValue interface {
		IsNull() bool
		IsUnknown() bool
	}
	pairs := []struct {
		value, unit string
		v, u        attrValue
	}{
		{"visibility_timeout", "visibility_timeout_unit", cfg.VisibilityTimeout, cfg.VisibilityTimeoutUnit},
		{"delivery_delay", "delivery_delay_unit", cfg.DeliveryDelay, cfg.DeliveryDelayUnit},
		// Data key period and unit are sent together.
		{"data_key_reuse_period", "data_key_reuse_period_unit", cfg.DataKeyReusePeriod, cfg.DataKeyReusePeriodUnit},
	}
	for _, p := range pairs {
		if !isKnown(p.v) || !isKnown(p.u) {
			continue
		}
		if isSet(p.v) != isSet(p.u) {
			diags.AddAttributeError(path.Root(p.value), "Incomplete attribute pair",
				fmt.Sprintf("%s and %s must be set together.", p.value, p.unit))
		}
	}
}

// validateUnitRanges checks unit-dependent ranges. The schema validators check only the unit-agnostic
// range from the OpenAPI spec; the API narrows it per unit, and the value and unit alone decide it,
// so it is rejected here instead of at apply.
func validateUnitRanges(cfg queueservice.QueueResource, diags *diag.Diagnostics) {
	unitRanges := []struct {
		value, unit string
		v           types.Int64
		u           types.String
		ranges      map[string][2]int64
	}{
		{"message_retention_period", "message_retention_period_unit", cfg.MessageRetentionPeriod, cfg.MessageRetentionPeriodUnit,
			map[string][2]int64{"second": {60, 1209600}, "minute": {1, 20160}, "hour": {1, 336}, "day": {1, 14}}},
		{"visibility_timeout", "visibility_timeout_unit", cfg.VisibilityTimeout, cfg.VisibilityTimeoutUnit,
			map[string][2]int64{"second": {0, 43200}, "minute": {0, 720}, "hour": {0, 12}}},
		{"delivery_delay", "delivery_delay_unit", cfg.DeliveryDelay, cfg.DeliveryDelayUnit,
			map[string][2]int64{"second": {0, 900}, "minute": {0, 15}}},
		{"data_key_reuse_period", "data_key_reuse_period_unit", cfg.DataKeyReusePeriod, cfg.DataKeyReusePeriodUnit,
			map[string][2]int64{"minute": {5, 1440}, "hour": {1, 24}}},
	}
	for _, r := range unitRanges {
		if r.v.IsNull() || r.v.IsUnknown() || r.u.IsNull() || r.u.IsUnknown() {
			continue
		}
		bounds, ok := r.ranges[r.u.ValueString()]
		if !ok {
			continue // an unknown unit is reported by the enum validator
		}
		if n := r.v.ValueInt64(); n < bounds[0] || n > bounds[1] {
			diags.AddAttributeError(path.Root(r.value), "Invalid Attribute Value",
				fmt.Sprintf("Attribute %s value must be between %d and %d when %s is %q, got: %d",
					r.value, bounds[0], bounds[1], r.unit, r.u.ValueString(), n))
		}
	}
}

// validateAllowIpAccess rejects an empty set and malformed entries.
func validateAllowIpAccess(cfg queueservice.QueueResource, diags *diag.Diagnostics) {
	if !isKnown(cfg.AllowIpAccess) || !isSet(cfg.AllowIpAccess) {
		return
	}
	elems := cfg.AllowIpAccess.Elements()
	if len(elems) == 0 {
		// The backend returns no ACL for both [] and unset, so import could not restore [].
		diags.AddAttributeError(path.Root("allow_ip_access"), "Invalid Attribute Value",
			"An empty allow_ip_access is the same as leaving it unset (access from every IP address is denied); omit allow_ip_access instead.")
	}
	for _, e := range elems {
		ip, ok := e.(types.String)
		if !ok || ip.IsNull() || ip.IsUnknown() {
			continue
		}
		if msg := invalidAllowIP(ip.ValueString()); msg != "" {
			diags.AddAttributeError(path.Root("allow_ip_access"), "Invalid Attribute Value", msg)
		}
	}
}

// validateRedriveAllowPolicy rejects an explicit denyAll.
func validateRedriveAllowPolicy(cfg queueservice.QueueResource, diags *diag.Diagnostics) {
	if !isKnown(cfg.RedriveAllowPolicy) || !isSet(cfg.RedriveAllowPolicy) {
		return
	}
	perm, ok := cfg.RedriveAllowPolicy.Attributes()["redrive_permission"].(types.String)
	if ok && !perm.IsUnknown() && perm.ValueString() == redrivePermissionDenyAll {
		// denyAll is what the backend uses when there is no policy and it reads back the same,
		// so import could not tell an explicit denyAll from an omitted block.
		diags.AddAttributeError(path.Root("redrive_allow_policy").AtName("redrive_permission"), "Invalid Attribute Value",
			"denyAll is the default when no policy is set; omit redrive_allow_policy instead.")
	}
}

// validateEncryption checks that the data key period is set if and only if encryption is set.
func validateEncryption(cfg queueservice.QueueResource, diags *diag.Diagnostics) {
	if !isKnown(cfg.Encryption) || !isKnown(cfg.DataKeyReusePeriod) || !isKnown(cfg.DataKeyReusePeriodUnit) {
		return
	}
	dataKeySet := isSet(cfg.DataKeyReusePeriod) || isSet(cfg.DataKeyReusePeriodUnit)
	if isSet(cfg.Encryption) && !dataKeySet {
		// Encryption without a data key period is rejected by the API with 400.
		diags.AddAttributeError(path.Root("data_key_reuse_period"), "Missing attribute for encryption",
			"data_key_reuse_period and data_key_reuse_period_unit are required when encryption is set.")
	}
	if !isSet(cfg.Encryption) && dataKeySet {
		// Without encryption the backend ignores the data key period; it would never read back.
		diags.AddAttributeError(path.Root("data_key_reuse_period"), "Invalid attribute without encryption",
			"data_key_reuse_period and data_key_reuse_period_unit are only allowed when encryption is set.")
	}
}

// withReason formats an API error with the detail the SCP API returned.
func withReason(err error) string {
	return err.Error() + "\nReason: " + client.GetDetailFromError(err)
}

// ModifyPlan sets the mutable computed attributes on update. The backend is synchronous and the queue
// state stays ACTIVE, so state is kept from the prior state. modified_at is kept only when no input
// changes; any input change, including an unknown value, plans it as unknown.
func (r *queueserviceQueueResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Destroy or create: nothing to keep.
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}

	var plan, state queueservice.QueueResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	plan.State = state.State
	plan.ModifiedAt = state.ModifiedAt
	if !plan.Name.Equal(state.Name) {
		// name forces a new queue.
		plan.State = types.StringUnknown()
	}
	if inputChanged(plan, state) {
		plan.ModifiedAt = types.StringUnknown()
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (r *queueserviceQueueResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan queueservice.QueueResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateQueue(ctx, buildCreateParams(plan))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Queue",
			"Could not create queue "+plan.Name.ValueString()+": "+withReason(err),
		)
		return
	}
	queueId := created.Id
	// Keep the id even if a later step fails, so the queue is tracked (tainted) instead of orphaned.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), queueId)...)

	add, _ := diffIPs(setStrings(plan.AllowIpAccess), nil)
	if err := r.client.AddQueueAcl(ctx, queueId, add); err != nil {
		resp.Diagnostics.AddError(
			"Error Adding Queue ACL",
			"Queue "+queueId+" was created, but adding allow_ip_access failed: "+withReason(err),
		)
		return
	}

	// Tag failures on create are swallowed by the backend; apply them again.
	if !plan.Tags.IsNull() && !plan.Tags.IsUnknown() {
		if err := updateQueueTags(r.clients, queueId, plan.Tags.Elements()); err != nil {
			resp.Diagnostics.AddError("Error Updating Tag",
				"Queue "+queueId+" was created, but setting its tags failed: "+withReason(err))
			return
		}
	}

	newState, status, err := r.readQueue(ctx, queueId, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Queue",
			fmt.Sprintf("Queue %s was created, but reading it back failed (status %d): %s", queueId, status, withReason(err)))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func (r *queueserviceQueueResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state queueservice.QueueResource
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, status, err := r.readQueue(ctx, state.Id.ValueString(), state)
	if err != nil {
		if status == http.StatusNotFound {
			// Deleted outside Terraform: drop it so the next plan recreates it.
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Queue",
			"Could not read queue "+state.Id.ValueString()+": "+withReason(err),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func (r *queueserviceQueueResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state queueservice.QueueResource
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	queueId := state.Id.ValueString()

	fail := func(summary string, err error) {
		resp.Diagnostics.AddError(summary, "Queue "+queueId+": "+withReason(err))
	}

	if !plan.Description.IsUnknown() && !plan.Description.Equal(state.Description) {
		if err := r.client.UpdateQueueDescription(ctx, queueId, plan.Description.ValueString()); err != nil {
			fail("Error Updating Queue Description", err)
			return
		}
	}

	if strings.HasSuffix(plan.Name.ValueString(), fifoSuffix) {
		if v := knownBool(plan.ContentBasedDeduplication); v != nil && !plan.ContentBasedDeduplication.Equal(state.ContentBasedDeduplication) {
			if err := r.client.UpdateQueueDeduplication(ctx, queueId, *v); err != nil {
				fail("Error Updating Queue Deduplication", err)
				return
			}
		}
		if v := knownString(plan.DeduplicationScope); v != nil && !plan.DeduplicationScope.Equal(state.DeduplicationScope) {
			if err := r.client.UpdateQueueDeduplicationScope(ctx, queueId, *v); err != nil {
				fail("Error Updating Queue Deduplication Scope", err)
				return
			}
		}
	}

	if configChanged(plan, state) {
		if err := r.client.UpdateQueueConfig(ctx, queueId, buildConfigParams(plan, state)); err != nil {
			fail("Error Updating Queue Config", err)
			return
		}
	}

	// Add before remove: if the API rejects a new IP, the existing restriction stays.
	// Removing first would leave no allowed IP (access denied from everywhere) after a failed add.
	add, remove := diffIPs(setStrings(plan.AllowIpAccess), setStrings(state.AllowIpAccess))
	if err := r.client.AddQueueAcl(ctx, queueId, add); err != nil {
		fail("Error Adding Queue ACL", err)
		return
	}
	if err := r.client.RemoveQueueAcl(ctx, queueId, remove); err != nil {
		fail("Error Removing Queue ACL", err)
		return
	}

	if !plan.Tags.IsUnknown() && !plan.Tags.Equal(state.Tags) {
		if err := updateQueueTags(r.clients, queueId, plan.Tags.Elements()); err != nil {
			fail("Error Updating Tag", err)
			return
		}
	}

	newState, status, err := r.readQueue(ctx, queueId, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Queue",
			fmt.Sprintf("Could not read queue %s after update (status %d): %s", queueId, status, withReason(err)))
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func (r *queueserviceQueueResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state queueservice.QueueResource
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Tags are removed first; a failure here must not block deleting the queue.
	if err := deleteQueueTags(ctx, r.clients, state.Id.ValueString()); err != nil {
		resp.Diagnostics.AddWarning(
			"Error Deleting Queue Tags",
			"Could not delete tags of Queue "+state.Id.ValueString()+": "+withReason(err),
		)
	}

	status, err := r.client.DeleteQueue(ctx, state.Id.ValueString())
	if err != nil {
		if status == http.StatusNotFound {
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Queue",
			"Could not delete queue "+state.Id.ValueString()+": "+withReason(err),
		)
	}
}

func (r *queueserviceQueueResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// readQueue is the single read path used by Create, Read and Update:
// GET /queues/{id} + GET /queues/{id}/attributes + ResourceManager tags, normalised against prior.
// The returned status is the HTTP status of the failing queue call (0 if none).
func (r *queueserviceQueueResource) readQueue(ctx context.Context, queueId string, prior queueservice.QueueResource) (queueservice.QueueResource, int, error) {
	show, status, err := r.client.GetQueue(ctx, queueId)
	if err != nil {
		return queueservice.QueueResource{}, status, err
	}
	attrs, status, err := r.client.GetQueueAttributes(ctx, queueId, show.Name)
	if err != nil {
		return queueservice.QueueResource{}, status, err
	}

	tagsMap, err := getQueueTags(r.clients, queueId)
	if err != nil {
		return queueservice.QueueResource{}, 0, err
	}

	q := alignWithPrior(flattenQueue(show, attrs), prior)
	q.Tags = common.NullTagCheck(tagsMap, prior.Tags)
	return q, http.StatusOK, nil
}

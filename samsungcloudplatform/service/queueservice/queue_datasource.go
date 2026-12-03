package queueservice

import (
	"context"
	"fmt"
	"net/http"
	"regexp"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/queueservice"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	scpqueueservice "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/queueservice/1.3"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &queueserviceQueueDataSource{}
	_ datasource.DataSourceWithConfigure = &queueserviceQueueDataSource{}
)

func NewQueueserviceQueueDataSource() datasource.DataSource {
	return &queueserviceQueueDataSource{}
}

type queueserviceQueueDataSource struct {
	client  *queueservice.Client
	clients *client.SCPClient
}

func (d *queueserviceQueueDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_queueservice_queue"
}

func (d *queueserviceQueueDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	str := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Description: desc, MarkdownDescription: desc, Computed: true}
	}
	i64 := func(desc string) schema.Int64Attribute {
		return schema.Int64Attribute{Description: desc, MarkdownDescription: desc, Computed: true}
	}

	resp.Schema = schema.Schema{
		Description: "Show Queue. The queue is looked up by id; tags, when given, must all be on the queue " +
			"(exact, case-sensitive). When no queue matches, queue is null without an error.",
		Attributes: map[string]schema.Attribute{
			common.ToSnakeCase("Id"): schema.StringAttribute{
				Description:         "Queue ID\n  - example : '0123456789abcdef0123456789abcdef'\n  - pattern : '^[0-9a-f]{32}$'",
				MarkdownDescription: "Queue ID\n  - example : '0123456789abcdef0123456789abcdef'\n  - pattern : '^[0-9a-f]{32}$'",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(regexp.MustCompile(`^[0-9a-f]{32}$`), "must be a 32-character lowercase hexadecimal queue ID"),
				},
			},
			"tags": tag.DataSourceSchema(),
			"queue": schema.SingleNestedAttribute{
				Description:         "Queue.",
				MarkdownDescription: "Queue.",
				Computed:            true,
				Attributes: map[string]schema.Attribute{
					common.ToSnakeCase("Id"):                         str("Queue ID."),
					common.ToSnakeCase("Name"):                       str("Queue name."),
					common.ToSnakeCase("Description"):                str("Description of the queue."),
					common.ToSnakeCase("MessageSize"):                i64("Maximum message size in KB."),
					common.ToSnakeCase("MessageRetentionPeriod"):     i64("Message retention period, in message_retention_period_unit."),
					common.ToSnakeCase("MessageRetentionPeriodUnit"): str("Unit of message_retention_period.\n  - enum : 'second', 'minute', 'hour', 'day'"),
					common.ToSnakeCase("Encryption"): schema.SingleNestedAttribute{
						Description:         "KMS encryption.",
						MarkdownDescription: "KMS encryption.",
						Computed:            true,
						Attributes: map[string]schema.Attribute{
							"id":   str("KMS key ID."),
							"name": str("KMS key name."),
						},
					},
					common.ToSnakeCase("DataKeyReusePeriod"):            i64("Data key reuse period, in data_key_reuse_period_unit."),
					common.ToSnakeCase("DataKeyReusePeriodUnit"):        str("Unit of data_key_reuse_period.\n  - enum : 'minute', 'hour'"),
					common.ToSnakeCase("Type"):                          str("Queue type.\n  - enum : 'Basic', 'FIFO'"),
					common.ToSnakeCase("ContentBasedDeduplication"):     schema.BoolAttribute{Description: "Content based deduplication.", MarkdownDescription: "Content based deduplication.", Computed: true},
					common.ToSnakeCase("DeduplicationScope"):            str("Deduplication scope.\n  - enum : 'Queue', 'MessageGroup'"),
					common.ToSnakeCase("VisibilityTimeout"):             i64("Visibility timeout, in visibility_timeout_unit."),
					common.ToSnakeCase("VisibilityTimeoutUnit"):         str("Unit of visibility_timeout.\n  - enum : 'second', 'minute', 'hour'"),
					common.ToSnakeCase("DeliveryDelay"):                 i64("Delivery delay, in delivery_delay_unit."),
					common.ToSnakeCase("DeliveryDelayUnit"):             str("Unit of delivery_delay.\n  - enum : 'second', 'minute'"),
					common.ToSnakeCase("ReceiveMessageWaitTimeSeconds"): i64("Long polling wait time in seconds."),
					common.ToSnakeCase("RedrivePolicy"): schema.SingleNestedAttribute{
						Description:         "Dead letter queue policy.",
						MarkdownDescription: "Dead letter queue policy.",
						Computed:            true,
						Attributes: map[string]schema.Attribute{
							"dead_letter_target_srn": str("SRN of the dead letter queue."),
							"max_receive_count":      i64("Receive count before a message moves to the dead letter queue."),
						},
					},
					common.ToSnakeCase("RedriveAllowPolicy"): schema.SingleNestedAttribute{
						Description:         "Redrive allow policy.",
						MarkdownDescription: "Redrive allow policy.",
						Computed:            true,
						Attributes: map[string]schema.Attribute{
							"redrive_permission": str("Redrive permission.\n  - enum : 'allowAll', 'denyAll', 'byQueue'"),
							"source_queue_srns": schema.SetAttribute{
								Description:         "Source queue SRNs.",
								MarkdownDescription: "Source queue SRNs.",
								Computed:            true,
								ElementType:         types.StringType,
							},
						},
					},
					common.ToSnakeCase("AllowIpAccess"): schema.SetAttribute{
						Description:         "IP addresses or CIDRs allowed to access the queue. Empty means access from every IP address is denied.",
						MarkdownDescription: "IP addresses or CIDRs allowed to access the queue. Empty means access from every IP address is denied.",
						Computed:            true,
						ElementType:         types.StringType,
					},
					// The queue's actual tags: a Computed map. Only the top-level tags (the filter) use tag.DataSourceSchema().
					"tags": schema.MapAttribute{
						Description:         "Tags attached to the queue.",
						MarkdownDescription: "Tags attached to the queue.",
						ElementType:         types.StringType,
						Computed:            true,
					},
					common.ToSnakeCase("State"):                str("Queue state."),
					common.ToSnakeCase("AccountId"):            str("Account ID."),
					common.ToSnakeCase("QueueSrn"):             str("SRN of the queue."),
					common.ToSnakeCase("QueueUrl"):             str("URL of the queue."),
					common.ToSnakeCase("PrivatelinkServiceId"): str("PrivateLink service ID."),
					common.ToSnakeCase("CreatedAt"):            str("Created time (RFC3339)."),
					common.ToSnakeCase("ModifiedAt"):           str("Modified time (RFC3339)."),
					common.ToSnakeCase("NumberWaitMessages"):   i64("Number of messages waiting in the queue."),
				},
			},
		},
	}
}

func (d *queueserviceQueueDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = inst.Client.Queueservice
	d.clients = inst.Client
}

func (d *queueserviceQueueDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg queueservice.QueueDataSource
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	queueId := cfg.Id.ValueString()

	// When no queue matches the id and tags, the read ends without an error and queue stays null.
	// A resource that references the null value fails at its own plan.
	state := queueservice.QueueDataSource{
		Id:    cfg.Id,
		Tags:  cfg.Tags,
		Queue: types.ObjectNull(queueservice.QueueDataSourceQueue{}.AttributeTypes()),
	}

	show, status, err := d.client.GetQueue(ctx, queueId)
	if err != nil && status != http.StatusNotFound {
		resp.Diagnostics.AddError("Unable to Read Queue", "Could not read queue "+queueId+": "+withReason(err))
		return
	}
	if err == nil {
		queueObj, found := d.readQueue(ctx, queueId, show, cfg.Tags, resp)
		if resp.Diagnostics.HasError() {
			return
		}
		if found {
			state.Queue = queueObj
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// readQueue builds the nested queue object. found is false when the queue does not have every wanted tag.
func (d *queueserviceQueueDataSource) readQueue(ctx context.Context, queueId string, show *scpqueueservice.QueueShowResponseV13, wantTags types.Map, resp *datasource.ReadResponse) (types.Object, bool) {
	none := types.ObjectNull(queueservice.QueueDataSourceQueue{}.AttributeTypes())
	attrs, _, err := d.client.GetQueueAttributes(ctx, queueId, show.Name)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Queue Attributes", withReason(err))
		return none, false
	}
	tagsMap, err := getQueueTags(d.clients, queueId)
	if err != nil {
		resp.Diagnostics.AddError("Error Reading Tag", "Could not read tags of queue "+queueId+": "+withReason(err))
		return none, false
	}
	if !tagsContained(wantTags, tagsMap) {
		return none, false
	}

	queueModel := flattenQueueDataSource(show, attrs)
	queueModel.Tags = tagsMap
	if queueModel.Tags.IsNull() || queueModel.Tags.IsUnknown() {
		queueModel.Tags = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}
	queueObj, diags := types.ObjectValueFrom(ctx, queueservice.QueueDataSourceQueue{}.AttributeTypes(), queueModel)
	resp.Diagnostics.Append(diags...)
	return queueObj, !diags.HasError()
}

// tagsContained reports whether every wanted tag exists in actual with exactly the same value.
// An unset or empty filter matches everything.
func tagsContained(wanted, actual types.Map) bool {
	if wanted.IsNull() || wanted.IsUnknown() || len(wanted.Elements()) == 0 {
		return true
	}
	have := actual.Elements()
	for k, w := range wanted.Elements() {
		h, ok := have[k]
		if !ok {
			return false
		}
		ws, wok := w.(types.String)
		hs, hok := h.(types.String)
		if !wok || !hok || ws.IsNull() || hs.IsNull() || ws.ValueString() != hs.ValueString() {
			return false
		}
	}
	return true
}

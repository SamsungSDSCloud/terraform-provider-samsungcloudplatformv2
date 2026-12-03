package queueservice

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/queueservice"
	scpqueueservice "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/queueservice/1.3"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Pure state <-> API conversion for samsungcloudplatformv2_queueservice_queue.
// No I/O here; queue.go / queue_datasource.go do the calls.

const redrivePermissionDenyAll = "denyAll"

//------------------- plan -> request -------------------//

// buildCreateParams maps a plan to the create body. Unknown and null values are omitted
// so the server defaults apply; the computed values come back through read.
func buildCreateParams(plan queueservice.QueueResource) queueservice.QueueCreateParams {
	p := queueservice.QueueCreateParams{
		Name:                          plan.Name.ValueString(),
		MessageSize:                   plan.MessageSize.ValueInt64(),
		MessageRetentionPeriod:        plan.MessageRetentionPeriod.ValueInt64(),
		MessageRetentionPeriodUnit:    plan.MessageRetentionPeriodUnit.ValueString(),
		Encryption:                    encryptionParams(plan.Encryption),
		DataKeyReusePeriod:            knownInt64(plan.DataKeyReusePeriod),
		DataKeyReusePeriodUnit:        knownString(plan.DataKeyReusePeriodUnit),
		ContentBasedDeduplication:     knownBool(plan.ContentBasedDeduplication),
		DeduplicationScope:            knownString(plan.DeduplicationScope),
		VisibilityTimeout:             knownInt64(plan.VisibilityTimeout),
		VisibilityTimeoutUnit:         knownString(plan.VisibilityTimeoutUnit),
		DeliveryDelay:                 knownInt64(plan.DeliveryDelay),
		DeliveryDelayUnit:             knownString(plan.DeliveryDelayUnit),
		ReceiveMessageWaitTimeSeconds: knownInt64(plan.ReceiveMessageWaitTimeSeconds),
		RedrivePolicy:                 redriveParams(plan.RedrivePolicy),
		RedriveAllowPolicy:            redriveAllowParams(plan.RedriveAllowPolicy),
	}
	if d := knownString(plan.Description); d != nil && *d != "" {
		p.Description = d
	}
	if !plan.Tags.IsNull() && !plan.Tags.IsUnknown() {
		p.Tags = map[string]string{}
		for k, v := range plan.Tags.Elements() {
			if s, ok := v.(types.String); ok {
				p.Tags[k] = s.ValueString()
			}
		}
	}
	return p
}

// configChanged reports whether PUT /config has to be called at all. Attributes that are
// updated through other endpoints (description, deduplication, acl, tags) are ignored, so
// an unrelated change never touches encryption / DLQ / VT.
// An unknown optional+computed value means "keep" and is not a change.
func configChanged(plan, state queueservice.QueueResource) bool {
	changed := func(p, s attr.Value) bool { return !p.IsUnknown() && !p.Equal(s) }
	return changed(plan.MessageSize, state.MessageSize) ||
		changed(plan.MessageRetentionPeriod, state.MessageRetentionPeriod) ||
		changed(plan.MessageRetentionPeriodUnit, state.MessageRetentionPeriodUnit) ||
		changed(plan.Encryption, state.Encryption) ||
		changed(plan.DataKeyReusePeriod, state.DataKeyReusePeriod) ||
		changed(plan.DataKeyReusePeriodUnit, state.DataKeyReusePeriodUnit) ||
		changed(plan.VisibilityTimeout, state.VisibilityTimeout) ||
		changed(plan.VisibilityTimeoutUnit, state.VisibilityTimeoutUnit) ||
		changed(plan.DeliveryDelay, state.DeliveryDelay) ||
		changed(plan.DeliveryDelayUnit, state.DeliveryDelayUnit) ||
		changed(plan.ReceiveMessageWaitTimeSeconds, state.ReceiveMessageWaitTimeSeconds) ||
		changed(plan.RedrivePolicy, state.RedrivePolicy) ||
		changed(plan.RedriveAllowPolicy, state.RedriveAllowPolicy)
}

// inputChanged reports whether any user input differs between plan and state. Unlike configChanged,
// an unknown value counts as a change: at plan time it may resolve to a new value.
func inputChanged(plan, state queueservice.QueueResource) bool {
	pairs := [][2]attr.Value{
		{plan.Name, state.Name},
		{plan.Description, state.Description},
		{plan.MessageSize, state.MessageSize},
		{plan.MessageRetentionPeriod, state.MessageRetentionPeriod},
		{plan.MessageRetentionPeriodUnit, state.MessageRetentionPeriodUnit},
		{plan.Encryption, state.Encryption},
		{plan.DataKeyReusePeriod, state.DataKeyReusePeriod},
		{plan.DataKeyReusePeriodUnit, state.DataKeyReusePeriodUnit},
		{plan.ContentBasedDeduplication, state.ContentBasedDeduplication},
		{plan.DeduplicationScope, state.DeduplicationScope},
		{plan.VisibilityTimeout, state.VisibilityTimeout},
		{plan.VisibilityTimeoutUnit, state.VisibilityTimeoutUnit},
		{plan.DeliveryDelay, state.DeliveryDelay},
		{plan.DeliveryDelayUnit, state.DeliveryDelayUnit},
		{plan.ReceiveMessageWaitTimeSeconds, state.ReceiveMessageWaitTimeSeconds},
		{plan.RedrivePolicy, state.RedrivePolicy},
		{plan.RedriveAllowPolicy, state.RedriveAllowPolicy},
		{plan.AllowIpAccess, state.AllowIpAccess},
		{plan.Tags, state.Tags},
	}
	for _, p := range pairs {
		if !p[0].Equal(p[1]) {
			return true
		}
	}
	return false
}

// buildConfigParams builds the PUT /config body from the plan.
//   - message_size / retention / unit: always.
//   - encryption + data key: the plan value every time; null = omitted = KMS off.
//   - VT / delay / wait: only when the plan value is known and non-null; omitted = keep.
//   - delivery_delay / unit: never for a FIFO queue (the API rejects it with 400); the plan may carry a stale
//     server value through UseStateForUnknown.
//   - redrive_policy: unchanged -> omitted = keep (resending would re-run the backend DLQ target check);
//     changed & non-null -> value; plan null & state non-null -> explicit null.
//   - redrive_allow_policy: unchanged -> omitted; changed & non-null -> value;
//     plan null & state non-null -> denyAll.
func buildConfigParams(plan, state queueservice.QueueResource) queueservice.QueueConfigParams {
	p := queueservice.QueueConfigParams{
		MessageSize:                   plan.MessageSize.ValueInt64(),
		MessageRetentionPeriod:        plan.MessageRetentionPeriod.ValueInt64(),
		MessageRetentionPeriodUnit:    plan.MessageRetentionPeriodUnit.ValueString(),
		Encryption:                    encryptionParams(plan.Encryption),
		DataKeyReusePeriod:            knownInt64(plan.DataKeyReusePeriod),
		DataKeyReusePeriodUnit:        knownString(plan.DataKeyReusePeriodUnit),
		VisibilityTimeout:             knownInt64(plan.VisibilityTimeout),
		VisibilityTimeoutUnit:         knownString(plan.VisibilityTimeoutUnit),
		DeliveryDelay:                 knownInt64(plan.DeliveryDelay),
		DeliveryDelayUnit:             knownString(plan.DeliveryDelayUnit),
		ReceiveMessageWaitTimeSeconds: knownInt64(plan.ReceiveMessageWaitTimeSeconds),
	}
	if p.Encryption == nil {
		// data key has no meaning without encryption; do not send a stray value.
		p.DataKeyReusePeriod = nil
		p.DataKeyReusePeriodUnit = nil
	}
	if strings.HasSuffix(plan.Name.ValueString(), fifoSuffix) {
		// delivery_delay is Standard only; the API rejects it for FIFO.
		p.DeliveryDelay = nil
		p.DeliveryDelayUnit = nil
	}

	switch {
	case plan.RedrivePolicy.Equal(state.RedrivePolicy):
		// unchanged: omit = keep.
	case !plan.RedrivePolicy.IsNull() && !plan.RedrivePolicy.IsUnknown():
		p.RedrivePolicy = redriveParams(plan.RedrivePolicy)
	case plan.RedrivePolicy.IsNull() && !state.RedrivePolicy.IsNull():
		p.ClearRedrivePolicy = true
	}

	switch {
	case plan.RedriveAllowPolicy.Equal(state.RedriveAllowPolicy):
		// unchanged: omit = keep.
	case !plan.RedriveAllowPolicy.IsNull() && !plan.RedriveAllowPolicy.IsUnknown():
		p.RedriveAllowPolicy = redriveAllowParams(plan.RedriveAllowPolicy)
	case plan.RedriveAllowPolicy.IsNull() && !state.RedriveAllowPolicy.IsNull():
		p.RedriveAllowPolicy = &queueservice.QueueRedriveAllowPolicyParams{RedrivePermission: redrivePermissionDenyAll}
	}
	return p
}

// diffIPs returns what to add and what to remove to go from current to planned. ACL is a
// delta API and re-adding an existing IP is a 400, so only the differences are sent.
// Both results are sorted for deterministic requests.
func diffIPs(planned, current []string) (add, remove []string) {
	want := make(map[string]bool, len(planned))
	for _, ip := range planned {
		want[ip] = true
	}
	have := make(map[string]bool, len(current))
	for _, ip := range current {
		have[ip] = true
	}
	for ip := range want {
		if !have[ip] {
			add = append(add, ip)
		}
	}
	for ip := range have {
		if !want[ip] {
			remove = append(remove, ip)
		}
	}
	sort.Strings(add)
	sort.Strings(remove)
	return add, remove
}

//------------------- response -> state -------------------//

// flattenQueue maps GET /queues/{id} and GET /queues/{id}/attributes to state.
// Normalisation so that refresh produces no permanent diff:
//   - description nil -> ""
//   - redrive_policy {"",0} -> null; redrive_allow_policy {denyAll,[]} -> null
//   - no encryption -> data key period/unit null (backend returns 0/null)
//   - empty acl / empty source_queue_srns -> null
//
// Tags are not part of the queue API; the caller fills them (tag.GetTags).
func flattenQueue(show *scpqueueservice.QueueShowResponseV13, attrs *scpqueueservice.GetAttributesResponseV13) queueservice.QueueResource {
	q := queueservice.QueueResource{
		Id:                            types.StringValue(show.Id),
		Name:                          types.StringValue(show.Name),
		Description:                   types.StringValue(""),
		MessageSize:                   types.Int64Value(int64(show.MessageSize)),
		MessageRetentionPeriod:        types.Int64Value(int64(show.MessageRetentionPeriod)),
		MessageRetentionPeriodUnit:    types.StringValue(string(show.MessageRetentionPeriodUnit)),
		Encryption:                    types.ObjectNull(queueservice.QueueEncryption{}.AttributeTypes()),
		DataKeyReusePeriod:            types.Int64Null(),
		DataKeyReusePeriodUnit:        types.StringNull(),
		Type:                          types.StringValue(show.Type),
		ContentBasedDeduplication:     types.BoolValue(show.ContentBasedDeduplication),
		DeduplicationScope:            types.StringNull(),
		VisibilityTimeout:             nullableInt32(show.VisibilityTimeout),
		VisibilityTimeoutUnit:         types.StringNull(),
		DeliveryDelay:                 nullableInt32(show.DeliveryDelay),
		DeliveryDelayUnit:             types.StringNull(),
		ReceiveMessageWaitTimeSeconds: nullableInt32(show.ReceiveMessageWaitTimeSeconds),
		RedrivePolicy:                 types.ObjectNull(queueservice.QueueRedrivePolicy{}.AttributeTypes()),
		RedriveAllowPolicy:            types.ObjectNull(queueservice.QueueRedriveAllowPolicy{}.AttributeTypes()),
		AllowIpAccess:                 types.SetNull(types.StringType),
		Tags:                          types.MapNull(types.StringType),
		State:                         types.StringValue(show.State),
		AccountId:                     types.StringValue(show.AccountId),
		QueueSrn:                      types.StringNull(),
		QueueUrl:                      types.StringNull(),
		PrivatelinkServiceId:          types.StringValue(show.PrivatelinkServiceId),
		CreatedAt:                     types.StringValue(show.CreatedAt.Format(time.RFC3339)),
		ModifiedAt:                    types.StringValue(show.ModifiedAt.Format(time.RFC3339)),
	}

	if d := show.Description.Get(); d != nil {
		q.Description = types.StringValue(*d)
	}
	if e := show.Encryption.Get(); e != nil && e.Id.Get() != nil && *e.Id.Get() != "" {
		q.Encryption = types.ObjectValueMust(queueservice.QueueEncryption{}.AttributeTypes(), map[string]attr.Value{
			"id":   types.StringPointerValue(e.Id.Get()),
			"name": types.StringPointerValue(e.Name.Get()),
		})
		q.DataKeyReusePeriod = nullableInt32(show.DataKeyReusePeriod)
		if u := show.DataKeyReusePeriodUnit.Get(); u != nil {
			q.DataKeyReusePeriodUnit = types.StringValue(string(*u))
		}
	}
	if s := show.DeduplicationScope.Get(); s != nil {
		q.DeduplicationScope = types.StringValue(string(*s))
	}
	if u := show.VisibilityTimeoutUnit.Get(); u != nil {
		q.VisibilityTimeoutUnit = types.StringValue(string(*u))
	}
	if u := show.DeliveryDelayUnit.Get(); u != nil {
		q.DeliveryDelayUnit = types.StringValue(string(*u))
	}

	if rp := show.RedrivePolicy; rp.DeadLetterTargetSrn != "" {
		q.RedrivePolicy = types.ObjectValueMust(queueservice.QueueRedrivePolicy{}.AttributeTypes(), map[string]attr.Value{
			"dead_letter_target_srn": types.StringValue(rp.DeadLetterTargetSrn),
			"max_receive_count":      types.Int64Value(int64(rp.MaxReceiveCount)),
		})
	}
	if ap := show.RedriveAllowPolicy; ap.RedrivePermission != "" && (string(ap.RedrivePermission) != redrivePermissionDenyAll || len(ap.SourceQueueSrns) > 0) {
		q.RedriveAllowPolicy = types.ObjectValueMust(queueservice.QueueRedriveAllowPolicy{}.AttributeTypes(), map[string]attr.Value{
			"redrive_permission": types.StringValue(string(ap.RedrivePermission)),
			"source_queue_srns":  stringSetOrNull(ap.SourceQueueSrns),
		})
	}

	ips := make([]string, 0, len(show.AllowIpAccess))
	for _, a := range show.AllowIpAccess {
		ips = append(ips, a.IpAddress)
	}
	q.AllowIpAccess = stringSetOrNull(ips)

	if attrs != nil {
		if attrs.QueueUrl != "" {
			q.QueueUrl = types.StringValue(attrs.QueueUrl)
		}
		if s := attrs.Attributes.QueueSrn.Get(); s != nil {
			q.QueueSrn = types.StringValue(*s)
		}
	}
	return q
}

// alignWithPrior keeps the user's spelling of "empty" when the server value is equivalent:
// the server cannot tell an explicit [] / {denyAll} from unset, and returning null for a
// configured empty value is an inconsistent result after apply. Real differences still win.
func alignWithPrior(read, prior queueservice.QueueResource) queueservice.QueueResource {
	if read.AllowIpAccess.IsNull() && isEmptySet(prior.AllowIpAccess) {
		read.AllowIpAccess = prior.AllowIpAccess
	}

	if read.RedriveAllowPolicy.IsNull() && !prior.RedriveAllowPolicy.IsNull() && !prior.RedriveAllowPolicy.IsUnknown() {
		pa := prior.RedriveAllowPolicy.Attributes()
		perm, _ := pa["redrive_permission"].(types.String)
		srns, _ := pa["source_queue_srns"].(types.Set)
		if perm.ValueString() == redrivePermissionDenyAll && (srns.IsNull() || isEmptySet(srns)) {
			read.RedriveAllowPolicy = prior.RedriveAllowPolicy
		}
	}
	if !read.RedriveAllowPolicy.IsNull() && !prior.RedriveAllowPolicy.IsNull() && !prior.RedriveAllowPolicy.IsUnknown() {
		ra := read.RedriveAllowPolicy.Attributes()
		srns, _ := ra["source_queue_srns"].(types.Set)
		priorSrns, _ := prior.RedriveAllowPolicy.Attributes()["source_queue_srns"].(types.Set)
		if srns.IsNull() && isEmptySet(priorSrns) {
			ra["source_queue_srns"] = priorSrns
			read.RedriveAllowPolicy = types.ObjectValueMust(queueservice.QueueRedriveAllowPolicy{}.AttributeTypes(), ra)
		}
	}
	return read
}

// flattenQueueDataSource reuses flattenQueue and adds number_wait_messages.
func flattenQueueDataSource(show *scpqueueservice.QueueShowResponseV13, attrs *scpqueueservice.GetAttributesResponseV13) queueservice.QueueDataSourceQueue {
	q := flattenQueue(show, attrs)
	return queueservice.QueueDataSourceQueue{
		Id:                            q.Id,
		Name:                          q.Name,
		Description:                   q.Description,
		MessageSize:                   q.MessageSize,
		MessageRetentionPeriod:        q.MessageRetentionPeriod,
		MessageRetentionPeriodUnit:    q.MessageRetentionPeriodUnit,
		Encryption:                    q.Encryption,
		DataKeyReusePeriod:            q.DataKeyReusePeriod,
		DataKeyReusePeriodUnit:        q.DataKeyReusePeriodUnit,
		Type:                          q.Type,
		ContentBasedDeduplication:     q.ContentBasedDeduplication,
		DeduplicationScope:            q.DeduplicationScope,
		VisibilityTimeout:             q.VisibilityTimeout,
		VisibilityTimeoutUnit:         q.VisibilityTimeoutUnit,
		DeliveryDelay:                 q.DeliveryDelay,
		DeliveryDelayUnit:             q.DeliveryDelayUnit,
		ReceiveMessageWaitTimeSeconds: q.ReceiveMessageWaitTimeSeconds,
		RedrivePolicy:                 q.RedrivePolicy,
		RedriveAllowPolicy:            q.RedriveAllowPolicy,
		AllowIpAccess:                 q.AllowIpAccess,
		Tags:                          q.Tags,
		State:                         q.State,
		AccountId:                     q.AccountId,
		QueueSrn:                      q.QueueSrn,
		QueueUrl:                      q.QueueUrl,
		PrivatelinkServiceId:          q.PrivatelinkServiceId,
		CreatedAt:                     q.CreatedAt,
		ModifiedAt:                    q.ModifiedAt,
		NumberWaitMessages:            types.Int64Value(int64(show.NumberWaitMessages)),
	}
}

//------------------- helpers -------------------//

func knownString(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return v.ValueStringPointer()
}

func knownInt64(v types.Int64) *int64 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return v.ValueInt64Pointer()
}

func knownBool(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	return v.ValueBoolPointer()
}

func nullableInt32(v scpqueueservice.NullableInt32) types.Int64 {
	if p := v.Get(); p != nil {
		return types.Int64Value(int64(*p))
	}
	return types.Int64Null()
}

func stringSetOrNull(values []string) types.Set {
	if len(values) == 0 {
		return types.SetNull(types.StringType)
	}
	elems := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elems = append(elems, types.StringValue(v))
	}
	return types.SetValueMust(types.StringType, elems)
}

func isEmptySet(s types.Set) bool {
	return !s.IsNull() && !s.IsUnknown() && len(s.Elements()) == 0
}

// setStrings returns the known string elements of a set, sorted. Null/unknown -> nil.
func setStrings(s types.Set) []string {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	out := make([]string, 0, len(s.Elements()))
	for _, e := range s.Elements() {
		if v, ok := e.(types.String); ok && !v.IsNull() && !v.IsUnknown() {
			out = append(out, v.ValueString())
		}
	}
	sort.Strings(out)
	return out
}

func encryptionParams(o types.Object) *queueservice.QueueEncryptionParams {
	if o.IsNull() || o.IsUnknown() {
		return nil
	}
	a := o.Attributes()
	id, _ := a["id"].(types.String)
	name, _ := a["name"].(types.String)
	return &queueservice.QueueEncryptionParams{Id: id.ValueString(), Name: name.ValueString()}
}

func redriveParams(o types.Object) *queueservice.QueueRedrivePolicyParams {
	if o.IsNull() || o.IsUnknown() {
		return nil
	}
	a := o.Attributes()
	srn, _ := a["dead_letter_target_srn"].(types.String)
	count, _ := a["max_receive_count"].(types.Int64)
	return &queueservice.QueueRedrivePolicyParams{
		DeadLetterTargetSrn: srn.ValueString(),
		MaxReceiveCount:     knownInt64(count),
	}
}

func redriveAllowParams(o types.Object) *queueservice.QueueRedriveAllowPolicyParams {
	if o.IsNull() || o.IsUnknown() {
		return nil
	}
	a := o.Attributes()
	perm, _ := a["redrive_permission"].(types.String)
	srns, _ := a["source_queue_srns"].(types.Set)
	return &queueservice.QueueRedriveAllowPolicyParams{
		RedrivePermission: perm.ValueString(),
		SourceQueueSrns:   setStrings(srns),
	}
}

// invalidAllowIP checks one allow_ip_access entry against the API's validation of ACL entries:
// an IP or a CIDR (host bits allowed), excluding the ranges the API does not accept.
// It returns "" when the entry is valid.
func invalidAllowIP(v string) string {
	prefix, err := netip.ParsePrefix(v)
	if err != nil {
		addr, aerr := netip.ParseAddr(v)
		if aerr != nil {
			return fmt.Sprintf("%q is not a valid IP address or CIDR.", v)
		}
		prefix = netip.PrefixFrom(addr, addr.BitLen())
	}
	if prefix.Bits() == 0 {
		return fmt.Sprintf("%q is not allowed in allow_ip_access.", v)
	}
	loopback := netip.MustParseAddr("127.0.0.1")
	if prefix.Addr().Is6() {
		loopback = netip.IPv6Loopback()
	}
	if prefix.Masked().Contains(loopback) {
		return fmt.Sprintf("%q is not allowed in allow_ip_access.", v)
	}
	return ""
}

package queueservice

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/queueservice"
	scpqueueservice "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/queueservice/1.3"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// ---------- fixtures ----------

func encObj(id, name string) types.Object {
	return types.ObjectValueMust(queueservice.QueueEncryption{}.AttributeTypes(), map[string]attr.Value{
		"id":   types.StringValue(id),
		"name": types.StringValue(name),
	})
}

func redriveObj(srn string, count int64) types.Object {
	return types.ObjectValueMust(queueservice.QueueRedrivePolicy{}.AttributeTypes(), map[string]attr.Value{
		"dead_letter_target_srn": types.StringValue(srn),
		"max_receive_count":      types.Int64Value(count),
	})
}

func allowObj(perm string, srns []string) types.Object {
	srnSet := types.SetNull(types.StringType)
	if srns != nil {
		vals := make([]attr.Value, 0, len(srns))
		for _, s := range srns {
			vals = append(vals, types.StringValue(s))
		}
		srnSet = types.SetValueMust(types.StringType, vals)
	}
	return types.ObjectValueMust(queueservice.QueueRedriveAllowPolicy{}.AttributeTypes(), map[string]attr.Value{
		"redrive_permission": types.StringValue(perm),
		"source_queue_srns":  srnSet,
	})
}

func nullEnc() types.Object {
	return types.ObjectNull(queueservice.QueueEncryption{}.AttributeTypes())
}
func nullRedrive() types.Object {
	return types.ObjectNull(queueservice.QueueRedrivePolicy{}.AttributeTypes())
}
func nullAllow() types.Object {
	return types.ObjectNull(queueservice.QueueRedriveAllowPolicy{}.AttributeTypes())
}

// baseState is an encrypted Standard queue with DLQ and allow policy set.
func baseState() queueservice.QueueResource {
	return queueservice.QueueResource{
		Id:                            types.StringValue("0123456789abcdef0123456789abcdef"),
		Name:                          types.StringValue("orders"),
		Description:                   types.StringValue("old"),
		MessageSize:                   types.Int64Value(256),
		MessageRetentionPeriod:        types.Int64Value(4),
		MessageRetentionPeriodUnit:    types.StringValue("day"),
		Encryption:                    encObj("kms-1", "key-1"),
		DataKeyReusePeriod:            types.Int64Value(5),
		DataKeyReusePeriodUnit:        types.StringValue("minute"),
		Type:                          types.StringValue("Basic"),
		ContentBasedDeduplication:     types.BoolValue(false),
		DeduplicationScope:            types.StringNull(),
		VisibilityTimeout:             types.Int64Value(30),
		VisibilityTimeoutUnit:         types.StringValue("second"),
		DeliveryDelay:                 types.Int64Value(0),
		DeliveryDelayUnit:             types.StringValue("second"),
		ReceiveMessageWaitTimeSeconds: types.Int64Value(0),
		RedrivePolicy:                 redriveObj("srn:dlq", 3),
		RedriveAllowPolicy:            allowObj("allowAll", nil),
		AllowIpAccess:                 types.SetNull(types.StringType),
		Tags:                          types.MapNull(types.StringType),
	}
}

func i32p(v int32) *int32   { return &v }
func strp(v string) *string { return &v }

// ---------- configChanged / buildConfigParams ----------

func TestBuildConfigParams_DescriptionOnlyChange_NotCalled(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.Description = types.StringValue("new")
	if configChanged(plan, state) {
		t.Fatal("configChanged = true for description-only change; config must not be called")
	}
}

func TestConfigChanged_TagsAclDedupOnly_NotCalled(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.Tags = types.MapValueMust(types.StringType, map[string]attr.Value{"k": types.StringValue("v")})
	plan.AllowIpAccess = types.SetValueMust(types.StringType, []attr.Value{types.StringValue("10.0.0.1/32")})
	plan.ContentBasedDeduplication = types.BoolValue(true)
	if configChanged(plan, state) {
		t.Fatal("configChanged = true for non-config attributes")
	}
}

func TestConfigChanged_UnknownComputedIsNotAChange(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.VisibilityTimeout = types.Int64Unknown()
	plan.VisibilityTimeoutUnit = types.StringUnknown()
	if configChanged(plan, state) {
		t.Fatal("unknown optional+computed value must not trigger config")
	}
}

func TestConfigChanged_Detects(t *testing.T) {
	cases := map[string]func(p *queueservice.QueueResource){
		"vt":             func(p *queueservice.QueueResource) { p.VisibilityTimeout = types.Int64Value(60) },
		"size":           func(p *queueservice.QueueResource) { p.MessageSize = types.Int64Value(128) },
		"retention_unit": func(p *queueservice.QueueResource) { p.MessageRetentionPeriodUnit = types.StringValue("hour") },
		"encryption_off": func(p *queueservice.QueueResource) { p.Encryption = nullEnc() },
		"data_key":       func(p *queueservice.QueueResource) { p.DataKeyReusePeriod = types.Int64Value(10) },
		"delay":          func(p *queueservice.QueueResource) { p.DeliveryDelay = types.Int64Value(5) },
		"wait":           func(p *queueservice.QueueResource) { p.ReceiveMessageWaitTimeSeconds = types.Int64Value(20) },
		"redrive_remove": func(p *queueservice.QueueResource) { p.RedrivePolicy = nullRedrive() },
		"allow_remove":   func(p *queueservice.QueueResource) { p.RedriveAllowPolicy = nullAllow() },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			plan := baseState()
			mutate(&plan)
			if !configChanged(plan, baseState()) {
				t.Fatalf("configChanged = false for %s", name)
			}
		})
	}
}

func TestBuildConfigParams_KeepsEncryption(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.VisibilityTimeout = types.Int64Value(60)
	if !configChanged(plan, state) {
		t.Fatal("VT change must call config")
	}
	p := buildConfigParams(plan, state)
	if p.Encryption == nil || p.Encryption.Id != "kms-1" || p.Encryption.Name != "key-1" {
		t.Fatalf("Encryption = %+v, want plan value {kms-1 key-1} (omitting it would disable KMS)", p.Encryption)
	}
	if p.DataKeyReusePeriod == nil || *p.DataKeyReusePeriod != 5 || p.DataKeyReusePeriodUnit == nil || *p.DataKeyReusePeriodUnit != "minute" {
		t.Fatalf("data key = %v/%v, want 5/minute", p.DataKeyReusePeriod, p.DataKeyReusePeriodUnit)
	}
	if p.MessageSize != 256 || p.MessageRetentionPeriod != 4 || p.MessageRetentionPeriodUnit != "day" {
		t.Fatalf("required fields = %d/%d/%s", p.MessageSize, p.MessageRetentionPeriod, p.MessageRetentionPeriodUnit)
	}
	if p.VisibilityTimeout == nil || *p.VisibilityTimeout != 60 || p.VisibilityTimeoutUnit == nil || *p.VisibilityTimeoutUnit != "second" {
		t.Fatalf("VT = %v/%v", p.VisibilityTimeout, p.VisibilityTimeoutUnit)
	}
	// DLQ / allow policy unchanged → omitted (= keep), neither cleared nor re-validated.
	if p.ClearRedrivePolicy || p.RedrivePolicy != nil {
		t.Fatalf("redrive = %+v clear=%v, want omitted", p.RedrivePolicy, p.ClearRedrivePolicy)
	}
	if p.RedriveAllowPolicy != nil {
		t.Fatalf("allow = %+v, want omitted", p.RedriveAllowPolicy)
	}
}

// An unrelated config change must not resend an unchanged redrive_policy / redrive_allow_policy,
// because the backend re-validates the target's allow policy on every send (can 400). Omission = keep.
func TestBuildConfigParams_UnchangedRedriveOmitted(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.MessageRetentionPeriod = types.Int64Value(7)
	p := buildConfigParams(plan, state)
	if p.RedrivePolicy != nil || p.ClearRedrivePolicy {
		t.Fatalf("redrive = %+v clear=%v, want omitted", p.RedrivePolicy, p.ClearRedrivePolicy)
	}
	if p.RedriveAllowPolicy != nil {
		t.Fatalf("allow = %+v, want omitted", p.RedriveAllowPolicy)
	}
	if p.Encryption == nil || p.Encryption.Id != "kms-1" {
		t.Fatalf("encryption = %+v, want always resent (omitting it would disable KMS)", p.Encryption)
	}
}

func TestBuildConfigParams_ChangedRedriveSent(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.RedrivePolicy = redriveObj("srn:dlq", 5)
	plan.RedriveAllowPolicy = allowObj("denyAll", nil)
	p := buildConfigParams(plan, state)
	if p.RedrivePolicy == nil || p.RedrivePolicy.MaxReceiveCount == nil || *p.RedrivePolicy.MaxReceiveCount != 5 {
		t.Fatalf("redrive = %+v, want srn:dlq/5", p.RedrivePolicy)
	}
	if p.RedriveAllowPolicy == nil || p.RedriveAllowPolicy.RedrivePermission != "denyAll" {
		t.Fatalf("allow = %+v, want denyAll", p.RedriveAllowPolicy)
	}
}

// FIFO queues reject delivery_delay. With UseStateForUnknown the plan carries whatever the
// server last returned, so it must never be sent for a FIFO queue.
func TestBuildConfigParams_FifoOmitsDeliveryDelay(t *testing.T) {
	state := baseState()
	state.Name = types.StringValue("orders.fifo")
	state.Type = types.StringValue("FIFO")
	plan := state
	plan.VisibilityTimeout = types.Int64Value(60)
	p := buildConfigParams(plan, state)
	if p.DeliveryDelay != nil || p.DeliveryDelayUnit != nil {
		t.Fatalf("FIFO delivery_delay = %v/%v, want omitted (FIFO rejects delivery_delay)", p.DeliveryDelay, p.DeliveryDelayUnit)
	}
	if p.VisibilityTimeout == nil || *p.VisibilityTimeout != 60 {
		t.Fatalf("VT = %v, want 60", p.VisibilityTimeout)
	}
}

// Re-adding redrive_policy without max_receive_count after it was removed (prior nested value
// null) must plan max_receive_count as unknown, so the backend default 3 is consistent after
// apply. An existing non-null value is still kept (no diff on an unchanged block).
func TestMaxReceiveCountPlanModifier(t *testing.T) {
	s := resourceSchema(t)
	rp := s.Attributes["redrive_policy"].(rschema.SingleNestedAttribute)
	mrc := rp.Attributes["max_receive_count"].(rschema.Int64Attribute)
	st := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)}
	if diags := st.Set(context.Background(), baseState()); diags.HasError() {
		t.Fatalf("set: %v", diags)
	}
	run := func(stateVal types.Int64) types.Int64 {
		req := planmodifier.Int64Request{
			Path:        path.Root("redrive_policy").AtName("max_receive_count"),
			State:       st,
			StateValue:  stateVal,
			PlanValue:   types.Int64Unknown(),
			ConfigValue: types.Int64Null(),
		}
		resp := &planmodifier.Int64Response{PlanValue: req.PlanValue}
		for _, m := range mrc.PlanModifiers {
			m.PlanModifyInt64(context.Background(), req, resp)
		}
		return resp.PlanValue
	}
	if got := run(types.Int64Null()); !got.IsUnknown() {
		t.Fatalf("prior null: plan = %v, want unknown (backend fills 3)", got)
	}
	if got := run(types.Int64Value(5)); !got.Equal(types.Int64Value(5)) {
		t.Fatalf("prior 5: plan = %v, want 5 kept", got)
	}
}

func TestModifyPlan_MutableComputed(t *testing.T) {
	s := resourceSchema(t)
	prior := baseState()
	prior.State = types.StringValue("ACTIVE")
	prior.ModifiedAt = types.StringValue("2026-10-01T00:00:00Z")

	run := func(plan queueservice.QueueResource) queueservice.QueueResource {
		t.Helper()
		ctx := context.Background()
		raw := tftypes.NewValue(s.Type().TerraformType(ctx), nil)
		st := tfsdk.State{Schema: s, Raw: raw}
		pl := tfsdk.Plan{Schema: s, Raw: raw}
		if diags := st.Set(ctx, &prior); diags.HasError() {
			t.Fatalf("state set: %v", diags)
		}
		if diags := pl.Set(ctx, &plan); diags.HasError() {
			t.Fatalf("plan set: %v", diags)
		}
		resp := &resource.ModifyPlanResponse{Plan: pl}
		NewQueueserviceQueueResource().(resource.ResourceWithModifyPlan).ModifyPlan(ctx, resource.ModifyPlanRequest{Plan: pl, State: st}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("ModifyPlan: %v", resp.Diagnostics)
		}
		var got queueservice.QueueResource
		if diags := resp.Plan.Get(ctx, &got); diags.HasError() {
			t.Fatalf("plan get: %v", diags)
		}
		return got
	}
	// What the framework plans for computed attributes without a plan modifier on update.
	planned := func() queueservice.QueueResource {
		p := prior
		p.State = types.StringUnknown()
		p.ModifiedAt = types.StringUnknown()
		return p
	}

	if got := run(planned()); !got.State.Equal(prior.State) || !got.ModifiedAt.Equal(prior.ModifiedAt) {
		t.Fatalf("no input change: state=%v modified_at=%v, want prior kept", got.State, got.ModifiedAt)
	}

	changed := planned()
	changed.Description = types.StringValue("new")
	if got := run(changed); !got.State.Equal(prior.State) || !got.ModifiedAt.IsUnknown() {
		t.Fatalf("description change: state=%v modified_at=%v, want state kept and modified_at unknown", got.State, got.ModifiedAt)
	}

	unknownInput := planned()
	unknownInput.RedrivePolicy = types.ObjectUnknown(queueservice.QueueRedrivePolicy{}.AttributeTypes())
	if got := run(unknownInput); !got.ModifiedAt.IsUnknown() {
		t.Fatalf("unknown input: modified_at=%v, want unknown", got.ModifiedAt)
	}

	renamed := planned()
	renamed.Name = types.StringValue("orders-2")
	if got := run(renamed); !got.State.IsUnknown() || !got.ModifiedAt.IsUnknown() {
		t.Fatalf("name change: state=%v modified_at=%v, want both unknown", got.State, got.ModifiedAt)
	}
}

func TestBuildConfigParams_EncryptionRemovedIsOmitted(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.Encryption = nullEnc()
	plan.DataKeyReusePeriod = types.Int64Null()
	plan.DataKeyReusePeriodUnit = types.StringNull()
	p := buildConfigParams(plan, state)
	if p.Encryption != nil || p.DataKeyReusePeriod != nil || p.DataKeyReusePeriodUnit != nil {
		t.Fatalf("removed encryption must be omitted: %+v", p)
	}
}

func TestBuildConfigParams_UnknownComputedOmitted(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.MessageSize = types.Int64Value(1)
	plan.VisibilityTimeout = types.Int64Unknown()
	plan.VisibilityTimeoutUnit = types.StringUnknown()
	plan.DeliveryDelay = types.Int64Null()
	plan.DeliveryDelayUnit = types.StringNull()
	plan.ReceiveMessageWaitTimeSeconds = types.Int64Unknown()
	p := buildConfigParams(plan, state)
	if p.VisibilityTimeout != nil || p.VisibilityTimeoutUnit != nil || p.DeliveryDelay != nil || p.DeliveryDelayUnit != nil || p.ReceiveMessageWaitTimeSeconds != nil {
		t.Fatalf("unknown/null optional values must be omitted (keep): %+v", p)
	}
}

func TestBuildConfigParams_RemoveRedriveClears(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.RedrivePolicy = nullRedrive()
	p := buildConfigParams(plan, state)
	if !p.ClearRedrivePolicy || p.RedrivePolicy != nil {
		t.Fatalf("clear=%v redrive=%+v, want Clear=true and nil", p.ClearRedrivePolicy, p.RedrivePolicy)
	}
}

func TestBuildConfigParams_NoRedriveEitherSideOmitted(t *testing.T) {
	state := baseState()
	state.RedrivePolicy = nullRedrive()
	plan := state
	plan.MessageSize = types.Int64Value(10)
	p := buildConfigParams(plan, state)
	if p.ClearRedrivePolicy || p.RedrivePolicy != nil {
		t.Fatalf("clear=%v redrive=%+v, want omitted", p.ClearRedrivePolicy, p.RedrivePolicy)
	}
}

func TestBuildConfigParams_RedriveUnknownCountOmitted(t *testing.T) {
	state := baseState()
	state.RedrivePolicy = nullRedrive()
	plan := baseState()
	plan.RedrivePolicy = types.ObjectValueMust(queueservice.QueueRedrivePolicy{}.AttributeTypes(), map[string]attr.Value{
		"dead_letter_target_srn": types.StringValue("srn:new"),
		"max_receive_count":      types.Int64Unknown(),
	})
	p := buildConfigParams(plan, state)
	if p.RedrivePolicy == nil || p.RedrivePolicy.DeadLetterTargetSrn != "srn:new" || p.RedrivePolicy.MaxReceiveCount != nil {
		t.Fatalf("redrive = %+v, want srn:new with nil count", p.RedrivePolicy)
	}
}

func TestBuildConfigParams_RemoveAllowPolicySendsDenyAll(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.RedriveAllowPolicy = nullAllow()
	p := buildConfigParams(plan, state)
	if p.RedriveAllowPolicy == nil || p.RedriveAllowPolicy.RedrivePermission != "denyAll" || len(p.RedriveAllowPolicy.SourceQueueSrns) != 0 {
		t.Fatalf("allow = %+v, want {denyAll}", p.RedriveAllowPolicy)
	}
}

func TestBuildConfigParams_AllowPolicyByQueue(t *testing.T) {
	state := baseState()
	plan := baseState()
	plan.RedriveAllowPolicy = allowObj("byQueue", []string{"srn:b", "srn:a"})
	p := buildConfigParams(plan, state)
	if p.RedriveAllowPolicy == nil || p.RedriveAllowPolicy.RedrivePermission != "byQueue" ||
		!reflect.DeepEqual(p.RedriveAllowPolicy.SourceQueueSrns, []string{"srn:a", "srn:b"}) {
		t.Fatalf("allow = %+v", p.RedriveAllowPolicy)
	}
}

// ---------- buildCreateParams ----------

func TestBuildCreateParams(t *testing.T) {
	plan := baseState()
	plan.Id = types.StringUnknown()
	plan.Description = types.StringValue("")
	plan.ContentBasedDeduplication = types.BoolUnknown()
	plan.VisibilityTimeout = types.Int64Unknown()
	plan.VisibilityTimeoutUnit = types.StringUnknown()
	plan.Tags = types.MapValueMust(types.StringType, map[string]attr.Value{"env": types.StringValue("dev")})
	p := buildCreateParams(plan)
	if p.Name != "orders" || p.Description != nil {
		t.Fatalf("name/description = %s/%v (empty description must be omitted)", p.Name, p.Description)
	}
	if p.ContentBasedDeduplication != nil || p.VisibilityTimeout != nil || p.VisibilityTimeoutUnit != nil {
		t.Fatalf("unknown values must be omitted: %+v", p)
	}
	if p.Encryption == nil || p.Encryption.Id != "kms-1" || p.DataKeyReusePeriod == nil || *p.DataKeyReusePeriod != 5 {
		t.Fatalf("encryption = %+v", p)
	}
	if p.RedrivePolicy == nil || p.RedrivePolicy.DeadLetterTargetSrn != "srn:dlq" || p.RedriveAllowPolicy == nil {
		t.Fatalf("redrive = %+v / %+v", p.RedrivePolicy, p.RedriveAllowPolicy)
	}
	if !reflect.DeepEqual(p.Tags, map[string]string{"env": "dev"}) {
		t.Fatalf("tags = %v", p.Tags)
	}
	plan.Tags = types.MapNull(types.StringType)
	plan.RedrivePolicy = nullRedrive()
	plan.RedriveAllowPolicy = nullAllow()
	p = buildCreateParams(plan)
	if p.Tags != nil || p.RedrivePolicy != nil || p.RedriveAllowPolicy != nil {
		t.Fatalf("null blocks must be omitted on create: %+v", p)
	}
}

// ---------- diffIPs ----------

func TestDiffIPs(t *testing.T) {
	add, remove := diffIPs([]string{"b", "c"}, []string{"a", "b"})
	if !reflect.DeepEqual(add, []string{"c"}) || !reflect.DeepEqual(remove, []string{"a"}) {
		t.Fatalf("add=%v remove=%v, want [c] [a]", add, remove)
	}
}

func TestDiffIPs_Edges(t *testing.T) {
	add, remove := diffIPs(nil, nil)
	if len(add) != 0 || len(remove) != 0 {
		t.Fatalf("empty: add=%v remove=%v", add, remove)
	}
	add, remove = diffIPs([]string{"x", "y"}, []string{"y", "x"})
	if len(add) != 0 || len(remove) != 0 {
		t.Fatalf("same set: add=%v remove=%v (re-adding existing IP is 400)", add, remove)
	}
	add, remove = diffIPs([]string{"z", "a"}, nil)
	if !reflect.DeepEqual(add, []string{"a", "z"}) || len(remove) != 0 {
		t.Fatalf("all new: add=%v remove=%v", add, remove)
	}
	add, remove = diffIPs(nil, []string{"z", "a"})
	if len(add) != 0 || !reflect.DeepEqual(remove, []string{"a", "z"}) {
		t.Fatalf("all removed: add=%v remove=%v", add, remove)
	}
}

// ---------- flattenQueue ----------

func showFixture() *scpqueueservice.QueueShowResponseV13 {
	created := time.Date(2026, 10, 6, 1, 2, 3, 0, time.UTC)
	return &scpqueueservice.QueueShowResponseV13{
		AccountId:                     "acc",
		AllowIpAccess:                 []scpqueueservice.Acl{{IpAddress: "10.0.0.1/32"}},
		ContentBasedDeduplication:     false,
		CreatedAt:                     created,
		ModifiedAt:                    created.Add(time.Hour),
		DataKeyReusePeriod:            *scpqueueservice.NewNullableInt32(i32p(5)),
		DataKeyReusePeriodUnit:        *scpqueueservice.NewNullableDataKeyReusePeriodUnitEnum(dkUnit("minute")),
		DeduplicationScope:            *scpqueueservice.NewNullableDeduplicationScopeEnum(nil),
		DeliveryDelay:                 *scpqueueservice.NewNullableInt32(i32p(0)),
		DeliveryDelayUnit:             *scpqueueservice.NewNullableDeliveryDelayUnitEnum(ddUnit("second")),
		Description:                   *scpqueueservice.NewNullableString(nil),
		Encryption:                    *scpqueueservice.NewNullableEncryption(&scpqueueservice.Encryption{Id: *scpqueueservice.NewNullableString(strp("kms-1")), Name: *scpqueueservice.NewNullableString(strp("key-1"))}),
		Id:                            "0123456789abcdef0123456789abcdef",
		MessageRetentionPeriod:        4,
		MessageRetentionPeriodUnit:    scpqueueservice.MessageRetentionPeriodUnitEnum("day"),
		MessageSize:                   256,
		Name:                          "orders",
		NumberWaitMessages:            7,
		PrivatelinkServiceId:          "pl-1",
		ReceiveMessageWaitTimeSeconds: *scpqueueservice.NewNullableInt32(i32p(0)),
		RedriveAllowPolicy:            scpqueueservice.RedriveAllowPolicyResponse{RedrivePermission: "denyAll", SourceQueueSrns: []string{}},
		RedrivePolicy:                 scpqueueservice.RedrivePolicyResponse{DeadLetterTargetSrn: "", MaxReceiveCount: 0},
		State:                         "ACTIVE",
		Type:                          "Basic",
		VisibilityTimeout:             *scpqueueservice.NewNullableInt32(i32p(30)),
		VisibilityTimeoutUnit:         *scpqueueservice.NewNullableVisibilityTimeoutUnitEnum(vtUnit("second")),
	}
}

func attrsFixture() *scpqueueservice.GetAttributesResponseV13 {
	return &scpqueueservice.GetAttributesResponseV13{
		QueueUrl:   "https://q/acc/orders",
		Attributes: scpqueueservice.GetAttributeV13{QueueSrn: *scpqueueservice.NewNullableString(strp("srn:orders"))},
	}
}

func dkUnit(v string) *scpqueueservice.DataKeyReusePeriodUnitEnum {
	e := scpqueueservice.DataKeyReusePeriodUnitEnum(v)
	return &e
}
func ddUnit(v string) *scpqueueservice.DeliveryDelayUnitEnum {
	e := scpqueueservice.DeliveryDelayUnitEnum(v)
	return &e
}
func vtUnit(v string) *scpqueueservice.VisibilityTimeoutUnitEnum {
	e := scpqueueservice.VisibilityTimeoutUnitEnum(v)
	return &e
}

func TestFlattenQueue_EmptyRedriveIsNull(t *testing.T) {
	got := flattenQueue(showFixture(), attrsFixture())
	if !got.RedrivePolicy.IsNull() {
		t.Fatalf("redrive_policy = %v, want null for {\"\",0}", got.RedrivePolicy)
	}
	s := showFixture()
	s.RedrivePolicy = scpqueueservice.RedrivePolicyResponse{DeadLetterTargetSrn: "srn:dlq", MaxReceiveCount: 4}
	got = flattenQueue(s, attrsFixture())
	if !got.RedrivePolicy.Equal(redriveObj("srn:dlq", 4)) {
		t.Fatalf("redrive_policy = %v, want srn:dlq/4", got.RedrivePolicy)
	}
}

func TestFlattenQueue_DefaultAllowPolicyIsNull(t *testing.T) {
	got := flattenQueue(showFixture(), attrsFixture())
	if !got.RedriveAllowPolicy.IsNull() {
		t.Fatalf("redrive_allow_policy = %v, want null for {denyAll,[]}", got.RedriveAllowPolicy)
	}
	s := showFixture()
	s.RedriveAllowPolicy = scpqueueservice.RedriveAllowPolicyResponse{RedrivePermission: "denyAll"} // nil slice
	if got := flattenQueue(s, attrsFixture()); !got.RedriveAllowPolicy.IsNull() {
		t.Fatalf("nil srns: %v, want null", got.RedriveAllowPolicy)
	}
	s.RedriveAllowPolicy = scpqueueservice.RedriveAllowPolicyResponse{RedrivePermission: "byQueue", SourceQueueSrns: []string{"srn:a"}}
	if got := flattenQueue(s, attrsFixture()); !got.RedriveAllowPolicy.Equal(allowObj("byQueue", []string{"srn:a"})) {
		t.Fatalf("byQueue: %v", got.RedriveAllowPolicy)
	}
	s.RedriveAllowPolicy = scpqueueservice.RedriveAllowPolicyResponse{RedrivePermission: "allowAll", SourceQueueSrns: []string{}}
	if got := flattenQueue(s, attrsFixture()); !got.RedriveAllowPolicy.Equal(allowObj("allowAll", nil)) {
		t.Fatalf("allowAll with empty srns must flatten srns to null: %v", got.RedriveAllowPolicy)
	}
}

func TestFlattenQueue_NilDescriptionIsEmpty(t *testing.T) {
	got := flattenQueue(showFixture(), attrsFixture())
	if got.Description.IsNull() || got.Description.ValueString() != "" {
		t.Fatalf("description = %v, want \"\"", got.Description)
	}
	s := showFixture()
	s.Description = *scpqueueservice.NewNullableString(strp("hello"))
	if got := flattenQueue(s, attrsFixture()); got.Description.ValueString() != "hello" {
		t.Fatalf("description = %v", got.Description)
	}
}

func TestFlattenQueue_Fields(t *testing.T) {
	got := flattenQueue(showFixture(), attrsFixture())
	checks := []struct {
		name string
		got  attr.Value
		want attr.Value
	}{
		{"id", got.Id, types.StringValue("0123456789abcdef0123456789abcdef")},
		{"name", got.Name, types.StringValue("orders")},
		{"message_size", got.MessageSize, types.Int64Value(256)},
		{"retention", got.MessageRetentionPeriod, types.Int64Value(4)},
		{"retention_unit", got.MessageRetentionPeriodUnit, types.StringValue("day")},
		{"encryption", got.Encryption, encObj("kms-1", "key-1")},
		{"data_key", got.DataKeyReusePeriod, types.Int64Value(5)},
		{"data_key_unit", got.DataKeyReusePeriodUnit, types.StringValue("minute")},
		{"type", got.Type, types.StringValue("Basic")},
		{"cbd", got.ContentBasedDeduplication, types.BoolValue(false)},
		{"scope", got.DeduplicationScope, types.StringNull()},
		{"vt", got.VisibilityTimeout, types.Int64Value(30)},
		{"vt_unit", got.VisibilityTimeoutUnit, types.StringValue("second")},
		{"delay", got.DeliveryDelay, types.Int64Value(0)},
		{"delay_unit", got.DeliveryDelayUnit, types.StringValue("second")},
		{"wait", got.ReceiveMessageWaitTimeSeconds, types.Int64Value(0)},
		{"acl", got.AllowIpAccess, types.SetValueMust(types.StringType, []attr.Value{types.StringValue("10.0.0.1/32")})},
		{"state", got.State, types.StringValue("ACTIVE")},
		{"account", got.AccountId, types.StringValue("acc")},
		{"srn", got.QueueSrn, types.StringValue("srn:orders")},
		{"url", got.QueueUrl, types.StringValue("https://q/acc/orders")},
		{"pl", got.PrivatelinkServiceId, types.StringValue("pl-1")},
		{"created", got.CreatedAt, types.StringValue("2026-10-06T01:02:03Z")},
		{"modified", got.ModifiedAt, types.StringValue("2026-10-06T02:02:03Z")},
	}
	for _, c := range checks {
		if !c.got.Equal(c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestFlattenQueue_NoEncryptionNullsDataKey(t *testing.T) {
	s := showFixture()
	s.Encryption = *scpqueueservice.NewNullableEncryption(nil)
	s.DataKeyReusePeriod = *scpqueueservice.NewNullableInt32(i32p(0))
	s.DataKeyReusePeriodUnit = *scpqueueservice.NewNullableDataKeyReusePeriodUnitEnum(nil)
	got := flattenQueue(s, attrsFixture())
	if !got.Encryption.IsNull() || !got.DataKeyReusePeriod.IsNull() || !got.DataKeyReusePeriodUnit.IsNull() {
		t.Fatalf("no encryption: enc=%v dk=%v unit=%v, want all null", got.Encryption, got.DataKeyReusePeriod, got.DataKeyReusePeriodUnit)
	}
}

func TestFlattenQueue_EmptyAclAndNilAttrs(t *testing.T) {
	s := showFixture()
	s.AllowIpAccess = nil
	got := flattenQueue(s, nil)
	if !got.AllowIpAccess.IsNull() {
		t.Fatalf("acl = %v, want null", got.AllowIpAccess)
	}
	if !got.QueueSrn.IsNull() || !got.QueueUrl.IsNull() {
		t.Fatalf("nil attrs: srn=%v url=%v", got.QueueSrn, got.QueueUrl)
	}
}

// ---------- alignWithPrior ----------

func TestAlignWithPrior_EmptyCollectionsKeepPriorShape(t *testing.T) {
	read := flattenQueue(showFixture(), attrsFixture())
	read.AllowIpAccess = types.SetNull(types.StringType)
	prior := baseState()
	prior.AllowIpAccess = types.SetValueMust(types.StringType, []attr.Value{})
	prior.RedriveAllowPolicy = allowObj("denyAll", []string{})
	got := alignWithPrior(read, prior)
	if !got.AllowIpAccess.Equal(prior.AllowIpAccess) {
		t.Fatalf("acl = %v, want empty set kept", got.AllowIpAccess)
	}
	if !got.RedriveAllowPolicy.Equal(prior.RedriveAllowPolicy) {
		t.Fatalf("allow = %v, want explicit denyAll kept", got.RedriveAllowPolicy)
	}
}

func TestAlignWithPrior_RealChangesWin(t *testing.T) {
	read := flattenQueue(showFixture(), attrsFixture()) // allow policy null, acl [10.0.0.1/32]
	prior := baseState()                                // allow policy allowAll
	got := alignWithPrior(read, prior)
	if !got.RedriveAllowPolicy.IsNull() {
		t.Fatalf("allow = %v, drift from allowAll must be reported as null", got.RedriveAllowPolicy)
	}
	if got.AllowIpAccess.IsNull() {
		t.Fatal("acl from server must win")
	}
	s := showFixture()
	s.RedriveAllowPolicy = scpqueueservice.RedriveAllowPolicyResponse{RedrivePermission: "allowAll", SourceQueueSrns: []string{}}
	read = flattenQueue(s, attrsFixture())
	prior.RedriveAllowPolicy = allowObj("allowAll", []string{})
	got = alignWithPrior(read, prior)
	if !got.RedriveAllowPolicy.Equal(allowObj("allowAll", []string{})) {
		t.Fatalf("allow srns: %v, want empty set kept", got.RedriveAllowPolicy)
	}
}

// ---------- data source ----------

func TestFlattenQueueDataSource_NumberWaitMessages(t *testing.T) {
	got := flattenQueueDataSource(showFixture(), attrsFixture())
	if !got.NumberWaitMessages.Equal(types.Int64Value(7)) {
		t.Fatalf("number_wait_messages = %v, want 7", got.NumberWaitMessages)
	}
	if got.Name.ValueString() != "orders" || got.QueueSrn.ValueString() != "srn:orders" || got.Description.ValueString() != "" || !got.RedrivePolicy.IsNull() {
		t.Fatalf("shared fields not reused from flattenQueue: %+v", got)
	}
}

// ---------- schema <-> model consistency, ValidateConfig ----------

func resourceSchema(t *testing.T) rschema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	NewQueueserviceQueueResource().Schema(context.Background(), resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diags: %v", resp.Diagnostics)
	}
	if diags := resp.Schema.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("schema invalid: %v", diags)
	}
	return resp.Schema
}

func validate(t *testing.T, cfg queueservice.QueueResource) []string {
	t.Helper()
	s := resourceSchema(t)
	st := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)}
	if diags := st.Set(context.Background(), &cfg); diags.HasError() {
		t.Fatalf("set: %v", diags)
	}
	r := NewQueueserviceQueueResource().(resource.ResourceWithValidateConfig)
	var resp resource.ValidateConfigResponse
	r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: s, Raw: st.Raw}}, &resp)
	var out []string
	for _, d := range resp.Diagnostics.Errors() {
		out = append(out, d.Summary())
	}
	return out
}

// minimalConfig is a valid Standard queue config (computed-only attributes null).
func minimalConfig() queueservice.QueueResource {
	c := baseState()
	c.Id = types.StringNull()
	c.Type = types.StringNull()
	c.ContentBasedDeduplication = types.BoolNull()
	c.RedrivePolicy = nullRedrive()
	c.RedriveAllowPolicy = nullAllow()
	c.State, c.AccountId, c.QueueSrn, c.QueueUrl = types.StringNull(), types.StringNull(), types.StringNull(), types.StringNull()
	c.PrivatelinkServiceId, c.CreatedAt, c.ModifiedAt = types.StringNull(), types.StringNull(), types.StringNull()
	return c
}

func TestValidateConfig(t *testing.T) {
	cases := map[string]struct {
		mutate  func(c *queueservice.QueueResource)
		wantErr bool
	}{
		"valid standard":      {func(c *queueservice.QueueResource) { /* the base config as is */ }, false},
		"standard with dedup": {func(c *queueservice.QueueResource) { c.ContentBasedDeduplication = types.BoolValue(false) }, true},
		"standard with scope": {func(c *queueservice.QueueResource) { c.DeduplicationScope = types.StringValue("Queue") }, true},
		"fifo without scope": {func(c *queueservice.QueueResource) {
			c.Name = types.StringValue("q.fifo")
			c.DeliveryDelay, c.DeliveryDelayUnit = types.Int64Null(), types.StringNull()
		}, true},
		"fifo with delay": {func(c *queueservice.QueueResource) {
			c.Name = types.StringValue("q.fifo")
			c.DeduplicationScope = types.StringValue("Queue")
		}, true},
		"valid fifo": {func(c *queueservice.QueueResource) {
			c.Name = types.StringValue("q.fifo")
			c.DeduplicationScope = types.StringValue("Queue")
			c.DeliveryDelay, c.DeliveryDelayUnit = types.Int64Null(), types.StringNull()
		}, false},
		"vt without unit":       {func(c *queueservice.QueueResource) { c.VisibilityTimeoutUnit = types.StringNull() }, true},
		"delay unit only":       {func(c *queueservice.QueueResource) { c.DeliveryDelay = types.Int64Null() }, true},
		"data key without unit": {func(c *queueservice.QueueResource) { c.DataKeyReusePeriodUnit = types.StringNull() }, true},
		"encryption no data key": {func(c *queueservice.QueueResource) {
			c.DataKeyReusePeriod, c.DataKeyReusePeriodUnit = types.Int64Null(), types.StringNull()
		}, true},
		"data key without enc": {func(c *queueservice.QueueResource) { c.Encryption = nullEnc() }, true},
		"no enc no data key": {func(c *queueservice.QueueResource) {
			c.Encryption = nullEnc()
			c.DataKeyReusePeriod, c.DataKeyReusePeriodUnit = types.Int64Null(), types.StringNull()
		}, false},
		"unknown name skipped": {func(c *queueservice.QueueResource) {
			c.Name = types.StringUnknown()
			c.DeduplicationScope = types.StringValue("Queue")
		}, false},
		"unknown unit skipped": {func(c *queueservice.QueueResource) {
			c.VisibilityTimeoutUnit = types.StringUnknown()
			c.VisibilityTimeout = types.Int64Null()
		}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := minimalConfig()
			tc.mutate(&c)
			errs := validate(t, c)
			if (len(errs) > 0) != tc.wantErr {
				t.Fatalf("errors = %v, wantErr %v", errs, tc.wantErr)
			}
		})
	}
}

// Development guide: the tags inside the response object are the queue's actual tags, so they are a
// Computed-only string map. Only the top-level tags (the lookup filter) use tag.DataSourceSchema().
func TestDataSourceQueueTagsIsComputedMap(t *testing.T) {
	var resp datasource.SchemaResponse
	NewQueueserviceQueueDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	queue, ok := resp.Schema.Attributes["queue"].(dsschema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("queue is %T, want SingleNestedAttribute", resp.Schema.Attributes["queue"])
	}
	tags, ok := queue.Attributes["tags"].(dsschema.MapAttribute)
	if !ok {
		t.Fatalf("queue.tags is %T, want MapAttribute", queue.Attributes["tags"])
	}
	if !tags.Computed || tags.Optional || tags.Required {
		t.Errorf("queue.tags: Computed=%v Optional=%v Required=%v, want Computed only", tags.Computed, tags.Optional, tags.Required)
	}
}

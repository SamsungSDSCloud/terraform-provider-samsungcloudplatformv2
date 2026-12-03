package queueservice

// Model <-> Schema checks run before any apply: if a tfsdk tag of the model and an attribute name of
// the schema differ, State.Set fails at runtime after the queue has been created. They call neither
// the provider nor the API. Run them with: go test ./samsungcloudplatform/service/queueservice/ -run ModelMatchesSchema

import (
	"context"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/queueservice"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestQueueModelMatchesSchema(t *testing.T) {
	s := resourceSchema(t)
	st := tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)}
	if diags := st.Set(context.Background(), baseState()); diags.HasError() {
		t.Fatalf("state.Set(QueueResource) failed (tfsdk/AttributeTypes mismatch): %v", diags)
	}
	q := flattenQueue(showFixture(), attrsFixture())
	if diags := st.Set(context.Background(), &q); diags.HasError() {
		t.Fatalf("state.Set(flattenQueue) failed: %v", diags)
	}
}

func TestQueueDataSourceModelMatchesSchema(t *testing.T) {
	var resp datasource.SchemaResponse
	NewQueueserviceQueueDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if diags := resp.Schema.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("schema invalid: %v", diags)
	}
	st := tfsdk.State{Schema: resp.Schema, Raw: tftypes.NewValue(resp.Schema.Type().TerraformType(context.Background()), nil)}
	q := flattenQueueDataSource(showFixture(), attrsFixture())
	q.Tags = types.MapValueMust(types.StringType, map[string]attr.Value{})
	obj, diags := types.ObjectValueFrom(context.Background(), queueservice.QueueDataSourceQueue{}.AttributeTypes(), q)
	if diags.HasError() {
		t.Fatalf("ObjectValueFrom(QueueDataSourceQueue) failed (tfsdk/AttributeTypes mismatch): %v", diags)
	}
	m := queueservice.QueueDataSource{Id: types.StringValue("q1"), Tags: types.MapNull(types.StringType), Queue: obj}
	if diags := st.Set(context.Background(), &m); diags.HasError() {
		t.Fatalf("state.Set(QueueDataSource) failed: %v", diags)
	}
}

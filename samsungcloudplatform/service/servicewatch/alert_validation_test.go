package servicewatch

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestAlertCountValidation(t *testing.T) {
	ctx := context.Background()
	alert := &serviceWatchAlertResource{}
	var schemaResponse resource.SchemaResponse
	alert.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
	objectType := schemaResponse.Schema.Type().TerraformType(ctx).(tftypes.Object)

	for _, tc := range []struct {
		name       string
		evaluation interface{}
		violation  interface{}
		wantError  bool
	}{
		{name: "omitted"},
		{name: "valid counts", evaluation: int64(3), violation: int64(2)},
		{name: "minimum counts", evaluation: int64(1), violation: int64(1)},
		{name: "zero evaluation", evaluation: int64(0), violation: int64(1), wantError: true},
		{name: "negative violation", evaluation: int64(3), violation: int64(-1), wantError: true},
		{name: "violation exceeds evaluation", evaluation: int64(2), violation: int64(3), wantError: true},
		{name: "unknown evaluation", evaluation: tftypes.UnknownValue, violation: int64(3)},
		{name: "omitted evaluation", violation: int64(2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attributes := make(map[string]tftypes.Value, len(objectType.AttributeTypes))
			for name, typ := range objectType.AttributeTypes {
				attributes[name] = tftypes.NewValue(typ, nil)
			}
			attributes["evaluation_count"] = tftypes.NewValue(tftypes.Number, tc.evaluation)
			attributes["violation_count"] = tftypes.NewValue(tftypes.Number, tc.violation)
			request := resource.ValidateConfigRequest{Config: tfsdk.Config{
				Schema: schemaResponse.Schema, Raw: tftypes.NewValue(objectType, attributes),
			}}
			var response resource.ValidateConfigResponse
			alert.ValidateConfig(ctx, request, &response)
			if response.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("diagnostics = %v, want error %v", response.Diagnostics, tc.wantError)
			}
		})
	}
}

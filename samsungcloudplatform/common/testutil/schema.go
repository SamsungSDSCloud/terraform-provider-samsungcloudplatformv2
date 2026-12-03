// Package testutil has helpers for the unit tests of resources and data sources.
// It is only meant to be imported from _test.go files.
package testutil

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// CheckResourceSchema checks the schema of a resource and its model without calling any API.
//
//   - The schema is valid (Schema.ValidateImplementation).
//   - The model struct matches the schema. Every attribute and block of the schema has a field
//     with the same tfsdk tag and a compatible type, and the struct has no other field.
//     If they differ, State.Set / State.Get fails at apply time, after the resource is created.
//
// model is a pointer to the zero value of the model struct that Create / Read / Update use.
func CheckResourceSchema(t testing.TB, r resource.Resource, model any) {
	t.Helper()

	ctx := context.Background()
	var resp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &resp)

	report(t, "invalid schema", resp.Schema.ValidateImplementation(ctx))
	report(t, "model does not match the schema",
		checkModel(ctx, tfsdk.State{Schema: resp.Schema}, model))
}

// CheckDataSourceSchema is CheckResourceSchema for a data source.
func CheckDataSourceSchema(t testing.TB, d datasource.DataSource, model any) {
	t.Helper()

	ctx := context.Background()
	var resp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &resp)

	report(t, "invalid schema", resp.Schema.ValidateImplementation(ctx))
	report(t, "model does not match the schema",
		checkModel(ctx, tfsdk.State{Schema: resp.Schema}, model))
}

// checkModel reads an object whose attributes are all null into model, then writes model back.
// The framework itself compares the tfsdk tags and the types, and reports every difference.
// It does not look inside the attributes of nested objects, because their types are decided
// by the model, not by the framework.
func checkModel(ctx context.Context, state tfsdk.State, model any) diag.Diagnostics {
	objType, ok := state.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		var diags diag.Diagnostics
		diags.AddError("The schema is not an object", "The schema type is not a tftypes.Object.")
		return diags
	}

	attributes := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		attributes[name] = tftypes.NewValue(attrType, nil)
	}
	state.Raw = tftypes.NewValue(objType, attributes)

	diags := state.Get(ctx, model)
	if diags.HasError() {
		return diags
	}

	// A fresh state, so that the value is written by the model and not copied from the raw value.
	written := tfsdk.State{Schema: state.Schema, Raw: tftypes.NewValue(objType, nil)}
	diags.Append(written.Set(ctx, model)...)
	return diags
}

func report(t testing.TB, title string, diags diag.Diagnostics) {
	t.Helper()

	if !diags.HasError() {
		return
	}

	var details []string
	for _, d := range diags.Errors() {
		detail := d.Summary() + ": " + d.Detail()
		if withPath, ok := d.(diag.DiagnosticWithPath); ok {
			detail = "attribute " + withPath.Path().String() + ": " + detail
		}
		details = append(details, detail)
	}
	t.Errorf("%s:\n%s", title, strings.Join(details, "\n"))
}

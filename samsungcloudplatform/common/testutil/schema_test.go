package testutil

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// fakeResource only has a schema. The helpers do not call anything else.
type fakeResource struct {
	resource.Resource
	schema schema.Schema
}

func (f fakeResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = f.schema
}

// recorder collects the errors that a helper reports instead of failing the real test.
type recorder struct {
	testing.TB
	errors []string
}

func (r *recorder) Helper() {
	// Nothing to do: the recorder does not report file and line numbers, so there is no frame to mark.
}

func (r *recorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, strings.TrimSpace(fmt.Sprintf(format, args...)))
}

var testSchema = schema.Schema{
	Attributes: map[string]schema.Attribute{
		"id":   schema.StringAttribute{Computed: true},
		"name": schema.StringAttribute{Required: true},
		"tags": schema.MapAttribute{Optional: true, ElementType: types.StringType},
	},
}

type matchingModel struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	Tags types.Map    `tfsdk:"tags"`
}

type missingFieldModel struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

type extraFieldModel struct {
	Id          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Tags        types.Map    `tfsdk:"tags"`
	Description types.String `tfsdk:"description"`
}

type wrongTypeModel struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	Tags types.List   `tfsdk:"tags"`
}

type wrongTagModel struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	Tags types.Map    `tfsdk:"tag"`
}

func TestCheckResourceSchema_MatchingModelPasses(t *testing.T) {
	rec := &recorder{}
	CheckResourceSchema(rec, fakeResource{schema: testSchema}, &matchingModel{})

	if len(rec.errors) != 0 {
		t.Fatalf("a matching model was reported: %v", rec.errors)
	}
}

func TestCheckResourceSchema_ReportsMismatch(t *testing.T) {
	cases := []struct {
		name  string
		model any
		want  string // a part of the error that tells what is wrong
	}{
		{"schema attribute without a field", &missingFieldModel{}, "tags"},
		{"field without a schema attribute", &extraFieldModel{}, "description"},
		{"field with another type", &wrongTypeModel{}, "tags"},
		{"field with another tag", &wrongTagModel{}, "tag"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &recorder{}
			CheckResourceSchema(rec, fakeResource{schema: testSchema}, c.model)

			if len(rec.errors) == 0 {
				t.Fatalf("a mismatch was not reported")
			}
			if !strings.Contains(strings.Join(rec.errors, "\n"), c.want) {
				t.Errorf("the error does not tell about %q: %v", c.want, rec.errors)
			}
		})
	}
}

func TestCheckResourceSchema_ReportsInvalidSchema(t *testing.T) {
	invalid := schema.Schema{
		Attributes: map[string]schema.Attribute{
			// Attribute names must be lowercase letters, digits and underscores.
			"Bad-Name": schema.StringAttribute{Required: true},
		},
	}

	rec := &recorder{}
	CheckResourceSchema(rec, fakeResource{schema: invalid}, &struct{}{})

	if len(rec.errors) == 0 {
		t.Fatalf("an invalid schema was not reported")
	}
	if !strings.Contains(rec.errors[0], "invalid schema") {
		t.Errorf("the first error is not about the schema: %v", rec.errors)
	}
}

package tag

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/filter"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// item stands for one element of the list a data source gets from its list API (for example a resource
// group or a SKE cluster). GetTagIndices looks at the field that holds the resource ID, here "id".
// The json tags matter: the elements are converted to maps through JSON, like the SDK structs, which
// have lower-case json names.
type item struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

var items = []item{
	{Id: "r0", Name: "zero"},
	{Id: "r1", Name: "one"},
	{Id: "r2", Name: "two"},
	{Id: "r3", Name: "three"},
}

// indicesOf applies the filters the same way GetTagIndices does, without calling any API.
func indicesOf(t *testing.T, filters []filter.Filter) []int {
	t.Helper()

	indices, err := filter.GetFilterIndices(items, filters)
	if err != nil {
		t.Fatalf("GetFilterIndices: %v", err)
	}
	return indices
}

func idFilter(ids ...string) filter.Filter {
	values := make([]types.String, 0, len(ids))
	for _, id := range ids {
		values = append(values, types.StringValue(id))
	}
	return filter.Filter{Name: types.StringValue("id"), Values: values}
}

// TestApplyFilterAndsFiltersButOrsValues pins the behaviour of filter.ApplyFilter that GetTagIndices
// depends on. It is also the reproduction of the bug the old GetTagIndices had.
//
// The old code added one filter per matching resource: {id = r1}, {id = r2}. Filters are applied one
// after another (AND), so no element can satisfy both and the result was empty, although two resources
// have the tag. The values inside one filter are OR-ed, so one filter {id = r1 or r2} returns both.
func TestApplyFilterAndsFiltersButOrsValues(t *testing.T) {
	oldShape := []filter.Filter{idFilter("r1"), idFilter("r2")}
	if got := indicesOf(t, oldShape); len(got) != 0 {
		t.Errorf("two filters on the same field are ANDed and must match nothing, got %v", got)
	}

	newShape := []filter.Filter{idFilter("r1", "r2")}
	if got, want := indicesOf(t, newShape), []int{1, 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("one filter with two values is ORed, got %v, want %v", got, want)
	}
}

func TestBuildTagFilters(t *testing.T) {
	cases := []struct {
		name      string
		idsPerTag [][]string
		wantOK    bool
		want      []int // indices of items that must be selected
	}{
		{
			name:      "one tag on one resource gives the same result as before the fix",
			idsPerTag: [][]string{{"r1"}},
			wantOK:    true,
			want:      []int{1},
		},
		{
			name:      "one tag on several resources keeps all of them (was empty before the fix)",
			idsPerTag: [][]string{{"r1", "r2", "r3"}},
			wantOK:    true,
			want:      []int{1, 2, 3},
		},
		{
			name:      "several tags select the resources that have all of them",
			idsPerTag: [][]string{{"r1", "r2"}, {"r2", "r3"}},
			wantOK:    true,
			want:      []int{2},
		},
		{
			name:      "tags without a common resource select nothing",
			idsPerTag: [][]string{{"r0"}, {"r3"}},
			wantOK:    true,
			want:      nil,
		},
		{
			name:      "ids that are not in the list are ignored",
			idsPerTag: [][]string{{"r2", "other-service-resource"}},
			wantOK:    true,
			want:      []int{2},
		},
		{
			name:      "a tag that no resource has selects nothing (it used to be ignored)",
			idsPerTag: [][]string{{"r1", "r2"}, {}},
			wantOK:    false,
		},
		{
			name:      "no tag at all selects nothing",
			idsPerTag: nil,
			wantOK:    false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			filters, ok := buildTagFilters("id", c.idsPerTag)
			if ok != c.wantOK {
				t.Fatalf("ok = %v, want %v", ok, c.wantOK)
			}
			if !ok {
				return
			}

			if got := indicesOf(t, filters); !reflect.DeepEqual(got, c.want) {
				t.Errorf("indices = %v, want %v", got, c.want)
			}
		})
	}
}

// StrictResourceSchema refuses at plan time what Resource Manager refuses, and counts characters
// like it (scp-resourcemanager tag_model.py, tags_service.py).
func TestResourceSchemaMatchesResourceManager(t *testing.T) {
	many := map[string]attr.Value{}
	for i := 0; i < 51; i++ {
		many["k"+strings.Repeat("x", i)] = types.StringValue("v")
	}
	cases := []struct {
		name  string
		tags  map[string]attr.Value
		valid bool
	}{
		{"plain", map[string]attr.Value{"team": types.StringValue("kms-1 a/b:c@d.e_f+g=h")}, true},
		{"korean 256 characters", map[string]attr.Value{"팀": types.StringValue(strings.Repeat("키", 256))}, true},
		{"korean 128-character key", map[string]attr.Value{strings.Repeat("키", 128): types.StringValue("v")}, true},
		{"value of 257 characters", map[string]attr.Value{"k": types.StringValue(strings.Repeat("a", 257))}, false},
		{"hash in value", map[string]attr.Value{"k": types.StringValue("bad#value")}, false},
		{"comma in key", map[string]attr.Value{"a,b": types.StringValue("v")}, false},
		{"empty key", map[string]attr.Value{"": types.StringValue("v")}, false},
		{"key of only spaces", map[string]attr.Value{"  ": types.StringValue("v")}, false},
		{"value of only spaces", map[string]attr.Value{"k": types.StringValue("  ")}, true},
		{"empty value", map[string]attr.Value{"k": types.StringValue("")}, true},
		{"null value", map[string]attr.Value{"k": types.StringNull()}, false},
		{"51 tags", many, false},
	}
	for _, c := range cases {
		value := types.MapValueMust(types.StringType, c.tags)
		resp := &validator.MapResponse{}
		for _, v := range StrictResourceSchema().Validators {
			v.ValidateMap(context.Background(), validator.MapRequest{Path: path.Root("tags"), ConfigValue: value}, resp)
		}
		if resp.Diagnostics.HasError() == c.valid {
			t.Errorf("%s: errors %v, want valid %v", c.name, resp.Diagnostics.Errors(), c.valid)
		}
	}
}

// ResourceSchema, shared by every resource, only counts characters; it keeps accepting what it
// accepted before (a stricter check would fail configurations of resources that ignore tag errors).
func TestResourceSchemaStaysLenient(t *testing.T) {
	cases := []struct {
		name  string
		tags  map[string]attr.Value
		valid bool
	}{
		{"comma in value", map[string]attr.Value{"note": types.StringValue("a,b")}, true},
		{"korean 128-character key", map[string]attr.Value{strings.Repeat("키", 128): types.StringValue("v")}, true},
		{"key of 129 characters", map[string]attr.Value{strings.Repeat("a", 129): types.StringValue("v")}, false},
	}
	for _, c := range cases {
		resp := &validator.MapResponse{}
		for _, v := range ResourceSchema().Validators {
			v.ValidateMap(context.Background(), validator.MapRequest{Path: path.Root("tags"), ConfigValue: types.MapValueMust(types.StringType, c.tags)}, resp)
		}
		if resp.Diagnostics.HasError() == c.valid {
			t.Errorf("%s: errors %v, want valid %v", c.name, resp.Diagnostics.Errors(), c.valid)
		}
	}
}

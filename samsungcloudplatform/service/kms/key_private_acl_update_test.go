package kms

import (
	"context"
	"reflect"
	"testing"

	kms1d5 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/kms/1.5"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// The server drops servers that no longer exist from the private ACL and answers 200 with what it
// saved. Update reports the planned IDs the response lacks.
func TestRemovedPrivateAclResourceIds(t *testing.T) {
	planned := func(ids ...string) types.Set {
		values := []attr.Value{}
		for _, id := range ids {
			values = append(values, types.StringValue(id))
		}
		return types.SetValueMust(types.StringType, values)
	}
	response := func(ids ...string) *kms1d5.KeyShowResponseV1Dot4 {
		resources := []kms1d5.PrivateAclResource{}
		for _, id := range ids {
			resources = append(resources, kms1d5.PrivateAclResource{ResourceId: &id})
		}
		return &kms1d5.KeyShowResponseV1Dot4{Key: kms1d5.KeyV1Dot4{
			PrivateAclResources: &kms1d5.PrivateAclResources1{ArrayOfPrivateAclResource: &resources},
		}}
	}
	cases := []struct {
		name     string
		planned  types.Set
		response *kms1d5.KeyShowResponseV1Dot4
		want     []string
	}{
		{name: "server removed deleted servers", planned: planned("vs-c", "vs-live", "vs-a"), response: response("vs-live"), want: []string{"vs-a", "vs-c"}},
		{name: "server kept everything", planned: planned("vs-live"), response: response("vs-live"), want: nil},
		{name: "private acl disabled", planned: planned(), response: response(), want: nil},
		{name: "no response body", planned: planned("vs-live"), response: nil, want: nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var diagnostics diag.Diagnostics
			got := removedPrivateAclResourceIds(context.Background(), testCase.planned, testCase.response, &diagnostics)
			if diagnostics.HasError() || !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %v diagnostics=%v; want %v", got, diagnostics, testCase.want)
			}
		})
	}
}

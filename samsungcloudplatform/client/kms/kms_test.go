package kms

import (
	"context"
	"testing"

	kms1d5 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/kms/1.5"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestExpandPrivateAclResourceIds(t *testing.T) {
	set := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("vs-1")})

	got := ExpandPrivateAclResourceIds(set)
	if got.ArrayOfPrivateAclResourceId == nil || len(*got.ArrayOfPrivateAclResourceId) != 1 ||
		*(*got.ArrayOfPrivateAclResourceId)[0].ResourceId != "vs-1" {
		t.Fatalf("unexpected private ACL resources: %#v", got)
	}

	empty := ExpandPrivateAclResourceIds(types.SetValueMust(types.StringType, nil))
	if empty.ArrayOfPrivateAclResourceId == nil || len(*empty.ArrayOfPrivateAclResourceId) != 0 {
		t.Fatalf("an empty set must still send an empty list: %#v", empty)
	}
}

func TestFlattenPrivateAclResourceIds(t *testing.T) {
	first, second := "vs-1", "vs-2"
	resources := []kms1d5.PrivateAclResource{{ResourceId: &first}, {ResourceId: &second}, {}}

	var diagnostics diag.Diagnostics
	got := FlattenPrivateAclResourceIds(context.Background(), &kms1d5.PrivateAclResources1{ArrayOfPrivateAclResource: &resources}, &diagnostics)
	if diagnostics.HasError() || len(got.Elements()) != 2 {
		t.Fatalf("unexpected resource IDs: %s %#v", got, diagnostics)
	}

	none := FlattenPrivateAclResourceIds(context.Background(), nil, &diagnostics)
	if none.IsNull() || len(none.Elements()) != 0 {
		t.Fatalf("a missing list must flatten to an empty set: %s", none)
	}
}

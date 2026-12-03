package resourcemanager

import (
	"context"
	"testing"
	"time"

	resourcemanager "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/resourcemanagerv1d1"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/testutil"
	scpresourcemanager "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/resourcemanager/1.1"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func resourceGroupSchema(t *testing.T) resource.SchemaResponse {
	t.Helper()
	var resp resource.SchemaResponse
	(&resourceManagerResourceGroupResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)
	return resp
}

func apiResourceGroup(name, description string, resourceTypes []string, tags map[string]string) scpresourcemanager.CreateResourceGroup {
	rg := scpresourcemanager.CreateResourceGroup{
		CreatedAt:     time.Now(),
		CreatedBy:     "user",
		Id:            "rg-1",
		ModifiedAt:    time.Now(),
		ModifiedBy:    "user",
		Srn:           "srn:rg-1",
		ResourceTypes: resourceTypes,
	}
	rg.Name = *scpresourcemanager.NewNullableString(&name)
	if description != "" {
		rg.Description = *scpresourcemanager.NewNullableString(&description)
	}
	for k, v := range tags {
		v := v
		rg.Tags = append(rg.Tags, scpresourcemanager.Tag{Key: k, Value: *scpresourcemanager.NewNullableString(&v)})
	}
	return rg
}

func nullInputs() resourcemanager.ResourceGroupResource {
	return resourcemanager.ResourceGroupResource{
		Description:         types.StringNull(),
		ResourceTypes:       types.ListNull(types.StringType),
		GroupDefinitionTags: types.MapNull(types.StringType),
	}
}

func TestResourceGroupSchema(t *testing.T) {
	resp := resourceGroupSchema(t)
	if diags := resp.Schema.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("schema is invalid: %v", diags)
	}

	name, ok := resp.Schema.Attributes["name"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("name is not a string attribute")
	}
	if !name.Required {
		t.Errorf("name must be Required: the create API requires it")
	}
	if len(name.PlanModifiers) == 0 {
		t.Errorf("name must have RequiresReplace: the update API does not accept it")
	}
}

// The tfsdk tags of the model must match the schema. Otherwise State.Set fails at runtime.
func TestResourceGroupModelMatchesSchema(t *testing.T) {
	testutil.CheckResourceSchema(t, &resourceManagerResourceGroupResource{}, &resourcemanager.ResourceGroupResource{})
}

func TestResourceGroupDataSourceModelMatchesSchema(t *testing.T) {
	testutil.CheckDataSourceSchema(t, &resourceManagerResourceGroupDataSource{}, &resourcemanager.ResourceGroupDataSource{})
}

func TestResourceGroupDataSourcesModelMatchesSchema(t *testing.T) {
	testutil.CheckDataSourceSchema(t, &resourceManagerResourceGroupDataSources{}, &resourcemanager.ResourceGroupDataSourceIds{})
}

func TestSetResourceGroupInputs(t *testing.T) {
	ctx := context.Background()

	t.Run("detects a change made outside Terraform", func(t *testing.T) {
		state := nullInputs()
		state.Name = types.StringValue("old-name")
		state.Description = types.StringValue("old description")

		diags := setResourceGroupInputs(ctx, &state, apiResourceGroup("new-name", "new description", nil, nil))
		if diags.HasError() {
			t.Fatalf("%v", diags)
		}
		if state.Name.ValueString() != "new-name" || state.Description.ValueString() != "new description" {
			t.Errorf("inputs were not refreshed: name=%q description=%q", state.Name.ValueString(), state.Description.ValueString())
		}
	})

	t.Run("fills an imported state", func(t *testing.T) {
		state := nullInputs() // only id is known after ImportStatePassthroughID
		state.Id = types.StringValue("rg-1")
		state.Name = types.StringNull()

		diags := setResourceGroupInputs(ctx, &state, apiResourceGroup("rg-name", "desc", []string{"iam:policy"}, map[string]string{"k": "v"}))
		if diags.HasError() {
			t.Fatalf("%v", diags)
		}
		if state.Name.ValueString() != "rg-name" || state.Description.ValueString() != "desc" {
			t.Errorf("name/description not restored: %q / %q", state.Name.ValueString(), state.Description.ValueString())
		}
		if state.ResourceTypes.IsNull() || len(state.ResourceTypes.Elements()) != 1 {
			t.Errorf("resource_types not restored: %v", state.ResourceTypes)
		}
		if _, ok := state.GroupDefinitionTags.Elements()["k"]; !ok {
			t.Errorf("group_definition_tags not restored: %v", state.GroupDefinitionTags)
		}
	})

	t.Run("keeps null for what the user did not write", func(t *testing.T) {
		state := nullInputs()

		diags := setResourceGroupInputs(ctx, &state, apiResourceGroup("rg-name", "", nil, nil))
		if diags.HasError() {
			t.Fatalf("%v", diags)
		}
		if !state.Description.IsNull() {
			t.Errorf("description should stay null, got %v", state.Description)
		}
		if !state.ResourceTypes.IsNull() {
			t.Errorf("resource_types should stay null, got %v", state.ResourceTypes)
		}
		if !state.GroupDefinitionTags.IsNull() {
			t.Errorf("group_definition_tags should stay null, got %v", state.GroupDefinitionTags)
		}
	})

	t.Run("keeps an empty value the user wrote", func(t *testing.T) {
		state := nullInputs()
		state.ResourceTypes = types.ListValueMust(types.StringType, nil)
		state.GroupDefinitionTags = types.MapValueMust(types.StringType, nil)

		diags := setResourceGroupInputs(ctx, &state, apiResourceGroup("rg-name", "", nil, nil))
		if diags.HasError() {
			t.Fatalf("%v", diags)
		}
		if state.ResourceTypes.IsNull() || state.GroupDefinitionTags.IsNull() {
			t.Errorf("an empty list/map written by the user must not become null")
		}
	})
}

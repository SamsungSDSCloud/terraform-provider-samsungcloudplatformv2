package servicewatch

import (
	"context"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

// createOnlyTagsSchema is the common tag schema with changes rejected after create.
// ServiceWatch passes tags to Resource Manager only when the resource is created;
// its update APIs do not accept tags, so a later change would never reach the server.
func createOnlyTagsSchema(resourceName string) schema.MapAttribute {
	attribute := tag.ResourceSchema()
	attribute.Description += "\n  - Tags cannot be changed after the " + resourceName + " is created."
	attribute.PlanModifiers = []planmodifier.Map{createOnlyTags{resourceName: resourceName}}
	return attribute
}

// createOnlyTags rejects a tags change (including removing all tags) at plan time.
type createOnlyTags struct {
	resourceName string
}

func (m createOnlyTags) Description(_ context.Context) string {
	return "Rejects changes to the tags after the " + m.resourceName + " is created."
}

func (m createOnlyTags) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m createOnlyTags) PlanModifyMap(_ context.Context, req planmodifier.MapRequest, resp *planmodifier.MapResponse) {
	// Create (no prior state), destroy (no plan), or no recorded tags: nothing to compare.
	// Read does not load tags, so an imported resource has null tags in state; comparing
	// would reject the import's own tags. Adding tags to a resource without tags therefore
	// passes the plan but, as before, does not reach the server.
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || req.StateValue.IsNull() || req.PlanValue.IsUnknown() {
		return
	}

	if !req.PlanValue.Equal(req.StateValue) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Tags Cannot Be Changed",
			"The "+m.resourceName+" tags cannot be changed after the "+m.resourceName+" is created.",
		)
	}
}

package kms

import (
	"context"
	"fmt"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"regexp"
)

// generatedTagPattern is the character set Resource Manager accepts in tag keys and values
// (scp-resourcemanager api/models/tag_model.py Tag). Lengths count characters, as the server does.
var generatedTagPattern = regexp.MustCompile(`^[a-zA-Z0-9가-힣ㄱ-ㅎㅏ-ㅣ +\-=._:/@]*$`)

const generatedTagPatternText = "ASCII letters, digits, Korean, spaces and + - = . _ : / @"

// generatedNoNullTagValues refuses a tag whose value is null ({ k = null }): Terraform keeps it in the map,
// ValueStringsAre skips it, and Resource Manager refuses it.
type generatedNoNullTagValues struct{}

func (generatedNoNullTagValues) Description(context.Context) string {
	return "tag values must not be null"
}

func (v generatedNoNullTagValues) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (generatedNoNullTagValues) ValidateMap(_ context.Context, req validator.MapRequest, resp *validator.MapResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	for key, value := range req.ConfigValue.Elements() {
		if value.IsNull() {
			resp.Diagnostics.AddAttributeError(req.Path.AtMapKey(key), "Null tag value",
				fmt.Sprintf("Tag %q has a null value; use \"\" for an empty value.", key))
		}
	}
}

// generatedStrictTagSchema is ResourceSchema that also refuses at plan time every tag Resource Manager
// refuses (scp-resourcemanager tag_model.py Tag, tags_service.py: at most 50, no key of only spaces).
// It is for resources that are created before they are tagged and would otherwise be left without
// their tags; it is opt-in so that other resources keep accepting the configurations they accept today.
func generatedStrictTagSchema() resourceschema.MapAttribute {
	attribute := tag.ResourceSchema()
	attribute.Validators = []validator.Map{
		mapvalidator.SizeAtMost(50),
		generatedNoNullTagValues{},
		mapvalidator.KeysAre(
			stringvalidator.UTF8LengthBetween(1, 128),
			stringvalidator.RegexMatches(generatedTagPattern, "may contain only "+generatedTagPatternText),
			stringvalidator.RegexMatches(regexp.MustCompile(`[^ ]`), "must contain a character other than a space"),
		),
		mapvalidator.ValueStringsAre(
			stringvalidator.UTF8LengthBetween(0, 256),
			stringvalidator.RegexMatches(generatedTagPattern, "may contain only "+generatedTagPatternText),
		),
	}
	return attribute
}

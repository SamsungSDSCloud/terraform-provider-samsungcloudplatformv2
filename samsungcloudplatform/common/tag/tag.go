package tag

import (
	"context"
	"fmt"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/resourcemanager"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/filter"
	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	datasourceschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"regexp"
	"strings"
)

// tagPattern is the character set Resource Manager accepts in tag keys and values
// (scp-resourcemanager api/models/tag_model.py Tag). Lengths count characters, as the server does.
var tagPattern = regexp.MustCompile(`^[a-zA-Z0-9가-힣ㄱ-ㅎㅏ-ㅣ +\-=._:/@]*$`)

const tagPatternText = "ASCII letters, digits, Korean, spaces and + - = . _ : / @"

// noNullTagValues refuses a tag whose value is null ({ k = null }): Terraform keeps it in the map,
// ValueStringsAre skips it, and Resource Manager refuses it.
type noNullTagValues struct{}

func (noNullTagValues) Description(context.Context) string {
	return "tag values must not be null"
}

func (v noNullTagValues) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (noNullTagValues) ValidateMap(_ context.Context, req validator.MapRequest, resp *validator.MapResponse) {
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

func ResourceSchema() resourceschema.MapAttribute {
	return resourceschema.MapAttribute{
		Optional:    true,
		ElementType: types.StringType,
		Description: "A map of key-value pairs representing tags for the resource.\n" +
			"  - Keys must be a maximum of 128 characters.\n" +
			"  - Values must be a maximum of 256 characters.",
		// Lengths count characters, as Resource Manager does (scp-resourcemanager tag_model.py).
		Validators: []validator.Map{
			mapvalidator.KeysAre(
				stringvalidator.UTF8LengthBetween(1, 128),
			),
			mapvalidator.ValueStringsAre(
				stringvalidator.UTF8LengthBetween(0, 256),
			),
		},
	}
}

// StrictResourceSchema is ResourceSchema that also refuses at plan time every tag Resource Manager
// refuses (scp-resourcemanager tag_model.py Tag, tags_service.py: at most 50, no key of only spaces).
// It is for resources that are created before they are tagged and would otherwise be left without
// their tags; it is opt-in so that other resources keep accepting the configurations they accept today.
func StrictResourceSchema() resourceschema.MapAttribute {
	attribute := ResourceSchema()
	attribute.Validators = []validator.Map{
		mapvalidator.SizeAtMost(50),
		noNullTagValues{},
		mapvalidator.KeysAre(
			stringvalidator.UTF8LengthBetween(1, 128),
			stringvalidator.RegexMatches(tagPattern, "may contain only "+tagPatternText),
			stringvalidator.RegexMatches(regexp.MustCompile(`[^ ]`), "must contain a character other than a space"),
		),
		mapvalidator.ValueStringsAre(
			stringvalidator.UTF8LengthBetween(0, 256),
			stringvalidator.RegexMatches(tagPattern, "may contain only "+tagPatternText),
		),
	}
	return attribute
}

func DataSourceSchema() datasourceschema.MapAttribute {
	return datasourceschema.MapAttribute{
		Optional:    true,
		ElementType: types.StringType,
		Description: "A map of key-value pairs representing tags for the resource.\n" +
			"  - Keys must be a maximum of 128 characters.\n" +
			"  - Values must be a maximum of 256 characters.",
		Validators: []validator.Map{
			mapvalidator.KeysAre(
				stringvalidator.UTF8LengthBetween(1, 128),
			),
			mapvalidator.ValueStringsAre(
				stringvalidator.UTF8LengthBetween(0, 256),
			),
		},
	}
}

// GetTagIndices returns the indices of the elements of input (a slice of structs) that carry ALL of the
// given tags. id is the name of the field of the element that holds its resource ID.
//
// Callers: the resource_group data sources (service/resourcemanager) and the SKE cluster data source
// (service/ske). Data sources use it to implement the `tags` argument.
//
// History of this function (2026-10-08, found while reviewing the "Data Source Tag" part of the guide):
//
// Problem. For every resource that has a tag, the old code added one filter {id = <that resource id>}
// and applied all filters one after another. filter.ApplyFilter narrows the list with each filter
// (logical AND), so two filters on the same field with different values can never both match: as soon as
// two resources carried the same tag, the result was empty. Several tag keys behaved wrongly too: a key
// that matched no resource simply added no filter and was ignored instead of making the result empty.
//
// How it was reproduced. A scratch program called filter.GetFilterIndices with two filters on "id"
// (one value each) and got no index, while one filter holding both values returned both. That behaviour
// is now pinned by TestApplyFilterAndsFiltersButOrsValues in tag_test.go.
//
// What was checked to find the cause and the right fix.
//   - GET /v1/tags (operationId listTags, spec: scp-terraform-sdk library/resourcemanager/1.0/api/openapi.yaml)
//     and its server implementation, osscp/scp-resourcemanager: api/controllers/resourcemanager/v1/tags_controller.py,
//     api/models/tag_model.py and db/repositories/tag_repository.py. The response content is a list of
//     {key, value, srn}: one entry per (resource, tag key). Several resources with the same key and value
//     therefore give several entries, which is what produced several filters.
//   - The server paginates with a default size of 20 (conf/config.py DEFAULT_LIMIT), and the old code did
//     not send size, so matches after the 20th were silently dropped. See GetTagListAll for how this is
//     avoided.
//   - The SDK needs no change: the ListTags request already has Size, Page, Key and Value.
//
// Fix. One filter per tag, holding the IDs of ALL resources that have the tag (the values of one filter
// are OR-ed). The filters of different tags are applied one after another, which is the AND the data
// source argument means ("resources that have all these tags"). A tag that no resource has makes the
// result empty. A single tag that is on a single resource gives exactly the same result as before.
//
// Not verified against the live API (dev2): the behaviour of the server was read from its source code.
func GetTagIndices(clients *client.SCPClient, input interface{}, tagElements map[string]attr.Value, id string) ([]int, error) {
	ctx := context.Background()

	idsPerTag := make([][]string, 0, len(tagElements))
	for k, v := range tagElements {
		// GetTagListAll, not GetTagList: the latter only returns the first 20 entries.
		tagInfo, err := clients.ResourceManager.GetTagListAll(ctx, resourcemanager.TagDataSource{
			Key:   types.StringValue(k),
			Value: types.StringValue(strings.Trim(v.String(), `"`)),
		})
		if err != nil {
			return nil, fmt.Errorf("GetTagIndices: GetTagListAll failed for key %s: %w", k, err)
		}

		ids := make([]string, 0, len(tagInfo.Content))
		for _, tagContent := range tagInfo.Content {
			ids = append(ids, common.GetIdFromSrn(tagContent.Srn))
		}
		idsPerTag = append(idsPerTag, ids)
	}

	filters, ok := buildTagFilters(id, idsPerTag)
	if !ok {
		return []int{}, nil
	}

	wrapStructs, err := filter.WrapStructs(input)
	if err != nil {
		return nil, fmt.Errorf("GetTagIndices: WrapStructs failed: %w", err)
	}

	contents, err := common.ConvertStructToMaps(wrapStructs)
	if err != nil {
		return nil, fmt.Errorf("GetTagIndices: ConvertStructToMaps failed: %w", err)
	}

	contents = filter.ApplyFilter(contents, filters)

	var indices []int
	for _, item := range contents {
		index, _ := common.ToInt(item["index"])
		indices = append(indices, index)
	}

	return indices, nil
}

// buildTagFilters turns the resource IDs found for each tag (idsPerTag, one list per tag) into the
// filters GetTagIndices applies on the field idField.
//
// It returns one filter per tag whose values are all the IDs of that tag. The second result is false
// when nothing can match: no tag was given, or a tag is on no resource. The caller then returns an
// empty result without looking at the input.
func buildTagFilters(idField string, idsPerTag [][]string) ([]filter.Filter, bool) {
	if len(idsPerTag) == 0 {
		return nil, false
	}

	filters := make([]filter.Filter, 0, len(idsPerTag))
	for _, ids := range idsPerTag {
		if len(ids) == 0 {
			return nil, false
		}

		values := make([]types.String, 0, len(ids))
		for _, id := range ids {
			values = append(values, types.StringValue(id))
		}
		filters = append(filters, filter.Filter{
			Name:   types.StringValue(idField),
			Values: values,
		})
	}

	return filters, true
}

func getOffering(AuthUrl string) (string, error) {
	regexPattern := `http[s]?://([a-zA-Z0-9-]+)\.([a-zA-Z0-9-]+)\.[a-zA-Z0-9-]+\.com`
	re := regexp.MustCompile(regexPattern)

	matches := re.FindStringSubmatch(AuthUrl)
	if len(matches) > 2 {
		return matches[2], nil
	}
	return "", fmt.Errorf("failed to parse offering")
}

func getPrimaryRegion(clients *client.SCPClient) (string, error) {
	iamClient := clients.Iam
	if iamClient.Config.Region != "" {
		return iamClient.Config.Region, nil
	} else if iamClient.Config.DefaultRegion != "" {
		return iamClient.Config.DefaultRegion, nil
	}
	regionList := iamClient.GetRegionList()
	if len(regionList) > 0 {
		return regionList[0], nil
	}
	return "", fmt.Errorf("failed to get region")
}

func GetSRN(clients *client.SCPClient, serviceName string, resourceType string, resourceIdentifier string, isGlobal bool) (string, error) {
	offering, err := getOffering(clients.Iam.Config.AuthUrl)
	if err != nil {
		return "", err
	}

	accountId := ""
	region := ""

	if !isGlobal {
		accountId, err = clients.Iam.GetAccountId()
		if err != nil {
			return "", err
		}

		region, err = getPrimaryRegion(clients)
		if err != nil {
			return "", err
		}
	}

	srnFormat := "srn:%s::%s:%s::%s:%s/%s"
	srn := fmt.Sprintf(srnFormat, offering, accountId, region, serviceName, resourceType, resourceIdentifier)
	encodedSrn := common.EncodeBase64(srn)

	return encodedSrn, nil
}

func UpdateTags(clients *client.SCPClient, serviceName string, resourceType string, resourceIdentifier string, tagElements map[string]attr.Value, isGlobal bool) (types.Map, error) {
	srn, err := GetSRN(clients, serviceName, resourceType, resourceIdentifier, isGlobal)
	if err != nil {
		return types.Map{}, err
	}
	_, err = clients.ResourceManager.BulkUpdateResourceTags(srn, tagElements)
	if err != nil {
		return types.Map{}, err
	}

	tagsMap, _ := types.MapValue(types.StringType, tagElements)
	return tagsMap, nil
}

func GetTags(clients *client.SCPClient, serviceName string, resourceType string, resourceIdentifier string, isGlobal bool) (types.Map, error) {
	srn, err := GetSRN(clients, serviceName, resourceType, resourceIdentifier, isGlobal)
	if err != nil {
		return types.Map{}, err
	}
	resp, err := clients.ResourceManager.GetResourceTags(srn)
	if err != nil {
		// resp is nil on error, so it must not be read before this check
		return types.Map{}, err
	}

	tags := make(map[string]attr.Value)
	for _, tag := range resp.Content.Tags {
		// A tag without a value is null, so Get() can return nil
		tags[tag.Key] = types.StringPointerValue(tag.Value.Get())
	}

	tagsMap, _ := types.MapValue(types.StringType, tags)
	return tagsMap, nil
}

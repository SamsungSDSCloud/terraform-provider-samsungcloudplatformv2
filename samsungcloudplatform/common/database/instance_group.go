package database

import (
	"context"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

type BSKey struct {
	RoleType   string
	SizeGb     int32
	VolumeType string
}

func MapInstanceGroupsList(
	ctx context.Context,
	planInstanceGroups types.List,
	respInstanceGroups []InstanceGroupResponse,
) types.List {
	// Import/최초 Read: plan이 비어있으면 응답 기반 매핑
	if len(planInstanceGroups.Elements()) == 0 {
		return MapInstanceGroupsFromResponse(ctx, respInstanceGroups)
	}

	var instanceGroups []InstanceGroup

	igVals := make([]InstanceGroup, 0, len(planInstanceGroups.Elements()))
	planInstanceGroups.ElementsAs(ctx, &igVals, false)

	for _, instanceGroup := range igVals {
		cutIGs, updatedIG := MapInstanceGroups(ctx, respInstanceGroups, instanceGroup)
		instanceGroups = append(instanceGroups, updatedIG)
		respInstanceGroups = cutIGs
	}

	lst, _ := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: InstanceGroup{}.AttributeTypes()},
		instanceGroups)
	return lst
}

func MapInstanceGroupsFromResponse(
	ctx context.Context,
	respInstanceGroups []InstanceGroupResponse,
) types.List {
	instanceGroups := make([]InstanceGroup, 0, len(respInstanceGroups))

	// The API does not return groups in a stable order and an import has no
	// config to follow. Sort groups by a fixed role order (main nodes, then
	// auxiliary nodes, then UI) so a config written in that order imports
	// without planning a reorder.
	ordered := append([]InstanceGroupResponse(nil), respInstanceGroups...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return groupRoleRank(ordered[i].RoleType) < groupRoleRank(ordered[j].RoleType)
	})

	for _, ig := range ordered {
		bsList, itList := mapInstanceGroupFromResponse(ctx, ig)
		instanceGroups = append(instanceGroups, InstanceGroup{
			Id:                 types.StringValue(ig.Id),
			BlockStorageGroups: bsList,
			Instances:          itList,
			RoleType:           types.StringValue(ig.RoleType),
			ServerTypeName:     types.StringValue(ig.ServerTypeName),
		})
	}

	lst, _ := types.ListValueFrom(ctx,
		types.ObjectType{AttrTypes: InstanceGroup{}.AttributeTypes()},
		instanceGroups)
	return lst
}

func mapInstanceGroupFromResponse(ctx context.Context, ig InstanceGroupResponse) (types.List, types.List) {
	bsVals := make([]BlockStorageGroup, 0, len(ig.BlockStorageGroups))
	for _, bs := range ig.BlockStorageGroups {
		bsVals = append(bsVals, BlockStorageGroup{
			Id:            types.StringValue(bs.Id),
			Name:          types.StringValue(bs.Name),
			RoleType:      types.StringValue(bs.RoleType),
			SizeGb:        types.Int32Value(bs.SizeGb),
			VolumeType:    types.StringValue(bs.VolumeType),
			MaxIops:       preserveOrResponseInt(types.Int32Null(), bs.MaxIops),
			MaxThroughput: preserveOrResponseInt(types.Int32Null(), bs.MaxThroughput),
		})
	}
	bsList, _ := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: BlockStorageGroup{}.AttributeTypes()}, bsVals)

	itVals := make([]Instance, 0, len(ig.Instances))
	for _, it := range ig.Instances {
		itVals = append(itVals, Instance{
			Name:             types.StringValue(it.Name),
			RoleType:         types.StringValue(it.RoleType),
			ServiceIpAddress: types.StringPointerValue(stringPtrIfNotEmpty(it.ServiceIpAddress)),
			PublicIpId:       types.StringPointerValue(stringPtrIfNotEmpty(it.PublicIpId)),
			ZoneName:         types.StringPointerValue(stringPtrIfNotEmpty(it.ZoneName)),
			LocalIpAddress:   types.StringPointerValue(stringPtrIfNotEmpty(it.LocalIpAddress)),
		})
	}
	itList, _ := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: Instance{}.AttributeTypes()}, itVals)

	return bsList, itList
}

func CompareSlices[T comparable](actual, expect []T) bool {
	if len(actual) != len(expect) {
		return false
	}

	count := make(map[T]int, len(actual))
	for _, v := range actual {
		count[v]++
	}
	for _, v := range expect {
		count[v]--
		if count[v] == 0 {
			delete(count, v)
		}
	}
	return len(count) == 0
}

func CompareBlockStorages(actual, expect []BSKey) bool {
	return CompareSlices(actual, expect)
}

func CompareInstances(actual, expect []string) bool {
	return CompareSlices(actual, expect)
}

func CompareInstanceGroupKeys(
	actualRoleType, actualServerTypeName string,
	expectRoleType, expectServerTypeName string,
	actualItKey, expectItKey []string,
	actualBSKey, expectBSKey []BSKey,
) bool {
	equal := actualRoleType == expectRoleType
	equal = equal && actualServerTypeName == expectServerTypeName
	equal = equal && CompareInstances(actualItKey, expectItKey)
	equal = equal && CompareBlockStorages(actualBSKey, expectBSKey)
	return equal
}

func MatchByDefOrder[T any, R any](defs []T, resps []R, match func(T, R) bool) []int {
	result := make([]int, 0, len(defs))
	used := make([]bool, len(resps))
	for _, d := range defs {
		for i, r := range resps {
			if used[i] {
				continue
			}
			if match(d, r) {
				used[i] = true
				result = append(result, i)
				break
			}
		}
	}
	return result
}

// knownId returns the value of id when it is known and non-empty.
func knownId(id types.String) (string, bool) {
	if id.IsNull() || id.IsUnknown() || id.ValueString() == "" {
		return "", false
	}
	return id.ValueString(), true
}

// findInstanceGroup returns the index of the response group for def. A stored
// Id is matched first so that a changed server type or disk size shows up as a
// diff instead of hiding the group; without an Id the attributes are compared.
func findInstanceGroup(ctx context.Context, instanceGroups []InstanceGroupResponse, def InstanceGroup) int {
	if id, ok := knownId(def.Id); ok {
		for i, ig := range instanceGroups {
			if ig.Id == id {
				return i
			}
		}
	}
	for i, ig := range instanceGroups {
		if IsEqualInstanceGroup(ctx, ig, def) {
			return i
		}
	}
	return -1
}

func MapInstanceGroups(ctx context.Context, instanceGroups []InstanceGroupResponse, def InstanceGroup) ([]InstanceGroupResponse, InstanceGroup) {

	if rm := findInstanceGroup(ctx, instanceGroups, def); rm >= 0 {
		instanceGroup := instanceGroups[rm]

		defBs := make([]BlockStorageGroup, len(def.BlockStorageGroups.Elements()))
		def.BlockStorageGroups.ElementsAs(ctx, &defBs, false)
		defIt := make([]Instance, len(def.Instances.Elements()))
		def.Instances.ElementsAs(ctx, &defIt, false)

		bsList, itList := MapInstanceGroup(ctx, &MapInstanceGroupParams{
			DefBs:   defBs,
			DefIt:   defIt,
			BsResps: instanceGroup.BlockStorageGroups,
			ItResps: instanceGroup.Instances,
		})

		return append(instanceGroups[:rm], instanceGroups[rm+1:]...), InstanceGroup{
			Id:                 types.StringValue(instanceGroup.Id),
			BlockStorageGroups: bsList,
			Instances:          itList,
			RoleType:           types.StringValue(instanceGroup.RoleType),
			ServerTypeName:     types.StringValue(instanceGroup.ServerTypeName),
		}
	}

	return instanceGroups, def
}

type MapInstanceGroupParams struct {
	DefBs   []BlockStorageGroup
	DefIt   []Instance
	BsResps []BlockStorageGroupResponse
	ItResps []InstanceResponse
}

func MapInstanceGroup(ctx context.Context, p *MapInstanceGroupParams) (types.List, types.List) {
	bsMatched := matchBlockStoragesIndexed(p.DefBs, p.BsResps)
	bsVals := make([]BlockStorageGroup, 0, len(bsMatched))
	// Iterate by def index (not the map) so the result keeps the plan order.
	for di := range p.DefBs {
		idx, ok := bsMatched[di]
		if !ok {
			continue
		}
		bs := p.BsResps[idx]
		planBs := p.DefBs[di]
		bsVals = append(bsVals, BlockStorageGroup{
			Id:            types.StringValue(bs.Id),
			Name:          types.StringValue(bs.Name),
			RoleType:      types.StringValue(bs.RoleType),
			SizeGb:        types.Int32Value(bs.SizeGb),
			VolumeType:    types.StringValue(bs.VolumeType),
			MaxIops:       preserveOrResponseInt(planBs.MaxIops, bs.MaxIops),
			MaxThroughput: preserveOrResponseInt(planBs.MaxThroughput, bs.MaxThroughput),
		})
	}
	bsList, _ := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: BlockStorageGroup{}.AttributeTypes()}, bsVals)

	itMatched := matchByDefOrderIndexed(p.DefIt, p.ItResps, MatchInstance)
	itVals := make([]Instance, 0, len(itMatched))
	for di := range p.DefIt {
		idx, ok := itMatched[di]
		if !ok {
			continue
		}
		it := p.ItResps[idx]
		planIt := p.DefIt[di]
		itVals = append(itVals, Instance{
			Name:             types.StringValue(it.Name),
			RoleType:         types.StringValue(it.RoleType),
			ServiceIpAddress: preserveOrResponse(planIt.ServiceIpAddress, it.ServiceIpAddress),
			PublicIpId:       preserveOrResponse(planIt.PublicIpId, it.PublicIpId),
			ZoneName:         preserveOrResponse(planIt.ZoneName, it.ZoneName),
			LocalIpAddress:   preserveOrResponse(planIt.LocalIpAddress, it.LocalIpAddress),
		})
	}
	itList, _ := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: Instance{}.AttributeTypes()}, itVals)

	return bsList, itList
}

// matchBlockStoragesIndexed matches stored block storages with a known Id
// before the rest, so a new disk with the same role/volume/size placed ahead
// of an existing one cannot take the existing disk's response entry.
func matchBlockStoragesIndexed(defs []BlockStorageGroup, resps []BlockStorageGroupResponse) map[int]int {
	used := make([]bool, len(resps))
	result := make(map[int]int, len(defs))
	for _, withId := range []bool{true, false} {
		for di, d := range defs {
			if _, ok := knownId(d.Id); ok != withId {
				continue
			}
			for ri, r := range resps {
				if !used[ri] && MatchBlockStorage(d, r) {
					used[ri] = true
					result[di] = ri
					break
				}
			}
		}
	}
	return result
}

// matchByDefOrderIndexed matches defs to resps in def order and returns a map
// from def index to matched response index (unmatched defs are omitted).
func matchByDefOrderIndexed[T any, R any](defs []T, resps []R, match func(T, R) bool) map[int]int {
	used := make([]bool, len(resps))
	result := make(map[int]int, len(defs))
	for di, d := range defs {
		for ri, r := range resps {
			if used[ri] {
				continue
			}
			if match(d, r) {
				used[ri] = true
				result[di] = ri
				break
			}
		}
	}
	return result
}

// preserveOrResponse keeps the plan value when the user set it, otherwise
// falls back to the value returned by the server.
func preserveOrResponse(plan types.String, resp string) types.String {
	if !plan.IsNull() && !plan.IsUnknown() {
		return plan
	}
	if resp == "" {
		return types.StringNull()
	}
	return types.StringValue(resp)
}

// preserveOrResponseInt keeps the plan value when the user set it, otherwise
// falls back to the value returned by the server.
func preserveOrResponseInt(plan types.Int32, resp int32) types.Int32 {
	if !plan.IsNull() && !plan.IsUnknown() {
		return plan
	}
	if resp == 0 {
		return types.Int32Null()
	}
	return types.Int32Value(resp)
}

// stringPtrIfNotEmpty returns a pointer to s when non-empty, nil otherwise.
func stringPtrIfNotEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func ToAnySlice[T any](src []T) []any {
	out := make([]any, len(src))
	for i, v := range src {
		out[i] = v
	}
	return out
}

// MatchBlockStorage matches a stored block storage to a response entry. A
// stored Id wins so that an externally resized disk keeps its identity (and
// shows a size diff) instead of dropping out of state.
func MatchBlockStorage(dv BlockStorageGroup, rv BlockStorageGroupResponse) bool {
	if id, ok := knownId(dv.Id); ok {
		return rv.Id == id
	}
	nameExists := !dv.Name.IsNull() && dv.Name.ValueString() != ""
	nameMatch := nameExists && rv.Name == dv.Name.ValueString()
	attrMatch := rv.RoleType == dv.RoleType.ValueString() &&
		rv.VolumeType == dv.VolumeType.ValueString() &&
		rv.SizeGb == dv.SizeGb.ValueInt32()
	return attrMatch && (!nameExists || nameMatch)
}

func MatchInstance(dv Instance, rv InstanceResponse) bool {
	nameExists := !dv.Name.IsNull() && dv.Name.ValueString() != ""
	nameMatch := nameExists && rv.Name == dv.Name.ValueString()
	roleMatch := rv.RoleType == dv.RoleType.ValueString()
	return roleMatch && (!nameExists || nameMatch)
}

func IsEqualInstanceGroup(ctx context.Context, actual InstanceGroupResponse, expect InstanceGroup) bool {

	expectIt := make([]Instance, len(expect.Instances.Elements()))
	expect.Instances.ElementsAs(ctx, &expectIt, false)
	expectItKey := make([]string, len(expectIt))
	for i, it := range expectIt {
		expectItKey[i] = it.RoleType.ValueString()
	}
	actualItKey := make([]string, len(actual.Instances))
	for i, it := range actual.Instances {
		actualItKey[i] = it.RoleType
	}

	expectBS := make([]BlockStorageGroup, len(expect.BlockStorageGroups.Elements()))
	expect.BlockStorageGroups.ElementsAs(ctx, &expectBS, false)
	expectBSKey := make([]BSKey, len(expectBS))
	for i, bs := range expectBS {
		expectBSKey[i] = BSKey{
			RoleType:   bs.RoleType.ValueString(),
			VolumeType: bs.VolumeType.ValueString(),
			SizeGb:     bs.SizeGb.ValueInt32(),
		}
	}
	actualBSKey := make([]BSKey, len(actual.BlockStorageGroups))
	for i, bs := range actual.BlockStorageGroups {
		actualBSKey[i] = BSKey{
			RoleType:   bs.RoleType,
			VolumeType: bs.VolumeType,
			SizeGb:     bs.SizeGb,
		}
	}

	return CompareInstanceGroupKeys(
		actual.RoleType, actual.ServerTypeName,
		expect.RoleType.ValueString(), expect.ServerTypeName.ValueString(),
		actualItKey, expectItKey,
		actualBSKey, expectBSKey,
	)

}

// groupRoleOrder is the order instance groups are imported in.
var groupRoleOrder = []string{
	"ACTIVE", "ACTIVE_STANDBY", "PRIMARY", "PRIMARY_SECONDARY",
	"MASTER", "MASTER_REPLICA", "MASTER_DATA", "DATA",
	"ZOOKEEPER_BROKER", "CONTROLLER_BROKER", "ZOOKEEPER", "CONTROLLER", "BROKER",
	"REPLICA", "SENTINEL", "AKHQ", "KIBANA", "DASHBOARDS",
}

// groupRoleRank returns the position of roleType in groupRoleOrder. Unknown
// roles sort last.
func groupRoleRank(roleType string) int {
	for i, r := range groupRoleOrder {
		if r == roleType {
			return i
		}
	}
	return len(groupRoleOrder)
}

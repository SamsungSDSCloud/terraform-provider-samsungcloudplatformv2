package database

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ValidateInstanceChanges checks instance changes of the products that scale
// out with the AddInstances API (eventstreams, searchengine) at plan time:
//   - AddInstances has no role and always adds to the data tier, so instances
//     may only be added to a group whose role_type is in scalableRoles;
//   - existing instances cannot be removed;
//   - role_type, zone_name, service_ip_address, local_ip_address and public_ip_id of an
//     existing instance cannot be changed (no API applies them).
//
// Instances are matched by the Name that InstanceGroupsPlanModifier restores
// from state, groups by Id and then role_type.
func ValidateInstanceChanges(ctx context.Context, planList, stateList types.List, scalableRoles []string, diags *diag.Diagnostics) {
	if planList.IsNull() || planList.IsUnknown() || stateList.IsNull() || stateList.IsUnknown() {
		return
	}
	var planIGs, stateIGs []InstanceGroup
	diags.Append(planList.ElementsAs(ctx, &planIGs, true)...)
	diags.Append(stateList.ElementsAs(ctx, &stateIGs, true)...)
	if diags.HasError() {
		return
	}

	for i, pg := range planIGs {
		sg, ok := matchStateGroup(pg, stateIGs)
		if !ok || pg.Instances.IsUnknown() || pg.Instances.IsNull() {
			continue
		}
		var desired, current []Instance
		elemDiags := pg.Instances.ElementsAs(ctx, &desired, true)
		elemDiags.Append(sg.Instances.ElementsAs(ctx, &current, true)...)
		diags.Append(elemDiags...)
		if elemDiags.HasError() {
			return
		}
		at := path.Root("instance_groups").AtListIndex(i).AtName("instances")
		role := pg.RoleType.ValueString()

		upd := PlanInstanceUpdate(current, desired)
		if len(upd.Removed) > 0 {
			diags.AddAttributeError(at, "Instances cannot be removed",
				fmt.Sprintf("Removing an existing instance from the %s group is not supported.", role))
		}
		if len(upd.Adds) > 0 && !slices.Contains(scalableRoles, role) {
			diags.AddAttributeError(at, "Instances cannot be added to this group",
				fmt.Sprintf("Instances can only be added to %s groups; the add-instances API always adds to the data tier, not to %s.",
					strings.Join(scalableRoles, ", "), role))
		}

		currentByName := make(map[string]Instance, len(current))
		for _, c := range current {
			currentByName[c.Name.ValueString()] = c
		}
		for _, d := range desired {
			if d.Name.IsNull() || d.Name.IsUnknown() {
				continue
			}
			c, ok := currentByName[d.Name.ValueString()]
			if !ok {
				continue
			}
			if changed := changedInstanceFields(d, c); len(changed) > 0 {
				diags.AddAttributeError(at, "Existing instance cannot be modified",
					fmt.Sprintf("Instance %s: %s cannot be changed after creation.", d.Name.ValueString(), strings.Join(changed, ", ")))
			}
		}
	}
}

func matchStateGroup(pg InstanceGroup, stateIGs []InstanceGroup) (InstanceGroup, bool) {
	if id, ok := knownId(pg.Id); ok {
		for _, sg := range stateIGs {
			if sg.Id.ValueString() == id {
				return sg, true
			}
		}
	}
	for _, sg := range stateIGs {
		if sg.RoleType.ValueString() == pg.RoleType.ValueString() {
			return sg, true
		}
	}
	return InstanceGroup{}, false
}

// changedInstanceFields lists the user-settable fields whose known planned
// value differs from the existing one.
func changedInstanceFields(desired, current Instance) []string {
	var changed []string
	check := func(name string, d, c types.String) {
		if d.IsNull() || d.IsUnknown() {
			return
		}
		if d.ValueString() != c.ValueString() {
			changed = append(changed, name)
		}
	}
	check("role_type", desired.RoleType, current.RoleType)
	check("zone_name", desired.ZoneName, current.ZoneName)
	check("service_ip_address", desired.ServiceIpAddress, current.ServiceIpAddress)
	check("local_ip_address", desired.LocalIpAddress, current.LocalIpAddress)
	check("public_ip_id", desired.PublicIpId, current.PublicIpId)
	return changed
}

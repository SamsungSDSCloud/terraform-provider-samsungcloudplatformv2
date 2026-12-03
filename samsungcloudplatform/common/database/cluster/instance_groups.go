package cluster

import (
	"context"
	"fmt"
	"slices"
	"strings"

	databaseUtils "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// InstanceGroupOps adapts a product client to UpdateInstanceGroups. A nil
// function means the product does not support that change. IOPS/throughput
// pointers are nil when not set; clients that take plain int32 send 0.
type InstanceGroupOps struct {
	// Product is used in error messages (e.g. "cachestore").
	Product string

	SetServerType      func(ctx context.Context, instanceGroupId, serverTypeName string) error
	ResizeBlockStorage func(ctx context.Context, blockStorageId string, sizeGb int32, maxIops, maxThroughput *int32) error
	// AddBlockStorage is nil for products that cannot add block storage.
	AddBlockStorage func(ctx context.Context, instanceGroupId, roleType string, sizeGb int32, volumeType string, maxIops, maxThroughput *int32) error
	// AddBlockStorageRoles lists the role_type values that can be added.
	// Defaults to databaseUtils.BSRoleTypesExtra.
	AddBlockStorageRoles []string

	// AddInstances is nil for products whose instances cannot change.
	AddInstances func(ctx context.Context, clusterId string, instanceCount int32, serviceIpAddresses []string) error
	// ScalableRoles are the group role_type values AddInstances adds to.
	ScalableRoles []string
}

// Deref returns 0 for nil, for clients that take plain int32.
func Deref(v *int32) int32 {
	if v == nil {
		return 0
	}
	return *v
}

type groupChange struct {
	desired, current databaseUtils.InstanceGroup
	serverType       bool
	bs               databaseUtils.BlockStorageUpdatePlan
	instanceAdds     []databaseUtils.Instance
}

// UpdateInstanceGroups applies instance_groups changes. Every change is
// validated before the first API call so that a rejected change does not leave
// the cluster half modified, and each modify call is followed by a wait because
// the API rejects concurrent modify requests.
func UpdateInstanceGroups(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse, ops InstanceGroupOps, get StatusGetter) error {
	var planList, stateList types.List
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("instance_groups"), &planList)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("instance_groups"), &stateList)...)
	if resp.Diagnostics.HasError() {
		return fmt.Errorf("failed to read plan or state")
	}
	id, err := clusterId(ctx, req, resp)
	if err != nil {
		return err
	}

	var planIGs, stateIGs []databaseUtils.InstanceGroup
	resp.Diagnostics.Append(planList.ElementsAs(ctx, &planIGs, false)...)
	resp.Diagnostics.Append(stateList.ElementsAs(ctx, &stateIGs, false)...)
	if resp.Diagnostics.HasError() {
		return fmt.Errorf("failed to read instance_groups")
	}

	changes, err := planGroupChanges(ctx, planIGs, stateIGs, ops)
	if err != nil {
		return err
	}

	for _, c := range changes {
		if err := applyGroupChange(ctx, ops, get, id, c); err != nil {
			return err
		}
	}
	return nil
}

// applyGroupChange sends the modify requests of one instance group in order,
// waiting for the cluster to be RUNNING after each.
func applyGroupChange(ctx context.Context, ops InstanceGroupOps, get StatusGetter, id string, c groupChange) error {
	igId := c.current.Id.ValueString()
	role := c.desired.RoleType.ValueString()
	modify := func(msg string, fields map[string]interface{}, call func() error) error {
		fields["cluster_id"] = id
		fields["role_type"] = role
		tflog.Info(ctx, "cluster update: "+msg, fields)
		if err := call(); err != nil {
			return err
		}
		return WaitForRunning(ctx, get, id)
	}

	if c.serverType {
		serverType := c.desired.ServerTypeName.ValueString()
		if err := modify("server_type_name", map[string]interface{}{"server_type_name": serverType}, func() error {
			return ops.SetServerType(ctx, igId, serverType)
		}); err != nil {
			return err
		}
	}

	for _, resize := range c.bs.Resizes {
		if err := modify("resize block storage", map[string]interface{}{"block_storage_id": resize.Id, "size_gb": resize.SizeGb}, func() error {
			return ops.ResizeBlockStorage(ctx, resize.Id, resize.SizeGb,
				databaseUtils.Int32PtrIfNonZero(resize.MaxIops), databaseUtils.Int32PtrIfNonZero(resize.MaxThroughput))
		}); err != nil {
			return err
		}
	}

	for _, add := range c.bs.Adds {
		if err := modify("add block storage", map[string]interface{}{"block_storage_role_type": add.RoleType.ValueString(), "size_gb": add.SizeGb.ValueInt32()}, func() error {
			return ops.AddBlockStorage(ctx, igId, add.RoleType.ValueString(), add.SizeGb.ValueInt32(), add.VolumeType.ValueString(),
				databaseUtils.Int32PtrIfKnown(add.MaxIops), databaseUtils.Int32PtrIfKnown(add.MaxThroughput))
		}); err != nil {
			return err
		}
	}

	if len(c.instanceAdds) == 0 {
		return nil
	}
	return modify("add instances", map[string]interface{}{"count": len(c.instanceAdds)}, func() error {
		return ops.AddInstances(ctx, id, int32(len(c.instanceAdds)), serviceIPs(c.instanceAdds))
	})
}

// serviceIPs returns the service IPs of the new instances, or none unless
// every new instance has one.
func serviceIPs(adds []databaseUtils.Instance) []string {
	ips := []string{}
	for _, inst := range adds {
		if inst.ServiceIpAddress.IsNull() || inst.ServiceIpAddress.IsUnknown() {
			return []string{}
		}
		ips = append(ips, inst.ServiceIpAddress.ValueString())
	}
	return ips
}

// planGroupChanges matches each planned group to its existing group (by Id,
// then role_type) and validates the requested change.
func planGroupChanges(ctx context.Context, planIGs, stateIGs []databaseUtils.InstanceGroup, ops InstanceGroupOps) ([]groupChange, error) {
	addRoles := ops.AddBlockStorageRoles
	if addRoles == nil {
		addRoles = databaseUtils.BSRoleTypesExtra
	}

	var changes []groupChange
	used := make([]bool, len(stateIGs))
	for _, pg := range planIGs {
		j := matchGroup(pg, stateIGs, used)
		if j < 0 {
			return nil, fmt.Errorf("instance group %q does not exist in the cluster: instance groups cannot be added", pg.RoleType.ValueString())
		}
		used[j] = true
		sg := stateIGs[j]
		role := pg.RoleType.ValueString()

		c := groupChange{desired: pg, current: sg}
		if role != sg.RoleType.ValueString() {
			return nil, fmt.Errorf("immutable fields cannot be modified: RoleType (%s -> %s)", sg.RoleType.ValueString(), role)
		}
		c.serverType = pg.ServerTypeName.ValueString() != sg.ServerTypeName.ValueString()

		bsPlan, err := blockStorageChange(ctx, pg, sg, ops, addRoles)
		if err != nil {
			return nil, err
		}
		c.bs = bsPlan

		if !pg.Instances.Equal(sg.Instances) {
			adds, err := instanceAdds(ctx, pg, sg, ops)
			if err != nil {
				return nil, err
			}
			c.instanceAdds = adds
		}
		changes = append(changes, c)
	}

	if slices.Contains(used, false) {
		return nil, fmt.Errorf("an existing instance group is missing from instance_groups: instance groups cannot be removed")
	}
	return changes, nil
}

// blockStorageChange plans the block storage changes of one group and rejects
// removals and additions the product does not allow.
func blockStorageChange(ctx context.Context, pg, sg databaseUtils.InstanceGroup, ops InstanceGroupOps, addRoles []string) (databaseUtils.BlockStorageUpdatePlan, error) {
	var currentBS, desiredBS []databaseUtils.BlockStorageGroup
	sg.BlockStorageGroups.ElementsAs(ctx, &currentBS, false)
	pg.BlockStorageGroups.ElementsAs(ctx, &desiredBS, false)
	bsPlan, err := databaseUtils.PlanBlockStorageUpdate(currentBS, desiredBS)
	if err != nil {
		return bsPlan, err
	}
	if len(bsPlan.Removed) > 0 {
		return bsPlan, fmt.Errorf("operation not permitted for BLOCK_STORAGE_GROUP type: removing an existing block storage is not supported")
	}
	if len(bsPlan.Adds) > 0 && ops.AddBlockStorage == nil {
		return bsPlan, fmt.Errorf("operation not permitted for BLOCK_STORAGE_GROUP type: the %s product does not support the addition of storage, so the addition of block storage in instances is restricted", ops.Product)
	}
	for _, add := range bsPlan.Adds {
		if !slices.Contains(addRoles, add.RoleType.ValueString()) {
			return bsPlan, fmt.Errorf("operation not permitted for BLOCK_STORAGE_GROUP type: role_type %q cannot be added to an existing instance group (allowed: %s)",
				add.RoleType.ValueString(), strings.Join(addRoles, ", "))
		}
	}
	return bsPlan, nil
}

func matchGroup(pg databaseUtils.InstanceGroup, stateIGs []databaseUtils.InstanceGroup, used []bool) int {
	if !pg.Id.IsNull() && !pg.Id.IsUnknown() && pg.Id.ValueString() != "" {
		for j, sg := range stateIGs {
			if !used[j] && sg.Id.ValueString() == pg.Id.ValueString() {
				return j
			}
		}
	}
	for j, sg := range stateIGs {
		if !used[j] && sg.RoleType.ValueString() == pg.RoleType.ValueString() {
			return j
		}
	}
	return -1
}

func instanceAdds(ctx context.Context, pg, sg databaseUtils.InstanceGroup, ops InstanceGroupOps) ([]databaseUtils.Instance, error) {
	if ops.AddInstances == nil {
		return nil, fmt.Errorf("operation not permitted for INSTANCE type: modifying instances is not supported")
	}

	var current, desired []databaseUtils.Instance
	sg.Instances.ElementsAs(ctx, &current, false)
	pg.Instances.ElementsAs(ctx, &desired, false)

	upd := databaseUtils.PlanInstanceUpdate(current, desired)
	if len(upd.Removed) > 0 {
		return nil, fmt.Errorf("operation not permitted for INSTANCE type: removing an existing instance is not supported")
	}
	role := pg.RoleType.ValueString()
	if len(upd.Adds) > 0 && !slices.Contains(ops.ScalableRoles, role) {
		return nil, fmt.Errorf("instance group of type '%s' does not support adding instance (allowed: %s)", role, strings.Join(ops.ScalableRoles, ", "))
	}
	return upd.Adds, nil
}

package cluster

import (
	"context"
	"fmt"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// MaintenanceOps adapts a product client to UpdateMaintenance.
type MaintenanceOps struct {
	Set   func(ctx context.Context, clusterId, startDayOfWeek, startHour, startMinute, termHour string) error
	Unset func(ctx context.Context, clusterId string) error
}

type maintenanceWindow struct {
	use                              bool
	periodHour, dayOfWeek, startHHMM string
}

func readMaintenance(o types.Object) maintenanceWindow {
	if o.IsNull() || o.IsUnknown() {
		return maintenanceWindow{}
	}
	a := o.Attributes()
	str := func(name string) string {
		v, _ := a[common.ToSnakeCase(name)].(types.String)
		return v.ValueString()
	}
	use, _ := a[common.ToSnakeCase("UseMaintenanceOption")].(types.Bool)
	return maintenanceWindow{
		use:        use.ValueBool(),
		periodHour: str("PeriodHour"),
		dayOfWeek:  str("StartingDayOfWeek"),
		startHHMM:  str("StartingTime"),
	}
}

// UpdateMaintenance applies maintenance_option changes:
//   - use_maintenance_option false -> true, or a changed period_hour /
//     starting_day_of_week / starting_time: SetMaintenance (the API has no
//     separate update);
//   - true -> false: UnsetMaintenance, after which the API returns the three
//     schedule fields as null (matching a config that leaves them unset).
func UpdateMaintenance(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse, ops MaintenanceOps, get StatusGetter) error {
	var planObj, stateObj types.Object
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("maintenance_option"), &planObj)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("maintenance_option"), &stateObj)...)
	if resp.Diagnostics.HasError() {
		return fmt.Errorf("failed to read plan or state")
	}
	id, err := clusterId(ctx, req, resp)
	if err != nil {
		return err
	}
	desired, current := readMaintenance(planObj), readMaintenance(stateObj)

	switch {
	case desired.use && desired != current:
		hhmm := desired.startHHMM
		if len(hhmm) != 4 {
			return fmt.Errorf("maintenance_option.starting_time must be HHMM (e.g. \"0300\"), got %q", hhmm)
		}
		tflog.Info(ctx, "cluster update: set maintenance", map[string]interface{}{
			"cluster_id": id, "day": desired.dayOfWeek, "start": hhmm, "period_hour": desired.periodHour,
		})
		if err := ops.Set(ctx, id, desired.dayOfWeek, hhmm[:2], hhmm[2:], desired.periodHour); err != nil {
			return err
		}
	case !desired.use && current.use:
		tflog.Info(ctx, "cluster update: unset maintenance", map[string]interface{}{"cluster_id": id})
		if err := ops.Unset(ctx, id); err != nil {
			return err
		}
	default:
		return nil
	}
	return WaitForRunning(ctx, get, id)
}

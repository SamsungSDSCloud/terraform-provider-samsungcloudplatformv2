// Package cluster holds the DBaaS cluster logic shared by the nine database
// resources (cachestore, epas, eventstreams, mariadb, mysql, postgresql,
// searchengine, sqlserver, vertica) that needs the root client package.
//
// It lives below common/database because common/database itself cannot import
// client (client -> client/<svc> -> common/database). Only service/<svc> may
// import this package; client/* must not, or the cycle comes back.
package cluster

import (
	"context"
	"fmt"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	databaseUtils "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/database"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// StatusGetter returns the service_state of a cluster and the HTTP status of
// the lookup. Each product adapts its own GetCluster to it.
type StatusGetter func(ctx context.Context, clusterId string) (state string, httpStatus int, err error)

var (
	editing = []string{"EDITING"}
	running = []string{"RUNNING"}
)

// WaitForStatus polls the cluster until it reaches one of targetStates. A state
// outside pendingStates and targetStates is an error. A 404 is an error when
// errorOnNotFound is set, otherwise it counts as TERMINATED.
func WaitForStatus(ctx context.Context, get StatusGetter, clusterId string, pendingStates, targetStates []string, errorOnNotFound bool) error {
	tflog.Info(ctx, "cluster wait: start", map[string]interface{}{
		"cluster_id": clusterId, "pending": pendingStates, "target": targetStates,
	})
	err := client.WaitForStatus(ctx, nil, pendingStates, targetStates, func() (interface{}, string, error) {
		state, httpStatus, err := get(ctx, clusterId)
		switch {
		case httpStatus == 200:
			tflog.Debug(ctx, "cluster wait: poll", map[string]interface{}{"cluster_id": clusterId, "state": state})
			if contains(pendingStates, state) || contains(targetStates, state) {
				return state, state, nil
			}
			return nil, "", fmt.Errorf("cluster with id=%s transitioned to unexpected state: %s (waiting for %s)",
				clusterId, state, strings.Join(targetStates, ", "))
		case httpStatus == 404:
			if errorOnNotFound {
				return nil, "", fmt.Errorf("cluster with id=%s not found", clusterId)
			}
			return "TERMINATED", "TERMINATED", nil
		case err != nil:
			return nil, "", err
		}
		return state, state, nil
	}, -1, -1, -1, -1)
	if err != nil {
		tflog.Warn(ctx, "cluster wait: failed", map[string]interface{}{"cluster_id": clusterId, "error": err.Error()})
		return err
	}
	tflog.Info(ctx, "cluster wait: done", map[string]interface{}{"cluster_id": clusterId, "target": targetStates})
	return nil
}

// WaitForRunning waits for a modify request to finish (EDITING -> RUNNING).
func WaitForRunning(ctx context.Context, get StatusGetter, clusterId string) error {
	return WaitForStatus(ctx, get, clusterId, editing, running, true)
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func getString(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse, name string) (planValue, stateValue string, ok bool) {
	var p, s types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(name), &p)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(name), &s)...)
	return p.ValueString(), s.ValueString(), !resp.Diagnostics.HasError()
}

func clusterId(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) (string, error) {
	_, id, ok := getString(ctx, req, resp, "id")
	if !ok {
		return "", fmt.Errorf("failed to read plan or state")
	}
	return id, nil
}

// UpdateServiceState starts or stops the cluster (service_state).
func UpdateServiceState(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse, controller databaseUtils.ClusterLifecycleController, get StatusGetter) error {
	desiredState, currentState, ok := getString(ctx, req, resp, "service_state")
	if !ok {
		return fmt.Errorf("failed to read plan or state")
	}
	id, err := clusterId(ctx, req, resp)
	if err != nil {
		return err
	}
	if currentState == desiredState {
		return nil
	}

	// Wait out a running STOPPING/STARTING transition before sending a command.
	currentState, err = databaseUtils.WaitForSettledState(ctx, currentState, id,
		func(ctx context.Context, clusterId string, pendingStates, targetStates []string) error {
			return WaitForStatus(ctx, get, clusterId, pendingStates, targetStates, true)
		})
	if err != nil {
		return err
	}
	if currentState == desiredState {
		return nil
	}

	transition, ok := databaseUtils.GetStateTransitions(controller)[currentState][desiredState]
	if !ok || transition == nil {
		return fmt.Errorf("unsupported service_state transition: %q -> %q (allowed transitions: STOPPED->RUNNING, RUNNING->STOPPED)", currentState, desiredState)
	}
	tflog.Info(ctx, "cluster update: service_state", map[string]interface{}{"cluster_id": id, "from": currentState, "to": desiredState})
	if err := transition(ctx, id); err != nil {
		return err
	}
	return WaitForStatus(ctx, get, id, databaseUtils.GetPendingStates(currentState), []string{desiredState}, true)
}

// UpdateAllowableIpAddresses applies allowable_ip_addresses changes.
func UpdateAllowableIpAddresses(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse,
	setRules func(ctx context.Context, clusterId string, addedIPs, removedIPs []string) error, get StatusGetter) error {
	var planIPs, stateIPs types.Set
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("allowable_ip_addresses"), &planIPs)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("allowable_ip_addresses"), &stateIPs)...)
	if resp.Diagnostics.HasError() {
		return fmt.Errorf("failed to read plan or state")
	}
	id, err := clusterId(ctx, req, resp)
	if err != nil {
		return err
	}

	added, removed := databaseUtils.CompareIPAddresses(stateIPs, planIPs)
	tflog.Info(ctx, "cluster update: allowable_ip_addresses", map[string]interface{}{"cluster_id": id, "added": added, "removed": removed})
	if err := setRules(ctx, id, added, removed); err != nil {
		return err
	}
	return WaitForRunning(ctx, get, id)
}

// UpdateTags applies tags changes. serviceName and resourceType identify the
// cluster SRN (e.g. "cachestore", "cache-store").
func UpdateTags(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse, clients *client.SCPClient, serviceName, resourceType string) error {
	var tags types.Map
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("tags"), &tags)...)
	if resp.Diagnostics.HasError() {
		return fmt.Errorf("failed to read plan")
	}
	id, err := clusterId(ctx, req, resp)
	if err != nil {
		return err
	}
	tflog.Info(ctx, "cluster update: tags", map[string]interface{}{"cluster_id": id})
	_, err = tag.UpdateTags(clients, serviceName, resourceType, id, tags.Elements(), false)
	return err
}

// Delete deletes the cluster and waits until it is gone.
func Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse,
	deleteCluster func(ctx context.Context, clusterId string) error, get StatusGetter) {
	var id types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Info(ctx, "cluster delete", map[string]interface{}{"cluster_id": id.ValueString()})
	if err := deleteCluster(ctx, id.ValueString()); err != nil {
		resp.Diagnostics.AddError(
			"Error Deleting cluster",
			"Could not delete cluster, unexpected error: "+err.Error()+"\nReason: "+client.GetDetailFromError(err),
		)
		return
	}

	// A 404 while waiting means the cluster is gone (TERMINATED).
	if err := WaitForStatus(ctx, get, id.ValueString(), []string{"TERMINATING"}, []string{"TERMINATED"}, false); err != nil {
		resp.Diagnostics.AddError(
			"Error waiting for cluster deletion",
			"Could not wait for cluster deletion, unexpected error: "+err.Error(),
		)
	}
}

package filestorage

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/filestorage"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpfilestorage "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/filestorage/1.2"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
)

const ReplicationId = "replicationId"
const VolumeId = "volumeId"
const FieldName = "fieldName"
const ReplicationPolicy = "replicationPolicy"
const BackupRetentionCount = "backupRetentionCount"
const ReplicationFrequency = "replicationFrequency"
const ModifySchedule = "modify_schedule"
const Backup = "backup"
const Use = "use"

var (
	_ resource.Resource                = &fileStorageReplicationResource{}
	_ resource.ResourceWithConfigure   = &fileStorageReplicationResource{}
	_ resource.ResourceWithImportState = &fileStorageReplicationResource{}
)

func NewFileStorageReplicationResource() resource.Resource {
	return &fileStorageReplicationResource{}
}

type fileStorageReplicationResource struct {
	config  *scpsdk.Configuration
	client  *filestorage.Client
	clients *client.SCPClient
}

func (f *fileStorageReplicationResource) Configure(ctx context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	if request.ProviderData == nil {
		return
	}

	inst, ok := request.ProviderData.(client.Instance)
	if !ok {
		response.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Instance, got: %T. Please report this issue to the provider developers.", request.ProviderData),
		)

		return
	}

	f.client = inst.Client.FileStorage
	f.clients = inst.Client
}

func (f *fileStorageReplicationResource) Metadata(ctx context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_filestorage_replication"
}

func (f *fileStorageReplicationResource) Schema(ctx context.Context, request resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		Description: "Manages a File Storage Replication policy on Samsung Cloud Platform.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Description: "Name \n" +
					"  - example : 'my_volume' \n" +
					"  - maxLength: 21  \n" +
					"  - minLength: 3  \n" +
					"  - pattern: `^[a-z]([a-z0-9_]){2,20}$` \n",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"replication_frequency": schema.StringAttribute{
				Description: "Replication Frequency \n" +
					"  - example : '5min' \n" +
					"  - pattern: `^(5min|hourly|daily|weekly|monthly)$` \n",
				Required: true,
			},
			"zone": schema.StringAttribute{
				Description: "Zone \n" +
					"  - example : 'kr-west1' \n",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"volume_id": schema.StringAttribute{
				Description: "Source Volume ID \n" +
					"  - example : 'bfdbabf2-04d9-4e8b-a205-020f8e6da438' \n",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"cifs_password": schema.StringAttribute{
				Description: "Cifs Password \n" +
					"  - example : '<YOUR_CIFS_PASSWORD>' \n" +
					"  - maxLength: 20  \n" +
					"  - minLength: 6  \n" +
					"  - pattern: `^(?=.*[a-zA-Z])(?=.*\\d)(?=.*[!#&\\'*+,-.:;<=>?@^_`~/|])[a-zA-Z\\d!#&\\'*+,-.:;<=>?@^_`~/|]{6,20}$` \n",
				Optional:  true,
				WriteOnly: true,
			},
			"replication_id": schema.StringAttribute{
				Description: "Replication ID \n" +
					"  - example : 'bfdbabf2-04d9-4e8b-a205-020f8e6da438' \n",
				Computed: true,
			},
			"replication_policy": schema.StringAttribute{
				Description: "Replication Policy \n" +
					"  - example : 'use' \n" +
					"  - pattern: `^(use|paused)$` \n",
				Optional: true,
				Computed: true,
			},
			"replication_status": schema.StringAttribute{
				Description: "The current operational status of the replication (e.g., creating, error). \n" +
					"  - example : 'creating' \n",
				Computed: true,
			},
			"replication_volume_access_level": schema.StringAttribute{
				Description: "The access level of the target volume (e.g., 'ro' for read-only). \n" +
					"  - example : 'ro' \n",
				Computed: true,
			},
			"replication_volume_id": schema.StringAttribute{
				Description: "The ID of the target volume created in the destination region. \n" +
					"  - example : 'bfdbabf2-04d9-4e8b-a205-020f8e6da438' \n",
				Computed: true,
			},
			"replication_volume_name": schema.StringAttribute{
				Description: "The name of the target volume in the destination region. \n" +
					"  - example : 'my_volume' \n",
				Computed: true,
			},
			"replication_volume_zone": schema.StringAttribute{
				Description: "Target Volume Zone \n" +
					"  - example : 'kr-west1' \n",
				Computed: true,
			},
			"source_volume_access_level": schema.StringAttribute{
				Description: "The access level of the source volume. \n" +
					"  - example : 'ro' \n",
				Computed: true,
			},
			"source_volume_id": schema.StringAttribute{
				Description: "The ID of the source volume being replicated. \n" +
					"  - example : 'bfdbabf2-04d9-4e8b-a205-020f8e6da438' \n",
				Computed: true,
			},
			"source_volume_name": schema.StringAttribute{
				Description: "The name of the source volume being replicated. \n" +
					"  - example : 'my_volume' \n",
				Computed: true,
			},
			"source_volume_zone": schema.StringAttribute{
				Description: "Source Volume Zone \n" +
					"  - example : 'kr-west1' \n",
				Computed: true,
			},
			"replication_update_type": schema.StringAttribute{
				Description: "Replication Update Type \n" +
					"  - example : 'policy' \n" +
					"  - pattern: `^(policy|modify_schedule)$` \n",
				Optional: true,
			},
			"backup_retention_count": schema.Int32Attribute{
				Description: "Backup Retention Count \n" +
					"  - example : 10 \n" +
					"  - maximum : 128 \n" +
					"  - minimum : 1  \n",
				Optional: true,
				Computed: true,
				Validators: []validator.Int32{
					int32validator.Between(1, 128),
				},
				PlanModifiers: []planmodifier.Int32{
					int32planmodifier.UseStateForUnknown(),
				},
			},
			"replication_type": schema.StringAttribute{
				Description: "Replication Type \n" +
					"  - example : 'replication' \n" +
					"  - pattern: `^(replication|backup)$` \n",
				Required: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (f *fileStorageReplicationResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	// Values from plan
	var plan filestorage.ReplicationResource
	diags := request.Config.Get(ctx, &plan)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	data, err := f.client.CreateReplication(ctx, plan)
	if err != nil {
		detail := client.GetDetailFromError(err)
		response.Diagnostics.AddError(
			"Error creating replication",
			"Could not create replication, unexpected error: "+err.Error()+"\nReason: "+detail,
		)
		return
	}

	// Save the identifiers before waiting. If the wait fails, Terraform keeps this state and marks
	// the resource as tainted instead of leaving an untracked replication on the server.
	plan.ReplicationId = types.StringValue(data.ReplicationId)
	plan.ReplicationVolumeId = types.StringValue(data.ReplicationVolumeId)
	plan.ReplicationVolumeZone = types.StringValue(data.ReplicationVolumeZone)
	plan.SourceVolumeId = types.StringValue(data.SourceVolumeId)
	plan.SourceVolumeZone = types.StringValue(data.SourceVolumeZone)
	response.Diagnostics.Append(response.State.Set(ctx, plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	var params = map[string]string{
		ReplicationId: data.ReplicationId,
		VolumeId:      data.SourceVolumeId,
		FieldName:     ReplicationPolicy,
	}

	replication, err := waitForReplicationCreated(ctx, f.client, params, []string{Use})
	if err != nil {
		response.Diagnostics.AddError(
			"Error waiting for replication to complete",
			err.Error(),
		)
		return
	}

	plan = mapReplicationToPlan(replication, plan)
	plan.VolumeId = types.StringValue(replication.SourceVolumeId)
	if plan.BackupRetentionCount.IsNull() || plan.BackupRetentionCount.IsUnknown() {
		plan.BackupRetentionCount = mapBackupRetentionCount(replication, types.Int32Null())
	}
	response.Diagnostics.Append(response.State.Set(ctx, plan)...)
}

func (f *fileStorageReplicationResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state filestorage.ReplicationResource
	diags := request.State.Get(ctx, &state)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	replication, err := f.client.GetVolumeReplication(ctx, state.ReplicationId.ValueString(), state.VolumeId.ValueString())
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.AddError("Unable to Read Replication Policy", err.Error())
		return
	}
	state = mapReplicationToPlan(replication, state)
	state.BackupRetentionCount = mapBackupRetentionCount(replication, state.BackupRetentionCount)

	diags = response.State.Set(ctx, &state)
	response.Diagnostics.Append(diags...)

	if response.Diagnostics.HasError() {
		return
	}
}

func (f *fileStorageReplicationResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan, state filestorage.ReplicationResource
	diags := request.Plan.Get(ctx, &plan)
	response.Diagnostics.Append(diags...)
	diags = request.State.Get(ctx, &state)
	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}

	policy := filestorage.VolumeReplicationPolicy{
		ReplicationFrequency:  coalesceString(plan.ReplicationFrequency, state.ReplicationFrequency),
		ReplicationPolicy:     coalesceString(plan.ReplicationPolicy, state.ReplicationPolicy),
		ReplicationUpdateType: coalesceString(plan.ReplicationUpdateType, state.ReplicationUpdateType),
		BackupRetentionCount:  plan.BackupRetentionCount,
	}
	f.client.Config.Region = state.ReplicationVolumeZone.ValueString()
	err := f.client.UpdateVolumeReplication(ctx, state.ReplicationId.ValueString(), state.ReplicationVolumeId.ValueString(), policy)
	if err != nil {
		detail := client.GetDetailFromError(err)
		response.Diagnostics.AddError(
			"Error Updating Replication",
			"Could not update Replication, unexpected error: "+err.Error()+"\nReason: "+detail)
		return
	}

	var params, targetState = createUpdateParamMapAndTargetState(plan, state)

	replication, err := waitForReplicationStatus(ctx, f.client, params, []string{}, []string{targetState})
	if err != nil {
		response.Diagnostics.AddError("Error waiting for replication to complete", err.Error())
		return
	}

	if plan.ReplicationType.ValueString() == Backup && plan.ReplicationUpdateType.ValueString() == ModifySchedule && !plan.BackupRetentionCount.Equal(state.BackupRetentionCount) {
		params[FieldName] = BackupRetentionCount
		_, err = waitForReplicationStatus(ctx, f.client, params, []string{}, []string{plan.BackupRetentionCount.String()})
		if err != nil {
			response.Diagnostics.AddError("Error waiting for replication to complete", err.Error())
			return
		}
	}

	plan = mapReplicationToPlan(replication, plan)
	plan.VolumeId = types.StringValue(replication.SourceVolumeId)
	response.Diagnostics.Append(response.State.Set(ctx, plan)...)
}

func createUpdateParamMapAndTargetState(plan filestorage.ReplicationResource, state filestorage.ReplicationResource) (map[string]string, string) {
	var params = map[string]string{
		ReplicationId: state.ReplicationId.ValueString(),
		VolumeId:      state.ReplicationVolumeId.ValueString(),
	}

	if plan.ReplicationUpdateType.ValueString() == ModifySchedule {
		params[FieldName] = ReplicationFrequency
		return params, plan.ReplicationFrequency.ValueString()
	}

	params[FieldName] = ReplicationPolicy
	return params, plan.ReplicationPolicy.ValueString()
}

func coalesceString(planVal, stateVal types.String) types.String {
	if !planVal.IsNull() && !planVal.IsUnknown() {
		return planVal
	}
	return stateVal
}

func (f *fileStorageReplicationResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var err error
	var state filestorage.ReplicationResource
	diags := request.State.Get(ctx, &state)

	response.Diagnostics.Append(diags...)
	if response.Diagnostics.HasError() {
		return
	}
	// The delete API depends on the replication type, so look it up if state does not have it.
	if state.ReplicationType.ValueString() == "" || state.ReplicationVolumeId.ValueString() == "" {
		replication, err := f.client.GetVolumeReplication(ctx, state.ReplicationId.ValueString(), state.VolumeId.ValueString())
		if err != nil {
			if strings.HasPrefix(err.Error(), "404") {
				return
			}
			detail := client.GetDetailFromError(err)
			response.Diagnostics.AddError(
				"Error Delete Replication",
				"Could not read Replication before delete, unexpected error : "+err.Error()+"\nReason: "+detail)
			return
		}
		state = mapReplicationToPlan(replication, state)
	}

	f.client.Config.Region = state.ReplicationVolumeZone.ValueString()
	if state.ReplicationType.ValueString() == Backup {
		err = f.client.DeleteVolume(ctx, state.ReplicationVolumeId.ValueString())

	} else {
		err = f.client.DeleteVolumeReplication(ctx, state.ReplicationId.ValueString(), state.ReplicationVolumeId.ValueString())
	}

	if err != nil {
		detail := client.GetDetailFromError(err)
		response.Diagnostics.AddError(
			"Error Delete Replication",
			"Could not Delete Replication, unexpected error : "+err.Error()+"\nReason: "+detail)
		return
	}
}

func mapReplicationToPlan(replication *scpfilestorage.ReplicationShowResponseV1Dot2, plan filestorage.ReplicationResource) filestorage.ReplicationResource {
	plan.SourceVolumeId = types.StringValue(replication.SourceVolumeId)
	plan.SourceVolumeName = types.StringValue(replication.SourceVolumeName)
	plan.SourceVolumeZone = types.StringValue(replication.SourceVolumeZone)
	plan.SourceVolumeAccessLevel = types.StringValue(replication.SourceVolumeAccessLevel)
	plan.ReplicationVolumeId = types.StringValue(replication.ReplicationVolumeId)
	plan.ReplicationVolumeName = types.StringValue(replication.ReplicationVolumeName)
	plan.ReplicationVolumeZone = types.StringValue(replication.ReplicationVolumeZone)
	plan.ReplicationVolumeAccessLevel = types.StringValue(replication.ReplicationVolumeAccessLevel)
	plan.ReplicationFrequency = types.StringValue(replication.ReplicationFrequency)
	plan.ReplicationId = types.StringValue(replication.ReplicationId)
	plan.ReplicationPolicy = types.StringValue(replication.ReplicationPolicy)
	plan.ReplicationStatus = types.StringValue(replication.ReplicationStatus)
	plan.VolumeId = types.StringValue(replication.SourceVolumeId)

	// ImportState cannot set these, so fill them from the server only when they are missing.
	// Values from configuration are kept to stay consistent with the plan.
	if plan.ReplicationType.ValueString() == "" {
		plan.ReplicationType = types.StringValue(replication.ReplicationType)
	}
	if plan.Zone.ValueString() == "" {
		plan.Zone = types.StringValue(replication.ReplicationVolumeZone)
	}

	return plan
}

// mapBackupRetentionCount returns the server value, or current if the server does not report one.
func mapBackupRetentionCount(replication *scpfilestorage.ReplicationShowResponseV1Dot2, current types.Int32) types.Int32 {
	if v := replication.BackupRetentionCount.Get(); v != nil {
		return types.Int32Value(*v)
	}
	return current
}

// The server can answer 400 for a while right after a replication is created.
// Creation polling treats it as pending for this long before failing with the original error.
const replicationCreateGracePeriod = 5 * time.Minute

// Allows enough nil polling results to cover replicationCreateGracePeriod (the default 20 is about 3 minutes).
const replicationCreateNotFoundChecks = 40

func waitForReplicationCreated(ctx context.Context, fileStorageClient *filestorage.Client, params map[string]string, targetStates []string) (*scpfilestorage.ReplicationShowResponseV1Dot2, error) {
	var response *scpfilestorage.ReplicationShowResponseV1Dot2
	getReplication := func() (*scpfilestorage.ReplicationShowResponseV1Dot2, error) {
		replication, err := fileStorageClient.GetVolumeReplication(ctx, params[ReplicationId], params[VolumeId])
		if err == nil {
			response = replication
		}
		return replication, err
	}
	refresh := newReplicationCreateRefreshFunc(getReplication, params, replicationCreateGracePeriod, time.Now)
	_, err := newReplicationCreateStateConf(refresh, targetStates).WaitForStateContext(ctx)
	return response, err
}

// newReplicationCreateStateConf uses the same timing as client.WaitForStatus defaults,
// with a larger NotFoundChecks so that replicationCreateGracePeriod is not cut short.
// The refresh function already absorbs transient errors, so no consecutive error wrapper is needed.
func newReplicationCreateStateConf(refresh retry.StateRefreshFunc, targetStates []string) *retry.StateChangeConf {
	return &retry.StateChangeConf{
		Pending:        []string{},
		Target:         targetStates,
		Refresh:        refresh,
		Timeout:        client.DefaultTimeout,
		Delay:          2 * time.Second,
		MinTimeout:     3 * time.Second,
		NotFoundChecks: replicationCreateNotFoundChecks,
	}
}

func newReplicationCreateRefreshFunc(getReplication func() (*scpfilestorage.ReplicationShowResponseV1Dot2, error), params map[string]string, gracePeriod time.Duration, now func() time.Time) retry.StateRefreshFunc {
	var badRequestSince time.Time
	return func() (interface{}, string, error) {
		replication, err := getReplication()
		if err != nil {
			if client.IsTransientError(err) {
				return nil, "", nil
			}
			if strings.HasPrefix(err.Error(), "400") {
				if badRequestSince.IsZero() {
					badRequestSince = now()
				}
				if now().Sub(badRequestSince) < gracePeriod {
					return nil, "", nil
				}
				return nil, "", fmt.Errorf("%s (still returned after %s)\nReason: %s", err.Error(), gracePeriod, client.GetDetailFromError(err))
			}
			return nil, "", err
		}
		badRequestSince = time.Time{}
		return replication, getCurrentStatus(params, replication), nil
	}
}

func waitForReplicationStatus(ctx context.Context, fileStorageClient *filestorage.Client, params map[string]string, pendingStates []string, targetStates []string) (*scpfilestorage.ReplicationShowResponseV1Dot2, error) {
	var response *scpfilestorage.ReplicationShowResponseV1Dot2
	return response, client.WaitForStatus(ctx, nil, pendingStates, targetStates, func() (interface{}, string, error) {
		replication, err := fileStorageClient.GetVolumeReplication(ctx, params[ReplicationId], params[VolumeId])
		if err != nil {
			if client.IsTransientError(err) {
				return nil, "", nil
			}
			return nil, "", err
		}
		response = replication
		return replication, getCurrentStatus(params, replication), nil
	}, -1, -1, -1, -1)
}

func getCurrentStatus(params map[string]string, replication *scpfilestorage.ReplicationShowResponseV1Dot2) string {
	if params[FieldName] == BackupRetentionCount {
		if v := replication.BackupRetentionCount.Get(); v != nil {
			return strconv.Itoa(int(*v))
		}
		return ""
	} else if params[FieldName] == ReplicationFrequency {
		return replication.ReplicationFrequency
	} else {
		return replication.ReplicationPolicy
	}
}

func (r *fileStorageReplicationResource) ImportState(ctx context.Context,
	req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	replicationId, volumeId, name, err := parseReplicationImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("replication_id"), replicationId)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("volume_id"), volumeId)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
}

// parseReplicationImportID parses "<replication_id>,<volume_id>,<name>".
// The name is required because the server returns it with a unique suffix (replication_volume_name).
func parseReplicationImportID(id string) (string, string, string, error) {
	const format = "Import ID must be in the format: <replication_id>,<volume_id>,<name>"
	if strings.Contains(id, "/") {
		return "", "", "", fmt.Errorf("%s. The previous format <replication_id>/<volume_id> is no longer supported", format)
	}
	parts := strings.Split(id, ",")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", fmt.Errorf("%s", format)
	}
	return parts[0], parts[1], parts[2], nil
}

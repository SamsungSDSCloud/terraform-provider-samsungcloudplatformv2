package virtualserver

// SCPEQC-54893: 스키마에는 state 로 ACTIVE / SHUTOFF 가 모두 명시돼 있지만
// API 는 생성 시 ACTIVE 만 허용한다. 종전에는 Create() 안에서만 검사해서
// plan 은 멀쩡히 통과하고 apply 에서야 실패했다.
//
// ModifyPlan 이 prior state 가 없는 경우(= create)를 잡아 plan 단계에서 거부해야 한다.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/virtualserver"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// objectWithState: state 만 지정하고 나머지 속성은 전부 null 인 값.
func objectWithState(t *testing.T, s schema.Schema, state tftypes.Value) tftypes.Value {
	t.Helper()

	objType, ok := s.Type().TerraformType(context.Background()).(tftypes.Object)
	if !ok {
		t.Fatalf("서버 스키마가 object 가 아니다")
	}

	attributes := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		attributes[name] = tftypes.NewValue(attrType, nil)
	}
	attributes["state"] = state
	attributes["zone"] = tftypes.NewValue(tftypes.String, "kr-west1-a")

	return tftypes.NewValue(objType, attributes)
}

// modifyPlanOnCreate: prior state 가 없는(=create) 상황으로 ModifyPlan 을 돌린다.
func modifyPlanOnCreate(t *testing.T, planState tftypes.Value) resource.ModifyPlanResponse {
	t.Helper()

	ctx := context.Background()
	s := serverSchema(t)

	plan := tfsdk.Plan{Schema: s, Raw: objectWithState(t, s, planState)}

	req := resource.ModifyPlanRequest{
		Plan: plan,
		// Raw 를 비워두면 IsNull() 이 true 라서 create 로 취급된다.
		State: tfsdk.State{Schema: s},
	}
	resp := resource.ModifyPlanResponse{Plan: plan}

	(&virtualServerServerResource{}).ModifyPlan(ctx, req, &resp)
	return resp
}

// 생성 시 SHUTOFF 는 plan 단계에서 거부돼야 한다. apply 까지 가면 안 된다.
func TestModifyPlan_CreateWithShutoffIsRejected(t *testing.T) {
	resp := modifyPlanOnCreate(t, tftypes.NewValue(tftypes.String, ServerStateShutoff))

	if !resp.Diagnostics.HasError() {
		t.Fatalf("state=%s 로 생성하는 plan 이 통과했다. plan 단계에서 막아야 한다", ServerStateShutoff)
	}

	if !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), ServerStateActive) {
		t.Errorf("에러 메시지가 %s 만 허용된다는 걸 알려주지 않는다: %s",
			ServerStateActive, resp.Diagnostics.Errors()[0].Detail())
	}
}

// ACTIVE 는 정상 통과해야 한다.
func TestModifyPlan_CreateWithActiveIsAllowed(t *testing.T) {
	resp := modifyPlanOnCreate(t, tftypes.NewValue(tftypes.String, ServerStateActive))

	if resp.Diagnostics.HasError() {
		t.Fatalf("state=%s 로 생성하는 plan 이 막혔다: %v", ServerStateActive, resp.Diagnostics)
	}
}

// state 를 config 에 쓰지 않은 경우(null)도 통과해야 한다.
func TestModifyPlan_CreateWithoutStateIsAllowed(t *testing.T) {
	resp := modifyPlanOnCreate(t, tftypes.NewValue(tftypes.String, nil))

	if resp.Diagnostics.HasError() {
		t.Fatalf("state 를 지정하지 않은 plan 이 막혔다: %v", resp.Diagnostics)
	}
}

// 아직 값이 정해지지 않은 경우(unknown)는 판단할 수 없으므로 통과시켜야 한다.
func TestModifyPlan_CreateWithUnknownStateIsAllowed(t *testing.T) {
	resp := modifyPlanOnCreate(t, tftypes.NewValue(tftypes.String, tftypes.UnknownValue))

	if resp.Diagnostics.HasError() {
		t.Fatalf("state 가 unknown 인 plan 이 막혔다: %v", resp.Diagnostics)
	}
}

// ---------------------------------------------------------------------------
// GPU Server Deallocate / Reallocate — unit test:
//   - transition map (ACTIVE/SHUTOFF → DEALLOCATED, DEALLOCATED → ACTIVE) 이
//     올바른 API 를 호출하는지,
//   - 미정의 transition(예: ERROR → ACTIVE)에서 panic 없이 오류를 반환하는지,
//   - GetCodeDetailFromError 가 errors[] 가 여러 개인 경우와 래핑된(wrapped)
//     오류에서도 code·detail 를 추출하는지.
// ---------------------------------------------------------------------------

// objectWithStateAndId: state 와 id 만 지정하고 나머지 속성은 null.
func objectWithStateAndId(t *testing.T, s schema.Schema, stateVal, id string) tftypes.Value {
	t.Helper()

	objType, ok := s.Type().TerraformType(context.Background()).(tftypes.Object)
	if !ok {
		t.Fatalf("서버 스키마가 object 가 아니다")
	}

	attributes := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		attributes[name] = tftypes.NewValue(attrType, nil)
	}
	attributes["state"] = tftypes.NewValue(tftypes.String, stateVal)
	attributes["id"] = tftypes.NewValue(tftypes.String, id)

	return tftypes.NewValue(objType, attributes)
}

const testServerID = "11111111-2222-3333-4444-555555555555"

// mockServerConfig: httptest 서버 URL 을 Endpoint 로 사용하는 scpsdk.Configuration.
// SetupRequestHeader 가 HMAC 서명을 계산하므로 Credentials 는 더미 값으로 채워야 한다.
func mockServerConfig(t *testing.T, ts *httptest.Server) *scpsdk.Configuration {
	t.Helper()
	return &scpsdk.Configuration{
		Endpoint:        ts.URL,
		AllowSDKVersion: []string{"v1.6"},
		ServiceType:     "virtualserver",
		Credentials: &scpsdk.Credentials{
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
		},
	}
}

// mockServerJSON: GET /v1/servers/{id} 응답.
// SDK 1.6 는 required properties(account_id, created_at, ...) 를 검증하므로
// 모든 필드를 채워줘야 한다.
func mockServerJSON(id, state string) string {
	return fmt.Sprintf(`{
		"account_id": "test-account",
		"created_at": "2026-01-01T00:00:00Z",
		"created_by": "test-user",
		"disk_config": "manual",
		"id": %q,
		"locked": false,
		"metadata": {},
		"modified_at": "2026-01-01T00:00:00Z",
		"name": "test-server",
		"server_type": {"disk": 100, "ephemeral": 0, "extra_specs": {}, "name": "g1av16a1", "ram": 65536, "swap": 0, "vcpus": 16},
		"state": %q,
		"volumes": [],
		"zone": "kr-west1-z"
	}`, id, state)
}

// newMockServer: Virtual Server API 를 흉내 내는 mock 서버.
// - POST /v1/servers/{id}/... 요청은 200 OK 로 응답하고 (method, path) 를 기록한다.
// - GET /v1/servers/{id} 요청은 state=goalState 인 서버를 반환한다.
// - GET / (version check) 은 v1.6 을 반환한다.
func newMockServer(t *testing.T, goalState string) (*httptest.Server, *[]string) {
	t.Helper()

	var calls []string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/":
			fmt.Fprint(w, `{"versions":[{"id":"v1.6","status":"CURRENT"}]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/servers/"+testServerID:
			fmt.Fprint(w, mockServerJSON(testServerID, goalState))
		default:
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{}`)
		}
	}))
	t.Cleanup(ts.Close)

	return ts, &calls
}

// runStateTransition: mock 서버에 연결된 리소스로 handlerUpdateServerState 를 실행한다.
func runStateTransition(t *testing.T, currentState, desiredState string) []string {
	t.Helper()

	ts, calls := newMockServer(t, desiredState)
	config := mockServerConfig(t, ts)
	r := &virtualServerServerResource{
		config: config,
		client: virtualserver.NewClient(config),
	}

	s := serverSchema(t)
	plan := tfsdk.Plan{Schema: s, Raw: objectWithStateAndId(t, s, desiredState, testServerID)}
	priorState := tfsdk.State{Schema: s, Raw: objectWithStateAndId(t, s, currentState, testServerID)}

	req := resource.UpdateRequest{Plan: plan, State: priorState}
	resp := &resource.UpdateResponse{State: priorState}

	if err := r.handlerUpdateServerState(context.Background(), req, resp); err != nil {
		t.Fatalf("transition %s → %s 실패: %v", currentState, desiredState, err)
	}

	return *calls
}

// assertActionCalled: calls 목록에 POST /v1/servers/{id}/{action} 이 정확히 한 번 포함됐는지 확인한다.
func assertActionCalled(t *testing.T, calls []string, action string) {
	t.Helper()

	want := "POST /v1/servers/" + testServerID + "/" + action
	count := 0
	for _, c := range calls {
		if c == want {
			count++
		}
	}
	if count != 1 {
		t.Errorf("%s 호출 횟수 = %d (기대: 1), 전체 호출: %v", want, count, calls)
	}
}

// transition map 에 DEALLOCATED 조합이 모두 정의되어 있어야 한다.
func TestGetStateTransitions_DeallocateReallocateDefined(t *testing.T) {
	transitions := (&virtualServerServerResource{}).getStateTransitions()

	cases := [][2]string{
		{ServerStateActive, ServerStateDeallocated},
		{ServerStateShutoff, ServerStateDeallocated},
		{ServerStateDeallocated, ServerStateActive},
	}
	for _, c := range cases {
		if transitions[c[0]][c[1]] == nil {
			t.Errorf("transition %s → %s 가 정의되어 있지 않다", c[0], c[1])
		}
	}
}

// ACTIVE → DEALLOCATED 는 POST /v1/servers/{id}/deallocate 를 호출해야 한다.
func TestTransition_ActiveToDeallocatedCallsDeallocateAPI(t *testing.T) {
	calls := runStateTransition(t, ServerStateActive, ServerStateDeallocated)
	assertActionCalled(t, calls, "deallocate")
}

// SHUTOFF → DEALLOCATED 도 POST /v1/servers/{id}/deallocate 를 호출해야 한다.
func TestTransition_ShutoffToDeallocatedCallsDeallocateAPI(t *testing.T) {
	calls := runStateTransition(t, ServerStateShutoff, ServerStateDeallocated)
	assertActionCalled(t, calls, "deallocate")
}

// DEALLOCATED → ACTIVE 는 POST /v1/servers/{id}/reallocate 를 호출해야 한다.
func TestTransition_DeallocatedToActiveCallsReallocateAPI(t *testing.T) {
	calls := runStateTransition(t, ServerStateDeallocated, ServerStateActive)
	assertActionCalled(t, calls, "reallocate")
}

// ACTIVE → SHUTOFF 는 POST /v1/servers/{id}/stop 를 호출해야 한다.
func TestTransition_ActiveToShutoffCallsStopAPI(t *testing.T) {
	calls := runStateTransition(t, ServerStateActive, ServerStateShutoff)
	assertActionCalled(t, calls, "stop")
}

// SHUTOFF → ACTIVE 는 POST /v1/servers/{id}/start 를 호출해야 한다.
func TestTransition_ShutoffToActiveCallsStartAPI(t *testing.T) {
	calls := runStateTransition(t, ServerStateShutoff, ServerStateActive)
	assertActionCalled(t, calls, "start")
}

// 정의되지 않은 transition(예: ERROR → ACTIVE)은 nil 함수 호출(panic)이 아니라
// 명확한 오류를 반환해야 한다.
func TestHandlerUpdateServerState_UndefinedTransitionReturnsErrorWithoutPanic(t *testing.T) {
	ctx := context.Background()
	s := serverSchema(t)

	plan := tfsdk.Plan{Schema: s, Raw: objectWithState(t, s, tftypes.NewValue(tftypes.String, ServerStateActive))}
	priorState := tfsdk.State{Schema: s, Raw: objectWithState(t, s, tftypes.NewValue(tftypes.String, "ERROR"))}

	req := resource.UpdateRequest{Plan: plan, State: priorState}
	resp := &resource.UpdateResponse{State: priorState}

	err := (&virtualServerServerResource{}).handlerUpdateServerState(ctx, req, resp)

	if err == nil {
		t.Fatalf("정의되지 않은 transition(ERROR → %s)에서 오류가 반환되지 않았다", ServerStateActive)
	}
	if !strings.Contains(err.Error(), "unsupported state transition") {
		t.Errorf("오류 메시지가 unsupported transition 을 알려주지 않는다: %s", err.Error())
	}
}

// errors[] 에 여러 항목이 있으면 각 항목의 [code] detail 를 ", " 로 이어 붙여
// 모두 추출해야 한다.
func TestGetCodeDetailFromError_MultipleErrors(t *testing.T) {
	body := `{"errors":[
		{"status":409,"code":"VirtualServer.InvalidVirtualServerState.Locked","title":"InvalidVirtualServerState","detail":"Deallocate is impossible when gpu_server state is locked.","links":[]},
		{"status":409,"code":"VirtualServer.InvalidOperation.GpuSpotServer","title":"InvalidOperation","detail":"Deallocate is impossible for Spot type GPU servers.","links":[]}
	]}`

	err := &scpsdk.GenericOpenAPIError{
		ResponseBody:   []byte(body),
		ErrorMessage:   "409 Conflict",
	}

	got := client.GetCodeDetailFromError(err)
	want := "[VirtualServer.InvalidVirtualServerState.Locked] Deallocate is impossible when gpu_server state is locked., " +
		"[VirtualServer.InvalidOperation.GpuSpotServer] Deallocate is impossible for Spot type GPU servers."
	if got != want {
		t.Errorf("GetCodeDetailFromError(multiple errors) = %q, want %q", got, want)
	}
}

// 래핑된 오류(fmt.Errorf("%w") 로 여러 겹 감긴 GenericOpenAPIError)에서도
// errors.As 를 통해 code·detail 를 추출해야 한다.
func TestGetCodeDetailFromError_WrappedError(t *testing.T) {
	body := `{"errors":[
		{"status":409,"code":"VirtualServer.InvalidOperation.AutoScalingGroup","title":"InvalidOperation","detail":"Deallocate is impossible when Virtual Server was created from Auto-Scaling-Group.","links":[]}
	]}`

	inner := &scpsdk.GenericOpenAPIError{
		ResponseBody:   []byte(body),
		ErrorMessage:   "409 Conflict",
	}
	// handlerUpdateServerState 와 같은 방식의 2중 래핑.
	err := fmt.Errorf("deallocate server %s: %w", testServerID, fmt.Errorf("409 Conflict: %w", inner))

	got := client.GetCodeDetailFromError(err)
	want := "[VirtualServer.InvalidOperation.AutoScalingGroup] Deallocate is impossible when Virtual Server was created from Auto-Scaling-Group."
	if got != want {
		t.Errorf("GetCodeDetailFromError(wrapped) = %q, want %q", got, want)
	}
}

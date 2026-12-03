package kms

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/kms"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	kms1d5 "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/kms/1.5"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const rollbackKeyID = "key-1"

type rollbackCase struct {
	name             string
	cancelPolling    bool
	rejectActivation bool
	rejectRestore    bool
	wantRemote       string
	wantTransitions  []string
	wantErrors       int
}

// Exercise Update itself: rollback must be registered before activation polling.
func TestUpdateRestoresStoppedKeyAfterActivationFailure(t *testing.T) {
	cases := []rollbackCase{
		{name: "poll failure", wantRemote: keyStateStop, wantTransitions: []string{keyStateActive, keyStateStop}, wantErrors: 1},
		{name: "canceled polling", cancelPolling: true, wantRemote: keyStateStop, wantTransitions: []string{keyStateActive, keyStateStop}, wantErrors: 1},
		{name: "activation rejected", rejectActivation: true, wantRemote: keyStateStop, wantTransitions: []string{keyStateActive}, wantErrors: 1},
		{name: "restore rejected", rejectRestore: true, wantRemote: keyStateActive, wantTransitions: []string{keyStateActive, keyStateStop}, wantErrors: 2},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) { runRollbackCase(t, testCase) })
	}
}

type rollbackServer struct {
	mu          sync.Mutex
	t           *testing.T
	testCase    rollbackCase
	cancel      context.CancelFunc
	remote      string
	transitions []string
	failedPoll  bool
}

func (s *rollbackServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case req.Method == http.MethodPut && strings.HasSuffix(req.URL.Path, "/state"):
		s.changeState(w, req)
	case req.Method == http.MethodGet && req.URL.Path == "/v1/kms/transit/"+rollbackKeyID:
		s.showKey(w)
	default:
		s.t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}
}

func (s *rollbackServer) changeState(w http.ResponseWriter, req *http.Request) {
	var body struct {
		State string `json:"state"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		s.t.Error(err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.transitions = append(s.transitions, body.State)
	rejected := (body.State == keyStateActive && s.testCase.rejectActivation) || (body.State == keyStateStop && s.testCase.rejectRestore)
	if rejected {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"errors":[{"detail":"injected state rejection"}]}`))
		return
	}
	s.remote = body.State
	_ = json.NewEncoder(w).Encode(kms1d5.KeyShowResponse{Key: kms1d5.Key{Id: rollbackKeyID}})
}

func (s *rollbackServer) showKey(w http.ResponseWriter) {
	if s.remote == keyStateActive && !s.failedPoll {
		s.failedPoll = true
		if s.testCase.cancelPolling {
			s.cancel()
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"errors":[{"detail":"injected polling failure"}]}`))
		return
	}
	current := s.remote
	_ = json.NewEncoder(w).Encode(kms1d5.KeyShowResponseIncludePrivateAclAndSrnV1Dot4{Key: kms1d5.KeyIncludePrivateAclAndSrnV1Dot4{
		Id: rollbackKeyID, State: *kms1d5.NewNullableString(&current),
	}})
}

func runRollbackCase(t *testing.T, testCase rollbackCase) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fixture := &rollbackServer{t: t, testCase: testCase, cancel: cancel, remote: keyStateStop}
	server := httptest.NewServer(fixture)
	defer server.Close()
	r := &kmsKey{client: kms.NewClient(&scpsdk.Configuration{
		Endpoint: server.URL, AllowSDKVersion: []string{"v1.5"}, DisableVersionCheck: true,
		Credentials: &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"},
		HTTPClient:  server.Client(), DefaultHeader: map[string]string{},
	})}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	state := keyModel("tftestrollback", keyStateStop)
	plan := state
	plan.AutoRotate, plan.RotateCycle = types.StringValue("Y"), types.Int32Value(30)
	req := resource.UpdateRequest{State: tfsdk.State{Schema: schema.Schema}, Plan: tfsdk.Plan{Schema: schema.Schema}}
	if d := req.State.Set(ctx, state); d.HasError() {
		t.Fatal(d)
	}
	if d := req.Plan.Set(ctx, plan); d.HasError() {
		t.Fatal(d)
	}
	resp := resource.UpdateResponse{State: req.State}
	r.Update(ctx, req, &resp)
	fixture.assertResult(t, resp)
}

func (s *rollbackServer) assertResult(t *testing.T, resp resource.UpdateResponse) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(resp.Diagnostics.Errors()) < s.testCase.wantErrors {
		t.Fatalf("injected failure diagnostics=%v; want at least %d errors", resp.Diagnostics, s.testCase.wantErrors)
	}
	if s.remote != s.testCase.wantRemote || !reflect.DeepEqual(s.transitions, s.testCase.wantTransitions) {
		t.Fatalf("remote=%s transitions=%v; want remote=%s transitions=%v; diagnostics=%v", s.remote, s.transitions, s.testCase.wantRemote, s.testCase.wantTransitions, resp.Diagnostics)
	}
}

package queueservice

// Wrapper unit tests. They assert the requests (method, path, headers, body) received by an httptest fake server.
// The setup idiom follows newMockedResource in service/virtualserver/server_import_test.go.

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
)

const testQueueId = "0123456789abcdef0123456789abcdef"

type recorded struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	Body   []byte
}

type fakeServer struct {
	mu       sync.Mutex
	requests []recorded
	status   int
	body     string
}

func (f *fakeServer) last(t *testing.T) recorded {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("the fake server received no request")
	}
	return f.requests[len(f.requests)-1]
}

// queuePath returns the path of testQueueId followed by suffix.
func queuePath(suffix string) string {
	return "/v1/queues/" + testQueueId + suffix
}

// expectRequest fails unless r is method path.
func expectRequest(t *testing.T, r recorded, method, path string) {
	t.Helper()
	if r.Method != method || r.Path != path {
		t.Fatalf("request = %s %s, want %s %s", r.Method, r.Path, method, path)
	}
}

// newTestClient: a server that records every request and answers with the given status/body, and a Client pointing at it.
func newTestClient(t *testing.T, status int, body string) (*Client, *fakeServer) {
	t.Helper()
	f := &fakeServer{status: status, body: body}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.requests = append(f.requests, recorded{
			Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: b,
		})
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(f.status)
		if f.body != "" {
			_, _ = w.Write([]byte(f.body))
		}
	}))
	t.Cleanup(srv.Close)

	cfg := &scpsdk.Configuration{
		Endpoint:            srv.URL,
		AllowSDKVersion:     []string{"v1.3"},
		DisableVersionCheck: true,
		AccountId:           "acc",
		Region:              "kr-west1",
		DefaultRegion:       "kr-west1",
		ServiceType:         ServiceType,
		Credentials:         &scpsdk.Credentials{AccessKey: "ak", SecretKey: "sk"},
		DefaultHeader:       map[string]string{},
		HTTPClient:          srv.Client(),
	}
	return NewClient(cfg), f
}

func decodeBody(t *testing.T, b []byte) map[string]json.RawMessage {
	t.Helper()
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("body decode failed: %v (body=%s)", err, string(b))
	}
	return m
}

func i64(v int64) *int64   { return &v }
func str(v string) *string { return &v }
func boolp(v bool) *bool   { return &v }

func baseConfig() QueueConfigParams {
	return QueueConfigParams{MessageSize: 256, MessageRetentionPeriod: 4, MessageRetentionPeriodUnit: "day"}
}

// ── Required tests ──────────────────────────────────────────────

func TestUpdateQueueConfig_ClearRedriveSendsNull(t *testing.T) {
	c, f := newTestClient(t, 200, `{"id":"`+testQueueId+`","name":"q"}`)
	p := baseConfig()
	p.ClearRedrivePolicy = true
	if err := c.UpdateQueueConfig(context.Background(), testQueueId, p); err != nil {
		t.Fatalf("UpdateQueueConfig: %v", err)
	}
	r := f.last(t)
	expectRequest(t, r, http.MethodPut, queuePath("/config"))
	m := decodeBody(t, r.Body)
	raw, ok := m["redrive_policy"]
	if !ok {
		t.Fatalf("redrive_policy key is missing (dropped by omitempty): %s", string(r.Body))
	}
	if string(raw) != "null" {
		t.Fatalf(`redrive_policy = %s, want null`, string(raw))
	}
}

func TestUpdateQueueConfig_OmitRedriveWhenNil(t *testing.T) {
	c, f := newTestClient(t, 200, `{"id":"`+testQueueId+`","name":"q"}`)
	if err := c.UpdateQueueConfig(context.Background(), testQueueId, baseConfig()); err != nil {
		t.Fatalf("UpdateQueueConfig: %v", err)
	}
	m := decodeBody(t, f.last(t).Body)
	for _, k := range []string{"redrive_policy", "redrive_allow_policy", "encryption", "visibility_timeout",
		"visibility_timeout_unit", "delivery_delay", "delivery_delay_unit", "receive_message_wait_time_seconds",
		"data_key_reuse_period", "data_key_reuse_period_unit"} {
		if v, ok := m[k]; ok {
			t.Errorf("%s should be omitted but was sent as %s", k, string(v))
		}
	}
	for k, want := range map[string]string{"message_size": "256", "message_retention_period": "4", "message_retention_period_unit": `"day"`} {
		if string(m[k]) != want {
			t.Errorf("%s = %s, want %s", k, string(m[k]), want)
		}
	}
}

func TestGetQueue_404ReturnsStatus(t *testing.T) {
	c, _ := newTestClient(t, 404, `{"errors":[{"code":"scp-queueservice.resource-not-found"}]}`)
	resp, status, err := c.GetQueue(context.Background(), testQueueId)
	if err == nil {
		t.Fatal("err is nil for a 404")
	}
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", status)
	}
	_ = resp
}

func TestCreateQueue_SendsVersionHeader(t *testing.T) {
	c, f := newTestClient(t, 201, `{"id":"`+testQueueId+`","messages":"","state":"ACTIVE"}`)
	_, err := c.CreateQueue(context.Background(), QueueCreateParams{
		Name: "q1", MessageSize: 256, MessageRetentionPeriod: 4, MessageRetentionPeriodUnit: "day",
	})
	if err != nil {
		t.Fatalf("CreateQueue: %v", err)
	}
	r := f.last(t)
	if got := r.Header.Get("Scp-Api-Version"); got != "queueservice 1.3" {
		t.Fatalf("Scp-Api-Version = %q, want %q", got, "queueservice 1.3")
	}
	expectRequest(t, r, http.MethodPost, "/v1/queues")
}

// ── Additional tests ──────────────────────────────────────────────────

func TestCreateQueue_MapsAllFields(t *testing.T) {
	c, f := newTestClient(t, 201, `{"id":"`+testQueueId+`","messages":"","state":"ACTIVE"}`)
	resp, err := c.CreateQueue(context.Background(), QueueCreateParams{
		Name:                          "q1.fifo",
		Description:                   str("d"),
		MessageSize:                   128,
		MessageRetentionPeriod:        60,
		MessageRetentionPeriodUnit:    "second",
		Encryption:                    &QueueEncryptionParams{Id: "kid", Name: "kname"},
		DataKeyReusePeriod:            i64(5),
		DataKeyReusePeriodUnit:        str("minute"),
		ContentBasedDeduplication:     boolp(true),
		DeduplicationScope:            str("MessageGroup"),
		VisibilityTimeout:             i64(30),
		VisibilityTimeoutUnit:         str("second"),
		DeliveryDelay:                 i64(1),
		DeliveryDelayUnit:             str("minute"),
		ReceiveMessageWaitTimeSeconds: i64(20),
		RedrivePolicy:                 &QueueRedrivePolicyParams{DeadLetterTargetSrn: "srn:dlq", MaxReceiveCount: i64(3)},
		RedriveAllowPolicy:            &QueueRedriveAllowPolicyParams{RedrivePermission: "byQueue", SourceQueueSrns: []string{"srn:a"}},
		Tags:                          map[string]string{"k": "v"},
	})
	if err != nil {
		t.Fatalf("CreateQueue: %v", err)
	}
	if resp == nil || resp.Id != testQueueId {
		t.Fatalf("resp = %+v", resp)
	}
	m := decodeBody(t, f.last(t).Body)
	want := map[string]string{
		"name":                              `"q1.fifo"`,
		"description":                       `"d"`,
		"message_size":                      `128`,
		"message_retention_period":          `60`,
		"message_retention_period_unit":     `"second"`,
		"encryption":                        `{"id":"kid","name":"kname"}`,
		"data_key_reuse_period":             `5`,
		"data_key_reuse_period_unit":        `"minute"`,
		"content_based_deduplication":       `true`,
		"deduplication_scope":               `"MessageGroup"`,
		"visibility_timeout":                `30`,
		"visibility_timeout_unit":           `"second"`,
		"delivery_delay":                    `1`,
		"delivery_delay_unit":               `"minute"`,
		"receive_message_wait_time_seconds": `20`,
		"redrive_policy":                    `{"dead_letter_target_srn":"srn:dlq","max_receive_count":3}`,
		"redrive_allow_policy":              `{"redrive_permission":"byQueue","source_queue_srns":["srn:a"]}`,
		"tags":                              `[{"key":"k","value":"v"}]`,
	}
	for k, w := range want {
		if string(m[k]) != w {
			t.Errorf("%s = %s, want %s", k, string(m[k]), w)
		}
	}
	if len(m) != len(want) {
		t.Errorf("key count = %d, want %d (body=%s)", len(m), len(want), f.last(t).Body)
	}
}

func TestCreateQueue_OmitsUnsetOptionals(t *testing.T) {
	c, f := newTestClient(t, 201, `{"id":"`+testQueueId+`","messages":"","state":"ACTIVE"}`)
	_, err := c.CreateQueue(context.Background(), QueueCreateParams{
		Name: "q1", MessageSize: 256, MessageRetentionPeriod: 4, MessageRetentionPeriodUnit: "day",
	})
	if err != nil {
		t.Fatalf("CreateQueue: %v", err)
	}
	m := decodeBody(t, f.last(t).Body)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if got := strings.Join(keys, ","); got != "message_retention_period,message_retention_period_unit,message_size,name" {
		t.Fatalf("sent keys = %s", got)
	}
}

func TestCreateQueue_RedrivePolicyWithoutMaxReceiveCountOmitsIt(t *testing.T) {
	c, f := newTestClient(t, 201, `{"id":"`+testQueueId+`","messages":"","state":"ACTIVE"}`)
	_, err := c.CreateQueue(context.Background(), QueueCreateParams{
		Name: "q1", MessageSize: 256, MessageRetentionPeriod: 4, MessageRetentionPeriodUnit: "day",
		RedrivePolicy: &QueueRedrivePolicyParams{DeadLetterTargetSrn: "srn:dlq"},
	})
	if err != nil {
		t.Fatalf("CreateQueue: %v", err)
	}
	m := decodeBody(t, f.last(t).Body)
	if got := string(m["redrive_policy"]); got != `{"dead_letter_target_srn":"srn:dlq"}` {
		t.Fatalf("redrive_policy = %s", got)
	}
}

func TestCreateQueue_InvalidEnumReturnsErrorWithoutRequest(t *testing.T) {
	c, f := newTestClient(t, 201, `{}`)
	_, err := c.CreateQueue(context.Background(), QueueCreateParams{
		Name: "q1", MessageSize: 256, MessageRetentionPeriod: 4, MessageRetentionPeriodUnit: "week",
	})
	if err == nil {
		t.Fatal("err is nil for an invalid unit")
	}
	if len(f.requests) != 0 {
		t.Fatalf("a request was sent despite validation failure: %d", len(f.requests))
	}
}

func TestCreateQueue_Int32OverflowReturnsError(t *testing.T) {
	c, f := newTestClient(t, 201, `{}`)
	_, err := c.CreateQueue(context.Background(), QueueCreateParams{
		Name: "q1", MessageSize: math.MaxInt32 + 1, MessageRetentionPeriod: 4, MessageRetentionPeriodUnit: "day",
	})
	if err == nil || !strings.Contains(err.Error(), "message_size") {
		t.Fatalf("err = %v, want message_size range error", err)
	}
	if len(f.requests) != 0 {
		t.Fatal("a request was sent despite validation failure")
	}
}

func TestUpdateQueueConfig_SendsAllValues(t *testing.T) {
	c, f := newTestClient(t, 200, `{"id":"`+testQueueId+`","name":"q"}`)
	p := baseConfig()
	p.Encryption = &QueueEncryptionParams{Id: "kid", Name: "kname"}
	p.DataKeyReusePeriod = i64(1)
	p.DataKeyReusePeriodUnit = str("hour")
	p.VisibilityTimeout = i64(2)
	p.VisibilityTimeoutUnit = str("minute")
	p.DeliveryDelay = i64(0)
	p.DeliveryDelayUnit = str("second")
	p.ReceiveMessageWaitTimeSeconds = i64(0)
	p.RedrivePolicy = &QueueRedrivePolicyParams{DeadLetterTargetSrn: "srn:dlq", MaxReceiveCount: i64(10)}
	p.RedriveAllowPolicy = &QueueRedriveAllowPolicyParams{RedrivePermission: "denyAll"}
	if err := c.UpdateQueueConfig(context.Background(), testQueueId, p); err != nil {
		t.Fatalf("UpdateQueueConfig: %v", err)
	}
	m := decodeBody(t, f.last(t).Body)
	want := map[string]string{
		"message_size":                      `256`,
		"message_retention_period":          `4`,
		"message_retention_period_unit":     `"day"`,
		"encryption":                        `{"id":"kid","name":"kname"}`,
		"data_key_reuse_period":             `1`,
		"data_key_reuse_period_unit":        `"hour"`,
		"visibility_timeout":                `2`,
		"visibility_timeout_unit":           `"minute"`,
		"delivery_delay":                    `0`,
		"delivery_delay_unit":               `"second"`,
		"receive_message_wait_time_seconds": `0`,
		"redrive_policy":                    `{"dead_letter_target_srn":"srn:dlq","max_receive_count":10}`,
		"redrive_allow_policy":              `{"redrive_permission":"denyAll"}`,
	}
	for k, w := range want {
		if string(m[k]) != w {
			t.Errorf("%s = %s, want %s", k, string(m[k]), w)
		}
	}
	if len(m) != len(want) {
		t.Errorf("key count = %d, want %d", len(m), len(want))
	}
}

func TestUpdateQueueConfig_ClearAndValueConflict(t *testing.T) {
	c, f := newTestClient(t, 200, `{}`)
	p := baseConfig()
	p.ClearRedrivePolicy = true
	p.RedrivePolicy = &QueueRedrivePolicyParams{DeadLetterTargetSrn: "srn:dlq"}
	if err := c.UpdateQueueConfig(context.Background(), testQueueId, p); err == nil {
		t.Fatal("err is nil when ClearRedrivePolicy and RedrivePolicy are both set")
	}
	if len(f.requests) != 0 {
		t.Fatal("a request was sent despite validation failure")
	}
}

func TestUpdateQueueConfig_ErrorStatusReturnsError(t *testing.T) {
	c, _ := newTestClient(t, 400, `{"errors":[{"code":"scp-queueservice.bad-request"}]}`)
	if err := c.UpdateQueueConfig(context.Background(), testQueueId, baseConfig()); err == nil {
		t.Fatal("err is nil for a 400")
	}
}

func TestGetQueue_OKReturnsModel(t *testing.T) {
	body := `{"id":"` + testQueueId + `","name":"q","account_id":"acc","type":"Basic","state":"ACTIVE",
	"message_size":256,"message_retention_period":4,"message_retention_period_unit":"day",
	"content_based_deduplication":false,"number_wait_messages":0,"privatelink_service_id":"pl",
	"created_at":"2026-10-06T00:00:00Z","created_by":"u","modified_at":"2026-10-06T00:00:00Z","modified_by":"u",
	"redrive_policy":{"dead_letter_target_srn":"","max_receive_count":0},
	"redrive_allow_policy":{"redrive_permission":"denyAll","source_queue_srns":[]}}`
	c, f := newTestClient(t, 200, body)
	resp, status, err := c.GetQueue(context.Background(), testQueueId)
	if err != nil || status != 200 {
		t.Fatalf("GetQueue: status=%d err=%v", status, err)
	}
	if resp.Id != testQueueId || resp.MessageSize != 256 || resp.RedriveAllowPolicy.RedrivePermission != "denyAll" {
		t.Fatalf("resp = %+v", resp)
	}
	r := f.last(t)
	expectRequest(t, r, http.MethodGet, queuePath(""))
}

func TestGetQueueAttributes_SendsQuery(t *testing.T) {
	c, f := newTestClient(t, 200, `{"queue_url":"https://e/acc/q","attributes":{"queue_srn":"srn:q"}}`)
	resp, status, err := c.GetQueueAttributes(context.Background(), testQueueId, "q")
	if err != nil || status != 200 {
		t.Fatalf("GetQueueAttributes: status=%d err=%v", status, err)
	}
	if resp.QueueUrl != "https://e/acc/q" || resp.Attributes.GetQueueSrn() != "srn:q" {
		t.Fatalf("resp = %+v", resp)
	}
	r := f.last(t)
	if r.Path != queuePath("/attributes") {
		t.Fatalf("path = %s", r.Path)
	}
	if !strings.Contains(r.Query, "attributes=All") || !strings.Contains(r.Query, "name=q") {
		t.Fatalf("query = %s", r.Query)
	}
}

func TestGetQueueAttributes_EmptyNameFallsBackToId(t *testing.T) {
	c, f := newTestClient(t, 200, `{"queue_url":"u","attributes":{}}`)
	if _, _, err := c.GetQueueAttributes(context.Background(), testQueueId, ""); err != nil {
		t.Fatalf("GetQueueAttributes: %v", err)
	}
	if q := f.last(t).Query; !strings.Contains(q, "name="+testQueueId) {
		t.Fatalf("query = %s", q)
	}
}

func TestGetQueueAttributes_404ReturnsStatus(t *testing.T) {
	c, _ := newTestClient(t, 404, `{"errors":[]}`)
	_, status, err := c.GetQueueAttributes(context.Background(), testQueueId, "q")
	if err == nil || status != 404 {
		t.Fatalf("status=%d err=%v", status, err)
	}
}

func TestUpdateQueueDescription_SendsBody(t *testing.T) {
	c, f := newTestClient(t, 200, `{"id":"`+testQueueId+`"}`)
	if err := c.UpdateQueueDescription(context.Background(), testQueueId, ""); err != nil {
		t.Fatalf("UpdateQueueDescription: %v", err)
	}
	r := f.last(t)
	expectRequest(t, r, http.MethodPut, queuePath("/description"))
	if got := string(decodeBody(t, r.Body)["description"]); got != `""` {
		t.Fatalf(`description = %s, want ""`, got)
	}
}

func TestUpdateQueueDeduplication_SendsFalse(t *testing.T) {
	c, f := newTestClient(t, 200, `{"id":"`+testQueueId+`","name":"q"}`)
	if err := c.UpdateQueueDeduplication(context.Background(), testQueueId, false); err != nil {
		t.Fatalf("UpdateQueueDeduplication: %v", err)
	}
	r := f.last(t)
	expectRequest(t, r, http.MethodPut, queuePath("/deduplication"))
	if got := string(decodeBody(t, r.Body)["content_based_deduplication"]); got != "false" {
		t.Fatalf("content_based_deduplication = %s", got)
	}
}

func TestUpdateQueueDeduplicationScope_SendsBody(t *testing.T) {
	c, f := newTestClient(t, 200, `{"id":"`+testQueueId+`","name":"q"}`)
	if err := c.UpdateQueueDeduplicationScope(context.Background(), testQueueId, "Queue"); err != nil {
		t.Fatalf("UpdateQueueDeduplicationScope: %v", err)
	}
	r := f.last(t)
	expectRequest(t, r, http.MethodPut, queuePath("/deduplication-scope"))
	if got := string(decodeBody(t, r.Body)["deduplication_scope"]); got != `"Queue"` {
		t.Fatalf("deduplication_scope = %s", got)
	}
}

func TestUpdateQueueDeduplicationScope_InvalidReturnsError(t *testing.T) {
	c, f := newTestClient(t, 200, `{}`)
	if err := c.UpdateQueueDeduplicationScope(context.Background(), testQueueId, "queue"); err == nil {
		t.Fatal("err is nil for an invalid scope")
	}
	if len(f.requests) != 0 {
		t.Fatal("a request was sent despite validation failure")
	}
}

func TestAddQueueAcl_PostsIps(t *testing.T) {
	c, f := newTestClient(t, 200, `{"id":"`+testQueueId+`"}`)
	if err := c.AddQueueAcl(context.Background(), testQueueId, []string{"10.0.0.1", "10.0.0.0/24"}); err != nil {
		t.Fatalf("AddQueueAcl: %v", err)
	}
	r := f.last(t)
	expectRequest(t, r, http.MethodPost, queuePath("/acl"))
	if got := string(decodeBody(t, r.Body)["ip_address"]); got != `["10.0.0.1","10.0.0.0/24"]` {
		t.Fatalf("ip_address = %s", got)
	}
}

func TestRemoveQueueAcl_DeletesWithBody(t *testing.T) {
	c, f := newTestClient(t, 200, `{"id":"`+testQueueId+`"}`)
	if err := c.RemoveQueueAcl(context.Background(), testQueueId, []string{"10.0.0.1"}); err != nil {
		t.Fatalf("RemoveQueueAcl: %v", err)
	}
	r := f.last(t)
	expectRequest(t, r, http.MethodDelete, queuePath("/acl"))
	if got := string(decodeBody(t, r.Body)["ip_address"]); got != `["10.0.0.1"]` {
		t.Fatalf("ip_address = %s", got)
	}
}

func TestAddQueueAcl_EmptyIsNoop(t *testing.T) {
	c, f := newTestClient(t, 200, `{}`)
	if err := c.AddQueueAcl(context.Background(), testQueueId, nil); err != nil {
		t.Fatalf("AddQueueAcl: %v", err)
	}
	if err := c.RemoveQueueAcl(context.Background(), testQueueId, []string{}); err != nil {
		t.Fatalf("RemoveQueueAcl: %v", err)
	}
	if len(f.requests) != 0 {
		t.Fatalf("%d requests for an empty list", len(f.requests))
	}
}

func TestDeleteQueue_ReturnsStatus(t *testing.T) {
	c, f := newTestClient(t, 204, "")
	status, err := c.DeleteQueue(context.Background(), testQueueId)
	if err != nil || status != 204 {
		t.Fatalf("status=%d err=%v", status, err)
	}
	r := f.last(t)
	expectRequest(t, r, http.MethodDelete, queuePath(""))
}

func TestDeleteQueue_404ReturnsStatus(t *testing.T) {
	c, _ := newTestClient(t, 404, `{"errors":[]}`)
	status, err := c.DeleteQueue(context.Background(), testQueueId)
	if err == nil || status != 404 {
		t.Fatalf("status=%d err=%v", status, err)
	}
}

func TestServiceType(t *testing.T) {
	if ServiceType != "scp-queueservice" {
		t.Fatalf("ServiceType = %q", ServiceType)
	}
}

// ── model.go: tfsdk tags map 1:1 to AttributeTypes() keys ───────────────────

func tfsdkTags(t *testing.T, v any) []string {
	t.Helper()
	rt := reflect.TypeOf(v)
	tags := make([]string, 0, rt.NumField())
	for i := 0; i < rt.NumField(); i++ {
		tags = append(tags, rt.Field(i).Tag.Get("tfsdk"))
	}
	sort.Strings(tags)
	return tags
}

func attrKeys(m map[string]attr.Type) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestAttributeTypesMatchTfsdkTags(t *testing.T) {
	cases := []struct {
		name  string
		model any
		types map[string]attr.Type
	}{
		{"QueueEncryption", QueueEncryption{}, QueueEncryption{}.AttributeTypes()},
		{"QueueRedrivePolicy", QueueRedrivePolicy{}, QueueRedrivePolicy{}.AttributeTypes()},
		{"QueueRedriveAllowPolicy", QueueRedriveAllowPolicy{}, QueueRedriveAllowPolicy{}.AttributeTypes()},
	}
	for _, tc := range cases {
		if got, want := attrKeys(tc.types), tfsdkTags(t, tc.model); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: AttributeTypes keys %v != tfsdk tags %v", tc.name, got, want)
		}
	}
}

func TestResourceModelTagsMatchSchemaTable(t *testing.T) {
	want := []string{
		"account_id", "allow_ip_access", "content_based_deduplication", "created_at", "data_key_reuse_period",
		"data_key_reuse_period_unit", "deduplication_scope", "delivery_delay", "delivery_delay_unit", "description",
		"encryption", "id", "message_retention_period", "message_retention_period_unit", "message_size",
		"modified_at", "name", "privatelink_service_id", "queue_srn", "queue_url",
		"receive_message_wait_time_seconds", "redrive_allow_policy", "redrive_policy", "state", "tags", "type",
		"visibility_timeout", "visibility_timeout_unit",
	}
	sort.Strings(want)
	if got := tfsdkTags(t, QueueResource{}); !reflect.DeepEqual(got, want) {
		t.Errorf("QueueResource tags %v\nwant %v", got, want)
	}
	wantDS := append(append([]string{}, want...), "number_wait_messages")
	sort.Strings(wantDS)
	// The data source response object has every resource attribute, id included: the development guide
	// says the found resource's id is read from the object (queue.id), the top-level id is the lookup input.
	wantQueue := wantDS
	if got := tfsdkTags(t, QueueDataSourceQueue{}); !reflect.DeepEqual(got, wantQueue) {
		t.Errorf("QueueDataSourceQueue tags %v\nwant %v", got, wantQueue)
	}
	if got, want := attrKeys(QueueDataSourceQueue{}.AttributeTypes()), wantQueue; !reflect.DeepEqual(got, want) {
		t.Errorf("QueueDataSourceQueue AttributeTypes keys %v\nwant %v", got, want)
	}
	wantTop := []string{"id", "queue", "tags"}
	if got := tfsdkTags(t, QueueDataSource{}); !reflect.DeepEqual(got, wantTop) {
		t.Errorf("QueueDataSource tags %v\nwant %v", got, wantTop)
	}
}

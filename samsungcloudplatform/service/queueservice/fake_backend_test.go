package queueservice_test

// Fake Queue Service backend, used only by the e2e plan-consistency tests.
//
// What is reproduced
//   (a) Response normalisation and defaults: backend defaults (VT 30s, delay 0 -- also 0 for FIFO, wait 0, redrive_allow denyAll),
//       backend defaults (max_receive_count 3, content_based_deduplication false),
//       read normalisation (redrive {"",0}, allow {denyAll,[]}, data key 0/null without encryption,
//       period = seconds // stored unit seconds, second/minute when no unit is stored).
//   (b) Inputs the provider blocks at plan time: dedup fields on Standard, missing scope on FIFO, delivery_delay on FIFO,
//       only one of value/unit, encryption without a data key. The backend rejects them with 400 as well.
//   (c) Semantics the provider relies on: encryption omitted in config = cleared, VT/delay/wait/redrive omitted = kept,
//       redrive_policy explicit null = cleared, empty permission in the allow block = denyAll,
//       ACL is a delta (re-adding an existing IP is 400), tag failures on create are swallowed (injected),
//       read 404 / delete 404.
//
// What is not reproduced
//   - Cases where privatelink_service_id becomes None.
//     The fake returns a fixed string.
//   - KMS key state (Active) and purpose (HMAC/ECDSA) checks. Every fake KMS key is Active and symmetric.
//   - The attributes filter of get_attributes. The fake always returns queue_srn/created_at/modified_at/type (+FIFO dedup)
//     regardless of the request.
//   - Normalisation of ACL IP notation (192.168.10.10 vs 192.168.10.10/32). The fake stores the string as received (real server behaviour unverified).
//   - Behaviour of acl_remove with an unregistered IP (not verified). The fake ignores it.
//   - A "queue deleted recently" error when a queue with the same name is re-created right after deletion (unverified).
//   - Rejecting deletion of a queue that still has messages (unverified). number_wait_messages is always 0.
//   - Routing when the Scp-API-Version header is omitted. The fake calls t.Errorf and returns 400 unless it is "queueservice 1.3".
//   - Real ResourceManager semantics. PUT /v1/tags/{srn}/bulk is assumed to "replace all" (RM code not checked).
//   - IAM and catalog. GET / returns every version in the provider's allow map as CURRENT, and GET /v1/access-keys returns one key.
//   - HMAC signature verification, authentication, RBAC, and account policies other than quota.
//
// content_based_deduplication on a Standard queue read is false: the backend always returns a value for it.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	fakeAccountID      = "e2eaccount0000000000000000000001"
	fakeRegion         = "kr-west1"
	fakeOffering       = "e2e" // tag.GetSRN takes it from the second label of the auth_url host
	fakeAuthURL        = "https://iam.e2e.example.com"
	fakeEngineEndpoint = "https://queue.e2e.example.com"
	fakePrivatelinkID  = "privatelink-e2e-0001"

	fakeKmsKeyID    = "kms-key-e2e-0001"
	fakeKmsKeyName  = "e2e-kms-key"
	fakeKmsKeyID2   = "kms-key-e2e-0002"
	fakeKmsKeyName2 = "e2e-kms-key-2"

	// Value of the Scp-API-Version request header
	queueAPIVersionHeader = "queueservice 1.3"
	// Default quota of active queues per account
	fakeQueueQuota = 20
	// Default max_receive_count
	defaultMaxReceiveCount = 3
	// Backend default VT 30s
	engineDefaultVisibilitySec = 30
	// Error code for a generic invalid request (scp-queueservice.bad-request)
	codeBadRequest = "bad-request"
)

var (
	// queue_id format
	queueIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
	// Queue name format
	queueNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*(?:\.fifo)?$`)

	// Retention range per unit
	retentionUnitSec = map[string]int64{"second": 1, "minute": 60, "hour": 3600, "day": 86400}
	retentionRange   = map[string][2]int64{"second": {60, 1209600}, "minute": {1, 20160}, "hour": {1, 336}, "day": {1, 14}}
	// Data key reuse period range per unit
	dataKeyUnitSec = map[string]int64{"minute": 60, "hour": 3600}
	dataKeyRange   = map[string][2]int64{"minute": {5, 1440}, "hour": {1, 24}}
	// VT/delay range per unit
	visibilityUnitSec = map[string]int64{"second": 1, "minute": 60, "hour": 3600}
	delayUnitSec      = map[string]int64{"second": 1, "minute": 60}
	delayRange        = map[string][2]int64{"second": {0, 900}, "minute": {0, 15}}
)

// ---------------------------------------------------------------------------
// Stored model: the settings as stored (name, unit, KMS, description) with the values in seconds
// ---------------------------------------------------------------------------

type fakeRedrive struct {
	targetSRN       string
	maxReceiveCount int64
}

type fakeQueue struct {
	id          string
	name        string
	fifo        bool
	description *string

	messageSizeKB int64
	retentionSec  int64
	retentionUnit *string // stored with the requested unit as is; read returns seconds // unit seconds

	kmsID, kmsName *string
	dataKeySec     int64
	dataKeyUnit    *string

	contentDedup bool
	dedupScope   *string // Queue | MessageGroup (FIFO only)

	visibilitySec  int64
	visibilityUnit *string
	delaySec       int64 // 0 is stored for FIFO too (FIFO does not accept a delay and it stays 0)
	delayUnit      *string
	waitSec        int64

	redrive    *fakeRedrive
	allowPerm  string
	allowSrns  []string
	acl        []string
	createdAt  time.Time
	modifiedAt time.Time
}

func (q *fakeQueue) clone() fakeQueue {
	c := *q
	c.allowSrns = append([]string(nil), q.allowSrns...)
	c.acl = append([]string(nil), q.acl...)
	if q.redrive != nil {
		r := *q.redrive
		c.redrive = &r
	}
	return c
}

type fakeCall struct {
	method string
	path   string
	body   jsonBody
}

type apiErr struct {
	status int
	code   string
	msg    string
}

// Error response format
func badRequest(code, msg string) *apiErr {
	return &apiErr{status: http.StatusBadRequest, code: "scp-queueservice." + code, msg: msg}
}

type fakeBackend struct {
	t   *testing.T
	srv *httptest.Server

	mu      sync.Mutex
	seq     int
	clock   time.Time
	queues  map[string]*fakeQueue        // active (del_yn=N) queues only
	tags    map[string]map[string]string // ResourceManager: queue id → tags
	kmsKeys map[string]string            // KMS id → name
	calls   []fakeCall

	// Partial failure injection
	dropCreateTags bool // swallow a ResourceManager failure when applying body.tags on create
	failAclAdd     bool // acl_add returns 500
	failTagPut     bool // ResourceManager PUT /v1/tags/{srn}/bulk returns 500
	failTagDelete  int  // non-zero: ResourceManager DELETE /v1/tags/{srn} responds with this status
	vanishOnDelete bool // DELETE returns 404 as if the queue had been removed through another path just before
}

func newFakeBackend(t *testing.T) *fakeBackend {
	t.Helper()
	fb := &fakeBackend{
		t:       t,
		clock:   time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC),
		queues:  map[string]*fakeQueue{},
		tags:    map[string]map[string]string{},
		kmsKeys: map[string]string{fakeKmsKeyID: fakeKmsKeyName, fakeKmsKeyID2: fakeKmsKeyName2},
	}
	fb.srv = httptest.NewServer(fb.handler())
	t.Cleanup(fb.srv.Close)
	return fb
}

// ---------------------------------------------------------------------------
// Operations and queries used by tests
// ---------------------------------------------------------------------------

func (fb *fakeBackend) set(f func(fb *fakeBackend)) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	f(fb)
}

func (fb *fakeBackend) queueByName(name string) (fakeQueue, bool) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	for _, q := range fb.queues {
		if q.name == name {
			return q.clone(), true
		}
	}
	return fakeQueue{}, false
}

func (fb *fakeBackend) tagsOf(id string) map[string]string {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	out := map[string]string{}
	for k, v := range fb.tags[id] {
		out[k] = v
	}
	return out
}

// deleteOutside: delete outside terraform (e.g. console). Subsequent GETs return 404.
func (fb *fakeBackend) deleteOutside(name string) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	for id, q := range fb.queues {
		if q.name == name {
			delete(fb.queues, id)
			delete(fb.tags, id)
			return
		}
	}
	fb.t.Errorf("fake: deleteOutside: queue %q does not exist", name)
}

func (fb *fakeBackend) mark() int {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return len(fb.calls)
}

func (fb *fakeBackend) callsSince(mark int, method, pathRe string) []fakeCall {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	re := regexp.MustCompile(pathRe)
	var out []fakeCall
	for _, c := range fb.calls[mark:] {
		if c.method == method && re.MatchString(c.path) {
			out = append(out, c)
		}
	}
	return out
}

func (fb *fakeBackend) countQueues() int {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return len(fb.queues)
}

func (fb *fakeBackend) srnOf(id string) string {
	return fmt.Sprintf("srn:%s::%s:%s::queueservice:queue/%s", fakeOffering, fakeAccountID, fakeRegion, id)
}

// checkQueue: a TestCheckFunc that asserts the actual values stored in the fake.
func (fb *fakeBackend) checkQueue(name string, f func(q fakeQueue) error) func(*terraform.State) error {
	return func(*terraform.State) error {
		q, ok := fb.queueByName(name)
		if !ok {
			return fmt.Errorf("fake: queue %q is not in the backend", name)
		}
		if err := f(q); err != nil {
			return fmt.Errorf("fake queue %q: %w", name, err)
		}
		return nil
	}
}

// checkNoQueues: CheckDestroy. No queue created by terraform may remain in the backend.
func (fb *fakeBackend) checkNoQueues(*terraform.State) error {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.queues) != 0 {
		var names []string
		for _, q := range fb.queues {
			names = append(names, q.name)
		}
		return fmt.Errorf("fake: queues remain after destroy: %v", names)
	}
	return nil
}

// ---------------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------------

type handlerFunc func(r *http.Request, body jsonBody) (int, any, *apiErr)

func (fb *fakeBackend) handler() http.Handler {
	mux := http.NewServeMux()
	route := func(pattern string, queueAPI bool, h handlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			var body jsonBody
			if len(bytes.TrimSpace(raw)) > 0 {
				if err := json.Unmarshal(raw, &body); err != nil {
					writeAPIError(w, badRequest(codeBadRequest, "invalid json: "+err.Error()))
					return
				}
			}
			fb.mu.Lock()
			defer fb.mu.Unlock()
			fb.calls = append(fb.calls, fakeCall{method: r.Method, path: r.URL.Path, body: body})
			if queueAPI {
				// Scp-API-Version header: the provider's version map and the backend's supported version must match
				if got := r.Header.Get("Scp-API-Version"); got != queueAPIVersionHeader {
					fb.t.Errorf("fake: Scp-API-Version of %s %s = %q, want %q", r.Method, r.URL.Path, got, queueAPIVersionHeader)
					writeAPIError(w, badRequest(codeBadRequest, "unsupported api version"))
					return
				}
				// a malformed queue_id is 400, not 404
				if id := r.PathValue("queue_id"); id != "" && !queueIDPattern.MatchString(id) {
					writeAPIError(w, badRequest(codeBadRequest, "invalid queue_id"))
					return
				}
			}
			status, resp, e := h(r, body)
			if e != nil {
				writeAPIError(w, e)
				return
			}
			if resp == nil {
				w.WriteHeader(status)
				return
			}
			writeJSONStatus(w, status, resp)
		})
	}

	// --- catalog, IAM, ResourceManager (all on the same endpoint_override host) ---
	route("GET /{$}", false, fb.versions)
	route("GET /v1/access-keys", false, fb.accessKeys)
	route("GET /v1/tags/{srn}", false, fb.getTags)
	route("PUT /v1/tags/{srn}/bulk", false, fb.putTags)
	route("DELETE /v1/tags/{srn}", false, fb.deleteTags)

	// --- Queue Service 1.3 (SDK library/queueservice/1.3 paths are basePath + "/v1/queues...") ---
	route("GET /v1/queues/check-duplication", true, fb.checkDuplication)
	route("GET /v1/queues", true, fb.listQueues)
	route("POST /v1/queues", true, fb.createQueue)
	route("GET /v1/queues/{queue_id}", true, fb.showQueue)
	route("DELETE /v1/queues/{queue_id}", true, fb.deleteQueue)
	route("GET /v1/queues/{queue_id}/attributes", true, fb.getAttributes)
	route("PUT /v1/queues/{queue_id}/config", true, fb.updateConfig)
	route("PUT /v1/queues/{queue_id}/description", true, fb.updateDescription)
	route("PUT /v1/queues/{queue_id}/deduplication", true, fb.updateDeduplication)
	route("PUT /v1/queues/{queue_id}/deduplication-scope", true, fb.updateDeduplicationScope)
	route("POST /v1/queues/{queue_id}/acl", true, fb.aclAdd)
	route("DELETE /v1/queues/{queue_id}/acl", true, fb.aclRemove)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern == "" {
			fb.t.Errorf("fake: unexpected call %s %s", r.Method, r.URL.String())
			http.Error(w, "unexpected request", http.StatusNotFound)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, e *apiErr) {
	writeJSONStatus(w, e.status, map[string]any{
		"errors": []map[string]any{{"code": e.code, "message": e.msg}},
	})
}

func (fb *fakeBackend) now() time.Time {
	fb.clock = fb.clock.Add(time.Second)
	return fb.clock
}

func (fb *fakeBackend) newID() string {
	fb.seq++
	return fmt.Sprintf("e2e0%028x", fb.seq)
}

// ---------------------------------------------------------------------------
// Catalog / IAM / ResourceManager
// ---------------------------------------------------------------------------

// Before every call the SDK does GET / on basePath and passes only if every AllowSDKVersion is in the list
// (scp-terraform-sdk client/catalog.go:325-401). All services share one host, so the whole allow map is returned.
func (fb *fakeBackend) versions(*http.Request, jsonBody) (int, any, *apiErr) {
	seen := map[string]bool{}
	var vs []map[string]any
	for _, versions := range client.AllowSDKDefaultVersion {
		for _, v := range versions {
			if !seen[v] {
				seen[v] = true
				vs = append(vs, map[string]any{"id": v, "status": "CURRENT", "links": []any{}})
			}
		}
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i]["id"].(string) < vs[j]["id"].(string) })
	return http.StatusOK, map[string]any{"versions": vs}, nil
}

// tag.GetSRN → Iam.GetAccountId → GET /v1/access-keys (client/iam/iam.go:123-136)
func (fb *fakeBackend) accessKeys(*http.Request, jsonBody) (int, any, *apiErr) {
	ts := fb.clock.Format(time.RFC3339)
	return http.StatusOK, map[string]any{
		"count": 1,
		"access_keys": []map[string]any{{
			"access_key": "e2e-access-key", "access_key_type": "PERMANENT", "account_id": fakeAccountID,
			"created_at": ts, "created_by": "e2e", "description": nil, "expiration_timestamp": "2099-01-01T00:00:00Z",
			"id": "e2e-access-key-id", "is_enabled": true, "modified_at": ts, "modified_by": "e2e",
			"parent_access_key_id": nil, "secret_key": "",
		}},
	}, nil
}

// Tag SRN: service_name=queueservice, resource_type=queue, resource_identifier=queue_id.
// With any other value the tag is attached to a different resource.
func (fb *fakeBackend) tagQueueID(r *http.Request) (string, *apiErr) {
	enc := r.PathValue("srn")
	dec, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		fb.t.Errorf("fake RM: srn %q is not base64: %v", enc, err)
		return "", &apiErr{status: http.StatusBadRequest, code: "resourcemanager.bad-request", msg: "invalid srn"}
	}
	srn := string(dec)
	idx := strings.LastIndex(srn, "::")
	if idx < 0 {
		fb.t.Errorf("fake RM: malformed srn %q", srn)
		return "", &apiErr{status: http.StatusBadRequest, code: "resourcemanager.bad-request", msg: "invalid srn"}
	}
	svc, rest, _ := strings.Cut(srn[idx+2:], ":")
	rtype, id, _ := strings.Cut(rest, "/")
	if svc != "queueservice" || rtype != "queue" {
		fb.t.Errorf("fake RM: service/resource_type of the tag SRN is %q/%q, want queueservice/queue (srn=%q)", svc, rtype, srn)
	}
	if !strings.Contains(srn, "::"+fakeAccountID+":"+fakeRegion+"::") {
		fb.t.Errorf("fake RM: account/region of the tag SRN differ: %q", srn)
	}
	return id, nil
}

func tagList(m map[string]string) []map[string]any {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, map[string]any{"key": k, "value": m[k]})
	}
	return out
}

func (fb *fakeBackend) getTags(r *http.Request, _ jsonBody) (int, any, *apiErr) {
	id, e := fb.tagQueueID(r)
	if e != nil {
		return 0, nil, e
	}
	tags := tagList(fb.tags[id])
	return http.StatusOK, map[string]any{
		"content": map[string]any{"srn": r.PathValue("srn"), "tags": tags},
		"count":   len(tags), "page": 0, "size": len(tags),
	}, nil
}

// Assumption: bulk PUT replaces all tags (RM code not checked, see the header comment)
func (fb *fakeBackend) putTags(r *http.Request, body jsonBody) (int, any, *apiErr) {
	id, e := fb.tagQueueID(r)
	if e != nil {
		return 0, nil, e
	}
	tags, e := parseTags(body, "tags")
	if e != nil {
		return 0, nil, e
	}
	if fb.failTagPut {
		return 0, nil, &apiErr{status: http.StatusInternalServerError, code: "resourcemanager.internal-error", msg: "injected tag update failure"}
	}
	fb.tags[id] = tags
	return http.StatusOK, map[string]any{"content": map[string]any{r.PathValue("srn"): tagList(tags)}}, nil
}

func (fb *fakeBackend) deleteTags(r *http.Request, _ jsonBody) (int, any, *apiErr) {
	id, e := fb.tagQueueID(r)
	if e != nil {
		return 0, nil, e
	}
	if fb.failTagDelete != 0 {
		return 0, nil, &apiErr{status: fb.failTagDelete, code: "resourcemanager.internal-error", msg: "injected tag delete failure"}
	}
	delete(fb.tags, id)
	return http.StatusNoContent, nil, nil
}

// ---------------------------------------------------------------------------
// Queue Service
// ---------------------------------------------------------------------------

func (fb *fakeBackend) lookup(r *http.Request) (*fakeQueue, *apiErr) {
	q, ok := fb.queues[r.PathValue("queue_id")]
	if !ok {
		// a missing queue is 404
		return nil, &apiErr{status: http.StatusNotFound, code: "scp-queueservice.resource-not-found", msg: "queue not found"}
	}
	return q, nil
}

func (fb *fakeBackend) queueBySRN(srn string) *fakeQueue {
	for _, q := range fb.queues {
		if fb.srnOf(q.id) == srn {
			return q
		}
	}
	return nil
}

// check_name_duplication
func (fb *fakeBackend) checkDuplication(r *http.Request, _ jsonBody) (int, any, *apiErr) {
	name := r.URL.Query().Get("name")
	for _, q := range fb.queues {
		if q.name == name {
			return http.StatusOK, map[string]any{"result": true}, nil
		}
	}
	return http.StatusOK, map[string]any{"result": false}, nil
}

// list returns only queue_urls; any query parameter is 400
func (fb *fakeBackend) listQueues(r *http.Request, _ jsonBody) (int, any, *apiErr) {
	if r.URL.RawQuery != "" {
		return 0, nil, badRequest(codeBadRequest, "query parameters are not allowed")
	}
	urls := []string{}
	for _, q := range fb.queues {
		urls = append(urls, queueURL(q.name))
	}
	sort.Strings(urls)
	return http.StatusOK, map[string]any{"count": len(urls), "queue_urls": urls}, nil
}

// queue_url = engine_endpoint/account_id/name
func queueURL(name string) string {
	return fakeEngineEndpoint + "/" + fakeAccountID + "/" + name
}

// create
func (fb *fakeBackend) createQueue(_ *http.Request, body jsonBody) (int, any, *apiErr) {
	name, err := body.str("name")
	if err != nil || name == nil {
		return 0, nil, badRequest(codeBadRequest, "name is required")
	}
	// name is 3~64 chars, ^[a-z][a-z0-9-]*(?:\.fifo)?$
	if len(*name) < 3 || len(*name) > 64 || !queueNamePattern.MatchString(*name) {
		return 0, nil, badRequest(codeBadRequest, "invalid name")
	}
	// duplicate active queue name is 400
	for _, q := range fb.queues {
		if q.name == *name {
			return 0, nil, badRequest("duplicate-name", "queue name already exists")
		}
	}
	// quota exceeded is 403
	if len(fb.queues) >= fakeQueueQuota {
		return 0, nil, &apiErr{status: http.StatusForbidden, code: "scp-queueservice.quota.value.exceeded", msg: "quota exceeded"}
	}
	// the kind is determined by the name suffix
	fifo := strings.HasSuffix(*name, ".fifo")
	q := &fakeQueue{name: *name, fifo: fifo}

	if e := fb.applyRequiredConfig(q, body); e != nil {
		return 0, nil, e
	}
	if desc, err := body.str("description"); err != nil {
		return 0, nil, badRequest(codeBadRequest, "invalid description")
	} else if desc != nil {
		if len(*desc) > 100 {
			return 0, nil, badRequest(codeBadRequest, "description too long")
		}
		q.description = desc
	}

	// dedup fields are FIFO only: on Standard any non-null value, even false, is 400
	cbd, err1 := body.boolean("content_based_deduplication")
	scope, err2 := body.str("deduplication_scope")
	if err1 != nil || err2 != nil {
		return 0, nil, badRequest(codeBadRequest, "invalid deduplication")
	}
	if !fifo && (cbd != nil || scope != nil) {
		return 0, nil, badRequest(codeBadRequest, "deduplication is supported only for FIFO queue")
	}
	if fifo {
		// FIFO requires deduplication_scope
		if scope == nil {
			return 0, nil, badRequest("invalid-deduplication-scope", "deduplication_scope is required for FIFO queue")
		}
		if *scope != "Queue" && *scope != "MessageGroup" {
			return 0, nil, badRequest("invalid-deduplication-scope", "invalid deduplication_scope")
		}
		q.dedupScope = scope
		// content_based_deduplication defaults to false
		q.contentDedup = cbd != nil && *cbd
	}

	// encryption omitted = no encryption
	if e := fb.applyEncryption(q, body); e != nil {
		return 0, nil, e
	}

	// Backend defaults
	// delivery_delay defaults to 0 and is stored for FIFO too
	q.visibilitySec = engineDefaultVisibilitySec
	q.delaySec = 0
	// redrive_allow_policy defaults to denyAll/[]
	q.allowPerm = "denyAll"
	if e := fb.applyOptionalConfig(q, body); e != nil {
		return 0, nil, e
	}

	tags, e := parseTags(body, "tags")
	if e != nil {
		return 0, nil, e
	}

	q.id = fb.newID()
	q.createdAt = fb.now()
	q.modifiedAt = q.createdAt
	fb.queues[q.id] = q
	// a ResourceManager failure is swallowed and 201 is returned
	if len(tags) > 0 && !fb.dropCreateTags {
		fb.tags[q.id] = tags
	}
	// synchronous, state constant ACTIVE
	return http.StatusCreated, map[string]any{"id": q.id, "messages": "", "state": "ACTIVE"}, nil
}

// message_size, retention and unit are required on every create/config
func (fb *fakeBackend) applyRequiredConfig(q *fakeQueue, body jsonBody) *apiErr {
	size, err1 := body.int("message_size")
	ret, err2 := body.int("message_retention_period")
	unit, err3 := body.str("message_retention_period_unit")
	if err1 != nil || err2 != nil || err3 != nil || size == nil || ret == nil || unit == nil {
		return badRequest(codeBadRequest, "message_size, message_retention_period, message_retention_period_unit are required")
	}
	// message_size 1~256 KB
	if *size < 1 || *size > 256 {
		return badRequest(codeBadRequest, "invalid message_size")
	}
	// range per unit
	rng, ok := retentionRange[*unit]
	if !ok || *ret < rng[0] || *ret > rng[1] {
		return badRequest("not-valid-period", "invalid message_retention_period")
	}
	q.messageSizeKB = *size
	q.retentionSec = *ret * retentionUnitSec[*unit]
	q.retentionUnit = unit
	return nil
}

// encryption / data key -- shared by create and config.
// omitted or null in config clears it
func (fb *fakeBackend) applyEncryption(q *fakeQueue, body jsonBody) *apiErr {
	enc, err := body.obj("encryption")
	if err != nil {
		return badRequest(codeBadRequest, "invalid encryption")
	}
	if enc == nil {
		q.kmsID, q.kmsName, q.dataKeyUnit, q.dataKeySec = nil, nil, nil, 0
		return nil
	}
	id, _ := enc.str("id")
	name, _ := enc.str("name")
	if id == nil || name == nil {
		return badRequest(codeBadRequest, "encryption.id and encryption.name are required")
	}
	// KMS key exists and the name matches
	keyName, ok := fb.kmsKeys[*id]
	if !ok {
		return &apiErr{status: http.StatusNotFound, code: "scp-queueservice.kms-not-found", msg: "kms key not found"}
	}
	if keyName != *name {
		return badRequest("kms-name-mismatch", "encryption.name does not match kms key name")
	}
	// data key value and unit are either both sent or both omitted. Range minute 5~1440, hour 1~24
	dk, err1 := body.int("data_key_reuse_period")
	dkUnit, err2 := body.str("data_key_reuse_period_unit")
	if err1 != nil || err2 != nil || (dk == nil) != (dkUnit == nil) {
		return badRequest(codeBadRequest, "data_key_reuse_period and data_key_reuse_period_unit must be set together")
	}
	if dk == nil {
		// with encryption but no data key, the API rejects it with 400
		return badRequest(codeBadRequest, "KmsDataKeyReusePeriodSeconds must be >= 60")
	}
	rng, ok := dataKeyRange[*dkUnit]
	if !ok || *dk < rng[0] || *dk > rng[1] {
		return badRequest("not-valid-period", "invalid data_key_reuse_period")
	}
	q.kmsID, q.kmsName = id, name
	q.dataKeySec = *dk * dataKeyUnitSec[*dkUnit]
	q.dataKeyUnit = dkUnit
	return nil
}

// VT / delay / wait / redrive / redrive_allow -- omitted = kept, redrive_policy explicit null = cleared
func (fb *fakeBackend) applyOptionalConfig(q *fakeQueue, body jsonBody) *apiErr {
	vt, vtUnit, e := parseVisibility(body)
	if e != nil {
		return e
	}
	dd, ddUnit, e := parseDelay(q, body)
	if e != nil {
		return e
	}
	// receive_message_wait_time_seconds 0~20
	wait, err := body.int("receive_message_wait_time_seconds")
	if err != nil || (wait != nil && (*wait < 0 || *wait > 20)) {
		return badRequest(codeBadRequest, "invalid receive_message_wait_time_seconds")
	}
	redriveSet, newRedrive, e := fb.parseRedrivePolicy(q, body)
	if e != nil {
		return e
	}
	allowSet, allowPerm, allowSrns, e := fb.parseRedriveAllowPolicy(body)
	if e != nil {
		return e
	}

	// apply only after every validation passed (atomic per request)
	if vt != nil {
		q.visibilitySec = *vt * visibilityUnitSec[*vtUnit]
		q.visibilityUnit = vtUnit
	}
	if dd != nil {
		q.delaySec = *dd * delayUnitSec[*ddUnit]
		q.delayUnit = ddUnit
	}
	if wait != nil {
		q.waitSec = *wait
	}
	if redriveSet {
		q.redrive = newRedrive // nil when null (cleared)
	}
	if allowSet {
		q.allowPerm, q.allowSrns = allowPerm, allowSrns
	}
	return nil
}

// value and unit must be given together
func valueWithUnit(body jsonBody, key string) (*int64, *string, *apiErr) {
	v, err1 := body.int(key)
	unit, err2 := body.str(key + "_unit")
	if err1 != nil || err2 != nil || (v == nil) != (unit == nil) {
		return nil, nil, badRequest(codeBadRequest, key+" and "+key+"_unit must be set together")
	}
	return v, unit, nil
}

// visibility (range check per unit)
func parseVisibility(body jsonBody) (*int64, *string, *apiErr) {
	vt, unit, e := valueWithUnit(body, "visibility_timeout")
	if e != nil || vt == nil {
		return vt, unit, e
	}
	sec, ok := visibilityUnitSec[*unit]
	if !ok || *vt < 0 || *vt*sec > 43200 {
		return nil, nil, badRequest(codeBadRequest, "invalid visibility_timeout")
	}
	return vt, unit, nil
}

// delay (range check per unit)
func parseDelay(q *fakeQueue, body jsonBody) (*int64, *string, *apiErr) {
	dd, unit, e := valueWithUnit(body, "delivery_delay")
	if e != nil || dd == nil {
		return dd, unit, e
	}
	rng, ok := delayRange[*unit]
	if !ok || *dd < rng[0] || *dd > rng[1] {
		return nil, nil, badRequest(codeBadRequest, "invalid delivery_delay")
	}
	// A delay on FIFO is rejected even when 0
	if q.fifo {
		return nil, nil, badRequest(codeBadRequest, "DelaySeconds is supported only for Standard queue")
	}
	return dd, unit, nil
}

// redrive_policy: key omitted = kept, explicit null = cleared
func (fb *fakeBackend) parseRedrivePolicy(q *fakeQueue, body jsonBody) (bool, *fakeRedrive, *apiErr) {
	if !body.present("redrive_policy") {
		return false, nil, nil
	}
	if !body.nonNull("redrive_policy") {
		return true, nil, nil
	}
	rp, err := body.obj("redrive_policy")
	if err != nil {
		return false, nil, badRequest(codeBadRequest, "invalid redrive_policy")
	}
	rd, e := fb.validateRedrive(q, rp)
	return true, rd, e
}

// redrive_allow_policy: omitted = kept, empty permission = denyAll
func (fb *fakeBackend) parseRedriveAllowPolicy(body jsonBody) (bool, string, []string, *apiErr) {
	if !body.nonNull("redrive_allow_policy") {
		return false, "", nil, nil
	}
	ap, err := body.obj("redrive_allow_policy")
	if err != nil {
		return false, "", nil, badRequest(codeBadRequest, "invalid redrive_allow_policy")
	}
	perm, srns, e := fb.validateAllow(ap)
	return true, perm, srns, e
}

// DLQ target validation
// max_receive_count defaults to 3 when omitted, range 1~10
func (fb *fakeBackend) validateRedrive(src *fakeQueue, rp jsonBody) (*fakeRedrive, *apiErr) {
	srn, _ := rp.str("dead_letter_target_srn")
	if srn == nil || *srn == "" {
		return nil, badRequest(codeBadRequest, "dead_letter_target_srn is required")
	}
	max, err := rp.int("max_receive_count")
	if err != nil {
		return nil, badRequest(codeBadRequest, "invalid max_receive_count")
	}
	count := int64(defaultMaxReceiveCount)
	if max != nil {
		count = *max
	}
	if count < 1 || count > 10 {
		return nil, badRequest(codeBadRequest, "max_receive_count must be 1~10")
	}
	target := fb.queueBySRN(*srn)
	if target == nil {
		return nil, badRequest(codeBadRequest, "dead letter target queue not found")
	}
	if src.id != "" && target.id == src.id {
		return nil, badRequest(codeBadRequest, "dead letter target must not be itself")
	}
	if target.fifo != src.fifo {
		return nil, badRequest(codeBadRequest, "dead letter target must be the same queue type")
	}
	allowed := target.allowPerm == "allowAll"
	if target.allowPerm == "byQueue" && src.id != "" {
		for _, s := range target.allowSrns {
			if s == fb.srnOf(src.id) {
				allowed = true
			}
		}
	}
	if !allowed {
		return nil, badRequest(codeBadRequest, "dead letter target does not allow this source queue")
	}
	return &fakeRedrive{targetSRN: *srn, maxReceiveCount: count}, nil
}

// allow policy validation, empty permission = denyAll
func (fb *fakeBackend) validateAllow(ap jsonBody) (string, []string, *apiErr) {
	perm, _ := ap.str("redrive_permission")
	p := "denyAll"
	if perm != nil && *perm != "" {
		p = *perm
	}
	if p != "allowAll" && p != "denyAll" && p != "byQueue" {
		return "", nil, badRequest(codeBadRequest, "invalid redrive_permission")
	}
	srns, err := ap.strList("source_queue_srns")
	if err != nil {
		return "", nil, badRequest(codeBadRequest, "invalid source_queue_srns")
	}
	if len(srns) > 10 {
		return "", nil, badRequest(codeBadRequest, "source_queue_srns must be <= 10")
	}
	if len(srns) > 0 && p != "byQueue" {
		return "", nil, badRequest(codeBadRequest, "source_queue_srns is allowed only for byQueue")
	}
	for _, s := range srns {
		if fb.queueBySRN(s) == nil {
			return "", nil, badRequest(codeBadRequest, "source queue not found: "+s)
		}
	}
	if srns == nil {
		srns = []string{}
	}
	return p, srns, nil
}

func orDefault(p *string, d string) string {
	if p == nil {
		return d
	}
	return *p
}

// read
func (fb *fakeBackend) showQueue(r *http.Request, _ jsonBody) (int, any, *apiErr) {
	// show forbids query parameters
	if r.URL.RawQuery != "" {
		return 0, nil, badRequest(codeBadRequest, "query parameters are not allowed")
	}
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	typ := "Basic"
	if q.fifo {
		typ = "FIFO"
	}
	// seconds // stored unit seconds. When no unit is stored, retention/VT/delay=second, data key=minute
	retUnit := orDefault(q.retentionUnit, "second")
	vtUnit := orDefault(q.visibilityUnit, "second")
	resp := map[string]any{
		"id": q.id, "name": q.name, "account_id": fakeAccountID,
		"state": "ACTIVE", "type": typ,
		"message_size":                      q.messageSizeKB, // bytes // 1024
		"message_retention_period":          q.retentionSec / retentionUnitSec[retUnit],
		"message_retention_period_unit":     retUnit,
		"description":                       q.description, // null when unset
		"encryption":                        nil,
		"data_key_reuse_period":             0, // (0, None) without encryption
		"data_key_reuse_period_unit":        nil,
		"allow_ip_access":                   aclView(q.acl),
		"number_wait_messages":              0,
		"privatelink_service_id":            fakePrivatelinkID,
		"content_based_deduplication":       q.contentDedup, // false for Standard (see the header comment)
		"visibility_timeout":                q.visibilitySec / visibilityUnitSec[vtUnit],
		"visibility_timeout_unit":           vtUnit,
		"receive_message_wait_time_seconds": q.waitSec,
		"redrive_policy":                    redriveView(q.redrive),                                                                      // unset: {"",0}
		"redrive_allow_policy":              map[string]any{"redrive_permission": q.allowPerm, "source_queue_srns": nonNil(q.allowSrns)}, // unset: {denyAll,[]}
		"created_at":                        q.createdAt.Format(time.RFC3339),
		"created_by":                        "e2e-user",
		"modified_at":                       q.modifiedAt.Format(time.RFC3339),
		"modified_by":                       "e2e-user",
	}
	if q.kmsID != nil {
		resp["encryption"] = map[string]any{"id": *q.kmsID, "name": *q.kmsName}
		dkUnit := orDefault(q.dataKeyUnit, "minute")
		resp["data_key_reuse_period"] = q.dataKeySec / dataKeyUnitSec[dkUnit]
		resp["data_key_reuse_period_unit"] = dkUnit
	}
	if q.fifo && q.dedupScope != nil {
		resp["deduplication_scope"] = *q.dedupScope
	}
	// The delay is always present -- 0 for FIFO too -- and second is used when no unit is stored,
	// so a FIFO read is also 0/second.
	ddUnit := orDefault(q.delayUnit, "second")
	resp["delivery_delay"] = q.delaySec / delayUnitSec[ddUnit]
	resp["delivery_delay_unit"] = ddUnit
	return http.StatusOK, resp, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// acl entries as returned by the API
func aclView(acl []string) []map[string]any {
	out := []map[string]any{}
	for _, ip := range acl {
		out = append(out, map[string]any{"ip_address": ip})
	}
	return out
}

// an unset redrive is {"",0}
func redriveView(r *fakeRedrive) map[string]any {
	if r == nil {
		return map[string]any{"dead_letter_target_srn": "", "max_receive_count": 0}
	}
	return map[string]any{"dead_letter_target_srn": r.targetSRN, "max_receive_count": r.maxReceiveCount}
}

// get_attributes
func (fb *fakeBackend) getAttributes(r *http.Request, _ jsonBody) (int, any, *apiErr) {
	// the query name is a required str in the model
	if !r.URL.Query().Has("name") {
		return 0, nil, badRequest(codeBadRequest, "name is required")
	}
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	typ := "Basic"
	if q.fifo {
		typ = "FIFO"
	}
	attrs := map[string]any{
		"queue_srn":   fb.srnOf(q.id),
		"created_at":  q.createdAt.Format(time.RFC3339),
		"modified_at": q.modifiedAt.Format(time.RFC3339),
		"type":        typ,
	}
	if q.fifo {
		attrs["content_based_deduplication"] = q.contentDedup
		if q.dedupScope != nil {
			attrs["deduplication_scope"] = *q.dedupScope
		}
	}
	return http.StatusOK, map[string]any{"queue_url": queueURL(q.name), "attributes": attrs}, nil
}

// update_config
func (fb *fakeBackend) updateConfig(r *http.Request, body jsonBody) (int, any, *apiErr) {
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	// apply to a copy so the original is untouched when validation fails
	next := q.clone()
	if e := fb.applyRequiredConfig(&next, body); e != nil {
		return 0, nil, e
	}
	if e := fb.applyEncryption(&next, body); e != nil { // encryption omitted = cleared
		return 0, nil, e
	}
	if e := fb.applyOptionalConfig(&next, body); e != nil { // omitted = kept, redrive_policy null = cleared
		return 0, nil, e
	}
	// FIFO dedup is not changed by config (next keeps q's values as they are)
	// config does not touch description
	next.modifiedAt = fb.now()
	*q = next
	return http.StatusOK, map[string]any{"id": q.id, "name": q.name}, nil
}

// description-only API
func (fb *fakeBackend) updateDescription(r *http.Request, body jsonBody) (int, any, *apiErr) {
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	desc, err := body.str("description")
	if err != nil || desc == nil {
		return 0, nil, badRequest(codeBadRequest, "description is required")
	}
	if len(*desc) > 100 {
		return 0, nil, badRequest(codeBadRequest, "description too long")
	}
	q.description = desc
	q.modifiedAt = fb.now()
	return http.StatusOK, map[string]any{"id": q.id}, nil
}

// FIFO only, other settings are kept
func (fb *fakeBackend) updateDeduplication(r *http.Request, body jsonBody) (int, any, *apiErr) {
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	v, err := body.boolean("content_based_deduplication")
	if err != nil || v == nil {
		return 0, nil, badRequest(codeBadRequest, "content_based_deduplication is required")
	}
	if !q.fifo {
		return 0, nil, badRequest(codeBadRequest, "deduplication is supported only for FIFO queue")
	}
	q.contentDedup = *v
	q.modifiedAt = fb.now()
	return http.StatusOK, map[string]any{"id": q.id, "name": q.name}, nil
}

// FIFO only, other settings are kept
func (fb *fakeBackend) updateDeduplicationScope(r *http.Request, body jsonBody) (int, any, *apiErr) {
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	v, err := body.str("deduplication_scope")
	if err != nil || v == nil || (*v != "Queue" && *v != "MessageGroup") {
		return 0, nil, badRequest("invalid-deduplication-scope", "invalid deduplication_scope")
	}
	if !q.fifo {
		return 0, nil, badRequest(codeBadRequest, "deduplication is supported only for FIFO queue")
	}
	q.dedupScope = v
	q.modifiedAt = fb.now()
	return http.StatusOK, map[string]any{"id": q.id, "name": q.name}, nil
}

// ACL format check: IP or CIDR, excluding the ranges the API does not accept
func validIPOrCIDR(s string) bool {
	var ipnet *net.IPNet
	if strings.Contains(s, "/") {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			return false
		}
		ipnet = n
	} else {
		ip := net.ParseIP(s)
		if ip == nil {
			return false
		}
		bits := 128
		if ip.To4() != nil {
			ip, bits = ip.To4(), 32
		}
		ipnet = &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}
	}
	if ones, _ := ipnet.Mask.Size(); ones == 0 {
		return false
	}
	loop := net.ParseIP("::1")
	if ipnet.IP.To4() != nil {
		loop = net.ParseIP("127.0.0.1")
	}
	return !ipnet.Contains(loop)
}

// acl_add — delta
func (fb *fakeBackend) aclAdd(r *http.Request, body jsonBody) (int, any, *apiErr) {
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	ips, err := body.strList("ip_address")
	if err != nil || ips == nil {
		return 0, nil, badRequest(codeBadRequest, "ip_address is required")
	}
	if fb.failAclAdd {
		return 0, nil, &apiErr{status: http.StatusInternalServerError, code: "scp-queueservice.internal-error", msg: "injected acl_add failure"}
	}
	seen := map[string]bool{}
	for _, ip := range ips {
		if ip == "0.0.0.0" {
			return 0, nil, badRequest(codeBadRequest, "0.0.0.0 is not allowed")
		}
		if seen[ip] {
			return 0, nil, badRequest(codeBadRequest, ip+" is duplicated requested")
		}
		seen[ip] = true
		if !validIPOrCIDR(ip) {
			return 0, nil, badRequest("not-valid-ip-address", "invalid ip address "+ip)
		}
	}
	if len(q.acl)+len(ips) > 150 {
		return 0, nil, badRequest(codeBadRequest, "IP registration maximum limit exceeded")
	}
	for _, have := range q.acl {
		if seen[have] {
			return 0, nil, badRequest(codeBadRequest, have+" is duplicated IP")
		}
	}
	q.acl = append(q.acl, ips...)
	return http.StatusOK, map[string]any{"id": q.id}, nil
}

// acl_remove. An unregistered IP is ignored (not reproduced, see the header comment)
func (fb *fakeBackend) aclRemove(r *http.Request, body jsonBody) (int, any, *apiErr) {
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	ips, err := body.strList("ip_address")
	if err != nil || ips == nil {
		return 0, nil, badRequest(codeBadRequest, "ip_address is required")
	}
	drop := map[string]bool{}
	for _, ip := range ips {
		drop[ip] = true
	}
	kept := []string{}
	for _, ip := range q.acl {
		if !drop[ip] {
			kept = append(kept, ip)
		}
	}
	q.acl = kept
	return http.StatusOK, map[string]any{"id": q.id}, nil
}

// delete -- 204, then GET is 404
func (fb *fakeBackend) deleteQueue(r *http.Request, _ jsonBody) (int, any, *apiErr) {
	q, e := fb.lookup(r)
	if e != nil {
		return 0, nil, e
	}
	// The real backend does not remove ResourceManager tags when a queue is deleted; the provider must.
	delete(fb.queues, q.id)
	if fb.vanishOnDelete {
		// a queue already deleted through another path (del_yn=Y) -> 404
		return 0, nil, &apiErr{status: http.StatusNotFound, code: "scp-queueservice.resource-not-found", msg: "queue not found"}
	}
	return http.StatusNoContent, nil, nil
}

// ---------------------------------------------------------------------------
// JSON body -- an omitted key must be distinguished from an explicit null (redrive_policy in config: omitted = kept, null = cleared)
// ---------------------------------------------------------------------------

type jsonBody map[string]json.RawMessage

func (b jsonBody) present(k string) bool {
	_, ok := b[k]
	return ok
}

func (b jsonBody) nonNull(k string) bool {
	raw, ok := b[k]
	return ok && string(bytes.TrimSpace(raw)) != "null"
}

func decodeOpt[T any](b jsonBody, k string) (*T, error) {
	if !b.nonNull(k) {
		return nil, nil
	}
	var v T
	if err := json.Unmarshal(b[k], &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func (b jsonBody) str(k string) (*string, error)   { return decodeOpt[string](b, k) }
func (b jsonBody) int(k string) (*int64, error)    { return decodeOpt[int64](b, k) }
func (b jsonBody) boolean(k string) (*bool, error) { return decodeOpt[bool](b, k) }

func (b jsonBody) obj(k string) (jsonBody, error) {
	v, err := decodeOpt[jsonBody](b, k)
	if v == nil || err != nil {
		return nil, err
	}
	if *v == nil {
		return jsonBody{}, nil
	}
	return *v, nil
}

func (b jsonBody) strList(k string) ([]string, error) {
	v, err := decodeOpt[[]string](b, k)
	if v == nil || err != nil {
		return nil, err
	}
	if *v == nil {
		return []string{}, nil
	}
	return *v, nil
}

// tags: list<{key, value|null}>. Duplicate key is 400 (not reachable through a terraform map)
func parseTags(b jsonBody, k string) (map[string]string, *apiErr) {
	type tag struct {
		Key   string  `json:"key"`
		Value *string `json:"value"`
	}
	list, err := decodeOpt[[]tag](b, k)
	if err != nil {
		return nil, badRequest(codeBadRequest, "invalid tags")
	}
	out := map[string]string{}
	if list == nil {
		return out, nil
	}
	for _, t := range *list {
		if _, dup := out[t.Key]; dup {
			return nil, badRequest(codeBadRequest, "duplicated tag key "+t.Key)
		}
		out[t.Key] = orDefault(t.Value, "")
	}
	return out, nil
}

// providerBlock: attaches to the fake via endpoint_override. skip_version_check skips the catalog lookup in Configure
// (samsungcloudplatform/provider.go:151-175). The per-call SDK version check (GET /) is served by the fake.
func (fb *fakeBackend) providerBlock() string {
	return fmt.Sprintf(`
provider "samsungcloudplatformv2" {
  auth_url           = %q
  endpoint_override  = %q
  account_id         = %q
  default_region     = %q
  access_key         = "e2e-access-key"
  secret_key         = "e2e-secret-key"
  skip_version_check = true
}
`, fakeAuthURL, fb.srv.URL, fakeAccountID, fakeRegion)
}

package queueservice

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// stubTagFns swaps the package-level tag seams for the duration of the test.
func stubTagFns(t *testing.T, get func(*client.SCPClient, string, string, string, bool) (types.Map, error),
	update func(*client.SCPClient, string, string, string, map[string]attr.Value, bool) (types.Map, error)) {
	t.Helper()
	origGet, origUpdate := getTagsFn, updateTagsFn
	t.Cleanup(func() { getTagsFn, updateTagsFn = origGet, origUpdate })
	if get != nil {
		getTagsFn = get
	}
	if update != nil {
		updateTagsFn = update
	}
}

func assertTagError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "ResourceManager") || !strings.Contains(err.Error(), "tags") {
		t.Fatalf("error should name tags/ResourceManager, got %q", err.Error())
	}
}

// The shared tag.GetTags dereferences the ResourceManager response before checking
// the error, so a 5xx/timeout/403 panics. The wrapper must
// turn that into an error.
func TestTagGetQueueTags_PanicBecomesError(t *testing.T) {
	stubTagFns(t, func(*client.SCPClient, string, string, string, bool) (types.Map, error) {
		var resp *struct{ Content []string }
		_ = resp.Content // nil dereference, as in tag.GetTags on an RM error
		return types.Map{}, nil
	}, nil)

	_, err := getQueueTags(nil, "q-1")
	assertTagError(t, err)
	if !strings.Contains(err.Error(), "q-1") {
		t.Fatalf("error should name the queue id, got %q", err.Error())
	}
}

func TestTagUpdateQueueTags_PanicBecomesError(t *testing.T) {
	stubTagFns(t, nil, func(*client.SCPClient, string, string, string, map[string]attr.Value, bool) (types.Map, error) {
		panic("boom")
	})

	err := updateQueueTags(nil, "q-1", map[string]attr.Value{"k": types.StringValue("v")})
	assertTagError(t, err)
}

func TestTagGetQueueTags_ErrorPassesThrough(t *testing.T) {
	want := errors.New("403 forbidden")
	stubTagFns(t, func(*client.SCPClient, string, string, string, bool) (types.Map, error) {
		return types.Map{}, want
	}, nil)

	_, err := getQueueTags(nil, "q-1")
	if !errors.Is(err, want) {
		t.Fatalf("expected wrapped %v, got %v", want, err)
	}
}

func TestTagGetQueueTags_PassesQueueCoordinates(t *testing.T) {
	stubTagFns(t, func(_ *client.SCPClient, svc, rtype, id string, global bool) (types.Map, error) {
		if svc != tagServiceName || rtype != tagResourceType || id != "q-1" || global {
			t.Fatalf("unexpected coordinates %s/%s/%s global=%v", svc, rtype, id, global)
		}
		return types.MapValueMust(types.StringType, map[string]attr.Value{"k": types.StringValue("v")}), nil
	}, nil)

	got, err := getQueueTags(nil, "q-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Elements()) != 1 {
		t.Fatalf("expected one tag, got %v", got)
	}
}

// Through the real shared helper: an unconfigured client panics inside tag.GetSRN.
// The default seam must still be guarded.
func TestTagGetQueueTags_RealHelperPanicGuarded(t *testing.T) {
	_, err := getQueueTags(&client.SCPClient{}, "q-1")
	assertTagError(t, err)
}

// stubDeleteTagFns swaps the SRN and delete seams for the duration of the test.
func stubDeleteTagFns(t *testing.T, srn func(*client.SCPClient, string, string, string, bool) (string, error),
	del func(context.Context, *client.SCPClient, string) error) {
	t.Helper()
	origSRN, origDel := tagSRNFn, deleteTagsFn
	t.Cleanup(func() { tagSRNFn, deleteTagsFn = origSRN, origDel })
	tagSRNFn = srn
	deleteTagsFn = del
}

func okSRN(*client.SCPClient, string, string, string, bool) (string, error) {
	return "srn:test::queueservice:queue/q-1", nil
}

func TestDeleteQueueTags_Success(t *testing.T) {
	var gotSRN string
	calls := 0
	stubDeleteTagFns(t, okSRN, func(_ context.Context, _ *client.SCPClient, srn string) error {
		calls++
		gotSRN = srn
		return nil
	})
	if err := deleteQueueTags(context.Background(), nil, "q-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want, _ := okSRN(nil, "", "", "", false)
	if calls != 1 || gotSRN != want {
		t.Fatalf("delete calls=%d srn=%q, want 1 call with %q", calls, gotSRN, want)
	}
}

func TestDeleteQueueTags_NotFoundIsSuccess(t *testing.T) {
	stubDeleteTagFns(t, okSRN, func(context.Context, *client.SCPClient, string) error { return errors.New("404 Not Found") })
	if err := deleteQueueTags(context.Background(), nil, "q-1"); err != nil {
		t.Fatalf("404 must be treated as success, got %v", err)
	}
}

func TestDeleteQueueTags_ServerError(t *testing.T) {
	stubDeleteTagFns(t, okSRN, func(context.Context, *client.SCPClient, string) error { return errors.New("500 Internal Server Error") })
	if err := deleteQueueTags(context.Background(), nil, "q-1"); err == nil {
		t.Fatal("expected an error for a 500 response")
	}
}

func TestDeleteQueueTags_SRNError(t *testing.T) {
	calls := 0
	stubDeleteTagFns(t,
		func(*client.SCPClient, string, string, string, bool) (string, error) { return "", errors.New("no srn") },
		func(context.Context, *client.SCPClient, string) error { calls++; return nil })
	if err := deleteQueueTags(context.Background(), nil, "q-1"); err == nil {
		t.Fatal("expected an error when the SRN cannot be computed")
	}
	if calls != 0 {
		t.Fatalf("delete must not be called without an SRN, got %d calls", calls)
	}
}

func TestDeleteQueueTags_Panic(t *testing.T) {
	stubDeleteTagFns(t, okSRN, func(context.Context, *client.SCPClient, string) error { panic("boom") })
	if err := deleteQueueTags(context.Background(), nil, "q-1"); err == nil {
		t.Fatal("a panic must be converted to an error")
	}
}

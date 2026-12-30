// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package whomst

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// identifyServer starts Karl's typed identify socket in a temporary folder.
func identifyServer(
	t *testing.T, handler http.HandlerFunc,
) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "wm")
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "karl.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		_ = os.RemoveAll(dir)
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		_ = server.Close()
		_ = os.RemoveAll(dir)
	})
	return dir
}

// TestKarlIndexReadsTypedIdentify reads the typed socket operation.
//
//	tests: OpenKarl, KarlIndex.Identify, karlIdentity, identifyReply
//	behaviour: Karl's typed identities become sessions and harnesses
//	added: 2026-12-29
func TestKarlIndexReadsTypedIdentify(t *testing.T) {
	ctx := context.Background()
	if _, err := OpenKarl(ctx, ""); !errors.Is(err, ErrNoIndex) {
		t.Errorf("empty dir: %v", err)
	}
	saw := make(chan string, 4)
	dir := identifyServer(t, func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Asked string `json:"asked"`
		}
		if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		saw <- ask.Asked
		w.Header().Set("Content-Type", "application/json")
		switch ask.Asked {
		case "ses_123":
			_, _ = w.Write([]byte(`{"identities":[{"key":` +
				`"opencode:key","platform":"opencode",` +
				`"native":"ses_123"}]}`))
		case "missing":
			_, _ = w.Write([]byte(`{"identities":[]}`))
		default:
			_, _ = w.Write([]byte(`{"identities":[{"key":"codex:a",` +
				`"platform":"codex","native":"a"},` +
				`{"key":"claude:b","platform":"claude","native":"b"}]}`))
		}
	})
	index, err := OpenKarl(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := index.Identify(ctx, "ses_123")
	if err != nil {
		t.Fatal(err)
	}
	want := Session{Key: "opencode:key", Harness: "opencode",
		Native: "ses_123"}
	if len(got) != 1 || got[0] != want {
		t.Errorf("got %#v, want %#v", got, want)
	}
	if asked := <-saw; asked != "ses_123" {
		t.Errorf("asked %q", asked)
	}
	got, err = index.Identify(ctx, "missing")
	if err != nil || len(got) != 0 {
		t.Errorf("missing: %#v, %v", got, err)
	}
	<-saw
	got, err = index.Identify(ctx, "many")
	if err != nil || len(got) != 2 || got[0].Harness != "codex" ||
		got[1].Native != "b" {
		t.Errorf("many: %#v, %v", got, err)
	}
	<-saw
}

// TestKarlIndexReportsIdentifyFailures reports each failure path.
//
//	tests: OpenKarl, KarlIndex.Identify
//	behaviour: missing sockets, refusals and bad replies are errors
//	anti-test of: TestKarlIndexReadsTypedIdentify
//	added: 2026-12-29
func TestKarlIndexReportsIdentifyFailures(t *testing.T) {
	ctx := context.Background()
	dir := identifyServer(t, func(w http.ResponseWriter,
		r *http.Request) {
		var ask struct {
			Asked string `json:"asked"`
		}
		_ = json.NewDecoder(r.Body).Decode(&ask)
		if ask.Asked == "bad-json" {
			_, _ = w.Write([]byte(`not json`))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"reason":"karl is loading"}`))
	})
	index, err := OpenKarl(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := index.Identify(ctx, "bad-json"); err == nil {
		t.Error("bad JSON read succeeded")
	}
	if _, err := index.Identify(ctx, "down"); err == nil ||
		!strings.Contains(err.Error(), "loading") {
		t.Errorf("reason error %v", err)
	}
	absent, err := OpenKarl(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := absent.Identify(ctx, "x"); err == nil {
		t.Error("absent karl succeeded")
	}
	old := newRequest
	newRequest = func(context.Context, string, string,
		io.Reader) (*http.Request, error) {
		return nil, errors.New("request failed")
	}
	t.Cleanup(func() { newRequest = old })
	if _, err := index.Identify(ctx, "x"); err == nil ||
		!strings.Contains(err.Error(), "request failed") {
		t.Errorf("request error %v", err)
	}
}

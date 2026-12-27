package catalog

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testLimit = 1 << 20

func serve(t *testing.T, status int, tag, body string) (string, *http.Header) {
	t.Helper()
	sent := &http.Header{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*sent = r.Header.Clone()
		w.Header().Set("ETag", tag)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, sent
}

func TestFetch(t *testing.T) {
	url, sent := serve(t, http.StatusOK, `"v2"`, "{}")
	body, tag, current, err := Fetch(context.Background(), http.DefaultClient, url, `"v1"`, testLimit)
	if err != nil || current || string(body) != "{}" || tag != `"v2"` {
		t.Fatalf("Fetch = %q, %q, %v, %v", body, tag, current, err)
	}
	if got := sent.Get("User-Agent"); got != "lich" {
		t.Errorf("User-Agent = %q", got)
	}
	if got := sent.Get("If-None-Match"); got != `"v1"` {
		t.Errorf("If-None-Match = %q", got)
	}
}

func TestFetchWithNoETagHeldAsksUnconditionally(t *testing.T) {
	url, sent := serve(t, http.StatusOK, "", "")
	body, tag, current, err := Fetch(context.Background(), http.DefaultClient, url, "", testLimit)
	if err != nil || current || len(body) != 0 || tag != "" {
		t.Fatalf("Fetch = %q, %q, %v, %v", body, tag, current, err)
	}
	if _, ok := (*sent)["If-None-Match"]; ok {
		t.Errorf("If-None-Match sent with no ETag held: %q", sent.Get("If-None-Match"))
	}
}

func TestFetchSaysTheCopyHeldIsCurrent(t *testing.T) {
	url, _ := serve(t, http.StatusNotModified, `"v1"`, "")
	body, tag, current, err := Fetch(context.Background(), http.DefaultClient, url, `"v1"`, testLimit)
	if err != nil || !current || body != nil || tag != "" {
		t.Fatalf("Fetch = %q, %q, %v, %v", body, tag, current, err)
	}
}

func TestFetchRefusesAnotherStatus(t *testing.T) {
	url, _ := serve(t, http.StatusNotFound, `"v1"`, "gone")
	body, _, current, err := Fetch(context.Background(), http.DefaultClient, url, "", testLimit)
	if err == nil || err.Error() != "status 404" || current || body != nil {
		t.Fatalf("Fetch = %q, %v, %v", body, current, err)
	}
}

func TestFetchHoldsTheBodyToTheLimit(t *testing.T) {
	url, _ := serve(t, http.StatusOK, "", strings.Repeat(" ", testLimit))
	body, _, _, err := Fetch(context.Background(), http.DefaultClient, url, "", testLimit)
	if err != nil || len(body) != testLimit {
		t.Fatalf("at the limit: %d bytes, %v", len(body), err)
	}

	url, _ = serve(t, http.StatusOK, "", strings.Repeat(" ", testLimit+1))
	body, _, _, err = Fetch(context.Background(), http.DefaultClient, url, "", testLimit)
	if err == nil || err.Error() != "larger than the 1 MiB lich accepts" || body != nil {
		t.Fatalf("over the limit: %d bytes, %v", len(body), err)
	}
}

func TestFetchStopsWithItsContext(t *testing.T) {
	url, _ := serve(t, http.StatusOK, "", "{}")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := Fetch(ctx, http.DefaultClient, url, "", testLimit); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want canceled", err)
	}
}

package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.2.0", "1.1.0", true},
		{"1.1.1", "1.1.0", true},
		{"2.0.0", "1.9.9", true},
		{"1.10.0", "1.9.0", true},
		{"1.1.0", "1.1.0", false},
		{"1.1.0", "1.2.0", false},
		{"v1.2.0", "1.1.0", true},
		{"1.1.0", "1.1.0-3-gabc1234", false}, // a build after the 1.1.0 tag
		{"1.2", "1.1.9", true},
		{"1.2.0", "dev", true},
		{"1.2.0", "fb0134a", true},
		{"garbage", "1.0.0", false},
		{"", "1.0.0", false},
		{"1.2.3.4", "1.0.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestLatest(t *testing.T) {
	var agent, accept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent, accept = r.Header.Get("User-Agent"), r.Header.Get("Accept")
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte(`{"tag_name":"v1.2.0","html_url":"https://github.com/AristarhUcolov/SyncPods/releases/tag/v1.2.0","draft":false}`))
		case "/elsewhere":
			w.Write([]byte(`{"tag_name":"v1.2.0","html_url":"https://example.com/download"}`))
		case "/badtag":
			w.Write([]byte(`{"tag_name":"nightly","html_url":"https://github.com/AristarhUcolov/SyncPods/releases/tag/nightly"}`))
		default:
			http.Error(w, "rate limited", http.StatusForbidden)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	rel, err := Latest(ctx, srv.Client(), srv.URL+"/ok", "SyncPods/1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "1.2.0" || rel.URL != "https://github.com/AristarhUcolov/SyncPods/releases/tag/v1.2.0" {
		t.Errorf("release = %+v", rel)
	}
	if agent != "SyncPods/1.1.0" || accept != "application/vnd.github+json" {
		t.Errorf("headers: User-Agent %q, Accept %q", agent, accept)
	}

	rel, err = Latest(ctx, srv.Client(), srv.URL+"/elsewhere", "SyncPods/1.1.0")
	if err != nil || rel.URL != ReleasesURL {
		t.Errorf("a link outside the project must fall back to the releases page: %+v, %v", rel, err)
	}
	if _, err := Latest(ctx, srv.Client(), srv.URL+"/badtag", "SyncPods/1.1.0"); err == nil {
		t.Error("a tag that isn't a version must fail")
	}
	if _, err := Latest(ctx, srv.Client(), srv.URL+"/limited", "SyncPods/1.1.0"); err == nil {
		t.Error("an HTTP error must fail")
	}
}

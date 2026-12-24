package versions

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

var testDigest = "sha256:" + strings.Repeat("ab", 32)

func TestDockerHubDigest(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("scope"); got != "repository:miabi/agent:pull" {
			t.Errorf("scope = %q", got)
		}
		_, _ = w.Write([]byte(`{"token":"tok"}`))
	})
	mux.HandleFunc("/v2/miabi/agent/manifests/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" || !strings.Contains(r.Header.Get("Accept"), "image.index") {
			t.Errorf("headers = %v", r.Header)
		}
		switch r.URL.Path {
		case "/v2/miabi/agent/manifests/0.7.0":
			w.Header().Set("Docker-Content-Digest", testDigest)
		case "/v2/miabi/agent/manifests/0.7.1":
		case "/v2/miabi/agent/manifests/0.7.2":
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	hub := &DockerHub{AuthURL: srv.URL, RegistryURL: srv.URL, Client: srv.Client()}

	got, err := hub.Digest("miabi/agent:0.7.0")
	if err != nil || got != testDigest {
		t.Fatalf("Digest = %q, %v", got, err)
	}
	for tag, want := range map[string]string{"0.7.1": "returned", "0.7.2": "429", "9.9.9": "not on Docker Hub"} {
		if _, err := hub.Digest("miabi/agent:" + tag); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", tag, err, want)
		}
	}
}

func TestBumpRecordsDigest(t *testing.T) {
	root := t.TempDir()
	calls := 0
	digest := func(image string) (string, error) {
		calls++
		if image != "miabi/agent:0.7.0" {
			t.Errorf("image = %q", image)
		}
		return testDigest, nil
	}
	m := mustBump(t, root, BumpInput{Component: "agent", Version: "0.7.0", Digest: digest})
	if m.Stable.ImageDigest != testDigest {
		t.Fatalf("digest = %q", m.Stable.ImageDigest)
	}
	if err := Validate(root, ""); err != nil {
		t.Fatal(err)
	}
	mustBump(t, root, BumpInput{Component: "agent", Version: "0.7.0", SkipOlder: true, Digest: digest})
	if calls != 1 {
		t.Fatalf("a skipped version must not be looked up, got %d lookups", calls)
	}

	path := ManifestPath(root, "agent")
	bad := strings.Replace(mustRead(t, path), testDigest, "sha256:abc", 1)
	if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Validate(root, ""); err == nil || !strings.Contains(err.Error(), "image_digest") {
		t.Fatalf("err = %v", err)
	}
}

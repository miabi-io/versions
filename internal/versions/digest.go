package versions

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Without these the registry answers with a single platform's manifest, whose digest pins one architecture.
var manifestTypes = []string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}

// DockerHub looks up image digests on Docker Hub.
type DockerHub struct {
	AuthURL     string
	RegistryURL string
	Client      *http.Client
}

// NewDockerHub returns a client for the public registry.
func NewDockerHub() *DockerHub {
	return &DockerHub{
		AuthURL:     "https://auth.docker.io",
		RegistryURL: "https://registry-1.docker.io",
		Client:      &http.Client{Timeout: 30 * time.Second},
	}
}

// Digest returns the digest that image ("repo/name:tag") points at, covering all its platforms.
func (h *DockerHub) Digest(image string) (string, error) {
	repo, tag, ok := strings.Cut(image, ":")
	if !ok {
		return "", fmt.Errorf("image %q has no tag", image)
	}
	token, err := h.token(repo)
	if err != nil {
		return "", fmt.Errorf("digest of %s: %w", image, err)
	}
	req, err := http.NewRequest(http.MethodHead, h.RegistryURL+"/v2/"+repo+"/manifests/"+tag, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", strings.Join(manifestTypes, ", "))
	resp, err := h.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("digest of %s: %w", image, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("image %s is not on Docker Hub: push it before publishing", image)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("digest of %s: registry answered %s", image, resp.Status)
	}
	digest := resp.Header.Get("Docker-Content-Digest")
	if !digestPattern.MatchString(digest) {
		return "", fmt.Errorf("digest of %s: registry returned %q", image, digest)
	}
	return digest, nil
}

func (h *DockerHub) token(repo string) (string, error) {
	q := url.Values{"service": {"registry.docker.io"}, "scope": {"repository:" + repo + ":pull"}}
	resp, err := h.Client.Get(h.AuthURL + "/token?" + q.Encode())
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token request answered %s", resp.Status)
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("token response: %w", err)
	}
	return body.Token, nil
}

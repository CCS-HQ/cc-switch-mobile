package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ccswitch-mobile/internal/model"
)

func testPNGBytes() []byte {
	return []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15c\x44\x00\x00\x00\rIDATx\x9cc`\x00\x00\x00\x02\x00\x01H\xaf\xa4q\x00\x00\x00\x00IEND\xaeB`\x82")
}

func TestAccountAvatarDataURI(t *testing.T) {
	s := NewService(Options{DataDir: t.TempDir()})
	defer s.Close()

	pngBytes := testPNGBytes()
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	got := s.AccountAvatar("github_copilot", "gh-1", dataURI)
	if !bytes.Equal(got, pngBytes) {
		t.Fatalf("expected decoded PNG bytes, got %d bytes", len(got))
	}

	if got := s.AccountAvatar("github_copilot", "gh-1", "data:image/svg+xml;base64,PHN2Zy8+"); got != nil {
		t.Fatalf("expected SVG data URI to be rejected")
	}
}

func TestAccountAvatarPrefetchDiskCacheAndUnpairPurge(t *testing.T) {
	pngBytes := testPNGBytes()
	const deviceID = "dev-test-avatar"
	const token = "tok-123"
	const avatarURL = "https://avatars.githubusercontent.com/u/99?v=4"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/pair":
			_ = json.NewEncoder(w).Encode(model.PairResponse{
				Token:      token,
				DeviceID:   deviceID,
				DeviceName: "Test-PC",
				Platform:   "windows",
				AppVersion: "4.0.63",
			})
		case "/api/v1/info":
			_ = json.NewEncoder(w).Encode(model.InfoResponse{
				DeviceID:   deviceID,
				DeviceName: "Test-PC",
				Platform:   "windows",
				AppVersion: "4.0.63",
				ServerTime: time.Now().UnixMilli(),
			})
		case "/api/v1/auth/overview":
			_ = json.NewEncoder(w).Encode(model.AuthOverview{
				GeneratedAt:  time.Now().UnixMilli(),
				QuotaDisplay: "left",
				Sections: []model.AuthSection{
					{
						Target: "github_copilot",
						Name:   "GitHub Copilot",
						Icon:   "githubcopilot",
						Accounts: []model.AuthAccount{
							{
								ID:        "gh-99",
								Login:     "octocat",
								AvatarURL: avatarURL,
								Domain:    "github.com",
								IsDefault: true,
							},
						},
					},
				},
			})
		case "/api/v1/auth/avatar":
			if r.URL.Query().Get("target") != "github_copilot" || r.URL.Query().Get("accountId") != "gh-99" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case "/api/v1/usage/overview":
			_ = json.NewEncoder(w).Encode(model.UsageOverview{GeneratedAt: time.Now().UnixMilli(), Currency: "USD"})
		case "/api/v1/events":
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	host := strings.TrimPrefix(srv.URL, "http://")
	dir := t.TempDir()
	s := NewService(Options{DataDir: dir})
	authEvents := make(chan struct{}, 10)
	unsub := s.Subscribe(func(topic Topic) {
		if topic == TopicAuth {
			select {
			case authEvents <- struct{}{}:
			default:
			}
		}
	})
	defer unsub()

	if _, err := s.Pair(context.Background(), []string{host}, "123456"); err != nil {
		t.Fatalf("pair failed: %v", err)
	}

	deadline := time.After(3 * time.Second)
	for {
		if got := s.AccountAvatar("github_copilot", "gh-99", avatarURL); bytes.Equal(got, pngBytes) {
			break
		}
		select {
		case <-authEvents:
		case <-deadline:
			t.Fatalf("timed out waiting for prefetched avatar")
		}
	}
	s.Close()

	// Offline restart with same DataDir must still serve the cached avatar from disk.
	srv.Close()
	offline := NewService(Options{DataDir: dir})
	defer offline.Close()
	if got := offline.AccountAvatar("github_copilot", "gh-99", avatarURL); !bytes.Equal(got, pngBytes) {
		t.Fatalf("expected disk-cached avatar after offline restart, got %d bytes", len(got))
	}

	if err := offline.UnpairHost(deviceID); err != nil {
		t.Fatalf("unpair failed: %v", err)
	}
	if got := offline.AccountAvatar("github_copilot", "gh-99", avatarURL); got != nil {
		t.Fatalf("expected avatar purged after unpair")
	}
}

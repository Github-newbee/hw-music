package huawei

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestAudioCacheScopes(t *testing.T) {
	a := &Session{userID: "42", token: "first"}
	key := a.AudioCacheKey("song")
	a.token = "restored"
	if key != a.AudioCacheKey("song") || key == a.AudioCacheKey("other") || key == (*Session)(nil).AudioCacheKey("song") || key == (&Session{userID: "43"}).AudioCacheKey("song") {
		t.Fatal("incorrect account or song isolation")
	}
}

func TestDownloadAudio(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	for _, tc := range []struct {
		name       string
		status     int
		length     int64
		mime, body string
		ok         bool
	}{
		{"audio", 200, 3, "audio/mpeg", "abc", true}, {"chunked", 200, -1, "application/octet-stream", "xyz", true},
		{"short", 200, 4, "audio/mpeg", "abc", false}, {"partial", 206, 3, "audio/mpeg", "abc", false},
		{"error page", 200, 3, "text/html", "bad", false}, {"empty", 200, 0, "audio/mpeg", "", false},
		{"too large", 200, 65 << 20, "audio/mpeg", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "cdn.tingmall.com" || r.Header.Get("Authorization") != "" {
					t.Fatal("unexpected CDN request")
				}
				res := respond(tc.body)
				res.StatusCode, res.ContentLength = tc.status, tc.length
				res.Header.Set("Content-Type", tc.mime)
				return res, nil
			})}
			var dst bytes.Buffer
			err := DownloadAudio(context.Background(), "https://cdn.tingmall.com/song", &dst)
			if (err == nil) != tc.ok || (tc.ok && dst.String() != tc.body) {
				t.Fatal(err, dst.String())
			}
		})
	}
	if err := DownloadAudio(context.Background(), "https://elsewhere.example/song", &strings.Builder{}); err == nil {
		t.Fatal("untrusted CDN")
	}
}

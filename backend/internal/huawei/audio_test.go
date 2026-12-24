package huawei

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"hw-music/internal/playlog"
)

func TestAudioCacheScopes(t *testing.T) {
	a := &Session{userID: "42", token: "first"}
	key := a.AudioCacheKey("song")
	a.token = "restored"
	if key != a.AudioCacheKey("song") || key == a.AudioCacheKey("other") || key == (*Session)(nil).AudioCacheKey("song") || key == (&Session{userID: "43"}).AudioCacheKey("song") {
		t.Fatal("incorrect account or song isolation")
	}
}

func TestOpenAudio(t *testing.T) {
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
		{"truncated large response", 200, 65 << 20, "audio/mpeg", "", false},
		{"download type", 200, 6, "application/force-download", "ID3abc", true},
		{"mp3 frame", 200, 4, "binary/octet-stream", "\xff\xfb\x90\x64", true},
		{"download error page", 200, -1, "application/download", "<html>denied</html>", false},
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
			audio, err := OpenAudio(context.Background(), "https://cdn.tingmall.com/song", "", "")
			if err == nil {
				defer audio.Body.Close()
				err = audio.CopyTo(&dst)
			}
			if (err == nil) != tc.ok || (tc.ok && dst.String() != tc.body) {
				t.Fatal(err, dst.String())
			}
		})
	}
	if _, err := OpenAudio(context.Background(), "https://elsewhere.example/song", "", ""); err == nil {
		t.Fatal("untrusted CDN")
	}
}

func TestAudioRanges(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	for _, tc := range []struct {
		name, span, etag, mime string
		play, cache            bool
	}{
		{"valid", "bytes 3-5/6", `"one"`, "audio/mpeg", true, true},
		{"mixed case", "Bytes   3-5 / 6", `"one"`, "audio/mpeg", true, true},
		{"equals separator", "bytes=3-5/6", `"one"`, "audio/mpeg", true, true},
		{"unknown size", "bytes 3-5/*", `"one"`, "audio/mpeg", true, false},
		{"missing validator", "bytes 3-5/6", "", "audio/mpeg", true, false},
		{"weak validator", "bytes 3-5/6", `W/"one"`, "audio/mpeg", true, false},
		{"wrong offset", "bytes 0-2/6", `"one"`, "audio/mpeg", false, false},
		{"overrun", "bytes 3-6/8", `"one"`, "audio/mpeg", false, false},
		{"incorrect length", "bytes 3-4/6", `"one"`, "audio/mpeg", false, false},
		{"impossible total", "bytes 3-5/5", `"one"`, "audio/mpeg", false, false},
		{"error on seek", "bytes 3-5/6", `"one"`, "text/html", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Range") != "bytes=3-5" {
					t.Fatal("seek restarted from zero")
				}
				res := respond("def")
				res.StatusCode, res.ContentLength = 206, 3
				res.Header.Set("Content-Type", tc.mime)
				res.Header.Set("Content-Range", tc.span)
				res.Header.Set("ETag", tc.etag)
				return res, nil
			})}
			audio, err := OpenAudio(t.Context(), "https://cdn.dbankcdn.cn/song", "bytes=3-5", "audio/mpeg")
			if err != nil {
				if tc.play {
					t.Fatal(err)
				}
				return
			}
			defer audio.Body.Close()
			total := "6"
			if strings.HasSuffix(tc.span, "/*") {
				total = "*"
			}
			if !tc.play || audio.Cacheable != tc.cache || audio.ContentRange != "bytes 3-5/"+total {
				t.Fatal("invalid range decision", audio.Cacheable, audio.ContentRange)
			}
			var dst bytes.Buffer
			if err := audio.CopyTo(&dst); err != nil || dst.String() != "def" {
				t.Fatal("wrong playback bytes", err)
			}
		})
	}
}

func TestInitialRangeFallback(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	var logs bytes.Buffer
	ctx := playlog.With(t.Context(), slog.New(slog.NewJSONHandler(&logs, nil)))
	requests := 0
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		if requests == 1 && r.Header.Get("Range") == "bytes=0-4194303" {
			res := respond("bad")
			res.StatusCode, res.ContentLength = 206, 3
			res.Header.Set("Content-Range", "invalid-private-header")
			return res, nil
		}
		if requests != 2 || r.Header.Get("Range") != "" {
			t.Fatal("unexpected retry")
		}
		res := respond("valid")
		res.ContentLength = 5
		res.Header.Set("Content-Type", "audio/mpeg")
		res.Header.Add("Cache-Control", "private")
		res.Header.Add("Cache-Control", "no-store")
		return res, nil
	})}
	a, err := OpenAudio(ctx, "https://cdn.dbankcdn.cn/song?private-url", "bytes=0-4194303", "")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Body.Close()
	body, err := io.ReadAll(a.Body)
	if err != nil || string(body) != "valid" || a.Cacheable || a.ContentRange != "" {
		t.Fatal("invalid fallback response", err)
	}
	if !strings.Contains(logs.String(), "invalid_range") || strings.Contains(logs.String(), "private") {
		t.Fatal("missing or unsafe range diagnostics")
	}
}

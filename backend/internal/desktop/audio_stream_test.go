package desktop

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"hw-music/internal/huawei"
)

func streamRequest(ticket, span string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/media/"+ticket, nil)
	r.SetPathValue("ticket", ticket)
	if span != "" {
		r.Header.Set("Range", span)
	}
	return r
}

func TestAudioStreamPlaybackAndCache(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	log := slog.New(slog.DiscardHandler)
	cache := &audioCache{dir: t.TempDir()}
	defer cache.closeStreams()
	manager := &sessionManager{}
	requests := 0
	http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Host == "api-drcn.music.dbankcloud.cn" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"result":{"resultCode":"000000"},"fileURL":"https://cdn.tingmall.com/track?private"}`))}, nil
		}
		if r.URL.Host != "cdn.tingmall.com" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected CDN request")
		}
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("ETag", `"one"`)
		http.ServeContent(w, r, "track.mp3", time.Time{}, strings.NewReader("abcdefgh"))
		return w.Result(), nil
	})
	play := func(w *httptest.ResponseRecorder) *huawei.Playback {
		media, err := cache.play(w, httptest.NewRequest("GET", "/api/play?id=42", nil), manager, log)
		if err != nil {
			t.Fatal(err)
		}
		return media
	}
	media := play(httptest.NewRecorder())
	if media == nil || !strings.HasPrefix(media.URL, "/media/") || strings.Contains(media.URL, "private") || requests != 1 {
		t.Fatal("expected an opaque playback URL, no eager CDN download")
	}
	ticket := strings.TrimPrefix(media.URL, "/media/")
	for _, part := range []struct{ span, contentRange, body string }{{"bytes=0-3", "bytes 0-3/8", "abcd"}, {"bytes=6-", "bytes 6-7/8", "gh"}, {"bytes=4-", "bytes 4-7/8", "efgh"}} {
		w := httptest.NewRecorder()
		cache.serveStream(w, streamRequest(ticket, part.span), nil)
		if w.Code != 206 || w.Header().Get("Content-Range") != part.contentRange || w.Body.String() != part.body {
			t.Fatal(w.Code, w.Header(), w.Body.String())
		}
		if part.body != "efgh" && cache.serve(httptest.NewRecorder(), (*huawei.Session)(nil).AudioCacheKey("42")) {
			t.Fatal("published incomplete ranges")
		}
	}
	cache.release(ticket)
	w := httptest.NewRecorder()
	cache.serveStream(w, streamRequest(ticket, ""), nil)
	if w.Code != 404 {
		t.Fatal("a released stream was reusable")
	}
	w = httptest.NewRecorder()
	if play(w) != nil || requests != 4 || !bytes.Contains(w.Body.Bytes(), []byte("abcdefgh")) || bytes.Contains(w.Body.Bytes(), []byte("private")) {
		t.Fatal("cache miss, duplicate download or signed URL persisted", requests)
	}
}

func TestAudioStreamNotCached(t *testing.T) {
	for _, mode := range []string{"no-store", "short", "partial", "oversize", "disk error", "changed validator"} {
		t.Run(mode, func(t *testing.T) {
			c := &audioCache{dir: t.TempDir()}
			if mode == "disk error" {
				c.dir = t.TempDir() + "/file"
				if err := os.WriteFile(c.dir, []byte("blocked"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			ticket := strings.TrimPrefix(c.register("42", "key", huawei.Playback{}, slog.New(slog.DiscardHandler)), "/media/")
			defer c.release(ticket)
			s := c.streams[ticket]
			a := &huawei.AudioResponse{Body: io.NopCloser(strings.NewReader("abc")), Length: 3, Size: 3, Cacheable: true}
			switch mode {
			case "no-store":
				a.Cacheable = false
			case "short":
				a.Length, a.Size = 4, 4
			case "partial", "changed validator":
				a.Size = 6
			case "oversize":
				a.Size = maxCachedTrack + 1
			}
			var out bytes.Buffer
			err := c.streamBody(ticket, s, &out, a)
			if (err != nil) != (mode == "short") || out.String() != "abc" {
				t.Fatal("playback affected by cache policy", err)
			}
			if mode == "changed validator" {
				a.Start, a.Validator, a.Body = 3, "v2", io.NopCloser(strings.NewReader("def"))
				if err := c.streamBody(ticket, s, &out, a); err != nil || out.String() != "abcdef" {
					t.Fatal("seek failed", err)
				}
			}
			if c.serve(httptest.NewRecorder(), "key") {
				t.Fatal("unsafe cache hit")
			}
			c.release(ticket)
			if mode != "disk error" {
				if entries, err := os.ReadDir(c.dir); err != nil || len(entries) != 0 {
					t.Fatal("abandoned temporary file", err)
				}
			}
		})
	}
}

func TestMislabeledStreamCanSeekWithoutCaching(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	c := &audioCache{dir: t.TempDir()}
	key := (*huawei.Session)(nil).AudioCacheKey("42")
	ticket := strings.TrimPrefix(c.register("42", key, huawei.Playback{URL: "https://cdn.dbankcdn.cn/song"}, slog.New(slog.DiscardHandler)), "/media/")
	defer c.release(ticket)
	body := "ID3" + strings.Repeat("a", 1021) + "tail"
	http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "application/force-download")
		w.Header().Set("ETag", `"same"`)
		http.ServeContent(w, r, "song", time.Time{}, strings.NewReader(body))
		return w.Result(), nil
	})
	for _, part := range []struct{ span, want string }{{"bytes=0-1023", body[:1024]}, {"bytes=1024-", body[1024:]}} {
		w := httptest.NewRecorder()
		c.serveStream(w, streamRequest(ticket, part.span), nil)
		if w.Code != 206 || w.Header().Get("Content-Type") != "audio/mpeg" || w.Body.String() != part.want {
			t.Fatal("lost or rejected valid audio", part.span, w.Code, w.Body.Len())
		}
	}
	if c.serve(httptest.NewRecorder(), key) {
		t.Fatal("untrusted type was persisted")
	}
}

func TestAudioStreamReleaseCancelsDownload(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	started := make(chan struct{})
	http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
		close(started)
		<-r.Context().Done()
		if r.Context().Err() != context.Canceled {
			t.Error("stream timed out instead of being canceled")
		}
		return nil, r.Context().Err()
	})
	c := &audioCache{dir: t.TempDir()}
	key := (*huawei.Session)(nil).AudioCacheKey("42")
	ticket := strings.TrimPrefix(c.register("42", key, huawei.Playback{URL: "https://cdn.tingmall.com/song"}, slog.New(slog.DiscardHandler)), "/media/")
	done := make(chan struct{})
	go func() { defer close(done); c.serveStream(httptest.NewRecorder(), streamRequest(ticket, ""), nil) }()
	<-started
	c.release(ticket)
	<-done
	if c.serve(httptest.NewRecorder(), key) {
		t.Fatal("canceled download entered the cache")
	}
}

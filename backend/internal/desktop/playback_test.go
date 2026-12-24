package desktop

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"hw-music/internal/huawei"
)

func TestCachedFavoriteInterruption(t *testing.T) {
	var output bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&output, nil))
	cache := &audioCache{dir: t.TempDir()}
	var session *huawei.Session
	key := session.AudioCacheKey("private-id")
	if err := cache.store(key, huawei.Playback{}, func(w io.Writer) error {
		_, err := io.WriteString(w, "audio")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/play?id=private-id&attempt=7&favorite=1&durationMs=0", nil)
	w := httptest.NewRecorder()
	if media, err := cache.play(w, r, &sessionManager{}, log); media != nil || err != nil || !strings.Contains(w.Body.String(), "audio") {
		t.Fatal("cache replay failed", err)
	}
	q, _ := url.ParseQuery("id=private-id&attempt=7&event=error&elapsedMs=95000&positionMs=91250&durationMs=240000&code=3&ready=2&network=1&played=1&cached=1&message=private")
	if !recordMediaEvent(log, q) {
		t.Fatal("media error discarded")
	}
	q.Set("event", "private")
	if recordMediaEvent(log, q) {
		t.Fatal("accepted arbitrary event name")
	}
	q.Set("event", "error")
	q.Set("code", "private")
	if recordMediaEvent(log, q) || strings.Contains(output.String(), "private") {
		t.Fatal("untrusted text in log")
	}
	var selected, hit, failure struct {
		Msg, Song                 string
		Attempt, PositionMs, Code int
		Played, Cached, Favorite  bool
	}
	dec := json.NewDecoder(&output)
	if dec.Decode(&selected) != nil || dec.Decode(&hit) != nil || dec.Decode(&failure) != nil ||
		!selected.Favorite || selected.Song == "" || selected.Song != failure.Song || hit.Msg != "cache.hit" ||
		failure.Msg != "media.error" || failure.Attempt != 7 || failure.PositionMs != 91250 || failure.Code != 3 || !failure.Played || !failure.Cached {
		t.Fatal(selected, hit, failure)
	}
}

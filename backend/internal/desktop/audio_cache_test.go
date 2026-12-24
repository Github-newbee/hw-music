package desktop

import (
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hw-music/internal/huawei"
)

func (c *audioCache) store(key string, media huawei.Playback, download func(io.Writer) error) error {
	entry, err := c.begin(key, media)
	if err != nil {
		return err
	}
	defer entry.discard()
	if err := download(entry.audio); err != nil {
		return err
	}
	return c.publish(key, entry)
}

func TestAudioCacheReplay(t *testing.T) {
	c := &audioCache{dir: t.TempDir()}
	key := (*huawei.Session)(nil).AudioCacheKey("a")
	if c.serve(httptest.NewRecorder(), key) {
		t.Fatal("unexpected hit")
	}
	store := func(w io.Writer) error { _, err := io.WriteString(w, "complete audio"); return err }
	if err := c.store(key, huawei.Playback{Preview: true}, store); err != nil {
		t.Fatal(err)
	}
	// A failed replacement must never publish its partial download.
	if err := c.store(key, huawei.Playback{}, func(w io.Writer) error { io.WriteString(w, "partial"); return errors.New("disconnected") }); err == nil {
		t.Fatal("partial accepted")
	}
	restarted := &audioCache{dir: c.dir}
	w := httptest.NewRecorder()
	if !restarted.serve(w, key) {
		t.Fatal("restart missed complete file")
	}
	r := httptest.NewRequest("POST", "/", w.Body)
	r.Header.Set("Content-Type", w.Header().Get("Content-Type"))
	var media huawei.Playback
	if err := json.Unmarshal([]byte(r.FormValue("metadata")), &media); err != nil || !media.Preview {
		t.Fatal(media, err)
	}
	f, _, err := r.FormFile("audio")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil || string(data) != "complete audio" {
		t.Fatal(string(data), err)
	}
	old := time.Now().Add(-audioCacheAge - time.Second)
	if err := os.Chtimes(filepath.Join(c.dir, key+".audio"), old, old); err != nil {
		t.Fatal(err)
	}
	if c.serve(httptest.NewRecorder(), key) {
		t.Fatal("expired hit")
	}
}

func TestAudioCacheEviction(t *testing.T) {
	c := &audioCache{dir: t.TempDir()}
	for _, name := range []string{"old.audio", "new.audio"} {
		if err := os.WriteFile(filepath.Join(c.dir, name), []byte("123"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(c.dir, "old.audio"), old, old); err != nil {
		t.Fatal(err)
	}
	c.prune(3)
	if _, err := os.Stat(filepath.Join(c.dir, "old.audio")); !os.IsNotExist(err) {
		t.Fatal("old entry survived", err)
	}
	if _, err := os.Stat(filepath.Join(c.dir, "new.audio")); err != nil {
		t.Fatal(err)
	}
}

package desktop

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"
)

const audioCacheAge = 7 * 24 * time.Hour
const audioCacheBudget = 512 << 20

type audioCache struct {
	dir    string
	mu     sync.Mutex
	active map[string]bool
}

func newAudioCache() *audioCache {
	c := &audioCache{active: make(map[string]bool)}
	if root, err := os.UserCacheDir(); err == nil {
		c.dir = filepath.Join(root, "HW Music", "audio-v1")
	}
	return c
}

// Each entry is the complete multipart response, so a hit opens just one file.
func (c *audioCache) serve(w http.ResponseWriter, key string) bool {
	if c.dir == "" {
		return false
	}
	f, err := os.Open(filepath.Join(c.dir, key+".audio"))
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || time.Since(info.ModTime()) > audioCacheAge {
		return false
	}
	w.Header().Set("Content-Type", "multipart/form-data; boundary="+key)
	io.Copy(w, f)
	return true
}

func (c *audioCache) fill(key string, media huawei.Playback, log *slog.Logger) {
	if c.dir == "" {
		log.Info("cache.disabled")
		return
	}
	c.mu.Lock()
	if c.active[key] || len(c.active) >= 2 {
		c.mu.Unlock()
		log.Info("cache.busy")
		return
	}
	c.active[key] = true
	c.mu.Unlock()
	go func() {
		defer func() { c.mu.Lock(); delete(c.active, key); c.mu.Unlock() }()
		raw := media.URL
		media.URL = "" // Do not persist the signed audio URL.
		ctx := playlog.With(context.Background(), log)
		err := c.store(key, media, func(w io.Writer) error { return huawei.DownloadAudio(ctx, raw, w) })
		log.Info("cache.store", "ok", err == nil)
	}()
}

func (c *audioCache) store(key string, media huawei.Playback, download func(io.Writer) error) error {
	if err := os.MkdirAll(c.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(c.dir, "*.part")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	body := multipart.NewWriter(f)
	if err := body.SetBoundary(key); err != nil {
		return err
	}
	meta, err := body.CreateFormField("metadata")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(meta).Encode(media); err != nil {
		return err
	}
	audio, err := body.CreateFormFile("audio", "track")
	if err != nil {
		return err
	}
	if err := download(audio); err != nil {
		return err
	}
	if err := body.Close(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), filepath.Join(c.dir, key+".audio")); err != nil {
		return err
	}
	c.prune(audioCacheBudget)
	return nil
}

func (c *audioCache) prune(budget int64) {
	entries, _ := os.ReadDir(c.dir)
	var files []os.FileInfo
	var total int64
	for _, e := range entries {
		if e.IsDir() || !(strings.HasSuffix(e.Name(), ".audio") || strings.HasSuffix(e.Name(), ".part")) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if time.Since(info.ModTime()) > audioCacheAge {
			os.Remove(filepath.Join(c.dir, e.Name()))
		} else if strings.HasSuffix(e.Name(), ".audio") {
			files = append(files, info)
			total += info.Size()
		}
	}
	if total <= budget {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().Before(files[j].ModTime()) })
	for _, f := range files {
		if os.Remove(filepath.Join(c.dir, f.Name())) == nil {
			total -= f.Size()
		}
		if total <= budget {
			break
		}
	}
}

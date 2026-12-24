package desktop

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"hw-music/internal/huawei"
)

const audioCacheAge = 7 * 24 * time.Hour
const audioCacheBudget = 512 << 20

type audioCache struct {
	dir     string
	mu      sync.Mutex
	streams map[string]*audioStream
}

func newAudioCache() *audioCache {
	c := &audioCache{}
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

// A partial entry is private to one playback. Only publish a complete file.
type cacheEntry struct {
	file      *os.File
	body      *multipart.Writer
	audio     io.Writer
	written   int64
	size      int64
	validator string
}

func (c *audioCache) begin(key string, media huawei.Playback) (*cacheEntry, error) {
	if err := os.MkdirAll(c.dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(c.dir, "*.part")
	if err != nil {
		return nil, err
	}
	entry := &cacheEntry{file: f, body: multipart.NewWriter(f)}
	defer func() {
		if entry.audio == nil {
			entry.discard()
		}
	}()
	if err := entry.body.SetBoundary(key); err != nil {
		return nil, err
	}
	meta, err := entry.body.CreateFormField("metadata")
	if err != nil {
		return nil, err
	}
	media.URL = "" // Never persist the signed CDN URL.
	if err := json.NewEncoder(meta).Encode(media); err != nil {
		return nil, err
	}
	audio, err := entry.body.CreateFormFile("audio", "track")
	if err != nil {
		return nil, err
	}
	entry.audio = audio
	return entry, nil
}

func (e *cacheEntry) discard() {
	e.file.Close()
	os.Remove(e.file.Name())
}

func (c *audioCache) publish(key string, e *cacheEntry) error {
	if err := e.body.Close(); err != nil {
		return err
	}
	if err := e.file.Close(); err != nil {
		return err
	}
	if err := os.Rename(e.file.Name(), filepath.Join(c.dir, key+".audio")); err != nil {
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

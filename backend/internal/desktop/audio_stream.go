package desktop

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"
)

const maxCachedTrack = 64 << 20

// Only /api/play can issue a ticket. Range requests refer to that exact
// resolution, never a URL or a filesystem path supplied by the WebView.
type audioStream struct {
	id, key string
	media   huawei.Playback
	ctx     context.Context
	cancel  context.CancelFunc
	pending *time.Timer
	// Protected by audioCache.mu. While writing, the handler owns the file.
	writing   bool
	partial   *cacheEntry
	mediaType string
}

func (c *audioCache) register(id, key string, media huawei.Playback, log *slog.Logger) string {
	ticket := rand.Text()
	ctx, cancel := context.WithCancel(playlog.With(context.Background(), log))
	s := &audioStream{id: id, key: key, media: media, ctx: ctx, cancel: cancel}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.streams == nil {
		c.streams = make(map[string]*audioStream)
	}
	c.streams[ticket] = s
	// An aborted fetch may never deliver its ticket to the player.
	s.pending = time.AfterFunc(time.Minute, func() { c.release(ticket) })
	return "/media/" + ticket
}

func (c *audioCache) release(ticket string) {
	c.mu.Lock()
	s := c.streams[ticket]
	delete(c.streams, ticket)
	c.mu.Unlock()
	if s != nil {
		s.close()
	}
}

func (c *audioCache) closeStreams() {
	c.mu.Lock()
	streams := c.streams
	c.streams = nil
	c.mu.Unlock()
	for _, s := range streams {
		s.close()
	}
}

func (s *audioStream) close() {
	s.pending.Stop()
	s.cancel()
	if s.partial != nil {
		s.partial.discard()
	}
}

func (c *audioCache) serveStream(w http.ResponseWriter, r *http.Request, session *huawei.Session) {
	ticket := r.PathValue("ticket")
	c.mu.Lock()
	s := c.streams[ticket]
	var knownType string
	if s != nil {
		knownType = s.mediaType
	}
	c.mu.Unlock()
	if s == nil || s.key != session.AudioCacheKey(s.id) {
		http.NotFound(w, r)
		return
	}
	s.pending.Stop()
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	log := playlog.From(ctx)
	audio, err := huawei.OpenAudio(ctx, s.media.URL, r.Header.Get("Range"), knownType)
	if err != nil {
		log.Warn("media.open_error", "canceled", ctx.Err() != nil)
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer audio.Body.Close()
	if audio.Start == 0 {
		c.mu.Lock()
		s.mediaType = audio.Type
		c.mu.Unlock()
	}
	h := w.Header()
	h.Set("Content-Type", audio.Type)
	h.Set("Cache-Control", "no-store")
	h.Set("Accept-Ranges", "bytes")
	if audio.Length >= 0 {
		h.Set("Content-Length", strconv.FormatInt(audio.Length, 10))
	}
	if audio.ContentRange != "" {
		h.Set("Content-Range", audio.ContentRange)
		w.WriteHeader(http.StatusPartialContent)
	}
	if err := c.streamBody(ticket, s, w, audio); err != nil {
		log.Warn("media.read_error", "canceled", ctx.Err() != nil)
	}
}

// Disk errors, out-of-order seeks and overlapping requests must not block
// playback. Only consecutive bytes of the same resource may become a hit.
func (c *audioCache) streamBody(ticket string, s *audioStream, w io.Writer, a *huawei.AudioResponse) error {
	c.mu.Lock()
	e := s.partial
	if c.streams[ticket] != s || s.writing || !a.Cacheable || a.Size > maxCachedTrack ||
		(e == nil && a.Start != 0) || (e != nil && (e.written != a.Start || e.size != a.Size || e.validator != a.Validator)) {
		c.mu.Unlock()
		return a.CopyTo(w)
	}
	s.writing, s.partial = true, nil
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		s.writing = false
		active := c.streams[ticket] == s
		if active {
			s.partial = e
		}
		c.mu.Unlock()
		if !active && e != nil {
			e.discard()
		}
	}()
	if e == nil {
		var err error
		e, err = c.begin(s.key, s.media)
		if err != nil {
			playlog.From(s.ctx).Warn("cache.disabled")
			return a.CopyTo(w)
		}
		e.size, e.validator = a.Size, a.Validator
	}
	err := a.CopyTo(io.MultiWriter(w, e))
	if err != nil || e.audio == nil || s.ctx.Err() != nil {
		e.discard()
		e = nil
		return err
	}
	if e.size < 0 || e.written == e.size {
		storeErr := c.publish(s.key, e)
		if storeErr != nil {
			e.discard()
		}
		playlog.From(s.ctx).Info("cache.store", "ok", storeErr == nil)
		e = nil
	}
	return nil
}

// A failed cache is dropped independently of the WebView's response.
func (e *cacheEntry) Write(p []byte) (int, error) {
	if e.audio != nil {
		e.written += int64(len(p))
		if e.written > maxCachedTrack {
			e.audio = nil
		} else if _, err := e.audio.Write(p); err != nil {
			e.audio = nil
		}
	}
	return len(p), nil
}

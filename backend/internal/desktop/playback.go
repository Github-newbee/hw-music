package desktop

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"
)

func playbackLogger(log *slog.Logger, q url.Values) *slog.Logger {
	attempt, _ := strconv.ParseUint(q.Get("attempt"), 10, 53)
	return log.With("song", playlog.Song(q.Get("id")), "attempt", attempt)
}

func (c *audioCache) play(w http.ResponseWriter, r *http.Request, service *sessionManager, log *slog.Logger) (*huawei.Playback, error) {
	view := service.snapshot()
	q := r.URL.Query()
	id := q.Get("id")
	key := view.session.AudioCacheKey(id)
	log = playbackLogger(log, q)
	duration, _ := strconv.ParseUint(q.Get("durationMs"), 10, 53)
	log.Info("select", "favorite", q.Has("favorite"), "listMs", duration, "signedIn", view.session != nil, "refresh", q.Has("refresh"))
	if !q.Has("refresh") && c.serve(w, key) {
		log.Info("cache.hit")
		return nil, nil
	}
	log.Info("resolve", "quality", 1)
	ctx := playlog.With(r.Context(), log)
	media, err := view.play(ctx, id)
	if err != nil {
		return nil, err
	}
	if c.dir != "" {
		media.URL = c.register(id, key, *media, log)
	}
	return media, nil
}

// Only accept known event names and numeric fields. Never persist WebView messages or URLs.
func recordMediaEvent(log *slog.Logger, q url.Values) bool {
	event := q.Get("event")
	switch event {
	case "loadedmetadata", "playing", "pause", "waiting", "stalled", "ended", "error", "rejected":
	default:
		return false
	}
	if q.Get("id") == "" || len(q.Get("id")) > 128 {
		return false
	}
	fields := make([]any, 0, 18)
	for _, name := range []string{"elapsedMs", "positionMs", "durationMs", "code", "ready", "network"} {
		value, err := strconv.ParseUint(q.Get(name), 10, 53)
		if err != nil {
			return false
		}
		fields = append(fields, name, value)
	}
	fields = append(fields, "played", q.Has("played"), "cached", q.Has("cached"), "preview", q.Has("preview"))
	playbackLogger(log, q).Info("media."+event, fields...)
	return true
}

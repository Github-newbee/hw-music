package desktop

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"hw-music/internal/playlog"
)

var errAccountChanged = errors.New("登录状态已改变，请重新打开收藏。")

func (s *musicService) favorites(r *http.Request, log *slog.Logger) (any, error) {
	q := r.URL.Query()
	version, err := strconv.ParseUint(q.Get("sessionVersion"), 10, 64)
	if err != nil {
		return nil, errAccountChanged
	}
	s.mu.Lock()
	session := s.session
	if session == nil || version != s.sessionVersion {
		s.mu.Unlock()
		return nil, errAccountChanged
	}
	var result any
	var id string
	if r.Method == http.MethodGet {
		s.mu.Unlock()
		start, parseErr := strconv.Atoi(q.Get("start"))
		if parseErr != nil {
			return nil, errors.New("收藏分页位置无效。")
		}
		ctx := playlog.With(r.Context(), log.With("request", "favorites", "start", start))
		result, err = session.Favorites(ctx, start)
	} else {
		id = q.Get("id")
		target := q.Get("liked")
		if len(q["id"]) != 1 || len(q["liked"]) != 1 || (target != "1" && target != "0") {
			s.mu.Unlock()
			return nil, errors.New("收藏操作无效。")
		}
		if s.favoriteWrites[id] != nil {
			s.mu.Unlock()
			return nil, errors.New("这首歌正在同步收藏，请稍后重试。")
		}
		if s.favoriteWrites == nil {
			s.favoriteWrites = make(map[string]context.CancelFunc)
		}
		ctx, cancel := context.WithCancel(r.Context())
		s.favoriteWrites[id] = cancel
		s.mu.Unlock()

		err = session.SetFavorite(playlog.With(ctx, log), id, target == "1")
		cancel()
		result = struct{}{}
	}
	if s.expireSession(session, err) {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != session {
		return nil, errAccountChanged
	}
	if r.Method == http.MethodPost {
		delete(s.favoriteWrites, id)
	}
	return result, err
}

package desktop

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"
)

var errAccountChanged = errors.New("登录状态已改变，请重新打开收藏。")

func favorites(s *sessionManager, r *http.Request, log *slog.Logger) (any, error) {
	q := r.URL.Query()
	version, err := strconv.ParseUint(q.Get("sessionVersion"), 10, 64)
	if err != nil {
		return nil, errAccountChanged
	}
	view := s.snapshot()
	if view.session == nil || view.version != version {
		return nil, errAccountChanged
	}
	if r.Method == http.MethodGet {
		start, err := strconv.Atoi(q.Get("start"))
		if err != nil {
			return nil, errors.New("收藏分页位置无效。")
		}
		ctx := playlog.With(r.Context(), log.With("request", "favorites", "start", start))
		return view.favorites(ctx, start)
	}
	target := q.Get("liked")
	if len(q["id"]) != 1 || len(q["liked"]) != 1 || (target != "1" && target != "0") {
		return nil, errors.New("收藏操作无效。")
	}
	return struct{}{}, view.setFavorite(playlog.With(r.Context(), log), q.Get("id"), target == "1")
}

func (v sessionView) setFavorite(ctx context.Context, id string, liked bool) error {
	s := v.manager
	s.mu.Lock()
	if s.session != v.session {
		s.mu.Unlock()
		return errAccountChanged
	}
	if s.favoriteWrites[id] != nil {
		s.mu.Unlock()
		return errors.New("这首歌正在同步收藏，请稍后重试。")
	}
	if s.favoriteWrites == nil {
		s.favoriteWrites = make(map[string]context.CancelFunc)
	}
	ctx, cancel := context.WithCancel(ctx)
	s.favoriteWrites[id] = cancel
	s.mu.Unlock()

	err := v.session.SetFavorite(ctx, id, liked)
	cancel()
	if s.expireSession(v.session, err) {
		return err
	}
	// A rejected mutation can trigger recovery, but is never replayed.
	if errors.Is(err, huawei.ErrReauthorize) {
		s.mu.Lock()
		recovering := s.requestRecoveryLocked(v.session, "favorites")
		s.mu.Unlock()
		if !recovering {
			s.updateReauthorization(v.session, err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != v.session {
		return errAccountChanged
	}
	delete(s.favoriteWrites, id)
	return err
}

func (s *sessionManager) cancelFavoriteWritesLocked() {
	for _, cancel := range s.favoriteWrites {
		cancel()
	}
	s.favoriteWrites = nil
}

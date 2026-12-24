package desktop

import (
	"context"
	"errors"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"
)

// Bind cache lookup and network requests to the same account and recovery round.
type sessionView struct {
	manager  *sessionManager
	session  *huawei.Session
	version  uint64
	recovery *ssoRecovery
}

func (s *sessionManager) snapshot() sessionView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sessionView{manager: s, session: s.session, version: s.sessionVersion, recovery: s.recovery}
}

func (v sessionView) play(ctx context.Context, id string) (*huawei.Playback, error) {
	return readSession(ctx, v, "play", func(session *huawei.Session) (*huawei.Playback, error) {
		return session.Play(ctx, id)
	})
}

func (v sessionView) favorites(ctx context.Context, start int) (*huawei.SongPage, error) {
	return readSession(ctx, v, "favorites", func(session *huawei.Session) (*huawei.SongPage, error) {
		return session.Favorites(ctx, start)
	})
}

// Only idempotent reads may wait for a shared grant and replay once. Canceling
// one read abandons that waiter, not the recovery other requests may still need.
func readSession[T any](ctx context.Context, v sessionView, source string, read func(*huawei.Session) (*T, error)) (*T, error) {
	s, session := v.manager, v.session
	result, err := read(session)
	if errors.Is(err, huawei.ErrReauthorize) {
		if next := s.recoverRead(ctx, session, v.recovery, source); next != nil {
			session = next
			result, err = read(session)
			denied := errors.Is(err, huawei.ErrReauthorize)
			if denied {
				s.replayDenied(v.recovery)
			}
			if source == "play" {
				playlog.From(ctx).Info("sso.replay", "resolved", err == nil, "denied", denied)
			}
		} else if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if s.expireSession(session, err) {
		return nil, err
	}
	if err != nil || session != v.session {
		s.updateReauthorization(session, err)
	}
	if source == "favorites" {
		// A successful page remains valid across same-account SSO rotations,
		// but an obsolete refusal must not sign out the replacement session.
		s.mu.Lock()
		stale := s.session != session && (err != nil || s.session == nil || s.sessionVersion != v.version)
		s.mu.Unlock()
		if stale {
			return nil, errAccountChanged
		}
	}
	return result, err
}

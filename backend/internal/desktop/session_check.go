package desktop

import (
	"context"
	"errors"
	"time"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"
)

func (s *sessionManager) sessionContext(request string) context.Context {
	ctx := context.Background()
	if s.sessionLog != nil {
		ctx = playlog.With(ctx, s.sessionLog.With("request", request))
	}
	return ctx
}

// Only a verified check clears the hint; a cache hit says nothing about the session.
func (s *sessionManager) updateReauthorization(session *huawei.Session, err error) {
	denied := errors.Is(err, huawei.ErrReauthorize)
	if session == nil || (err != nil && !denied) {
		return
	}
	s.mu.Lock()
	if s.session != session || s.reauthorize == denied || s.attempt != nil {
		s.mu.Unlock()
		return
	}
	// A successful API check cannot recreate the browser after restart or
	// after recovery stopped. Only a new scan can restore that capability.
	if !denied && s.recovery == nil && s.loginConfig.useSSO() {
		s.mu.Unlock()
		return
	}
	s.reauthorize = denied
	s.message = ""
	version := s.sessionVersion
	s.mu.Unlock()
	if s.onReauthorize != nil {
		s.onReauthorize(version)
	}
}

func (s *sessionManager) monitorSession(ctx context.Context, session *huawei.Session, version uint64, browser *ssoBrowser, round *ssoRecovery) {
	interval := 5 * time.Minute
	useSSO := s.loginConfig.useSSO()
	if useSSO {
		interval = 15 * time.Minute
	}
	// Only a confirmed cross-API denial wakes the isolated browser.
	defer func() {
		if browser != nil {
			browser.close()
		}
	}()
	denials := 0
	timer := time.NewTimer(session.NextCheck(interval))
	defer timer.Stop()
	for ctx.Err() == nil {
		var wake <-chan struct{}
		if round != nil {
			wake = round.wake
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
			if ctx.Err() != nil {
				return
			}
			if round.from == nil {
				round = nil // Repeated replay refusal stopped recovery.
			} else {
				previous := session
				session, round = s.attemptSSO(session, browser, round)
				if session != previous {
					denials = 0
				}
			}
			if round == nil {
				browser.close()
				browser = nil
				if denials >= 2 {
					playlog.From(ctx).Info("session.paused", "denials", denials)
					return
				}
			}
			timer.Reset(session.NextCheck(interval))
			continue
		case <-timer.C:
		}
		probe, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := session.Check(probe)
		cancel()
		if ctx.Err() != nil {
			return
		}
		playlog.From(ctx).Info("session.check", "verified", err == nil, "failed", err != nil, "invalid", errors.Is(err, huawei.ErrInvalidSession))
		if s.expireSession(session, err) {
			if s.onSessionExpired != nil {
				s.onSessionExpired(version)
			}
			return
		}
		if errors.Is(err, huawei.ErrReauthorize) {
			denials++
			s.mu.Lock()
			recovering := s.requestRecoveryLocked(session, "periodic")
			s.mu.Unlock()
			if recovering {
				continue
			}
		} else {
			denials = 0
		}
		s.updateReauthorization(session, err)
		if useSSO && denials >= 2 {
			playlog.From(ctx).Info("session.paused", "denials", denials)
			if browser == nil {
				return
			}
			continue
		}
		timer.Reset(session.NextCheck(interval))
	}
}

package desktop

import (
	"context"
	"errors"
	"time"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"
)

func (s *musicService) sessionContext(request string) context.Context {
	ctx := context.Background()
	if s.sessionLog != nil {
		ctx = playlog.With(ctx, s.sessionLog.With("request", request))
	}
	return ctx
}

func (s *musicService) activateSessionLocked(session *huawei.Session, browser *ssoBrowser) {
	sameAccount := s.session != nil && s.session.SameAccount(session)
	if s.session != nil {
		s.clearSessionLocked()
	}
	s.restoreState = ""
	s.reauthorize = false
	s.session = session
	if !sameAccount {
		s.sessionVersion++
	}
	if s.onSessionExpired != nil {
		ctx, cancel := context.WithCancel(s.sessionContext("periodic"))
		s.cancelCheck = cancel
		if browser != nil {
			browser.recovery = &ssoRecovery{ctx: ctx, wake: make(chan struct{})}
			s.recovery = browser.recovery
		}
		go s.monitorSession(ctx, session, s.sessionVersion, browser)
	}
}

// Only a verified check clears the hint; a cache hit says nothing about the session.
func (s *musicService) updateReauthorization(session *huawei.Session, err error) {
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

func (s *musicService) monitorSession(ctx context.Context, session *huawei.Session, version uint64, browser *ssoBrowser) {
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
		if browser != nil {
			wake = browser.recovery.wake
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
			if ctx.Err() != nil {
				return
			}
			if browser.recovery.from == nil {
				browser.recovery = nil // Repeated replay refusal stopped recovery.
			} else if next := s.attemptSSO(session, browser); next != session {
				session = next
				denials = 0
			}
			if browser.recovery == nil {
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
			s.onSessionExpired(version)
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

// Closing the player cancels outstanding work without removing the saved login.
func (s *musicService) shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearSessionLocked()
}

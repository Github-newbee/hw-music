package desktop

import (
	"context"
	"time"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"
)

type ssoBrowser struct {
	authorize func(context.Context, *huawei.Attempt) authorizationResult
	close     func()
	trace     huawei.SSOTrace
	recovery  *ssoRecovery
}

const recoveryCooldown = 5 * time.Minute

// One round per verified session or failed attempt. Keep each completed
// result for its own waiters, never for requests from a later round.
type ssoRecovery struct {
	ctx        context.Context
	wake       chan struct{}
	done       chan struct{}
	from, next *huawei.Session
	notBefore  time.Time
	failures   int
}

func (s *musicService) requestRecoveryLocked(session *huawei.Session, source string) bool {
	r := s.recovery
	if r == nil || s.session != session || s.attempt != nil {
		return false
	}
	if r.from == nil {
		if remaining := time.Until(r.notBefore); remaining > 0 {
			playlog.From(r.ctx).Info("sso.cooldown", "source", source, "remainingMs", remaining.Milliseconds())
			return false
		}
		r.from = session
		r.done = make(chan struct{})
		playlog.From(r.ctx).Info("sso.request", "source", source)
		close(r.wake)
	}
	return true
}

func (s *musicService) recoverRead(ctx context.Context, session *huawei.Session, r *ssoRecovery, source string) *huawei.Session {
	if r == nil || ctx.Err() != nil {
		return nil
	}
	s.mu.Lock()
	if s.recovery == r {
		s.requestRecoveryLocked(session, source)
	}
	if r.from != session {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil
	case <-r.ctx.Done():
		return nil
	case <-r.done:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil || r.ctx.Err() != nil || s.session != r.next || s.attempt != nil {
		return nil
	}
	return r.next
}

// Count a cross-API refusal once per round even when several reads
// shared the same verified grant.
func (s *musicService) replayDenied(previous *ssoRecovery) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.recovery
	if r == nil || r.from != nil || s.session != previous.next {
		return
	}
	r.failures = previous.failures + 1
	if r.failures >= 2 {
		s.recovery = nil
		close(r.wake) // No request: release the browser without another grant.
		playlog.From(r.ctx).Info("sso.stopped", "reason", "replay_denied")
	}
}

// The browser only supplies a fresh authorization code. A successful redirect
// is not a successful recovery until loginex and the account check both pass.
func (s *musicService) attemptSSO(current *huawei.Session, browser *ssoBrowser) *huawei.Session {
	r := browser.recovery
	log := playlog.From(r.ctx).With("phase", "recover")
	ctx := playlog.With(r.ctx, log)
	a := huawei.NewAttempt(s.loginConfig.id, s.loginConfig.redirect)
	a.Trace = &browser.trace
	log.Info("sso.start")
	result := browser.authorize(ctx, a)
	var next *huawei.Session
	if ctx.Err() == nil && result.code != "" {
		var err error
		next, err = a.Exchange(ctx, result.code, "", nil)
		switch {
		case err != nil:
			result.outcome = "exchange_failed"
		case !current.SameAccount(next):
			next = nil
			result.outcome = "account_mismatch"
		default:
			result.outcome = "verified"
		}
	}
	s.mu.Lock()
	browser.recovery = nil
	if s.recovery != r || ctx.Err() != nil || s.session != current || s.attempt != nil {
		if s.recovery == r {
			s.recovery = nil
		}
		close(r.done)
		s.mu.Unlock()
		log.Info("sso.result", "outcome", "superseded")
		return current
	}
	version := s.sessionVersion
	failures := 0
	if next != nil {
		s.session = next
		s.reauthorize = false
		s.cancelFavoriteWritesLocked()
		s.message = ""
		r.next = next
	} else {
		failures = r.failures + 1
		s.reauthorize = true
		s.message = "免扫码恢复未通过，已保留当前登录。请用原帐号重新扫码。"
	}
	// Only transient failures are eligible for a second attempt, and only
	// on another confirmed denial after the cooldown, never on a timer.
	transient := result.outcome == "exchange_failed" || result.outcome == "load_error" || result.outcome == "timeout"
	if next != nil || (transient && failures < 2) {
		browser.recovery = &ssoRecovery{
			ctx: r.ctx, wake: make(chan struct{}),
			notBefore: time.Now().Add(recoveryCooldown), failures: failures,
		}
	}
	s.recovery = browser.recovery
	close(r.done)
	s.mu.Unlock()
	log.Info("sso.result", "outcome", result.outcome, "recoveryEnabled", browser.recovery != nil)
	if next != nil {
		s.saveRefreshedSession(next, current)
		current = next
	}
	if s.onReauthorize != nil {
		s.onReauthorize(version)
	}
	return current
}

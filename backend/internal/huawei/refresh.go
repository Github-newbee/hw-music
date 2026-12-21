package huawei

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"time"

	"hw-music/internal/playlog"
)

// Only a live OAuth login can renew. The Windows credential never contains OAuth tokens.
type renewal struct {
	mu                              sync.Mutex // protects the music token, refresh token and in-flight exchange
	clientID, clientSecret, refresh string
	pending                         *refreshCall
	next                            time.Time
	onRefresh                       func(current, previous *Session)
}

type refreshCall struct {
	done   chan struct{}
	cancel context.CancelFunc
	err    error
	stage  string
	next   time.Time
}

func (s *Session) currentToken() string {
	if s == nil {
		return ""
	}
	if r := s.renewal; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	return s.token
}

// NextCheck lets the existing session monitor wake at the grant deadline
// even when login verification or a previous check took several seconds.
func (s *Session) NextCheck(interval time.Duration) time.Duration {
	if r := s.renewal; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.next.IsZero() {
			return min(interval, time.Until(r.next))
		}
	}
	return interval
}

// StopRefresh revokes this process's ability to renew after logout.
func (s *Session) StopRefresh() {
	if r := s.renewal; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.refresh = ""
		r.next = time.Time{}
		if r.pending != nil {
			r.pending.cancel()
		}
	}
}

func (s *Session) refresh(ctx context.Context, rejected string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r := s.renewal
	r.mu.Lock()
	if r.refresh == "" {
		r.mu.Unlock()
		return ErrInvalidSession
	}
	if s.token != rejected {
		r.mu.Unlock()
		return nil // A concurrent request already replaced the rejected token.
	}
	if call := r.pending; call != nil {
		r.mu.Unlock()
		select {
		case <-call.done:
			return call.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	// A track change must not cancel a rotating grant shared by other requests.
	shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	call := &refreshCall{done: make(chan struct{}), cancel: cancel}
	r.pending = call
	refresh := r.refresh
	r.mu.Unlock()

	next, rotated, err := call.renewMusic(shared, r.clientID, r.clientSecret, refresh, s.userID)
	r.mu.Lock()
	if r.refresh == "" {
		call.stage = "stopped"
		err = ErrInvalidSession
	} else if rotated != "" {
		// Rotation takes effect even if loginex or session verification timed out.
		r.refresh = rotated
	}
	if err == nil {
		call.stage = "complete"
		s.token = next.token
		r.next = call.next
	}
	r.mu.Unlock()

	if err == nil && r.onRefresh != nil {
		r.onRefresh(s, &Session{token: rejected, userID: s.userID})
	}
	playlog.From(ctx).Info("session.refresh", "refreshStage", call.stage, "ok", err == nil, "invalid", errors.Is(err, ErrInvalidSession))
	r.mu.Lock()
	call.err = err
	r.pending = nil
	close(call.done)
	r.mu.Unlock()
	return err
}

func (call *refreshCall) renewMusic(ctx context.Context, clientID, clientSecret, refresh, userID string) (*Session, string, error) {
	call.stage = "oauth"
	form := url.Values{
		"grant_type": {"refresh_token"}, "client_id": {clientID},
		"client_secret": {clientSecret}, "refresh_token": {refresh},
	}
	oauth, err := exchangeOAuth(ctx, form)
	if err != nil {
		return nil, "", err
	}
	call.next = oauth.refreshAt
	call.stage = "music_login"
	next, err := loginMusic(ctx, oauth.Access)
	if err != nil {
		return nil, oauth.Refresh, err
	}
	if next.userID != userID {
		call.stage = "account_mismatch"
		return nil, "", ErrInvalidSession
	}
	call.stage = "verify"
	return next, oauth.Refresh, checkSession(ctx, next.token)
}

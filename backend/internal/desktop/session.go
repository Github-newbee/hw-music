package desktop

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"hw-music/internal/huawei"
)

type restoreState string

const (
	restoreChecking restoreState = "checking"
	restoreRetry    restoreState = "retry"
)

type sessionStatus struct {
	Configured     bool         `json:"configured"`
	LoggedIn       bool         `json:"loggedIn"`
	SessionVersion uint64       `json:"sessionVersion"`
	Reauthorize    bool         `json:"reauthorize"`
	Pending        bool         `json:"pending"`
	Restore        restoreState `json:"restore"`
	Message        string       `json:"message"`
}

// The host supplies the authorization UI and notifications before startup.
// All mutable state below mu belongs to the manager, never to a window.
type sessionManager struct {
	loginConfig      loginConfig
	vault            credentialStore
	sessionLog       *slog.Logger
	authorize        authorizer
	onSessionExpired func(uint64)
	onReauthorize    func(uint64)

	mu             sync.Mutex
	session        *huawei.Session
	sessionVersion uint64
	favoriteWrites map[string]context.CancelFunc
	message        string
	attempt        *huawei.Attempt
	cancelLogin    context.CancelFunc
	cancelCheck    context.CancelFunc
	recovery       *ssoRecovery
	restoreState   restoreState
	restoreID      uint64
	reauthorize    bool
}

func (s *sessionManager) status() sessionStatus {
	cfg := s.loginConfig
	s.mu.Lock()
	defer s.mu.Unlock()
	return sessionStatus{
		Configured:     huawei.Configured(cfg.id, cfg.redirect),
		LoggedIn:       s.session != nil,
		SessionVersion: s.sessionVersion,
		Reauthorize:    s.reauthorize,
		Pending:        s.attempt != nil || s.restoreState == restoreChecking,
		Restore:        s.restoreState,
		Message:        s.message,
	}
}

func (s *sessionManager) activateSessionLocked(session *huawei.Session, browser *ssoBrowser) {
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
	if s.onSessionExpired != nil || browser != nil {
		ctx, cancel := context.WithCancel(s.sessionContext("periodic"))
		s.cancelCheck = cancel
		if browser != nil {
			s.recovery = &ssoRecovery{ctx: ctx, wake: make(chan struct{})}
		}
		go s.monitorSession(ctx, session, s.sessionVersion, browser, s.recovery)
	}
}

func (s *sessionManager) expireSession(session *huawei.Session, err error) bool {
	if session == nil || !errors.Is(err, huawei.ErrInvalidSession) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != session {
		return false
	}
	s.clearSessionLocked()
	s.discardExpiredCredentialLocked(session.Credential())
	return true
}

func (s *sessionManager) clearSessionLocked() {
	if s.cancelCheck != nil {
		s.cancelCheck()
		s.cancelCheck = nil
	}
	s.recovery = nil
	s.restoreID++
	s.restoreState = ""
	if s.cancelLogin != nil {
		s.cancelLogin()
		s.cancelLogin = nil
	}
	s.cancelFavoriteWritesLocked()
	if s.session != nil {
		s.session.StopRefresh()
	}
	s.session = nil
	s.reauthorize = false
	s.attempt = nil
}

func (s *sessionManager) logout() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.remove(); err != nil {
		return err
	}
	s.clearSessionLocked()
	s.message = "已退出本次会话。"
	return nil
}

// Closing the player cancels outstanding work without removing the saved login.
func (s *sessionManager) shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearSessionLocked()
}

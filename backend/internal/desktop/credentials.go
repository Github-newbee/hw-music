package desktop

import (
	"bytes"
	"errors"
	"runtime"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"

	"github.com/danieljoos/wincred"
)

// One named generic credential belongs to the current Windows user on this PC.
type credentialStore string

func (v credentialStore) load() ([]byte, error) {
	c, err := wincred.GetGenericCredential(string(v))
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("无法读取 Windows 凭据。")
	}
	return c.CredentialBlob, nil
}

func (v credentialStore) save(session *huawei.Session) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	blob, err := session.Credential()
	if err != nil {
		return err
	}
	c := wincred.NewGenericCredential(string(v))
	c.CredentialBlob = blob
	return c.Write()
}

func (v credentialStore) remove() error {
	if runtime.GOOS != "windows" {
		return nil
	}
	err := wincred.NewGenericCredential(string(v)).Delete()
	if err != nil && !errors.Is(err, wincred.ErrElementNotFound) {
		return errors.New("无法清除 Windows 凭据，请重试退出。")
	}
	return nil
}

func (s *sessionManager) startRestore() {
	if runtime.GOOS != "windows" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.beginRestoreLocked()
}

func (s *sessionManager) beginRestoreLocked() {
	s.restoreID++
	id := s.restoreID
	s.restoreState = restoreChecking
	s.reauthorize = false
	s.message = "正在验证保存的登录…"
	go func() {
		blob, err := s.vault.load()
		var session *huawei.Session
		ctx := s.sessionContext("restore")
		if err == nil && blob != nil {
			session, err = huawei.RestoreSession(ctx, blob)
		}
		playlog.From(ctx).Info("session.check", "saved", blob != nil, "verified", session != nil,
			"failed", err != nil, "invalid", errors.Is(err, huawei.ErrInvalidSession))
		s.finishRestore(id, blob, session, err)
	}()
}

func (s *sessionManager) finishRestore(id uint64, blob []byte, session *huawei.Session, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != s.restoreID || s.restoreState != restoreChecking {
		return
	}
	s.restoreState = ""
	switch {
	case errors.Is(err, huawei.ErrInvalidSession):
		s.discardExpiredCredentialLocked(blob, nil)
	case err != nil:
		s.restoreState = restoreRetry
		s.reauthorize = blob != nil
		s.message = "暂时无法验证保存的登录，请稍后重试。"
		if s.reauthorize {
			s.message = "无法验证保存的登录。请重试验证，或用原帐号重新扫码。"
		}
	default:
		if session != nil {
			s.activateSessionLocked(session, nil)
		}
		s.message = ""
		if session != nil && s.loginConfig.useSSO() {
			s.reauthorize = true
			s.message = "已恢复登录。用原帐号重新扫码可启用按需恢复。"
		}
	}
}

func (s *sessionManager) discardExpiredCredentialLocked(blob []byte, encodeErr error) {
	s.message = huawei.ErrInvalidSession.Error()
	if runtime.GOOS != "windows" || s.vault == "" {
		return
	}
	// Another instance may have saved a new login during the request.
	current, readErr := s.vault.load()
	if encodeErr != nil || readErr != nil || (bytes.Equal(current, blob) && s.vault.remove() != nil) {
		s.message += " Windows 凭据未能清除。"
	}
}

func (s *sessionManager) saveRefreshedSession(current, previous *huawei.Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.session != current || runtime.GOOS != "windows" || s.vault == "" {
		return
	}
	// Do not overwrite a different login saved by another process.
	before, err := previous.Credential()
	if err != nil {
		return
	}
	saved, err := s.vault.load()
	if err == nil && bytes.Equal(saved, before) {
		if err := s.vault.save(current); err != nil {
			s.message = "已续期，但 Windows 凭据保存失败。关闭后需重新扫码。"
		}
	}
}

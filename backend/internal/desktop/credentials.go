package desktop

import (
	"bytes"
	"context"
	"errors"
	"runtime"

	"github.com/danieljoos/wincred"
	"hw-music/internal/huawei"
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

func (s *musicService) startRestore() {
	if runtime.GOOS != "windows" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.beginRestoreLocked()
}

func (s *musicService) beginRestoreLocked() {
	s.restoreID++
	id := s.restoreID
	s.restoreState = "checking"
	s.message = "正在验证保存的登录…"
	go func() {
		blob, err := s.vault.load()
		var session *huawei.Session
		if err == nil && blob != nil {
			session, err = huawei.RestoreSession(context.Background(), blob)
		}
		s.finishRestore(id, blob, session, err)
	}()
}

func (s *musicService) finishRestore(id uint64, blob []byte, session *huawei.Session, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != s.restoreID || s.restoreState != "checking" {
		return
	}
	s.restoreState = ""
	switch {
	case errors.Is(err, huawei.ErrInvalidSession):
		s.message = huawei.ErrInvalidSession.Error()
		// Another instance may have saved a new login during the network check.
		current, readErr := s.vault.load()
		if readErr != nil || (bytes.Equal(current, blob) && s.vault.remove() != nil) {
			s.message += " Windows 凭据未能清除。"
		}
	case err != nil:
		s.restoreState = "retry"
		s.message = "暂时无法验证保存的登录，请稍后重试。"
	default:
		s.session = session
		s.message = ""
	}
}

func (s *musicService) logout() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.remove(); err != nil {
		return err
	}
	s.restoreID++
	s.restoreState = ""
	s.session = nil
	s.attempt = nil
	s.message = "已退出本次会话。"
	return nil
}

package desktop

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"

	"hw-music/internal/huawei"

	"github.com/joho/godotenv"
)

type authorizationResult struct {
	code, outcome, message string
}

// A successful scan may retain its isolated browser for later silent grants.
type authorizer func(ctx context.Context, attempt *huawei.Attempt, keepSSO bool) (authorizationResult, *ssoBrowser)

type loginConfig struct {
	id, redirect, clientSecret string
	err                        error
}

func (cfg loginConfig) useSSO() bool {
	return cfg.clientSecret == "" && huawei.Configured(cfg.id, cfg.redirect)
}

func readLoginConfig(path string) loginConfig {
	const clientID = "HW_MUSIC_CLIENT_ID"
	const redirectURI = "HW_MUSIC_REDIRECT_URI"
	// Never load the application secret from a distributed file or pass it
	// through to WebView2 children. This runs once before any windows exist.
	const secretKey = "HW_MUSIC_CLIENT_SECRET"
	secret := strings.TrimSpace(os.Getenv(secretKey))
	if secret != "" {
		if err := os.Unsetenv(secretKey); err != nil {
			return loginConfig{err: errors.New("无法从进程环境移除应用密钥，请检查登录配置。")}
		}
	}
	id, hasID := os.LookupEnv(clientID)
	redirect, hasRedirect := os.LookupEnv(redirectURI)
	if path != "" && (!hasID || !hasRedirect) {
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			values, err := godotenv.UnmarshalBytes(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
			if err != nil {
				return loginConfig{err: errors.New("扫码登录配置 .env 格式错误，请检查文件。")}
			}
			if !hasID {
				id = values[clientID]
			}
			if !hasRedirect {
				redirect = values[redirectURI]
			}
		case !errors.Is(err, os.ErrNotExist):
			return loginConfig{err: errors.New("无法读取扫码登录配置 .env，请检查文件权限。")}
		}
	}
	return loginConfig{id: strings.TrimSpace(id), redirect: strings.TrimSpace(redirect), clientSecret: secret}
}

func (s *sessionManager) finish(a *huawei.Attempt, session *huawei.Session, msg string, browser *ssoBrowser) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempt != a {
		if session != nil {
			session.StopRefresh()
		}
		return false
	}
	s.attempt = nil
	s.cancelLogin = nil
	s.message = msg
	if session != nil {
		mismatch := s.session != nil && !s.session.SameAccount(session)
		if s.restoreState == restoreRetry {
			saved, err := s.vault.load()
			if err != nil || saved == nil {
				session.StopRefresh()
				s.message = "无法读取原登录凭据，请重试验证。"
				return false
			}
			mismatch = !session.MatchesCredential(saved)
		}
		if mismatch {
			session.StopRefresh()
			s.message = "扫码帐号与当前帐号不一致，请使用原帐号重新扫码。"
			return false
		}
		s.activateSessionLocked(session, browser)
		if err := s.vault.save(session); err != nil {
			s.message = "已登录，但 Windows 凭据保存失败。关闭后需重新扫码。"
		}
	}
	return session != nil
}

func (s *sessionManager) login(reauthorize bool) error {
	s.mu.Lock()
	if s.attempt != nil {
		s.mu.Unlock()
		return errors.New("华为授权窗口已打开。")
	}
	if s.restoreState == restoreRetry && !reauthorize {
		s.beginRestoreLocked()
		s.mu.Unlock()
		return nil
	}
	if s.restoreState == restoreChecking || (reauthorize && !s.reauthorize) || (!reauthorize && s.session != nil) {
		s.mu.Unlock()
		return errors.New("登录状态已改变，请稍后重试。")
	}
	cfg := s.loginConfig
	if cfg.err != nil {
		s.mu.Unlock()
		return cfg.err
	}
	if !huawei.Configured(cfg.id, cfg.redirect) {
		s.mu.Unlock()
		return errors.New("扫码登录需要在 exe 同目录的 .env 中配置 HW_MUSIC_CLIENT_ID 和 HW_MUSIC_REDIRECT_URI，详见 README。")
	}
	a := huawei.NewAttempt(cfg.id, cfg.redirect)
	s.attempt = a
	s.message = "请在华为授权页完成扫码。"
	ctx, cancel := context.WithCancel(s.sessionContext("login"))
	s.cancelLogin = cancel
	s.mu.Unlock()
	go func() {
		defer cancel()
		result, browser := s.authorize(ctx, a, cfg.useSSO())
		var session *huawei.Session
		if result.code != "" && ctx.Err() == nil {
			if browser != nil {
				a.Trace = &browser.trace
			}
			var err error
			session, err = a.Exchange(ctx, result.code, cfg.clientSecret, s.saveRefreshedSession)
			if err != nil {
				result.message = err.Error()
			}
		}
		if !s.finish(a, session, result.message, browser) && browser != nil {
			browser.close()
		}
	}()
	return nil
}

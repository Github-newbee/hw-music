package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"hw-music/internal/huawei"

	"github.com/egoist/mygo"
	"github.com/joho/godotenv"
)

const loginTimeout = 10 * time.Minute

type musicService struct {
	mu             sync.Mutex
	session        *huawei.Session
	sessionVersion uint64
	favoriteWrites map[string]context.CancelFunc
	message        string
	attempt        *huawei.Attempt
	loginConfig    loginConfig
	vault          credentialStore
	restoreState   string
	restoreID      uint64
	restoreLog     *slog.Logger
}

type loginConfig struct {
	id, redirect string
	err          error
}

func readLoginConfig(path string) loginConfig {
	const clientID = "HW_MUSIC_CLIENT_ID"
	const redirectURI = "HW_MUSIC_REDIRECT_URI"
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
	return loginConfig{id: strings.TrimSpace(id), redirect: strings.TrimSpace(redirect)}
}

func (s *musicService) status() any {
	cfg := s.loginConfig
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{
		"configured": huawei.Configured(cfg.id, cfg.redirect), "loggedIn": s.session != nil,
		"sessionVersion": s.sessionVersion, "pending": s.attempt != nil || s.restoreState == "checking",
		"restore": s.restoreState, "message": s.message,
	}
}
func (s *musicService) finish(a *huawei.Attempt, session *huawei.Session, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempt != a {
		return
	}
	s.attempt = nil
	s.message = msg
	if session != nil {
		s.session = session
		s.sessionVersion++
		if err := s.vault.save(session); err != nil {
			s.message = "已登录，但 Windows 凭据保存失败。关闭后需重新扫码。"
		}
	}
}
func (s *musicService) login(parent *mygo.Window) error {
	s.mu.Lock()
	if s.restoreState == "retry" {
		s.beginRestoreLocked()
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	cfg := s.loginConfig
	if cfg.err != nil {
		return cfg.err
	}
	if !huawei.Configured(cfg.id, cfg.redirect) {
		return errors.New("扫码登录需要在 exe 同目录的 .env 中配置 HW_MUSIC_CLIENT_ID 和 HW_MUSIC_REDIRECT_URI，详见 README。")
	}
	a := huawei.NewAttempt(cfg.id, cfg.redirect)
	s.mu.Lock()
	if s.restoreState != "" || s.session != nil {
		s.mu.Unlock()
		return errors.New("登录状态已改变，请稍后重试。")
	}
	if s.attempt != nil {
		s.mu.Unlock()
		return errors.New("华为授权窗口已打开。")
	}
	s.attempt = a
	s.message = "请在华为授权页完成扫码。"
	s.mu.Unlock()
	mygo.RunOnMain(func() {
		win := newWindow(mygo.WindowOptions{Title: "华为帐号授权", Parent: parent, Width: 820, Height: 720, Page: mygo.PageOptions{Untrusted: true, Session: mygo.NewEphemeralSession()}})
		page := win.Page()
		settled := false // Only read or written on the UI thread.
		var timer *time.Timer
		finish := func(msg string) {
			if !settled {
				settled = true
				timer.Stop()
				s.finish(a, nil, msg)
			}
		}
		timer = time.AfterFunc(loginTimeout, func() {
			mygo.RunOnMain(func() {
				if !settled {
					finish("本次授权已超时，请重新扫码。")
					win.Close()
				}
			})
		})
		win.OnClosed(func() { finish("已关闭华为授权窗口。") })
		inspect := func(raw string) bool {
			u, err := url.Parse(raw)
			if settled || err != nil {
				return false
			}
			if !a.Callback(u) {
				return huawei.AllowedLoginNavigation(u)
			}
			settled = true
			timer.Stop()
			code := a.CallbackCode(raw, u)
			go func() {
				mygo.RunOnMain(win.Close)
				if code == "" {
					s.finish(a, nil, "授权已取消或回调校验失败，请重新扫码。")
					return
				}
				session, err := a.Exchange(code)
				if err != nil {
					s.finish(a, nil, err.Error())
					return
				}
				s.finish(a, session, "")
			}()
			return false
		}
		page.OnWillNavigate(func(e *mygo.NavigateEvent) {
			if !inspect(e.URL) {
				e.PreventDefault()
			}
		})
		page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
			if inspect(req.URL) {
				go mygo.RunOnMain(func() {
					if !settled {
						_ = page.LoadURL(req.URL)
					}
				})
			}
			return nil
		})
		page.OnDidFailLoad(func(err *mygo.LoadError) {
			if !settled {
				finish(fmt.Sprintf("无法加载华为授权页（WebView 错误 %d）。", err.Code))
				go mygo.RunOnMain(win.Close)
			}
		})
		if err := page.LoadURL(a.AuthorizeURL()); err != nil {
			finish("无法打开华为授权页。")
			win.Close()
		}
	})
	return nil
}

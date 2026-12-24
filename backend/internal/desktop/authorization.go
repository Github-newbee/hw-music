package desktop

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"hw-music/internal/huawei"

	"github.com/egoist/mygo"
)

const loginTimeout = 10 * time.Minute

func windowAuthorizer(parent *mygo.Window) authorizer {
	return func(ctx context.Context, a *huawei.Attempt, keepSSO bool) (authorizationResult, *ssoBrowser) {
		profile := mygo.NewEphemeralSession()
		var browser *ssoBrowser
		if keepSSO {
			browser = newSSOBrowser(ctx, parent, profile)
		}
		return authorize(ctx, parent, profile, a, false), browser
	}
}

// MyGo discards an ephemeral store when its last page closes. Keep a blank,
// untrusted page attached between grants, never a live Huawei login page.
func newSSOBrowser(ctx context.Context, parent *mygo.Window, profile *mygo.Session) *ssoBrowser {
	var keeper *mygo.Window
	mygo.RunOnMain(func() {
		if ctx.Err() == nil && !parent.IsDestroyed() {
			keeper = newWindow(mygo.WindowOptions{Parent: parent, URL: "about:blank", Hidden: true, SkipTaskbar: true,
				Page: mygo.PageOptions{Untrusted: true, Session: profile}})
		}
	})
	if keeper == nil {
		return nil
	}
	return &ssoBrowser{
		authorize: func(ctx context.Context, a *huawei.Attempt) authorizationResult {
			return authorize(ctx, parent, profile, a, true)
		},
		close: func() {
			mygo.RunOnMain(func() {
				if !keeper.IsDestroyed() {
					keeper.Close()
				}
			})
		},
	}
}

// Called from a worker. Only the UI thread touches the window and its callbacks.
func authorize(ctx context.Context, parent *mygo.Window, profile *mygo.Session, a *huawei.Attempt, silent bool) authorizationResult {
	timeout := loginTimeout
	target := a.AuthorizeURL()
	if silent {
		timeout = 25 * time.Second
		target += "&prompt=none"
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done := make(chan authorizationResult, 1)
	var win *mygo.Window
	var settled, loginPage bool
	mygo.RunOnMain(func() {
		if ctx.Err() != nil || parent.IsDestroyed() {
			return
		}
		win = newWindow(mygo.WindowOptions{Title: "华为帐号授权", Parent: parent, Width: 820, Height: 720,
			Hidden: silent, SkipTaskbar: silent, Page: mygo.PageOptions{Untrusted: true, Session: profile}})
		page := win.Page()
		finish := func(result authorizationResult) {
			if !settled {
				settled = true
				done <- result
			}
		}
		win.OnClosed(func() {
			finish(authorizationResult{outcome: "closed", message: "已关闭华为授权窗口。"})
		})
		inspect := func(raw string) bool {
			u, err := url.Parse(raw)
			if settled || ctx.Err() != nil || err != nil {
				return false
			}
			if !a.Callback(u) {
				return huawei.AllowedLoginNavigation(u)
			}
			code, outcome := a.CallbackResult(raw, u)
			result := authorizationResult{code: code, outcome: outcome}
			if code == "" {
				result.message = "授权已取消或回调校验失败，请重新扫码。"
			}
			finish(result)
			return false
		}
		page.OnWillNavigate(func(e *mygo.NavigateEvent) {
			if !inspect(e.URL) {
				e.PreventDefault()
			}
		})
		if silent {
			page.OnDidNavigate(func(raw string) {
				u, err := url.Parse(raw)
				loginPage = err == nil && u.Path == "/CAS/portal/login.html"
			})
		}
		page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
			if inspect(req.URL) {
				go mygo.RunOnMain(func() {
					if !settled && ctx.Err() == nil && !win.IsDestroyed() {
						if err := page.LoadURL(req.URL); err != nil {
							finish(authorizationResult{outcome: "load_error", message: "无法打开华为授权页。"})
						}
					}
				})
			}
			return nil
		})
		page.OnDidFailLoad(func(err *mygo.LoadError) {
			finish(authorizationResult{outcome: "load_error", message: fmt.Sprintf("无法加载华为授权页（WebView 错误 %d）。", err.Code)})
		})
		if err := page.LoadURL(target); err != nil {
			finish(authorizationResult{outcome: "load_error", message: "无法打开华为授权页。"})
		}
	})
	if win == nil {
		return authorizationResult{outcome: "closed", message: "播放器已关闭。"}
	}
	var result authorizationResult
	select {
	case result = <-done:
	case <-ctx.Done():
		result = authorizationResult{outcome: "timeout", message: "本次授权已超时，请重新扫码。"}
	}
	mygo.RunOnMain(func() {
		settled = true
		if loginPage && result.outcome == "timeout" {
			result.outcome = "login_page_timeout"
		}
		if !win.IsDestroyed() {
			win.Close()
		}
	})
	return result
}

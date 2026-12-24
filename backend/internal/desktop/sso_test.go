package desktop

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"hw-music/internal/huawei"
)

func TestSSOBrowserLifecycle(t *testing.T) {
	for _, mode := range []string{"multiple", "interaction_required", "login_page_timeout", "refused", "wrong_account", "exchange_failed", "shutdown", "unknown_lifetime"} {
		t.Run(mode, func(t *testing.T) {
			old := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = old })
			synctest.Test(t, func(t *testing.T) {
				var logs bytes.Buffer
				calls, grants, closed := 0, 0, 0
				var state, challenge string
				http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
					body := `{"result":{"resultCode":"000000"}}`
					switch r.URL.Path {
					case "/oauth2/v3/token":
						grants++
						if r.PostFormValue("grant_type") != "authorization_code" || r.PostFormValue("code_verifier") == "" || r.PostForm.Has("client_secret") {
							t.Error("not a fresh PKCE exchange")
						}
						body = `{"access_token":"private-access","expires_in":3600}`
						if mode == "unknown_lifetime" {
							body = `{"access_token":"private-access"}`
						}
						if mode == "exchange_failed" {
							body = `{"error":"private-error"}`
						}
					case "/music-odpapp-service/v5/service/userinfo/loginex":
						body = `{"result":{"resultCode":"000000"},"token":"private-new","snsUserID":"owner"}`
						if mode == "wrong_account" {
							body = strings.Replace(body, "owner", "other", 1)
						}
					case "/music-userbehavior-service/v1/service/recentlyplayed/query", "/music-userbehavior-service/v3/service/favorite/simple/all":
					default:
						t.Errorf("unexpected endpoint %s", r.URL.Path)
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				initial, err := huawei.RestoreSession(t.Context(), []byte(`{"token":"private-old","userId":"owner"}`))
				if err != nil {
					t.Fatal(err)
				}
				s := &sessionManager{loginConfig: loginConfig{id: "app", redirect: "hms://redirect_uri"}, sessionLog: slog.New(slog.NewJSONHandler(&logs, nil)), onSessionExpired: func(uint64) { t.Error("SSO signed out the user") }}
				defer s.shutdown()
				browser := &ssoBrowser{close: func() { closed++ }, authorize: func(ctx context.Context, a *huawei.Attempt) authorizationResult {
					calls++
					u, _ := url.Parse(a.AuthorizeURL())
					q := u.Query()
					if state == q.Get("state") || challenge == q.Get("code_challenge") {
						t.Error("reused PKCE challenge or state")
					}
					state, challenge = q.Get("state"), q.Get("code_challenge")
					switch mode {
					case "shutdown":
						<-ctx.Done()
					case "interaction_required", "refused", "login_page_timeout":
						return authorizationResult{outcome: mode}
					}
					return authorizationResult{code: "private-code"}
				}}
				s.activateSessionLocked(initial, browser)
				// Neither the initial login nor crossing the former renewal
				// deadlines should cause an extra authorization request.
				time.Sleep(2 * time.Hour)
				synctest.Wait()
				if calls != 0 || grants != 0 || s.session != initial {
					t.Fatal("healthy session triggered unsolicited SSO")
				}
				request := func() bool {
					s.mu.Lock()
					started := s.requestRecoveryLocked(s.session, "play")
					s.mu.Unlock()
					synctest.Wait()
					return started
				}
				if !request() || calls != 1 {
					t.Fatal("first recovery did not run on demand")
				}
				switch mode {
				case "multiple", "unknown_lifetime":
					if s.session == initial || s.sessionVersion != 1 || closed != 0 || s.reauthorize {
						t.Fatal("did not install the verified login")
					}
					for i := 2; i <= 3; i++ {
						active := s.session
						time.Sleep(5*time.Minute - time.Nanosecond)
						if request() || calls != i-1 {
							t.Fatal("attempt within the cooldown")
						}
						time.Sleep(time.Nanosecond)
						if !request() || calls != i || grants != i || closed != 0 || s.reauthorize || s.session == active || s.sessionVersion != 1 {
							t.Fatal("new denial at cooldown boundary failed to recover")
						}
					}
					time.Sleep(time.Hour)
					synctest.Wait()
					if calls != 3 {
						t.Fatal("cooldown or expiry initiated an unrequested grant")
					}
				case "shutdown":
					s.shutdown()
					synctest.Wait()
					if closed != 1 || grants != 0 || s.session != nil {
						t.Fatal("late completion survived shutdown")
					}
				case "exchange_failed":
					if closed != 0 || !s.reauthorize || request() {
						t.Fatal("first transient failure did not respect cooldown")
					}
					time.Sleep(5 * time.Minute)
					if !request() || closed != 1 || grants != 2 || s.session != initial || !s.reauthorize {
						t.Fatal("second failure did not switch to manual recovery")
					}
					time.Sleep(5 * time.Minute)
					if request() || calls != 2 {
						t.Fatal("retried after consecutive failures")
					}
				default:
					time.Sleep(5 * time.Minute)
					if request() || calls != 1 || closed != 1 || s.session != initial || s.sessionVersion != 1 || !s.reauthorize {
						t.Fatal("unsafe retry or replacement after interaction or refusal")
					}
				}
				if !strings.Contains(logs.String(), `"msg":"sso.result"`) || strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), state) {
					t.Fatal("missing or unsafe SSO diagnostics")
				}
			})
		})
	}
}

func TestSSOPauseRepeatedDenials(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	synctest.Test(t, func(t *testing.T) {
		var requests atomic.Int32
		http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
			body := `{"result":{"resultCode":"990000"}}`
			if requests.Add(1) == 1 {
				body = `{"result":{"resultCode":"000000"}}`
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		account, err := huawei.RestoreSession(t.Context(), []byte(`{"token":"saved","userId":"owner"}`))
		if err != nil {
			t.Fatal(err)
		}
		s := &sessionManager{loginConfig: loginConfig{id: "app", redirect: "hms://redirect_uri"}, onSessionExpired: func(uint64) { t.Error("ambiguous refusal signed out the user") }}
		defer s.shutdown()
		s.activateSessionLocked(account, nil)
		time.Sleep(14 * time.Minute)
		synctest.Wait()
		if requests.Load() != 1 {
			t.Fatal("early heartbeat")
		}
		time.Sleep(14 * time.Hour)
		synctest.Wait()
		if requests.Load() != 5 || s.session != account || !s.reauthorize {
			t.Fatal("expected two checks with history verification, then a pause")
		}
	})
}

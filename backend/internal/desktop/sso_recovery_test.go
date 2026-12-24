package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"hw-music/internal/huawei"
)

func TestSSORecovery(t *testing.T) {
	for _, mode := range []string{"play", "single_refusal", "still_denied", "wrong_account", "invalid_grant", "concurrent", "after_deadline", "shutdown", "periodic", "favorite_read", "favorite_canceled", "favorite_write", "multiple", "reused_music"} {
		t.Run(mode, func(t *testing.T) {
			old := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = old })
			synctest.Test(t, func(t *testing.T) {
				const ok = `{"result":{"resultCode":"000000"}}`
				const denied = `{"result":{"resultCode":"990000"}}`
				var logs bytes.Buffer
				log := slog.New(slog.NewJSONHandler(&logs, nil))
				var plays, retries, writes, reads atomic.Int32
				var grants int
				var rejectChecks atomic.Bool
				var rejectNew atomic.Bool
				http.DefaultTransport = favoriteTransport(func(req *http.Request) (*http.Response, error) {
					body := ok
					fresh := strings.HasSuffix(req.Header.Get("Authorization"), "token=private-new")
					switch req.URL.Path {
					case "/oauth2/v3/token":
						grants++
						body = `{"access_token":"private-access","expires_in":3600}`
						if mode == "reused_music" && grants >= 2 {
							body = `{"access_token":"private-next","expires_in":3600}`
						}
					case "/music-odpapp-service/v5/service/userinfo/loginex":
						body = `{"result":{"resultCode":"000000"},"token":"private-old","snsUserID":"owner"}`
						if grants == 3 {
							body = strings.Replace(body, "private-old", "private-third", 1)
						} else if grants == 2 && mode != "reused_music" {
							body = strings.Replace(body, "private-old", "private-new", 1)
							if mode == "wrong_account" {
								body = strings.Replace(body, "owner", "other", 1)
							}
						}
					case "/music-userbehavior-service/v3/service/favorite/simple/all":
						var query struct{ Start, Limit int }
						if json.NewDecoder(req.Body).Decode(&query) != nil {
							t.Error("missing favorites query")
						}
						if (mode == "favorite_read" || mode == "favorite_canceled") && query.Limit == 50 {
							if query.Start != 50 {
								t.Error("replayed the wrong favorites page")
							}
							reads.Add(1)
							if !fresh {
								body = denied
							}
						} else if (rejectChecks.Load() && !fresh) || (fresh && mode == "invalid_grant") {
							body = denied
						}
					case "/music-userbehavior-service/v1/service/recentlyplayed/query":
						if mode != "single_refusal" {
							body = denied
						}
					case "/music-userbehavior-service/v1/service/favorite/simple/exist":
						body = `{"result":{"resultCode":"000000"},"exist":0}`
					case "/music-userbehavior-service/v1/service/favorite/create":
						writes.Add(1)
						body = denied
					case "/music-play-service/v3/service/file/bycontentcode":
						plays.Add(1)
						var query struct{ ContentCode, QualityType string }
						if json.NewDecoder(req.Body).Decode(&query) != nil || query.ContentCode != "42" || query.QualityType != "1" {
							t.Error("incorrect song or quality")
						}
						body = denied
						if (fresh && !rejectNew.Load()) || strings.HasSuffix(req.Header.Get("Authorization"), "token=private-third") || (mode == "reused_music" && plays.Load() == 2) {
							retries.Add(1)
							if mode != "still_denied" {
								body = `{"result":{"resultCode":"000000"},"fileURL":"https://cdn.tingmall.com/track"}`
							}
						}
					default:
						t.Errorf("unexpected endpoint %s", req.URL.Path)
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				s := &sessionManager{loginConfig: loginConfig{id: "app", redirect: "hms://redirect_uri"}, sessionLog: log, onSessionExpired: func(uint64) { t.Error("unexpected logout") }}
				defer s.shutdown()
				release := make(chan struct{})
				closed := 0
				browser := &ssoBrowser{close: func() { closed++ }, authorize: func(ctx context.Context, _ *huawei.Attempt) authorizationResult {
					if grants == 1 && (mode == "concurrent" || mode == "shutdown" || mode == "after_deadline" || mode == "favorite_canceled") {
						select {
						case <-ctx.Done():
						case <-release:
						}
					}
					return authorizationResult{code: "private-code"}
				}}
				a := huawei.NewAttempt("app", "hms://redirect_uri")
				a.Trace = &browser.trace
				initial, err := a.Exchange(t.Context(), "private-login", "", nil)
				if err != nil {
					t.Fatal(err)
				}
				s.activateSessionLocked(initial, browser)
				synctest.Wait()
				s.mu.Lock()
				before := s.session
				s.mu.Unlock()
				hasComparison := func(oauth, music bool) bool {
					dec := json.NewDecoder(bytes.NewReader(logs.Bytes()))
					for dec.More() {
						var event struct {
							Msg                        string
							OAuthChanged, MusicChanged *bool
						}
						if err := dec.Decode(&event); err != nil {
							t.Fatal(err)
						}
						if event.Msg == "sso.tokens" && event.OAuthChanged != nil && *event.OAuthChanged == oauth && event.MusicChanged != nil && *event.MusicChanged == music {
							return true
						}
					}
					return false
				}
				play := func() error {
					media, err := (&audioCache{}).play(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/play?id=42&attempt=5", nil), s, log)
					if err == nil && (media == nil || media.URL != "https://cdn.tingmall.com/track") {
						t.Error("missing resolved song")
					}
					return err
				}
				switch mode {
				case "periodic":
					rejectChecks.Store(true)
					time.Sleep(15*time.Minute + time.Second)
				case "favorite_read":
					page, err := favorites(s, httptest.NewRequest("GET", "/api/favorites?sessionVersion=1&start=50", nil), log)
					if err != nil || page == nil || reads.Load() != 2 || writes.Load() != 0 {
						t.Fatal("failed to recover the rejected favorites page", err)
					}
				case "favorite_canceled":
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					pageDone, playDone := make(chan error, 1), make(chan error, 1)
					go func() {
						req := httptest.NewRequestWithContext(ctx, "GET", "/api/favorites?sessionVersion=1&start=50", nil)
						_, err := favorites(s, req, log)
						pageDone <- err
					}()
					synctest.Wait()
					go func() { playDone <- play() }()
					synctest.Wait()
					cancel()
					if !errors.Is(<-pageDone, context.Canceled) || s.status().Reauthorize {
						t.Fatal("canceling a page caused a reauthorization prompt")
					}
					close(release)
					if err := <-playDone; err != nil || reads.Load() != 1 || plays.Load() != 2 {
						t.Fatal("canceling a page interrupted shared playback recovery or replayed the page", err)
					}
				case "favorite_write":
					_, err = favorites(s, httptest.NewRequest("POST", "/api/favorites?sessionVersion=1&id=42&liked=1", nil), log)
					if err == nil || writes.Load() != 1 {
						t.Fatal("ambiguous mutation was lost or repeated")
					}
				case "single_refusal":
					if play() == nil || grants != 1 || plays.Load() != 1 || s.reauthorize {
						t.Fatal("single refusal triggered recovery")
					}
					return
				case "wrong_account", "invalid_grant":
					if !errors.Is(play(), huawei.ErrReauthorize) || s.session != before || !s.reauthorize || plays.Load() != 1 || grants != 2 {
						t.Fatal("unverified grant replaced session or retried song")
					}
					return
				case "still_denied":
					if !errors.Is(play(), huawei.ErrReauthorize) || !s.reauthorize || plays.Load() != 2 {
						t.Fatal("missing manual recovery after one retry")
					}
					if play() == nil || plays.Load() != 3 || grants != 2 {
						t.Fatal("repeated recovery loop")
					}
					time.Sleep(5 * time.Minute)
					if !errors.Is(play(), huawei.ErrReauthorize) || plays.Load() != 5 || grants != 3 {
						t.Fatal("missing second bounded attempt")
					}
					synctest.Wait()
					time.Sleep(5 * time.Minute)
					if play() == nil || grants != 3 || plays.Load() != 6 || closed != 1 || !s.reauthorize {
						t.Fatal("failed replays did not stop recovery")
					}
					return
				case "multiple":
					if err := play(); err != nil {
						t.Fatal(err)
					}
					rejectNew.Store(true)
					time.Sleep(5*time.Minute - time.Second)
					if !errors.Is(play(), huawei.ErrReauthorize) || plays.Load() != 3 || grants != 2 {
						t.Fatal("cooldown did not block a second grant")
					}
					time.Sleep(time.Second)
					if err := play(); err != nil || grants != 3 || plays.Load() != 5 || retries.Load() != 2 || s.sessionVersion != 1 || s.reauthorize {
						t.Fatal("second round did not replay with the new session", err)
					}
					return
				case "concurrent", "after_deadline", "shutdown":
					if mode == "after_deadline" {
						time.Sleep(55 * time.Minute)
						synctest.Wait()
					}
					results := make(chan error, 2)
					for range 2 {
						go func() { results <- play() }()
					}
					synctest.Wait()
					if mode == "shutdown" {
						s.shutdown()
						synctest.Wait()
						if <-results == nil || <-results == nil || plays.Load() != 2 || grants != 1 || s.session != nil || closed != 1 {
							t.Fatal("recovery survived shutdown")
						}
						return
					}
					close(release)
					if <-results != nil || <-results != nil || retries.Load() != 2 || plays.Load() != 4 {
						t.Fatal("concurrent requests did not share verified grant")
					}
				case "play", "reused_music":
					err = play()
					synctest.Wait()
					if err != nil || retries.Load() != 1 || plays.Load() != 2 || !strings.Contains(logs.String(), `"resolved":true`) {
						t.Fatal("missing successful replay", err)
					}
				}
				synctest.Wait()
				reused := mode == "reused_music"
				if grants != 2 || s.session == before || s.sessionVersion != 1 || strings.Contains(logs.String(), "private") || !hasComparison(reused, !reused) {
					t.Fatal("incorrect session rotation or unsafe token diagnostics")
				}
			})
		})
	}
}

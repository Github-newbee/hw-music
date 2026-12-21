package desktop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"hw-music/internal/huawei"
)

func TestPeriodicSessionCheck(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	synctest.Test(t, func(t *testing.T) {
		var requests atomic.Int32
		http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
			status, body := 200, `{"result":{"resultCode":"000000"}}`
			if r.Method == http.MethodPost {
				var query struct {
					Limit, Start    int
					TargetSnsUserID string
				}
				if !strings.HasSuffix(r.URL.Path, "/favorite/simple/all") || !strings.HasSuffix(r.Header.Get("Authorization"), "token=saved") || json.NewDecoder(r.Body).Decode(&query) != nil || query.Limit != 1 || query.Start != 0 || query.TargetSnsUserID != "owner" {
					t.Error("periodic check must only read one favorite for this account")
				}
				switch requests.Add(1) {
				case 1:
					status = 503
				case 2:
					body = `{"result":{"resultCode":"990000"}}`
				case 4:
					status = 401
				}
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		account, err := huawei.RestoreSession(context.Background(), []byte(`{"token":"saved","userId":"owner"}`))
		if err != nil {
			t.Fatal(err)
		}
		expired := make(chan uint64, 1)
		s := &musicService{restoreState: "checking", onSessionExpired: func(v uint64) { expired <- v }}
		defer s.shutdown()
		s.finishRestore(0, nil, account, nil)
		time.Sleep(5*time.Minute - time.Second)
		synctest.Wait()
		if requests.Load() != 0 {
			t.Fatal("unexpected immediate probe")
		}
		time.Sleep(time.Second)
		for i := int32(1); i <= 3; i++ {
			synctest.Wait()
			if requests.Load() != i || !s.status().(map[string]any)["loggedIn"].(bool) || len(expired) != 0 {
				t.Fatalf("check %d: temporary error or success changed login; requests=%d", i, requests.Load())
			}
			time.Sleep(5 * time.Minute)
		}
		synctest.Wait()
		if s.status().(map[string]any)["loggedIn"].(bool) || len(expired) != 1 || <-expired != 1 {
			t.Fatal("confirmed expiry did not notify the signed-in version")
		}
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if requests.Load() != 4 {
			t.Fatal("kept checking an expired session")
		}
	})
}

func TestPeriodicReauthorization(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	synctest.Test(t, func(t *testing.T) {
		var denied atomic.Bool
		http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
			body := `{"result":{"resultCode":"000000"}}`
			if denied.Load() {
				body = `{"result":{"resultCode":"990000"}}`
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		restore := func(owner string) *huawei.Session {
			account, err := huawei.RestoreSession(context.Background(), []byte(`{"token":"saved","userId":"`+owner+`"}`))
			if err != nil {
				t.Fatal(err)
			}
			return account
		}
		account, other := restore("owner"), restore("other")
		var notices []uint64
		s := &musicService{onSessionExpired: func(uint64) { t.Error("unexpected logout") },
			onReauthorize: func(v uint64) { notices = append(notices, v) }}
		defer s.shutdown()
		denied.Store(true)
		s.activateSessionLocked(account, nil)
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if !s.status().(map[string]any)["reauthorize"].(bool) || s.session != account || len(notices) != 1 || notices[0] != 1 {
			t.Fatal("expected one suggestion, without logout")
		}
		a := huawei.NewAttempt("app", "hms://redirect_uri")
		s.attempt = a
		s.finish(a, nil, "取消", nil)
		s.attempt = a
		s.finish(a, other, "", nil)
		if !s.reauthorize || s.session != account || s.sessionVersion != 1 || s.attempt != nil {
			t.Fatal("cancel or account mismatch changed the original login")
		}
		denied.Store(false)
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if s.reauthorize || len(notices) != 2 || notices[1] != 1 {
			t.Fatal("successful verification did not clear the suggestion")
		}
		s.updateReauthorization(other, huawei.ErrReauthorize)
		if s.reauthorize {
			t.Fatal("stale refusal affected current account")
		}
	})
}

func TestRestoredLoginKeepsRescanUntilBrowserAvailable(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	synctest.Test(t, func(t *testing.T) {
		var checks atomic.Int32
		http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPost {
				checks.Add(1)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"result":{"resultCode":"000000"}}`))}, nil
		})
		account, err := huawei.RestoreSession(t.Context(), []byte(`{"token":"saved","userId":"owner"}`))
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"", "configured"} {
			checks.Store(0)
			s := &musicService{
				loginConfig:  loginConfig{id: "app", redirect: "hms://redirect_uri", clientSecret: secret},
				restoreState: "checking", onSessionExpired: func(uint64) { t.Error("unexpected logout") },
			}
			s.finishRestore(0, nil, account, nil)
			time.Sleep(15 * time.Minute)
			synctest.Wait()
			wantChecks := int32(1)
			if secret != "" {
				wantChecks = 3
			}
			if checks.Load() != wantChecks || s.reauthorize != (secret == "") || s.session != account {
				t.Error("verification changed the available recovery method")
			}
			s.shutdown()
		}
	})
}

func TestSessionMonitorReplacementAndShutdown(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	synctest.Test(t, func(t *testing.T) {
		requests, canceled := 0, 0
		http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodGet {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"result":{"resultCode":"000000"}}`))}, nil
			}
			requests++
			<-r.Context().Done()
			if r.Context().Err() == context.Canceled {
				canceled++
			}
			return &http.Response{StatusCode: 401, Body: http.NoBody}, nil
		})
		s := &musicService{onSessionExpired: func(uint64) { t.Error("obsolete response expired an account") }}
		defer s.shutdown()
		for i := 1; i <= 2; i++ {
			session, err := huawei.RestoreSession(context.Background(), []byte(`{"token":"saved","userId":"owner"}`))
			if err != nil {
				t.Fatal(err)
			}
			s.mu.Lock()
			s.activateSessionLocked(session, nil)
			s.mu.Unlock()
			time.Sleep(5 * time.Minute)
			synctest.Wait()
			if requests != i || canceled != i-1 || s.session != session {
				t.Fatal("old session probe survived replacement")
			}
		}
		s.shutdown()
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if requests != 2 || canceled != 2 {
			t.Fatal("closing the app must cancel both pending and future checks")
		}
	})
}

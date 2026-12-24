package desktop

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hw-music/internal/huawei"
)

type favoriteTransport func(*http.Request) (*http.Response, error)

func (f favoriteTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFavoritesSessionChange(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	log := slog.New(slog.DiscardHandler)
	var service sessionManager
	request := func(query string) error {
		_, err := favorites(&service, httptest.NewRequest("POST", "/api/favorites?"+query, nil), log)
		return err
	}
	const remove = "sessionVersion=1&id=42&liked=0"
	if !errors.Is(request(remove), errAccountChanged) {
		t.Fatal("guest write accepted")
	}
	calls := 0
	http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `{"result":{"resultCode":"000000"}}`
		if calls == 2 {
			if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/simple/exist") {
				t.Fatal("expected preflight")
			}
			if request(remove) == nil {
				t.Fatal("duplicate submission accepted")
			}
			// Another request expires the session while the preflight is in flight.
			if !service.expireSession(service.session, errors.Join(errors.New("play"), huawei.ErrInvalidSession)) {
				t.Fatal("wrapped session error ignored")
			}
			body = `{"result":{"resultCode":"000000"},"exist":"1"}`
		} else if calls > 2 {
			t.Fatal("unexpected write")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	session, err := huawei.RestoreSession(context.Background(), []byte(`{"token":"fixture","userId":"fixture"}`))
	if err != nil {
		t.Fatal(err)
	}
	service.restoreState = "checking"
	service.finishRestore(0, nil, session, nil)
	for _, q := range []string{"sessionVersion=0&id=42&liked=0", "sessionVersion=1&id=42", remove + "&liked=1", "id=42&liked=0"} {
		if request(q) == nil || calls != 1 {
			t.Fatal("unsafe mutation", q)
		}
	}
	if !errors.Is(request(remove), errAccountChanged) || calls != 2 {
		t.Fatal("session change not honored")
	}
}

func TestFavoritesSessionExpiry(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	log := slog.New(slog.DiscardHandler)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			code := http.StatusOK
			http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"result":{"resultCode":"000000"}}`))}, nil
			})
			session, err := huawei.RestoreSession(context.Background(), []byte(`{"token":"fixture","userId":"fixture"}`))
			if err != nil {
				t.Fatal(err)
			}
			pending, cancel := context.WithCancel(context.Background())
			defer cancel()
			service := &sessionManager{session: session, sessionVersion: 1, favoriteWrites: map[string]context.CancelFunc{"other": cancel}}
			request := func() error {
				r := httptest.NewRequest(method, "/api/favorites?sessionVersion=1&start=0&id=42&liked=1", nil)
				_, err := favorites(service, r, log)
				return err
			}
			code = http.StatusServiceUnavailable
			if err := request(); err == nil || errors.Is(err, huawei.ErrInvalidSession) || service.session != session || pending.Err() != nil {
				t.Fatal("temporary outage invalidated session or canceled another write")
			}
			code = http.StatusUnauthorized
			if err := request(); !errors.Is(err, huawei.ErrInvalidSession) || service.session != nil || pending.Err() == nil || service.favoriteWrites != nil {
				t.Fatalf("expiration did not invalidate session and cancel writes: %v", err)
			}
			if service.expireSession(nil, huawei.ErrInvalidSession) {
				t.Fatal("guest treated as expired")
			}

			replacement := *session
			newWrite, cancelNew := context.WithCancel(context.Background())
			defer cancelNew()
			service.session = session
			http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
				service.mu.Lock()
				service.clearSessionLocked()
				service.session = &replacement
				service.sessionVersion++
				service.favoriteWrites = map[string]context.CancelFunc{"42": cancelNew}
				service.mu.Unlock()
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
			})
			if err := request(); !errors.Is(err, errAccountChanged) || service.session != &replacement || service.favoriteWrites["42"] == nil || newWrite.Err() != nil {
				t.Fatalf("stale response affected new session: %v", err)
			}
		})
	}
}

package huawei

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"hw-music/internal/playlog"
)

func TestMusicExpiryDiagnostics(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	synctest.Test(t, func(t *testing.T) {
		// The test clock starts at 2000-01-01 00:00 UTC.
		for _, tc := range []struct{ value, expected string }{
			{`"20000101090000"`, `"remainingSeconds":3600`},
			{`"2000-01-01T01:00:00Z"`, `"remainingSeconds":3600`},
			{`"1700000000"`, `"remainingSeconds":753315200`},
			{`1700000000000`, `"remainingSeconds":753315200`},
			{`"19991231000000"`, `"remainingSeconds":0`},
			{`"invalid-private"`, `"known":false`},
			{`null`, `"known":false`},
		} {
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				return respond(`{"result":{"resultCode":"000000"},"token":"private-token","snsUserID":"private-user","expireTime":` + tc.value + `}`), nil
			})}
			var logs bytes.Buffer
			ctx := playlog.With(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
			if _, err := loginMusic(ctx, "private-access"); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(logs.String(), tc.expected) || strings.Contains(logs.String(), "private") || strings.Contains(logs.String(), tc.value) {
				t.Errorf("incorrect or unsafe lifetime diagnostic for %s", tc.value)
			}
		}
	})
}

func TestScheduledRenewal(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		ctx := playlog.With(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
		grants, saves := 0, 0
		provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.RequestURI() {
			case "/oauth2/v3/token":
				grants++
				switch grants {
				case 1:
					return respond(`{"access_token":"private-access","refresh_token":"private-grant","expires_in":3600}`), nil
				case 2:
					if r.PostFormValue("refresh_token") != "private-grant" {
						t.Fatal("incorrect refresh grant")
					}
					return respond(`{"access_token":"private-next","refresh_token":"private-rotated","expires_in":"1200"}`), nil
				case 3:
					if r.PostFormValue("refresh_token") != "private-rotated" {
						t.Fatal("did not use the rotated grant")
					}
					res := respond(`{"error":"invalid_grant"}`)
					res.StatusCode = 400
					return res, nil
				}
			case musicLoginPath:
				if grants == 1 {
					time.Sleep(2 * time.Second)
					return respond(`{"result":{"resultCode":"000000"},"token":"old","snsUserID":"owner"}`), nil
				}
				return respond(freshLogin), nil
			case favoritesListPath, historyPath:
				return respond(validSession), nil
			}
			t.Fatal("unexpected request")
			return nil, nil
		})}
		s, err := NewAttempt("app", huaweiAppRedirect).Exchange(ctx, "code", "private-secret", func(*Session, *Session) { saves++ })
		if err != nil || !strings.Contains(logs.String(), `"msg":"oauth.login"`) || !strings.Contains(logs.String(), `"accessExpiresInSeconds":3600`) {
			t.Fatalf("missing login lifetime: %v", err)
		}
		time.Sleep(55*time.Minute - 3*time.Second)
		if err := s.Check(ctx); err != nil || grants != 1 || s.NextCheck(5*time.Minute) != time.Second {
			t.Fatalf("incorrect first deadline: %v", err)
		}
		time.Sleep(time.Second)
		if err := s.Check(ctx); err != nil || saves != 1 || s.currentToken() != "fresh" || s.NextCheck(time.Hour) != 15*time.Minute {
			t.Fatalf("renewed session not installed or rescheduled: %v", err)
		}
		time.Sleep(15 * time.Minute)
		if err := s.Check(ctx); err == nil || errors.Is(err, ErrInvalidSession) || s.currentToken() != "fresh" || saves != 1 {
			t.Fatalf("failed proactive renewal discarded the music login: %v", err)
		}
		if s.NextCheck(5*time.Minute) != 5*time.Minute || s.Check(ctx) != nil || grants != 3 || strings.Contains(logs.String(), "private") {
			t.Fatal("failed grant looped, interrupted checks or leaked credentials")
		}
	})
}

func TestShortOrUnknownAccessLifetime(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	synctest.Test(t, func(t *testing.T) {
		for _, tc := range []struct {
			ttl  string
			want time.Duration
		}{
			{`"300"`, 150 * time.Second}, {`0`, time.Hour}, {`1`, time.Hour},
			{`null`, time.Hour}, {`"unknown"`, time.Hour}, {`-1`, time.Hour},
		} {
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				switch r.URL.RequestURI() {
				case "/oauth2/v3/token":
					return respond(`{"access_token":"access","refresh_token":"grant","expires_in":` + tc.ttl + `}`), nil
				case musicLoginPath:
					return respond(freshLogin), nil
				default:
					return respond(validSession), nil
				}
			})}
			s, err := NewAttempt("app", huaweiAppRedirect).Exchange(context.Background(), "code", "secret", nil)
			if err != nil || s.NextCheck(time.Hour) != tc.want {
				t.Fatalf("unexpected deadline for %s: %v", tc.ttl, err)
			}
		}
	})
}

func TestRefreshResponseDiagnostics(t *testing.T) {
	for _, tc := range []struct{ body, kind string }{
		{"", "empty"}, {`{"error":`, "truncated"}, {`<html>private</html>`, "malformed"}, {`{"error":{"value":"private"}}`, "unexpected_type"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			old := provider
			t.Cleanup(func() { provider = old })
			provider = &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
				res := respond(tc.body)
				res.StatusCode = 400
				return res, nil
			})}
			var logs bytes.Buffer
			ctx := playlog.With(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
			s := &Session{token: "old", renewal: &renewal{refresh: "private-grant"}}
			err := s.refresh(ctx, "old")
			if err == nil || errors.Is(err, ErrInvalidSession) || !strings.Contains(logs.String(), `"response":"`+tc.kind+`"`) || strings.Contains(logs.String(), "private") {
				t.Fatal("missing or unsafe HTTP 400 diagnostics")
			}
		})
	}
}

func TestSessionCheckRenewsOnlyConfirmedExpiry(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	s := &Session{token: "old", userID: "owner", renewal: &renewal{clientID: "app", clientSecret: "secret", refresh: "grant"}}
	body := deniedSession
	exchanges := 0
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.RequestURI() {
		case favoritesListPath:
			return respond(body), nil
		case "/oauth2/v3/token":
			exchanges++
			return respond(`{"access_token":"access"}`), nil
		case musicLoginPath:
			return respond(freshLogin), nil
		case historyPath:
			return respond(validSession), nil
		default:
			t.Fatal("unexpected request")
			return nil, nil
		}
	})}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.Check(ctx); !errors.Is(err, errSessionDenied) || exchanges != 0 {
		t.Fatal("ambiguous denial triggered renewal")
	}
	body = `{"result":{"resultCode":"990006","resultMessage":"token expired"}}`
	if err := s.Check(ctx); err != nil || s.currentToken() != "fresh" || exchanges != 1 {
		t.Fatalf("failed to renew expired login: %v", err)
	}
}

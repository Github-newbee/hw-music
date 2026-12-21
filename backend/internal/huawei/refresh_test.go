package huawei

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"hw-music/internal/playlog"
)

const (
	deniedSession = `{"result":{"resultCode":"990000"}}`
	validSession  = `{"result":{"resultCode":"000000"}}`
	freshLogin    = `{"result":{"resultCode":"000000"},"token":"fresh","snsUserID":"owner"}`
	playable      = `{"result":{"resultCode":"000000"},"fileURL":"https://cdn.tingmall.com/track"}`
)

func TestPlaybackRefresh(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	var logs bytes.Buffer
	ctx := playlog.With(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
	var calls, saves int
	var originalBody string
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		auth := r.Header.Get("Authorization")
		switch calls {
		case 1:
			if r.ParseForm() != nil || r.PostForm.Has("client_secret") {
				t.Fatal("PKCE code exchange must not include the application secret")
			}
			return respond(`{"access_token":"private-access","refresh_token":"private-refresh"}`), nil
		case 2:
			return respond(`{"result":{"resultCode":"000000"},"token":"old","snsUserID":"owner"}`), nil
		case 3:
			return respond(validSession), nil
		case 4, 9:
			body, err := io.ReadAll(r.Body)
			if err != nil || !strings.HasSuffix(r.URL.Path, "/bycontentcode") || !strings.Contains(string(body), `"contentCode":"42"`) {
				t.Fatal("wrong playback request")
			}
			if calls == 4 {
				originalBody = string(body)
				return respond(deniedSession), nil
			}
			if string(body) != originalBody || !strings.HasSuffix(auth, "token=fresh") {
				t.Fatal("playback was not retried with the same song and renewed login")
			}
			return respond(playable), nil
		case 5, 8:
			if r.URL.RequestURI() != historyPath || r.Method != "GET" {
				t.Fatal("missing authenticated probe")
			}
			if calls == 5 && strings.HasSuffix(auth, "token=old") {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
			}
			if !strings.HasSuffix(auth, "token=fresh") || saves != 0 {
				t.Fatal("new music login must be verified before saving")
			}
			return respond(validSession), nil
		case 6:
			if r.URL.Host != "oauth-login.cloud.huawei.com" || r.URL.Path != "/oauth2/v3/token" || r.Method != "POST" || auth != "" || r.ParseForm() != nil || r.PostForm.Get("grant_type") != "refresh_token" || r.PostForm.Get("client_id") != "app" || r.PostForm.Get("client_secret") != "private+secret&=" || r.PostForm.Get("refresh_token") != "private-refresh" {
				t.Fatal("invalid refresh grant")
			}
			return respond(`{"access_token":"private-renewed","refresh_token":"private-rotated","expires_in":"3600"}`), nil
		case 7:
			body, _ := io.ReadAll(r.Body)
			if r.URL.Path != musicLoginPath || string(body) != `{"accessToken":"private-renewed"}` {
				t.Fatal("wrong OAuth token in renewed music login")
			}
			return respond(freshLogin), nil
		}
		t.Fatal("unexpected request")
		return nil, nil
	})}
	session, err := NewAttempt("app", huaweiAppRedirect).Exchange(ctx, "code", "private+secret&=", func(current, previous *Session) {
		saves++
		blob, err := current.Credential()
		if err != nil || string(blob) != `{"token":"fresh","userId":"owner"}` || previous.currentToken() != "old" {
			t.Fatal("unexpected saved credential")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	key := session.AudioCacheKey("42")
	media, err := session.Play(ctx, "42")
	if err != nil || media.URL != "https://cdn.tingmall.com/track" || saves != 1 || session.AudioCacheKey("42") != key || strings.Contains(logs.String(), "private") {
		t.Fatalf("did not restore playback safely: %v", err)
	}
	if !strings.Contains(logs.String(), `"accessExpiresInSeconds":3600`) || !strings.Contains(logs.String(), `"refreshStage":"complete"`) {
		t.Fatal("missing access token lifetime or renewal outcome")
	}
}

func TestPlaybackDenial(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	for _, tc := range []struct {
		name    string
		session *Session
		probe   string
		expired bool
	}{
		{"guest", nil, "", false},
		{"song only", &Session{token: "old", renewal: &renewal{refresh: "grant"}}, validSession, false},
		{"temporary probe failure", &Session{token: "old"}, `{}`, false},
		{"double refusal without refresh grant", &Session{token: "old"}, deniedSession, false},
		{"double refusal with refresh grant", &Session{token: "old", renewal: &renewal{refresh: "grant"}}, deniedSession, false},
		{"explicit expiry on probe", &Session{token: "old"}, `{"result":{"resultCode":"990000","resultMessage":"token expired"}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return respond(deniedSession), nil
				}
				if calls != 2 || r.URL.RequestURI() != historyPath || tc.probe == "" {
					t.Fatal("unexpected renewal")
				}
				return respond(tc.probe), nil
			})}
			_, err := tc.session.Play(context.Background(), "42")
			if err == nil || errors.Is(err, ErrInvalidSession) != tc.expired || (tc.probe != "" && calls != 2) {
				t.Fatalf("wrong denial classification: %v", err)
			}
			if errors.Is(err, ErrReauthorize) != (tc.probe == deniedSession) {
				t.Fatalf("wrong reauthorization suggestion: %v", err)
			}
			if !tc.expired && tc.session != nil && !errors.Is(err, errSessionDenied) {
				t.Fatalf("lost original refusal: %v", err)
			}
		})
	}
}

func TestRefreshFailures(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	for _, tc := range []struct {
		name                string
		status              int
		oauth, login, probe string
		expired             bool
		stage, code         string
	}{
		{"revoked", 400, `{"error":"invalid_grant"}`, "", "", true, "oauth", "invalid_grant"},
		{"invalid client", 401, `{"error":"invalid_client","error_description":"private-data"}`, "", "", false, "oauth", "invalid_client"},
		{"outage", 503, `{}`, "", "", false, "oauth", "http_error"},
		{"network", 0, "", "", "", false, "oauth", "network_error"},
		{"malformed", 502, `private-html`, "", "", false, "oauth", "invalid_response"},
		{"missing access", 200, `{"refresh_token":"private-refresh"}`, "", "", false, "oauth", "missing_access_token"},
		{"untrusted code", 400, `{"error":"private-user","access_token":"private-access"}`, "", "", false, "oauth", "unknown"},
		{"login failure", 200, `{"access_token":"private-access","expires_in":"private-text"}`, deniedSession, "", false, "music_login", ""},
		{"different owner", 200, `{"access_token":"access"}`, strings.Replace(freshLogin, "owner", "other", 1), "", true, "account_mismatch", ""},
		{"unverified music token", 200, `{"access_token":"access"}`, freshLogin, `{}`, false, "verify", ""},
		{"single refusal of new music token", 200, `{"access_token":"access"}`, freshLogin, deniedSession, false, "verify", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			ctx := playlog.With(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
			s := &Session{token: "old", userID: "owner", renewal: &renewal{refresh: "private-grant", clientID: "private-client", onRefresh: func(*Session, *Session) { t.Fatal("saved failed renewal") }}}
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				switch r.URL.RequestURI() {
				case "/oauth2/v3/token":
					if tc.status == 0 {
						return nil, errors.New("private-network-error")
					}
					res := respond(tc.oauth)
					res.StatusCode = tc.status
					return res, nil
				case musicLoginPath:
					if tc.login == "" {
						t.Fatal("unexpected login")
					}
					return respond(tc.login), nil
				case historyPath:
					if tc.probe == "" {
						t.Fatal("unexpected probe")
					}
					return respond(tc.probe), nil
				default:
					return &http.Response{StatusCode: 401, Body: http.NoBody}, nil
				}
			})}
			_, err := s.Play(ctx, "42")
			if err == nil || errors.Is(err, ErrInvalidSession) != tc.expired || s.currentToken() != "old" {
				t.Fatalf("incorrect refresh failure: %v", err)
			}
			if strings.Contains(logs.String(), "private") {
				t.Fatal("leaked OAuth request, response or transport error")
			}
			var oauthSeen, outcomeSeen bool
			dec := json.NewDecoder(&logs)
			for dec.More() {
				var event struct {
					Msg, Code, RefreshStage string
					HTTP                    int
				}
				if err := dec.Decode(&event); err != nil {
					t.Fatal(err)
				}
				switch event.Msg {
				case "oauth.refresh":
					oauthSeen = event.HTTP == tc.status && event.Code == tc.code
				case "session.refresh":
					outcomeSeen = event.RefreshStage == tc.stage
				}
			}
			if !oauthSeen || !outcomeSeen {
				t.Fatal("missing or incorrect HTTP status, OAuth category or failure stage")
			}
		})
	}
}

func TestHuaweiRefreshResponses(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	for _, tc := range []struct {
		name, body, code, subCode, hint string
		status                          int
		expired                         bool
	}{
		{"missing secret", `{"error":1101,"sub_error":20171,"error_description":"private"}`, "1101", "20171", "Client Secret", 400, false},
		{"wrong secret", `{"error":1101,"sub_error":12304}`, "1101", "12304", "Client Secret", 400, false},
		{"client mismatch", `{"error":"1101","sub_error":"20154"}`, "1101", "20154", "Client ID", 400, false},
		{"missing refresh", `{"error":1102,"sub_error":20191}`, "1102", "20191", "续期参数", 400, false},
		{"expired", `{"error":1203,"sub_error":11205}`, "1203", "11205", "重新扫码", 400, true},
		{"revoked", `{"error":1203,"sub_error":31204}`, "1203", "31204", "重新扫码", 401, true},
		{"server error", `{"error":1203,"sub_error":11205}`, "1203", "11205", "稍后重试", 503, false},
		{"untrusted subcode", `{"error":1203,"sub_error":"private"}`, "1203", "", "稍后重试", 400, false},
		{"overlong subcode", `{"error":1203,"sub_error":1234567891}`, "1203", "", "稍后重试", 400, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			ctx := playlog.With(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				res := respond(tc.body)
				res.StatusCode = tc.status
				return res, nil
			})}
			s := &Session{token: "old", userID: "owner", renewal: &renewal{clientID: "app", clientSecret: "private-secret", refresh: "private-refresh"}}
			err := s.refresh(ctx, "old")
			if err == nil || errors.Is(err, ErrInvalidSession) != tc.expired || !strings.Contains(err.Error(), tc.hint) {
				t.Fatalf("wrong recovery action: %v", err)
			}
			if strings.Contains(logs.String(), "private") || strings.Contains(err.Error(), "private") {
				t.Fatal("exposed application or response data")
			}
			var event struct{ Msg, Code, SubCode string }
			if json.NewDecoder(&logs).Decode(&event) != nil || event.Msg != "oauth.refresh" || event.Code != tc.code || event.SubCode != tc.subCode {
				t.Fatal("incorrect or unsafe Huawei error codes")
			}
		})
	}
}

func TestPKCEWithoutSecretDoesNotSubmitIncompleteGrant(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/oauth2/v3/token":
			if r.PostFormValue("grant_type") != "authorization_code" {
				t.Fatal("submitted refresh grant without a client secret")
			}
			return respond(`{"access_token":"access","refresh_token":"grant","expires_in":3600}`), nil
		case musicLoginPath:
			return respond(freshLogin), nil
		case "/music-userbehavior-service/v3/service/favorite/simple/all":
			return respond(validSession), nil
		default:
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
		}
	})}
	session, err := NewAttempt("app", huaweiAppRedirect).Exchange(context.Background(), "code", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if session.renewal != nil {
		t.Fatal("scheduled renewal without a client secret")
	}
	if _, err := session.Play(context.Background(), "42"); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expected reauthorization after expiration, got %v", err)
	}
}

func TestRenewedPlaybackRejectedOnce(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	s := &Session{token: "old", userID: "owner", renewal: &renewal{refresh: "grant"}}
	plays, exchanges := 0, 0
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.RequestURI() {
		case "/oauth2/v3/token":
			exchanges++
			if exchanges > 1 {
				t.Fatal("renewal loop")
			}
			return respond(`{"access_token":"new"}`), nil
		case musicLoginPath:
			return respond(freshLogin), nil
		case historyPath:
			return respond(validSession), nil
		default:
			plays++
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody}, nil
		}
	})}
	if _, err := s.Play(context.Background(), "42"); !errors.Is(err, ErrInvalidSession) || plays != 2 || exchanges != 1 {
		t.Fatalf("unexpected retry result: %v", err)
	}
}

func TestFavoriteVerificationAfterRotation(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	s := &Session{token: "old", userID: "owner", renewal: &renewal{refresh: "original"}}
	exchanges, writes := 0, 0
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/oauth2/v3/token":
			exchanges++
			if exchanges == 1 {
				return respond(`{"access_token":"one","refresh_token":"rotated"}`), nil
			}
			if exchanges != 2 || r.PostFormValue("refresh_token") != "rotated" {
				t.Fatal("lost rotated grant or retried indefinitely")
			}
			return respond(`{"access_token":"two"}`), nil
		case musicLoginPath:
			if exchanges == 1 {
				return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
			}
			return respond(freshLogin), nil
		case favoritePath + "simple/exist":
			if writes == 0 {
				return respond(`{"result":{"resultCode":"000000"},"exist":false}`), nil
			}
			if strings.HasSuffix(r.Header.Get("Authorization"), "token=fresh") {
				return respond(`{"result":{"resultCode":"000000"},"exist":true}`), nil
			}
		case favoritePath + "create":
			writes++
			return nil, errors.New("lost write response")
		case "/music-userbehavior-service/v1/service/recentlyplayed/query":
			return respond(validSession), nil
		}
		return &http.Response{StatusCode: 401, Body: http.NoBody}, nil
	})}
	ctx := context.Background()
	if _, err := s.Play(ctx, "42"); err == nil || errors.Is(err, ErrInvalidSession) {
		t.Fatal("temporary login failure must allow a later retry")
	}
	if err := s.SetFavorite(ctx, "42", true); err != nil || writes != 1 || exchanges != 2 {
		t.Fatalf("failed to verify without repeating a write: %v", err)
	}
}

func TestConcurrentRefreshAndLogout(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	for _, logout := range []bool{false, true} {
		var exchanges, saves atomic.Int32
		s := &Session{token: "old", userID: "owner", renewal: &renewal{refresh: "grant", onRefresh: func(*Session, *Session) { saves.Add(1) }}}
		started, release := make(chan struct{}), make(chan struct{})
		provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.RequestURI() {
			case "/oauth2/v3/token":
				if exchanges.Add(1) == 1 {
					close(started)
				}
				<-release
				return respond(`{"access_token":"access"}`), nil
			case musicLoginPath:
				return respond(freshLogin), nil
			case historyPath:
				return respond(validSession), nil
			default:
				return nil, errors.New("unexpected endpoint")
			}
		})}
		done := make(chan error, 2)
		go func() { done <- s.refresh(context.Background(), "old") }()
		<-started
		go func() { done <- s.refresh(context.Background(), "old") }()
		if logout {
			s.StopRefresh()
		}
		close(release)
		first, second := <-done, <-done
		if exchanges.Load() != 1 || (logout && (first == nil || second == nil || saves.Load() != 0 || s.currentToken() != "old")) || (!logout && (first != nil || second != nil || saves.Load() != 1 || s.currentToken() != "fresh")) {
			t.Fatalf("logout=%v: %v, %v", logout, first, second)
		}
	}
}

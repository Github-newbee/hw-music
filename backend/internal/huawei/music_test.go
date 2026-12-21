package huawei

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func respond(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}
func TestAuthorizedPlayback(t *testing.T) {
	original := provider
	defer func() { provider = original }()
	a := Attempt{id: "own-app", redirect: "https://client.example/oauth", state: "state", verifier: randomKey()}
	u, _ := url.Parse(a.AuthorizeURL())
	if u.Query().Get("access_type") != "offline" {
		t.Fatal("missing access type")
	}
	if u.Query().Get("client_id") != a.id || u.Query().Get("code_challenge") == "" || u.Query().Get("code_challenge_method") != "S256" {
		t.Fatal("invalid PKCE request")
	}
	for raw, want := range map[string]bool{"https://client.example/oauth?code=test": true, "https://client.example.evil.test/oauth": false, "https://client.example/oauth/another": false, "http://client.example/oauth": false} {
		dest, _ := url.Parse(raw)
		if a.Callback(dest) != want {
			t.Fatal("callback URI mismatch")
		}
	}
	var stages []string
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/oauth2/v3/token":
			stages = append(stages, "oauth")
			if err := r.ParseForm(); err != nil || r.Form.Get("code_verifier") != a.verifier || r.Form.Get("redirect_uri") != a.redirect {
				t.Fatal("bad token exchange")
			}
			return respond(`{"access_token":"test-access"}`), nil
		case musicLoginPath:
			stages = append(stages, "music")
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "Digest username=app-music-baseline, nonce=") || !strings.Contains(auth, ", created=") || strings.Contains(auth, ", token=") {
				t.Fatal("invalid anonymous Digest header for loginex")
			}
			var payload map[string]string
			json.NewDecoder(r.Body).Decode(&payload)
			if payload["accessToken"] != "test-access" {
				t.Fatal("missing access token")
			}
			return respond(`{"result":{"resultCode":"000000"},"token":"test-session","snsUserID":"test-account"}`), nil
		case "/music-userbehavior-service/v3/service/favorite/simple/all":
			stages = append(stages, "validate")
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["targetSnsUserID"] != "test-account" || payload["limit"] != float64(1) || !strings.HasSuffix(r.Header.Get("Authorization"), ", token=test-session") {
				t.Fatal("music session validation did not use the new session", err)
			}
			return respond(`{"result":{"resultCode":"000000"}}`), nil
		case "/music-play-service/v3/service/file/bycontentcode":
			stages = append(stages, "play")
			if !strings.Contains(r.Header.Get("Authorization"), "token=test-session") {
				t.Fatal("music token missing")
			}
			return respond(`{"result":{"resultCode":"000000"},"fileURL":"https://cdn.tingmall.com/preview/clip","songInfo":{"contentID":"42"}}`), nil
		}
		t.Fatal("unexpected endpoint")
		return nil, nil
	})}
	token, err := a.Exchange(context.Background(), "test-code", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := token.Play(context.Background(), "42")
	if err != nil || !out.Preview || strings.Join(stages, ",") != "oauth,music,validate,play" {
		t.Fatal("music playback did not complete", err)
	}
}
func TestResourceHost(t *testing.T) {
	for _, raw := range []string{"https://music.tingmall.com.invalid/clip", "https://user@media.dbankcdn.cn/clip", "file:///music", "http://media.dbankcdn.cn/clip"} {
		if resource(raw) != "" {
			t.Fatal("untrusted resource accepted")
		}
	}
}

func TestHuaweiScanCallback(t *testing.T) {
	a := Attempt{id: "101444301", redirect: huaweiAppRedirect, state: "expected", verifier: randomKey()}
	if !Configured(a.id, a.redirect) || Configured("", a.redirect) || Configured(a.id, a.redirect+"/") {
		t.Fatal("unexpected scan configuration")
	}
	u, err := url.Parse(a.AuthorizeURL())
	if err != nil || u.Query().Get("redirect_uri") != a.redirect || u.Query().Get("state") != a.state {
		t.Fatal("invalid scan authorization URL", err)
	}
	for _, tc := range []struct {
		raw   string
		match bool
		code  string
	}{
		{"hms://redirect_uri?state=expected&code=valid", true, "valid"},
		{"hms://redirect_uri?state=wrong&code=valid", true, ""},
		{"hms://redirect_uri?state=expected&error=access_denied", true, ""},
		{"hms://redirect_uri?state=expected&error=&code=valid", true, ""},
		{"hms://redirect_uri?state=expected&state=other&code=valid", true, ""},
		{"hms://redirect_uri?state=expected&code=valid&code=other", true, ""},
		{"hms://redirect_uri?state=expected&code=%zz", true, ""},
		{"hms://redirect_uri?state=expected&code=valid#", true, ""},
		{"hms://redirect_uri?state=expected", true, ""},
		{"hms://redirect_uri.evil.test?state=expected&code=valid", false, ""},
		{"hms://redirect_uri/?state=expected&code=valid", false, ""},
		{"hms://redirect_uri:443?state=expected&code=valid", false, ""},
		{"hms://user@redirect_uri?state=expected&code=valid", false, ""},
	} {
		u, err := url.Parse(tc.raw)
		code, _ := a.CallbackResult(tc.raw, u)
		if err != nil || a.Callback(u) != tc.match || code != tc.code {
			t.Errorf("unexpected callback handling for %q", tc.raw)
		}
	}
}

func TestSilentCallbackClassification(t *testing.T) {
	a := Attempt{redirect: huaweiAppRedirect, state: "expected"}
	for query, want := range map[string]string{
		"state=expected&error=login_required":             "interaction_required",
		"state=expected&error=consent_required":           "interaction_required",
		"state=expected&error=private":                    "refused",
		"state=wrong&error=login_required":                "invalid_callback",
		"state=expected&code=private&error=access_denied": "invalid_callback",
		"state=expected&error=login_required&error=other": "invalid_callback",
	} {
		raw := huaweiAppRedirect + "?" + query
		u, _ := url.Parse(raw)
		if code, outcome := a.CallbackResult(raw, u); code != "" || outcome != want {
			t.Errorf("unexpected callback result for %s", query)
		}
	}
}

func TestScanNavigation(t *testing.T) {
	for raw, allowed := range map[string]bool{
		"https://oauth-login.platform.hicloud.com/oauth2/v3/authorize":        true,
		"https://id1.cloud.huawei.com/CAS/portal/login.html":                  true,
		"https://oauth-login1.cloud.huawei.com:443/oauth2/v3/loginCallback":   true,
		"https://oauth-login1.cloud.huawei.com/oauth2/v3/loginCallback/other": false,
		"https://oauth-login1.cloud.huawei.com:444/oauth2/v3/loginCallback":   false,
		"https://account.huawei.com.evil.test/":                               false,
		"https://user@account.huawei.com/":                                    false,
		"http://account.huawei.com/":                                          false,
	} {
		u, err := url.Parse(raw)
		if err != nil || AllowedLoginNavigation(u) != allowed {
			t.Errorf("unexpected navigation policy for %q", raw)
		}
	}
}

func TestSearchPageWithIncompleteSong(t *testing.T) {
	original := provider
	t.Cleanup(func() { provider = original })
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if r.URL.Path != "/music-search-service/v10/service/fuzzysearch" || payload["queryWord"] != "月光" || payload["start"] != "20" || r.Header.Get("Authorization") != "" {
			t.Fatal("invalid anonymous search request", r.URL.Path, payload)
		}
		return respond(`{"result":{"resultCode":"000000"},"songSimpleInfos":[{"contentID":"42","contentName":"月光","artistName":"乐队","duration":"180"},{"contentName":"缺少标识"}],"hasNextPage":"1"}`), nil
	})}
	result, err := Search(context.Background(), " 月光 ", 20)
	if err != nil {
		t.Fatal(err)
	}
	page := result.(map[string]any)
	songs := page["songs"].([]song)
	if len(songs) != 1 || songs[0].ID != "42" || songs[0].Artist != "乐队" || songs[0].Duration != 180 || page["next"] != 22 || page["more"] != true {
		t.Fatal("discarding incomplete rows must not shift the next provider offset", page)
	}
}

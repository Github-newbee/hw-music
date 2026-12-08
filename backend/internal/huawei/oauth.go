package huawei

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	huaweiAppRedirect = "hms://redirect_uri"
	musicLoginPath    = "/music-odpapp-service/v5/service/userinfo/loginex"
)

type Attempt struct {
	id, redirect, state, verifier string
}

func NewAttempt(id, redirect string) *Attempt {
	return &Attempt{id: id, redirect: redirect, state: randomKey(), verifier: randomKey()}
}

func randomKey() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func Configured(id, redirect string) bool {
	if redirect == huaweiAppRedirect {
		return id != ""
	}
	u, err := url.Parse(redirect)
	return id != "" && err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(redirect, "?#")
}

func (a *Attempt) AuthorizeURL() string {
	hash := sha256.Sum256([]byte(a.verifier))
	query := url.Values{"client_id": {a.id}, "redirect_uri": {a.redirect}, "response_type": {"code"}, "access_type": {"offline"}, "scope": {"openid"}, "state": {a.state}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(hash[:])}, "ui_locales": {"zh-cn"}, "countryCode": {"cn"}}
	return "https://oauth-login.platform.hicloud.com/oauth2/v3/authorize?" + query.Encode()
}

func (a *Attempt) Callback(u *url.URL) bool {
	if u == nil || u.User != nil || u.Opaque != "" {
		return false
	}
	dest, err := url.Parse(a.redirect)
	return err == nil && u.Scheme == dest.Scheme && strings.EqualFold(u.Host, dest.Host) && u.EscapedPath() == dest.EscapedPath()
}

func (a *Attempt) CallbackCode(raw string, u *url.URL) string {
	if strings.Contains(raw, "#") {
		return ""
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || q.Has("error") || len(q["code"]) != 1 || len(q["state"]) != 1 {
		return ""
	}
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(a.state)) != 1 {
		return ""
	}
	return q.Get("code")
}

func AllowedLoginNavigation(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "oauth-login.platform.hicloud.com", "id1.cloud.huawei.com", "oauth-login.cloud.huawei.com", "account.huawei.com", "consumer.huawei.com":
		return true
	case "oauth-login1.cloud.huawei.com":
		return u.EscapedPath() == "/oauth2/v3/loginCallback"
	default:
		return false
	}
}

type Session struct {
	token, userID string
}

var ErrInvalidSession = errors.New("华为音乐登录已失效，请重新扫码。")

type musicCredential struct {
	Token  string `json:"token"`
	UserID string `json:"userId"`
}

func (c musicCredential) valid() bool {
	return strings.TrimSpace(c.Token) != "" && strings.TrimSpace(c.UserID) != "" && !strings.ContainsAny(c.Token, "\r\n,")
}

// Credential returns the private payload for the OS credential store only.
func (s *Session) Credential() ([]byte, error) {
	return json.Marshal(musicCredential{s.token, s.userID})
}

func RestoreSession(ctx context.Context, blob []byte) (*Session, error) {
	var c musicCredential
	if json.Unmarshal(blob, &c) != nil || !c.valid() {
		return nil, ErrInvalidSession
	}
	// The per-user favorites list can succeed anonymously. History requires
	// the caller's own session even when the account has no listening history.
	if err := musicRequest(ctx, http.MethodGet, "/music-userbehavior-service/v1/service/recentlyplayed/query?contentType=1", nil, c.Token, nil); err != nil {
		return nil, err
	}
	return &Session{c.Token, c.UserID}, nil
}

func expiredMessage(message string) bool {
	message = strings.ToLower(message)
	for _, phrase := range []string{"token expired", "token has expired", "invalid token", "session expired", "token已过期", "令牌已过期", "登录已过期", "会话已过期"} {
		if strings.Contains(message, phrase) {
			return true
		}
	}
	return false
}

func (a *Attempt) Exchange(code string) (*Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {a.id}, "code": {code}, "code_verifier": {a.verifier}, "redirect_uri": {a.redirect}}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://oauth-login.cloud.huawei.com/oauth2/v3/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("无法创建授权请求。")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := provider.Do(req)
	if err != nil {
		return nil, errors.New("无法连接华为帐号服务。")
	}
	defer res.Body.Close()
	var oauth struct {
		Access string `json:"access_token"`
	}
	if res.StatusCode != 200 || json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&oauth) != nil || oauth.Access == "" {
		return nil, errors.New("华为帐号未签发令牌，请检查应用配置后重新授权。")
	}
	var music struct{ Token, SnsUserID string }
	if err := musicPost(ctx, musicLoginPath, map[string]string{"accessToken": oauth.Access}, "", &music); err != nil {
		return nil, errors.New("华为帐号已授权，音乐服务未建立会话。" + err.Error())
	}
	if !(musicCredential{music.Token, music.SnsUserID}).valid() {
		return nil, errors.New("华为音乐未签发有效音乐会话，请核对该应用的音乐服务权限。")
	}
	session := &Session{music.Token, music.SnsUserID}
	if err := session.readFavorites(ctx, 0, 1, nil); err != nil {
		return nil, errors.New("华为音乐会话验证失败。" + err.Error())
	}
	return session, nil
}

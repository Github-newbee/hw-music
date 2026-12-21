package huawei

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hw-music/internal/playlog"
)

const (
	huaweiAppRedirect = "hms://redirect_uri"
	musicLoginPath    = "/music-odpapp-service/v5/service/userinfo/loginex"
	historyPath       = "/music-userbehavior-service/v1/service/recentlyplayed/query?contentType=1"
)

type Attempt struct {
	id, redirect, state, verifier string
	Trace                         *SSOTrace
}

// SSOTrace belongs to one scan and its serialized grants. Only equality
// results leave this process, never the tokens or their digests.
type SSOTrace struct {
	access, music [sha256.Size]byte
	initialized   bool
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

// CallbackResult returns a code or a fixed, non-sensitive failure category.
func (a *Attempt) CallbackResult(raw string, u *url.URL) (string, string) {
	if !a.Callback(u) || strings.Contains(raw, "#") {
		return "", "invalid_callback"
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(a.state)) != 1 {
		return "", "invalid_callback"
	}
	if len(q["error"]) == 1 && !q.Has("code") {
		switch q.Get("error") {
		case "login_required", "interaction_required", "consent_required", "account_selection_required":
			return "", "interaction_required"
		default:
			return "", "refused"
		}
	}
	if q.Has("error") || len(q["code"]) != 1 || q.Get("code") == "" {
		return "", "invalid_callback"
	}
	return q.Get("code"), ""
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
	renewal       *renewal
}

var ErrInvalidSession = errors.New("华为音乐登录已失效，请重新扫码。")

func (s *Session) SameAccount(other *Session) bool {
	return s.userID == other.userID
}

// MatchesCredential checks ownership without activating an unverified login.
func (s *Session) MatchesCredential(blob []byte) bool {
	var c musicCredential
	return json.Unmarshal(blob, &c) == nil && c.valid() && c.UserID == s.userID
}

type musicCredential struct {
	Token  string `json:"token"`
	UserID string `json:"userId"`
}

func (c musicCredential) valid() bool {
	return strings.TrimSpace(c.Token) != "" && strings.TrimSpace(c.UserID) != "" && !strings.ContainsAny(c.Token, "\r\n,")
}

// Credential returns the private payload for the OS credential store only.
func (s *Session) Credential() ([]byte, error) {
	return json.Marshal(musicCredential{s.currentToken(), s.userID})
}

func RestoreSession(ctx context.Context, blob []byte) (*Session, error) {
	var c musicCredential
	if json.Unmarshal(blob, &c) != nil || !c.valid() {
		return nil, ErrInvalidSession
	}
	if err := checkSession(ctx, c.Token); err != nil {
		return nil, err
	}
	return &Session{token: c.Token, userID: c.UserID}, nil
}

// Unlike favorites, history requires the caller's own session even for an empty list.
func checkSession(ctx context.Context, token string) error {
	return sendMusic(ctx, http.MethodGet, historyPath, nil, token, nil)
}

// Never log provider text: it may include account details or credentials.
func denialReason(message string) string {
	message = strings.ToLower(strings.TrimSpace(message))
	if message == "" {
		return "empty"
	}
	for _, phrase := range []string{"token expired", "token has expired", "invalid token", "session expired", "token已过期", "令牌已过期", "登录已过期", "会话已过期"} {
		if strings.Contains(message, phrase) {
			return "expired"
		}
	}
	// These hints are diagnostic only, not evidence of expiry.
	switch {
	case strings.Contains(message, "too many requests"), strings.Contains(message, "rate limit"), strings.Contains(message, "频繁"), strings.Contains(message, "限流"):
		return "rate_limit"
	case strings.Contains(message, "permission"), strings.Contains(message, "forbidden"), strings.Contains(message, "权限"), strings.Contains(message, "版权"):
		return "permission"
	case strings.Contains(message, "token"), strings.Contains(message, "auth"), strings.Contains(message, "session"), strings.Contains(message, "登录"), strings.Contains(message, "鉴权"), strings.Contains(message, "令牌"):
		return "auth"
	default:
		return "other"
	}
}

func (a *Attempt) Exchange(ctx context.Context, code, clientSecret string, onRefresh func(current, previous *Session)) (*Session, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {a.id}, "code": {code}, "code_verifier": {a.verifier}, "redirect_uri": {a.redirect}}
	loginCtx := playlog.With(ctx, playlog.From(ctx).With("refreshConfigured", clientSecret != ""))
	oauth, err := exchangeOAuth(loginCtx, form)
	if err != nil {
		return nil, err
	}
	session, err := loginMusic(ctx, oauth.Access)
	if trace := a.Trace; trace != nil {
		access := sha256.Sum256([]byte(oauth.Access))
		var music [sha256.Size]byte
		if session != nil {
			music = sha256.Sum256([]byte(session.token))
		}
		if trace.initialized {
			log := playlog.From(ctx).With("oauthChanged", access != trace.access, "musicIssued", session != nil)
			if session != nil {
				log = log.With("musicChanged", music != trace.music)
			}
			log.Info("sso.tokens")
		}
		if session != nil {
			trace.access, trace.music, trace.initialized = access, music, true
		}
	}
	if err != nil {
		return nil, err
	}
	if err := session.Check(ctx); err != nil {
		return nil, errors.New("华为音乐会话验证失败。" + err.Error())
	}
	// PKCE replaces the secret for code exchange, not for the refresh grant.
	if clientSecret != "" && oauth.Refresh != "" {
		session.renewal = &renewal{clientID: a.id, clientSecret: clientSecret, refresh: oauth.Refresh, next: oauth.refreshAt, onRefresh: onRefresh}
	}
	return session, nil
}

type oauthTokens struct {
	Access    string          `json:"access_token"`
	Refresh   string          `json:"refresh_token"`
	Error     oauthCode       `json:"error"`
	SubError  oauthCode       `json:"sub_error"`
	ExpiresIn json.RawMessage `json:"expires_in"`
	refreshAt time.Time
}

// Huawei uses integer error/sub_error pairs; OAuth intermediaries can return
// string codes such as invalid_grant. Keep both forms out of user-facing text.
type oauthCode string

func (code *oauthCode) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] >= '0' && data[0] <= '9' {
		*code = oauthCode(data)
		return nil
	}
	return json.Unmarshal(data, (*string)(code))
}

func exchangeOAuth(ctx context.Context, form url.Values) (*oauthTokens, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", "https://oauth-login.cloud.huawei.com/oauth2/v3/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("无法创建授权请求。")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	refresh := form.Get("grant_type") == "refresh_token"
	res, err := provider.Do(req)
	if err != nil {
		if refresh {
			playlog.From(ctx).Warn("oauth.refresh", "code", "network_error",
				"timeout", errors.Is(err, context.DeadlineExceeded), "canceled", errors.Is(err, context.Canceled))
		}
		return nil, errors.New("无法连接华为帐号服务。")
	}
	defer res.Body.Close()
	var oauth oauthTokens
	err = json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&oauth)
	if res.StatusCode != http.StatusOK || err != nil || oauth.Error != "" || oauth.SubError != "" || oauth.Access == "" {
		if refresh {
			return nil, oauth.refreshError(ctx, res.StatusCode, err)
		}
		return nil, errors.New("华为帐号未签发令牌，请检查应用配置后重新授权。")
	}
	// The access token and loginex music session have independent lifetimes.
	event := "oauth.login"
	log := playlog.From(ctx).With("http", res.StatusCode)
	if refresh {
		event = "oauth.refresh"
	} else {
		log = log.With("refreshIssued", oauth.Refresh != "")
	}
	seconds, parseErr := strconv.ParseUint(strings.Trim(string(oauth.ExpiresIn), `"`), 10, 32)
	if parseErr == nil && seconds > 0 {
		log.Info(event, "accessExpiresInSeconds", seconds)
		lifetime := time.Duration(seconds) * time.Second
		// Very short or malformed lifetimes must not cause a refresh loop.
		if lifetime >= time.Minute {
			delay := lifetime - 5*time.Minute
			if delay < 30*time.Second {
				delay = lifetime / 2
			}
			oauth.refreshAt = time.Now().Add(delay)
		}
	} else {
		log.Info(event, "known", false)
	}
	return &oauth, nil
}

func (oauth *oauthTokens) refreshError(ctx context.Context, status int, decodeErr error) error {
	code := oauthFailureCode(status, string(oauth.Error), decodeErr)
	log := playlog.From(ctx)
	sub := string(oauth.SubError)
	if decodeErr == nil && len(sub) >= 3 && len(sub) <= 5 && strings.Trim(sub, "0123456789") == "" {
		log = log.With("subCode", sub)
	}
	if decodeErr != nil {
		kind := "malformed"
		var field *json.UnmarshalTypeError
		var limit *http.MaxBytesError
		switch {
		case errors.Is(decodeErr, io.EOF):
			kind = "empty"
		case errors.Is(decodeErr, io.ErrUnexpectedEOF):
			kind = "truncated"
		case errors.As(decodeErr, &field):
			kind = "unexpected_type"
		case errors.As(decodeErr, &limit):
			kind = "too_large"
		}
		log = log.With("response", kind)
	}
	log.Warn("oauth.refresh", "http", status, "code", code)
	if status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusOK {
		switch {
		case code == "invalid_grant", code == "1203" && (sub == "11205" || sub == "31204"):
			return ErrInvalidSession
		case code == "invalid_client", code == "unauthorized_client",
			code == "1101" && (sub == "20171" || sub == "20172" || sub == "12304" || sub == "20154"),
			code == "1203" && sub == "12304":
			return errors.New("华为帐号未接受应用的续期凭据，请检查 Client ID 和 Client Secret，或退出帐号后重新扫码。")
		case code == "1101", code == "1102", code == "invalid_request", code == "unsupported_grant_type":
			return errors.New("华为帐号拒绝了续期参数，请检查应用配置或退出帐号后重新扫码。")
		}
	}
	return errors.New("暂时无法续期华为帐号，请稍后重试。")
}

// Never log arbitrary provider strings, error descriptions, or decoder errors.
func oauthFailureCode(status int, code string, decodeErr error) string {
	if decodeErr != nil {
		return "invalid_response"
	}
	switch code {
	case "1101", "1102", "1103", "1203", "1400", "1500", "1600",
		"invalid_request", "invalid_client", "invalid_grant", "unauthorized_client",
		"unsupported_grant_type", "invalid_scope", "access_denied", "server_error",
		"temporarily_unavailable", "invalid_token", "slow_down":
		return code
	case "":
		if status != http.StatusOK {
			return "http_error"
		}
		return "missing_access_token"
	default:
		return "unknown"
	}
}

func loginMusic(ctx context.Context, access string) (*Session, error) {
	var music struct {
		Token, SnsUserID string
		ExpireTime       json.RawMessage
	}
	if err := musicPost(ctx, musicLoginPath, map[string]string{"accessToken": access}, nil, &music); err != nil {
		return nil, errors.New("华为帐号已授权，音乐服务未建立会话。" + err.Error())
	}
	if !(musicCredential{music.Token, music.SnsUserID}).valid() {
		return nil, errors.New("华为音乐未签发有效音乐会话，请核对该应用的音乐服务权限。")
	}
	log := playlog.From(ctx)
	if expiry, err := musicExpiry(music.ExpireTime); err == nil {
		log.Info("session.expiry", "remainingSeconds", max(0, expiry.Unix()-time.Now().Unix()))
	} else {
		log.Info("session.expiry", "known", false)
	}
	return &Session{token: music.Token, userID: music.SnsUserID}, nil
}

// loginex on the China endpoint can use a wall-clock timestamp without a zone.
// This is diagnostic only; the server remains authoritative for session expiry.
func musicExpiry(raw json.RawMessage) (time.Time, error) {
	value := strings.Trim(string(raw), `"`)
	switch len(value) {
	case 14:
		return time.ParseInLocation("20060102150405", value, time.FixedZone("CST", 8*60*60))
	case 10, 13:
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n <= 0 {
			return time.Time{}, errors.New("invalid expiry")
		}
		if len(value) == 13 {
			return time.UnixMilli(n), nil
		}
		return time.Unix(n, 0), nil
	default:
		return time.Parse(time.RFC3339, value)
	}
}

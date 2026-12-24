package huawei

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hw-music/internal/playlog"
)

const musicBase = "https://api-drcn.music.dbankcloud.cn"

var provider = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type song struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Cover    string  `json:"cover"`
	Duration float64 `json:"duration"`
}

func resourceURL(raw string) (*url.URL, string) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return nil, ""
	}
	host := strings.ToLower(u.Hostname())
	for _, suffix := range []string{".tingmall.com", ".dbankcdn.cn", ".kuke.com"} {
		if strings.HasSuffix(host, suffix) {
			return u, suffix[1:]
		}
	}
	return nil, ""
}

func resource(raw string) string {
	if u, _ := resourceURL(raw); u != nil {
		return raw
	}
	return ""
}

var errSessionDenied = errors.New("华为音乐未允许本次请求（业务码 990000）。")

// ErrReauthorize is a recovery suggestion, not proof of an expired session.
var ErrReauthorize = fmt.Errorf("%w 可重新扫码授权。", errSessionDenied)

func verifyRefusal(ctx context.Context, token string, err error) error {
	if !errors.Is(err, errSessionDenied) {
		return err
	}
	probe := checkSession(ctx, token)
	switch {
	case errors.Is(probe, ErrInvalidSession):
		return ErrInvalidSession
	case errors.Is(probe, errSessionDenied):
		return ErrReauthorize
	default:
		return err
	}
}

func musicPost(ctx context.Context, path string, payload any, session *Session, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return musicRequest(ctx, http.MethodPost, path, body, session, out)
}

func musicRequest(ctx context.Context, method, path string, body []byte, session *Session, out any) error {
	token := session.currentToken()
	err := verifyRefusal(ctx, token, sendMusic(ctx, method, path, body, token, out))
	if !errors.Is(err, ErrInvalidSession) || session == nil || session.renewal == nil {
		return err
	}
	if err := session.refresh(ctx, token); err != nil {
		return err
	}
	// Only replay the explicitly rejected request, never a lost write or the
	// entire check/write/verify sequence.
	return sendMusic(ctx, method, path, body, session.currentToken(), out)
}

func sendMusic(ctx context.Context, method, path string, body []byte, token string, out any) error {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, musicBase+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" || path == musicLoginPath {
		auth := "Digest username=app-music-baseline, nonce=" + randomKey() + ", created=" + time.Now().UTC().Format("2006-01-02T15:04:05Z")
		if token != "" {
			auth += ", token=" + token
		}
		req.Header.Set("Authorization", auth)
	}
	log := playlog.From(ctx)
	res, err := provider.Do(req)
	if err != nil {
		log.Warn("api.network_error", "timeout", errors.Is(err, context.DeadlineExceeded), "canceled", errors.Is(err, context.Canceled))
		return errors.New("暂时无法连接华为音乐，请检查网络后重试。")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		log.Warn("api.http_error", "http", res.StatusCode)
	}
	if token != "" && res.StatusCode == http.StatusUnauthorized {
		return ErrInvalidSession
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("华为音乐请求失败（HTTP %d）。", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 5<<20))
	if err != nil {
		log.Warn("api.read_error")
		return errors.New("读取华为音乐响应失败。")
	}
	var envelope struct {
		Result struct {
			Code    string `json:"resultCode"`
			Message string `json:"resultMessage"`
		} `json:"result"`
	}
	if json.Unmarshal(data, &envelope) != nil || envelope.Result.Code == "" {
		log.Warn("api.invalid_response")
		return errors.New("华为音乐返回了无法识别的响应。")
	}
	if envelope.Result.Code != "000000" {
		code := envelope.Result.Code
		if len(code) > 16 || strings.Trim(code, "0123456789") != "" {
			code = "unknown"
		}
		reason := denialReason(envelope.Result.Message)
		expired := token != "" && reason == "expired"
		log.Warn("api.denied", "http", res.StatusCode, "code", code, "expired", expired,
			"reason", reason, "historyProbe", path == historyPath)
		if expired {
			return ErrInvalidSession
		}
		if token != "" && code == "990000" {
			return errSessionDenied
		}
		return fmt.Errorf("华为音乐未允许本次请求（业务码 %.16s）。", code)
	}
	if out != nil && json.Unmarshal(data, out) != nil {
		log.Warn("api.invalid_data")
		return errors.New("华为音乐返回的数据格式已变化。")
	}
	return nil
}

type providerSong struct {
	ID                                                                 string `json:"contentID"`
	SongCode, ContentName, SongName, ArtistName, SingerName, AlbumName string
	ArtistNamePairs                                                    []struct{ ArtistName, Name string }
	AlbumNamePair                                                      struct{ AlbumName, Name string }
	Duration, ContentExInfo                                            json.RawMessage
	Picture                                                            struct{ BigImgURL, MiddleImgURL, SmallImgURL string }
	CoverURL, Cover                                                    string
}

func positiveSeconds(raw json.RawMessage) float64 {
	d, err := strconv.ParseFloat(strings.Trim(string(raw), `"`), 64)
	if err == nil && d > 0 && !math.IsInf(d, 0) {
		return d
	}
	return 0
}

func (s *providerSong) durationSeconds() float64 {
	if d := positiveSeconds(s.Duration); d > 0 || len(s.ContentExInfo) == 0 {
		return d
	}
	// Favorites carry file durations inside a JSON-encoded contentExInfo object.
	type fileInfo struct{ Duration json.RawMessage }
	var extra struct{ FileInfos, SciFiFileInfos []fileInfo }
	if json.Unmarshal(unquoteObject(s.ContentExInfo), &extra) == nil {
		for _, files := range [2][]fileInfo{extra.FileInfos, extra.SciFiFileInfos} {
			for _, file := range files {
				if d := positiveSeconds(file.Duration); d > 0 {
					return d
				}
			}
		}
	}
	return 0
}

func first(values ...string) string {
	for _, value := range values {
		if v := strings.TrimSpace(value); v != "" {
			return v
		}
	}
	return ""
}

type SongPage struct {
	Songs []song `json:"songs"`
	Next  int    `json:"next"`
	More  bool   `json:"more"`
}

func songPage(ctx context.Context, rows []json.RawMessage, offset int, more bool) *SongPage {
	songs := make([]song, 0, len(rows))
	for _, row := range rows {
		var s providerSong
		if json.Unmarshal(row, &s) != nil {
			continue
		}
		id, name := first(s.ID, s.SongCode), first(s.ContentName, s.SongName)
		if id == "" || name == "" {
			continue
		}
		cover := ""
		for _, v := range []string{s.Picture.MiddleImgURL, s.Picture.BigImgURL, s.Picture.SmallImgURL, s.CoverURL, s.Cover} {
			if cover = resource(v); cover != "" {
				break
			}
		}
		var artists []string
		for _, pair := range s.ArtistNamePairs {
			if n := first(pair.ArtistName, pair.Name); n != "" {
				artists = append(artists, n)
			}
		}
		duration := s.durationSeconds()
		if duration == 0 {
			playlog.From(ctx).Info("duration.missing", "song", playlog.Song(id), "durationField", len(s.Duration) > 0,
				"extraField", len(s.ContentExInfo) > 0, "differentCodes", s.ID != "" && s.SongCode != "" && s.ID != s.SongCode)
		}
		songs = append(songs, song{id, name, first(strings.Join(artists, " / "), s.ArtistName, s.SingerName), first(s.AlbumName, s.AlbumNamePair.Name, s.AlbumNamePair.AlbumName), cover, duration})
	}
	return &SongPage{Songs: songs, Next: offset + len(rows), More: more && len(rows) > 0}
}

const favoritesListPath = "/music-userbehavior-service/v3/service/favorite/simple/all"

func (s *Session) favoriteQuery(start, limit int) map[string]any {
	return map[string]any{
		"targetSnsUserID": s.userID, "start": start, "limit": limit, "contentTypes": []int{1},
	}
}

// Check renews a due grant or reads one favorite without loading the library.
func (s *Session) Check(ctx context.Context) error {
	if r := s.renewal; r != nil {
		r.mu.Lock()
		if !r.next.IsZero() && !time.Now().Before(r.next) {
			token := s.token
			r.next = time.Time{} // One scheduled attempt per grant, even on failure.
			r.mu.Unlock()
			if err := s.refresh(ctx, token); err != nil {
				// A rejected refresh grant does not invalidate the current music token.
				return errors.New("未能提前续期，已保留当前音乐会话。")
			}
			return nil
		}
		r.mu.Unlock()
	}
	body, err := json.Marshal(s.favoriteQuery(0, 1))
	if err != nil {
		return err
	}
	token := s.currentToken()
	err = verifyRefusal(ctx, token, sendMusic(ctx, http.MethodPost, favoritesListPath, body, token, nil))
	if errors.Is(err, ErrInvalidSession) && s.renewal != nil {
		// A successful renewal has already verified the replacement token.
		return s.refresh(ctx, token)
	}
	return err
}

func (s *Session) Favorites(ctx context.Context, start int) (*SongPage, error) {
	if start < 0 || start > 1000000 {
		return nil, errors.New("收藏分页位置无效。")
	}
	if s == nil {
		return nil, errors.New("请先登录华为音乐。")
	}
	const limit = 50
	var data struct{ FavoriteInfos []json.RawMessage }
	if err := musicPost(ctx, favoritesListPath, s.favoriteQuery(start, limit), s, &data); err != nil {
		return nil, err
	}
	return songPage(ctx, data.FavoriteInfos, start, len(data.FavoriteInfos) == limit), nil
}

func Search(ctx context.Context, q string, offset int) (*SongPage, error) {
	q = strings.TrimSpace(q)
	if q == "" || len([]rune(q)) > 80 || offset < 0 || offset > 10000 {
		return nil, errors.New("请输入 1 至 80 个字符的搜索词。")
	}
	var data struct {
		Songs []json.RawMessage `json:"songSimpleInfos"`
		More  json.RawMessage   `json:"hasNextPage"`
	}
	err := musicPost(ctx, "/music-search-service/v10/service/fuzzysearch", map[string]string{"contentType": "1", "correct": "1", "queryWord": q, "start": strconv.Itoa(offset), "limit": "20"}, nil, &data)
	if err != nil {
		return nil, err
	}
	more := strings.Trim(string(data.More), "\"")
	return songPage(ctx, data.Songs, offset, more == "true" || more == "1"), nil
}

type Playback struct {
	URL     string `json:"url,omitempty"`
	Preview bool   `json:"preview"`
	Lyrics  lyrics `json:"lyrics"`
}

func (s *Session) Play(ctx context.Context, id string) (*Playback, error) {
	log := playlog.From(ctx)
	if id == "" || len(id) > 128 {
		log.Warn("resolve.invalid_id")
		return nil, errors.New("歌曲标识无效。")
	}
	var data struct {
		FileURL                                          string
		SongInfo                                         json.RawMessage
		LyricAddress, LyricAddres, Lyrics, ContentExInfo json.RawMessage
	}
	err := musicPost(ctx, "/music-play-service/v3/service/file/bycontentcode", map[string]string{"contentType": "1", "contentCode": id, "qualityType": "1"}, s, &data)
	if err != nil {
		return nil, err
	}
	var info struct{ ContentID, ContentCode string }
	if len(data.SongInfo) > 0 && json.Unmarshal(unquoteObject(data.SongInfo), &info) != nil {
		log.Warn("resolve.invalid_metadata")
		return nil, errors.New("播放歌曲信息无效。")
	}
	if (info.ContentID != "" && info.ContentID != id) || (info.ContentCode != "" && info.ContentCode != id) {
		log.Warn("resolve.id_mismatch", "contentID", info.ContentID != "" && info.ContentID != id, "contentCode", info.ContentCode != "" && info.ContentCode != id)
		return nil, errors.New("播放资源与所选歌曲不符。")
	}
	u, cdn := resourceURL(data.FileURL)
	if u == nil {
		log.Warn("resolve.unavailable", "urlPresent", data.FileURL != "")
		return nil, errors.New("华为音乐未提供可播放的标准音质资源，请检查账号权益或换一首歌。")
	}
	var sources lyrics
	for _, block := range []json.RawMessage{data.LyricAddress, data.LyricAddres, data.Lyrics} {
		sources.collect(block, true, 0)
	}
	sources.collect(data.SongInfo, false, 0)
	sources.collect(data.ContentExInfo, false, 0)
	preview := strings.Contains(strings.ToLower(u.Path), "/preview/")
	log.Info("resolve.ok", "cdn", cdn, "preview", preview)
	return &Playback{URL: data.FileURL, Preview: preview, Lyrics: sources}, nil
}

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

func resource(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return ""
	}
	for _, suffix := range []string{".tingmall.com", ".dbankcdn.cn", ".kuke.com"} {
		if strings.HasSuffix(strings.ToLower(u.Hostname()), suffix) {
			return raw
		}
	}
	return ""
}
func musicPost(ctx context.Context, path string, payload any, token string, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return musicRequest(ctx, http.MethodPost, path, bytes.NewReader(body), token, out)
}

func musicRequest(ctx context.Context, method, path string, body io.Reader, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, musicBase+path, body)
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
	res, err := provider.Do(req)
	if err != nil {
		return errors.New("暂时无法连接华为音乐，请检查网络后重试。")
	}
	defer res.Body.Close()
	if token != "" && res.StatusCode == http.StatusUnauthorized {
		return ErrInvalidSession
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("华为音乐请求失败（HTTP %d）。", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 5<<20))
	if err != nil {
		return errors.New("读取华为音乐响应失败。")
	}
	var envelope struct {
		Result struct {
			Code    string `json:"resultCode"`
			Message string `json:"resultMessage"`
		} `json:"result"`
	}
	if json.Unmarshal(data, &envelope) != nil || envelope.Result.Code == "" {
		return errors.New("华为音乐返回了无法识别的响应。")
	}
	if envelope.Result.Code != "000000" {
		if token != "" && expiredMessage(envelope.Result.Message) {
			return ErrInvalidSession
		}
		return fmt.Errorf("华为音乐未允许本次请求（业务码 %.16s）。", envelope.Result.Code)
	}
	if out != nil && json.Unmarshal(data, out) != nil {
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

func songPage(rows []json.RawMessage, offset int, more bool) map[string]any {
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
		songs = append(songs, song{id, name, first(strings.Join(artists, " / "), s.ArtistName, s.SingerName), first(s.AlbumName, s.AlbumNamePair.Name, s.AlbumNamePair.AlbumName), cover, s.durationSeconds()})
	}
	return map[string]any{"songs": songs, "next": offset + len(rows), "more": more && len(rows) > 0}
}

func (s *Session) readFavorites(ctx context.Context, start, limit int, out any) error {
	if s == nil {
		return errors.New("请先登录华为音乐。")
	}
	return musicPost(ctx, "/music-userbehavior-service/v3/service/favorite/simple/all", map[string]any{
		"targetSnsUserID": s.userID, "start": start, "limit": limit, "contentTypes": []int{1},
	}, s.token, out)
}

func (s *Session) Favorites(ctx context.Context, start int) (any, error) {
	if start < 0 || start > 1000000 {
		return nil, errors.New("收藏分页位置无效。")
	}
	const limit = 50
	var data struct{ FavoriteInfos []json.RawMessage }
	if err := s.readFavorites(ctx, start, limit, &data); err != nil {
		return nil, err
	}
	return songPage(data.FavoriteInfos, start, len(data.FavoriteInfos) == limit), nil
}

func Search(ctx context.Context, q string, offset int) (any, error) {
	q = strings.TrimSpace(q)
	if q == "" || len([]rune(q)) > 80 || offset < 0 || offset > 10000 {
		return nil, errors.New("请输入 1 至 80 个字符的搜索词。")
	}
	var data struct {
		Songs []json.RawMessage `json:"songSimpleInfos"`
		More  json.RawMessage   `json:"hasNextPage"`
	}
	err := musicPost(ctx, "/music-search-service/v10/service/fuzzysearch", map[string]string{"contentType": "1", "correct": "1", "queryWord": q, "start": strconv.Itoa(offset), "limit": "20"}, "", &data)
	if err != nil {
		return nil, err
	}
	more := strings.Trim(string(data.More), "\"")
	return songPage(data.Songs, offset, more == "true" || more == "1"), nil
}

type Playback struct {
	URL     string `json:"url,omitempty"`
	Preview bool   `json:"preview"`
	Lyrics  lyrics `json:"lyrics"`
}

func (s *Session) Play(ctx context.Context, id string) (*Playback, error) {
	if id == "" || len(id) > 128 {
		return nil, errors.New("歌曲标识无效。")
	}
	var data struct {
		FileURL                                          string
		SongInfo                                         json.RawMessage
		LyricAddress, LyricAddres, Lyrics, ContentExInfo json.RawMessage
	}
	var token string
	if s != nil {
		token = s.token
	}
	err := musicPost(ctx, "/music-play-service/v3/service/file/bycontentcode", map[string]string{"contentType": "1", "contentCode": id, "qualityType": "1"}, token, &data)
	if err != nil {
		return nil, err
	}
	var info struct{ ContentID, ContentCode string }
	if len(data.SongInfo) > 0 && json.Unmarshal(unquoteObject(data.SongInfo), &info) != nil {
		return nil, errors.New("播放歌曲信息无效。")
	}
	if (info.ContentID != "" && info.ContentID != id) || (info.ContentCode != "" && info.ContentCode != id) {
		return nil, errors.New("播放资源与所选歌曲不符。")
	}
	raw := resource(data.FileURL)
	if raw == "" {
		return nil, errors.New("华为音乐未提供可播放的标准音质资源，请检查账号权益或换一首歌。")
	}
	u, _ := url.Parse(raw)
	var sources lyrics
	for _, block := range []json.RawMessage{data.LyricAddress, data.LyricAddres, data.Lyrics} {
		sources.collect(block, true, 0)
	}
	sources.collect(data.SongInfo, false, 0)
	sources.collect(data.ContentExInfo, false, 0)
	return &Playback{URL: raw, Preview: strings.Contains(strings.ToLower(u.Path), "/preview/"), Lyrics: sources}, nil
}

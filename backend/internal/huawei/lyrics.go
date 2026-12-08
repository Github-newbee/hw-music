package huawei

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
)

const lyricLimit = 512 << 10

type lyrics struct {
	Text string   `json:"text,omitempty"`
	URLs []string `json:"urls,omitempty"`
}

func unquoteObject(raw json.RawMessage) json.RawMessage {
	var value string
	if json.Unmarshal(raw, &value) == nil && strings.HasPrefix(strings.TrimSpace(value), "{") {
		return json.RawMessage(value)
	}
	return raw
}

func (l *lyrics) collect(raw json.RawMessage, allowText bool, depth int) {
	if depth > 5 || len(raw) == 0 {
		return
	}
	raw = unquoteObject(raw)
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) == nil {
		for _, key := range []string{"lyricAddress", "lyricAddres", "lineByLineLyric", "wordByWordLyric", "lyric", "lyrics", "contentExInfo"} {
			l.collect(obj[key], key != "contentExInfo", depth+1)
		}
		return
	}
	var value string
	if !allowText || json.Unmarshal(raw, &value) != nil {
		return
	}
	value = strings.TrimSpace(value)
	if v := resource(value); v != "" {
		if !slices.Contains(l.URLs, v) {
			l.URLs = append(l.URLs, v)
		}
	} else if len(value) <= lyricLimit && l.Text == "" && !strings.Contains(value, "://") && !strings.HasPrefix(value, "{") {
		l.Text = value
	}
}

// LyricText uses the resource CDN without sending music session credentials.
func LyricText(ctx context.Context, raw string) ([]byte, error) {
	if resource(raw) == "" {
		return nil, errors.New("歌词资源地址无效。")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, errors.New("歌词资源地址无效。")
	}
	resp, err := provider.Do(req)
	if err != nil {
		return nil, errors.New("歌词下载失败。")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("歌词下载失败。")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, lyricLimit+1))
	if err != nil || len(body) > lyricLimit {
		return nil, errors.New("歌词文件读取失败或过大。")
	}
	return body, nil
}

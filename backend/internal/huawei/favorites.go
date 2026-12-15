package huawei

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"hw-music/internal/playlog"
)

const favoritePath = "/music-userbehavior-service/v1/service/favorite/"

func (s *Session) favoriteExists(ctx context.Context, id string) (bool, error) {
	q := url.Values{"contentType": {"1"}, "contentID": {id}}
	var result struct{ Exist json.RawMessage }
	if err := musicRequest(ctx, http.MethodGet, favoritePath+"simple/exist?"+q.Encode(), nil, s.token, &result); err != nil {
		return false, err
	}
	switch string(result.Exist) {
	case `"1"`, `1`, `true`:
		return true, nil
	case `"0"`, `0`, `false`:
		return false, nil
	default:
		return false, errors.New("华为音乐未返回有效的收藏状态。")
	}
}

// SetFavorite sets an absolute state. A lost write response is not a reason to repeat a mutation.
func (s *Session) SetFavorite(ctx context.Context, id string, liked bool) (err error) {
	if s == nil {
		return errors.New("请先登录华为音乐。")
	}
	if id == "" || len(id) > 128 || strings.TrimSpace(id) != id || strings.ContainsAny(id, "\r\n\x00") || strings.HasPrefix(id, "file:") {
		return errors.New("歌曲标识无效。")
	}
	action := "delete"
	if liked {
		action = "create"
	}
	log := playlog.From(ctx).With("request", "favorite."+action, "song", playlog.Song(id))
	stage := "check"
	defer func() { log.Info("favorite.result", "stage", stage, "ok", err == nil) }()
	current, err := s.favoriteExists(playlog.With(ctx, log.With("stage", stage)), id)
	if err != nil || current == liked {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	stage = "write"
	payload := map[string]string{"contentType": "1", "contentID": id}
	writeErr := musicPost(playlog.With(ctx, log.With("stage", stage)), favoritePath+action, payload, s.token, nil)
	if errors.Is(writeErr, ErrInvalidSession) {
		return writeErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	stage = "verify"
	actual, readErr := s.favoriteExists(playlog.With(ctx, log.With("stage", stage)), id)
	if readErr == nil && actual == liked {
		return nil
	}
	if errors.Is(readErr, ErrInvalidSession) {
		return readErr
	}
	if writeErr != nil {
		return fmt.Errorf("未能确认收藏变更：%w", writeErr)
	}
	if readErr != nil {
		return fmt.Errorf("无法确认云端收藏状态：%w", readErr)
	}
	return errors.New("华为音乐的收藏状态未改变，请刷新收藏后重试。")
}

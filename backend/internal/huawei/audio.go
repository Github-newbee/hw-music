package huawei

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"hw-music/internal/playlog"
)

// AudioCacheKey identifies standard-quality media without persisting account credentials.
func (s *Session) AudioCacheKey(id string) string {
	scope := "guest"
	if s != nil {
		scope = "user:" + s.userID
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%s:%s", len(scope), scope, id))))
}

// DownloadAudio copies a complete CDN resource, never forwarding the music session token.
func DownloadAudio(ctx context.Context, raw string, dst io.Writer) error {
	const maxSize = 64 << 20
	if resource(raw) == "" {
		return errors.New("音频资源地址无效。")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return err
	}
	res, err := provider.Do(req)
	if err != nil {
		playlog.From(ctx).Warn("cache.network_error", "timeout", errors.Is(err, context.DeadlineExceeded))
		return err
	}
	defer res.Body.Close()
	playlog.From(ctx).Info("cache.response", "http", res.StatusCode, "bytes", res.ContentLength)
	kind := strings.ToLower(strings.TrimSpace(strings.SplitN(res.Header.Get("Content-Type"), ";", 2)[0]))
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Range") != "" || res.ContentLength > maxSize ||
		strings.Contains(strings.ToLower(res.Header.Get("Cache-Control")), "no-store") ||
		(kind != "" && kind != "application/octet-stream" && !strings.HasPrefix(kind, "audio/") && kind != "video/mp4") {
		return errors.New("音频响应不可缓存。")
	}
	n, err := io.Copy(dst, io.LimitReader(res.Body, maxSize+1))
	if err != nil {
		return err
	}
	if n == 0 || n > maxSize || (res.ContentLength >= 0 && n != res.ContentLength) {
		return errors.New("音频不完整或文件过大。")
	}
	return nil
}

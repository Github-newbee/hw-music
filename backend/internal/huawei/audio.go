package huawei

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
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

// AudioResponse exposes only playback headers, not the upstream request or cookies.
type AudioResponse struct {
	Body                          io.ReadCloser
	Type, ContentRange, Validator string
	Start, Length, Size           int64
	Cacheable                     bool
}

func byteRange(value string) (int64, int64, bool) {
	lo, hi, ok := strings.Cut(value, "-")
	start, err := strconv.ParseInt(lo, 10, 64)
	if !ok || err != nil || start < 0 {
		return 0, 0, false
	}
	if hi == "" {
		return start, -1, true
	}
	end, err := strconv.ParseInt(hi, 10, 64)
	return start, end, err == nil && end >= start
}

// OpenAudio forwards only the media element's single byte range. knownType
// comes from the first segment of this playback, never from a request header.
func OpenAudio(ctx context.Context, raw, requested, knownType string) (*AudioResponse, error) {
	if resource(raw) == "" {
		return nil, errors.New("音频资源地址无效。")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	var first, last int64
	if requested != "" {
		var ok bool
		first, last, ok = byteRange(strings.TrimPrefix(requested, "bytes="))
		if !ok || !strings.HasPrefix(requested, "bytes=") {
			return nil, errors.New("音频范围无效。")
		}
		req.Header.Set("Range", requested)
	}
	log := playlog.From(ctx)
	res, err := provider.Do(req)
	if err != nil {
		log.Warn("media.network_error", "timeout", errors.Is(err, context.DeadlineExceeded))
		return nil, err
	}
	log.Info("media.response", "http", res.StatusCode, "bytes", res.ContentLength)
	audio := &AudioResponse{
		Body: res.Body, Size: res.ContentLength, Length: res.ContentLength,
		Validator: res.Header.Get("ETag"), Cacheable: true,
	}
	for _, directives := range res.Header.Values("Cache-Control") {
		if strings.Contains(strings.ToLower(directives), "no-store") {
			audio.Cacheable = false
		}
	}
	reject := func(reason string) (*AudioResponse, error) {
		res.Body.Close()
		log.Warn("media.invalid_response", "reason", reason)
		return nil, errors.New("音频响应无效。")
	}
	if audio.Length == 0 {
		return reject("empty")
	}
	switch res.StatusCode {
	case http.StatusOK:
		if res.Header.Get("Content-Range") != "" {
			return reject("unexpected_range")
		}
	case http.StatusPartialContent:
		if requested == "" {
			return reject("unsolicited_range")
		}
		if !audio.setRange(res.Header.Get("Content-Range"), first, last) {
			if first != 0 {
				return reject("invalid_range")
			}
			// Never forward ambiguous offsets. Retry the initial request once
			// as a full GET, before reading or caching any of the bad segment.
			res.Body.Close()
			log.Warn("media.range_fallback", "reason", "invalid_range")
			return OpenAudio(ctx, raw, "", "")
		}
	default:
		return reject("status")
	}
	kind, _, _ := strings.Cut(res.Header.Get("Content-Type"), ";")
	kind = strings.ToLower(strings.TrimSpace(kind))
	switch {
	case kind == "":
		audio.Type = "application/octet-stream"
	case kind == "application/octet-stream", strings.HasPrefix(kind, "audio/"), kind == "video/mp4":
		audio.Type = kind
	default:
		// A download MIME type is not evidence that the body is audio.
		// Verify the signature at offset zero, preserving every byte.
		if !audio.detectType(kind, knownType) {
			return reject("content_type")
		}
		audio.Cacheable = false
		log.Info("media.type_fallback", "first", audio.Start == 0)
	}
	return audio, nil
}

func (a *AudioResponse) setRange(header string, first, last int64) bool {
	i := strings.IndexAny(header, " \t=")
	if i < 0 || !strings.EqualFold(header[:i], "bytes") {
		return false
	}
	span, total, _ := strings.Cut(header[i+1:], "/")
	start, end, ok := byteRange(strings.TrimSpace(span))
	if !ok || start != first || end < start || last >= 0 && end > last {
		return false
	}
	total = strings.TrimSpace(total)
	size := int64(-1)
	if total != "*" {
		var err error
		size, err = strconv.ParseInt(total, 10, 64)
		if err != nil || end >= size {
			return false
		}
	}
	length := end - start + 1
	if length <= 0 || a.Length >= 0 && a.Length != length {
		return false
	}
	a.Start, a.Length, a.Size = start, length, size
	a.ContentRange = fmt.Sprintf("bytes %d-%d/%s", start, end, total)
	// Unknown totals and ranges without a strong validator are playable,
	// but cannot establish that several responses form a single recording.
	strong := len(a.Validator) >= 2 && a.Validator[0] == '"' && a.Validator[len(a.Validator)-1] == '"'
	if size < 0 || (length != size && !strong) {
		a.Cacheable = false
	}
	return true
}

func (a *AudioResponse) detectType(declared, knownType string) bool {
	if a.Start != 0 {
		// A seek has no file signature. Never relabel an error document.
		switch declared {
		case "text/html", "application/json", "application/xml", "text/xml", "application/xhtml+xml":
			return false
		}
		a.Type = knownType
		return a.Type != ""
	}
	reader := bufio.NewReaderSize(a.Body, 512)
	prefix, err := reader.Peek(512)
	if err != nil && err != io.EOF {
		return false
	}
	switch kind := http.DetectContentType(prefix); {
	case strings.HasPrefix(kind, "audio/"), kind == "video/mp4", kind == "application/ogg":
		a.Type = kind
	case bytes.HasPrefix(prefix, []byte("fLaC")):
		a.Type = "audio/flac"
	case mp3Frame(prefix):
		a.Type = "audio/mpeg"
	default:
		return false
	}
	a.Body = struct {
		io.Reader
		io.Closer
	}{reader, a.Body}
	return true
}

// MP3 without an ID3 tag starts directly with an MPEG Layer III frame.
func mp3Frame(p []byte) bool {
	if len(p) < 4 || p[0] != 0xff || p[1]&0xe0 != 0xe0 {
		return false
	}
	version, layer := (p[1]>>3)&3, (p[1]>>1)&3
	bitrate, sampleRate := p[2]>>4, (p[2]>>2)&3
	return version != 1 && layer == 1 && bitrate != 15 && sampleRate != 3
}

// CopyTo streams without buffering the whole file. A short body must not
// complete a cache entry even if the transport reports a clean EOF.
func (a *AudioResponse) CopyTo(w io.Writer) error {
	n, err := io.Copy(w, a.Body)
	if err != nil {
		return err
	}
	if n == 0 || (a.Length >= 0 && n != a.Length) {
		return io.ErrUnexpectedEOF
	}
	return nil
}

package huawei

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"hw-music/internal/playlog"
)

func TestFavoriteReplaySessionExpired(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	responses := []string{
		`{"result":{"resultCode":"000000"},"favoriteInfos":[{"songCode":"private-id","songName":"private-name","contentExInfo":"malformed"}]}`,
		`{"result":{"resultCode":"000000"},"fileURL":"https://private.tingmall.com/song?signature=private"}`,
		`{"result":{"resultCode":"1005","resultMessage":"invalid token private"}}`,
	}
	provider = &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		body := responses[0]
		responses = responses[1:]
		return respond(body), nil
	})}
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, nil))
	ctx := playlog.With(context.Background(), log)
	s := &Session{"private-token", "private-user"}
	if _, err := s.Favorites(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Play(ctx, "private-id"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Play(ctx, "private-id"); !errors.Is(err, ErrInvalidSession) {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "private") {
		t.Fatal("leaked provider data")
	}
	for _, want := range []string{"duration.missing", playlog.Song("private-id"), "resolve.ok", "api.denied", `"code":"1005"`, `"expired":true`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
}

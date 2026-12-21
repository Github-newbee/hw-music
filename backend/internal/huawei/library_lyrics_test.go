package huawei

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestFavoritesPage(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	s := &Session{token: "test-token", userID: "owner"}
	calls := 0
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		var q struct {
			TargetSnsUserID string
			Start, Limit    int
			ContentTypes    []int
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil || q.Start != 50 || q.Limit != 50 || q.TargetSnsUserID != "owner" || len(q.ContentTypes) != 1 || q.ContentTypes[0] != 1 || !strings.HasSuffix(r.Header.Get("Authorization"), "token=test-token") {
			t.Fatal("unexpected favorites request", q)
		}
		return respond(`{"result":{"resultCode":"000000"},"favoriteInfos":[{"songCode":"42","songName":"月光","artistNamePairs":[{"name":"乐队"}],"albumNamePair":{"name":"现场"},"contentExInfo":"{\"fileInfos\":[{\"duration\":\"302\"}]}"},null]}`), nil
	})}
	got, err := s.Favorites(context.Background(), 50)
	if err != nil {
		t.Fatal(err)
	}
	page := got.(map[string]any)
	rows := page["songs"].([]song)
	if len(rows) != 1 || rows[0].ID != "42" || rows[0].Artist != "乐队" || rows[0].Album != "现场" || rows[0].Duration != 302 || page["next"] != 52 || page["more"] != false {
		t.Fatal(page)
	}
	if _, err := (*Session)(nil).Favorites(context.Background(), 0); err == nil {
		t.Fatal("missing session accepted")
	}
	if _, err := s.Favorites(context.Background(), -1); err == nil || calls != 1 {
		t.Fatal("invalid offset reached provider")
	}
}

func TestSongPageDuration(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		want         float64
	}{
		{"prefer top level", `"duration":"180","contentExInfo":{"fileInfos":[{"duration":99}]}`, 180},
		{"skip unusable durations", `"duration":0,"contentExInfo":{"fileInfos":[{"duration":"NaN"},{"duration":302.5}],"sciFiFileInfos":[{"duration":99}]}`, 302.5},
		{"use alternate files", `"contentExInfo":{"fileInfos":[{"duration":-1}],"sciFiFileInfos":[{"duration":"205"}]}`, 205},
		{"keep song without duration", `"contentExInfo":"malformed"`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := json.RawMessage(`{"contentID":"42","contentName":"月光",` + tc.fields + `}`)
			songs := songPage(context.Background(), []json.RawMessage{row}, 0, false)["songs"].([]song)
			if len(songs) != 1 || songs[0].Duration != tc.want {
				t.Fatalf("songs = %+v, want one song with duration %v", songs, tc.want)
			}
		})
	}
}

func TestPlaybackLyricResources(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	ctx := context.Background()
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/music-play-service/v3/service/file/bycontentcode":
			return respond(`{"result":{"resultCode":"000000"},"fileURL":"https://cdn.tingmall.com/song","lyricAddress":"https://example.org/private","songInfo":{"contentID":"42","lyrics":"{\"lineByLineLyric\":\"https://cdn.tingmall.com/lines\",\"wordByWordLyric\":\"https://cdn.tingmall.com/words\"}"},"contentExInfo":{"lyric":"[00:02.20]月光"}}`), nil
		case "/lines":
			if r.Method != "GET" || r.Header.Get("Authorization") != "" {
				t.Fatal("unexpected CDN request")
			}
			return respond("[00:00.50]歌词"), nil
		case "/large":
			return respond(strings.Repeat("x", lyricLimit+1)), nil
		default:
			t.Fatal("unexpected URL", r.URL.Path)
			return nil, nil
		}
	})}
	got, err := (*Session)(nil).Play(ctx, "42")
	if err != nil {
		t.Fatal(err)
	}
	lyric := got.Lyrics
	if len(lyric.URLs) != 2 || lyric.Text != "[00:02.20]月光" {
		t.Fatal(lyric)
	}
	body, err := LyricText(ctx, lyric.URLs[0])
	if err != nil || string(body) != "[00:00.50]歌词" {
		t.Fatal(err, string(body))
	}
	for _, url := range []string{"https://example.org/lyrics", "https://cdn.tingmall.com/large"} {
		if _, err := LyricText(ctx, url); err == nil {
			t.Fatal("unexpected lyric response")
		}
	}
}

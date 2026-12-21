package huawei

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"hw-music/internal/playlog"
)

func TestSetFavorite(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	const id = "private-song&test=1"
	const absent = `{"result":{"resultCode":"000000"},"exist":"0"}`
	const present = `{"result":{"resultCode":"000000"},"exist":"1"}`
	const success = `{"result":{"resultCode":"000000"}}`
	const denied = `{"result":{"resultCode":"1007","resultMessage":"private-data"}}`
	const expired = `{"result":{"resultCode":"1008","resultMessage":"token expired"}}`
	for _, tc := range []struct {
		name                 string
		liked                bool
		before, write, after string
		ok                   bool
	}{
		{"add", true, absent, success, present, true},
		{"remove", false, present, success, absent, true},
		{"already removed by phone", false, absent, "", "", true},
		{"already added by phone", true, present, "", "", true},
		{"unknown state", false, success, "", "", false},
		{"read denied", true, denied, "", "", false},
		{"false success", false, present, success, present, false},
		{"write denied", true, absent, denied, absent, false},
		{"lost write response", true, absent, "lost", present, true},
		{"expired after lost write response", true, absent, "lost", expired, false},
		{"no confirmation", false, present, success, denied, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reads, writes := 0, 0
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				if !strings.HasSuffix(r.Header.Get("Authorization"), "token=private-token") {
					t.Fatal("missing authorization")
				}
				if r.Method == "GET" {
					reads++
					if r.URL.Path != "/music-userbehavior-service/v1/service/favorite/simple/exist" || r.URL.Query().Get("contentID") != id || r.URL.Query().Get("contentType") != "1" {
						t.Fatal("incorrect song query")
					}
					if reads == 1 {
						return respond(tc.before), nil
					}
					return respond(tc.after), nil
				}
				writes++
				action := "delete"
				if tc.liked {
					action = "create"
				}
				var payload map[string]string
				if reads != 1 || r.Method != "POST" || r.URL.Path != "/music-userbehavior-service/v1/service/favorite/"+action || json.NewDecoder(r.Body).Decode(&payload) != nil || payload["contentID"] != id || payload["contentType"] != "1" {
					t.Fatal("incorrect favorite mutation")
				}
				if tc.write == "lost" {
					return nil, errors.New("private-network-error")
				}
				return respond(tc.write), nil
			})}
			var output bytes.Buffer
			ctx := playlog.With(context.Background(), slog.New(slog.NewJSONHandler(&output, nil)))
			err := (&Session{token: "private-token", userID: "private-user"}).SetFavorite(ctx, id, tc.liked)
			if (err == nil) != tc.ok || (tc.write == "" && writes != 0) || (tc.write != "" && writes != 1) || reads != writes+1 {
				t.Fatalf("reads=%d writes=%d error=%v", reads, writes, err)
			}
			if errors.Is(err, ErrInvalidSession) != (tc.after == expired) {
				t.Fatalf("incorrect expiration status: %v", err)
			}
			if strings.Contains(output.String(), "private") || !strings.Contains(output.String(), "favorite.result") || (tc.write == denied && !strings.Contains(output.String(), "1007")) {
				t.Fatal("unsafe or incomplete diagnostics")
			}
		})
	}
}

func TestFavoriteRefusesInvalidOrExpiredSession(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	calls := 0
	provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		res := respond("")
		res.StatusCode = 401
		return res, nil
	})}
	ctx := context.Background()
	if (*Session)(nil).SetFavorite(ctx, "42", true) == nil {
		t.Fatal("guest wrote to cloud")
	}
	s := &Session{token: "test", userID: "user"}
	for _, id := range []string{"", "file:123", " 42", strings.Repeat("x", 129)} {
		if s.SetFavorite(ctx, id, false) == nil {
			t.Fatal("invalid ID accepted")
		}
	}
	if !errors.Is(s.SetFavorite(ctx, "42", false), ErrInvalidSession) || calls != 1 {
		t.Fatal("unexpected requests after rejection", calls)
	}
}

package huawei

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestRestoreSession(t *testing.T) {
	old := provider
	t.Cleanup(func() { provider = old })
	original := &Session{token: "test-session", userID: "test-owner"}
	blob, err := original.Credential()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		status      int
		json        string
		expired, ok bool
	}{
		{"valid", 200, `{"result":{"resultCode":"000000"},"contentSimpleInfos":[]}`, false, true},
		{"expired", 401, `{}`, true, false},
		{"single history refusal is retryable", 200, `{"result":{"resultCode":"990000"}}`, false, false},
		{"business expiry", 200, `{"result":{"resultCode":"990006","resultMessage":"Token has expired"}}`, true, false},
		{"permission", 403, `{}`, false, false},
		{"unavailable", 503, `{}`, false, false},
		{"ambiguous refusal", 200, `{"result":{"resultCode":"990006"}}`, false, false},
		{"malformed", 200, `{}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.URL.Path != "/music-userbehavior-service/v1/service/recentlyplayed/query" || r.URL.Query().Get("contentType") != "1" || !strings.HasSuffix(r.Header.Get("Authorization"), "token=test-session") {
					t.Fatal("incorrect session probe")
				}
				res := respond(tc.json)
				res.StatusCode = tc.status
				return res, nil
			})}
			session, err := RestoreSession(context.Background(), blob)
			if (err == nil) != tc.ok || errors.Is(err, ErrInvalidSession) != tc.expired || (session != nil) != tc.ok {
				t.Fatal("incorrect restore outcome")
			}
			if session != nil && *session != *original {
				t.Fatal("restored wrong session")
			}
		})
	}
	for _, blob := range []string{"", `{}`, `{"token":"a,b","userId":"owner"}`} {
		if _, err := RestoreSession(context.Background(), []byte(blob)); !errors.Is(err, ErrInvalidSession) {
			t.Fatal("malformed credential accepted")
		}
	}
}

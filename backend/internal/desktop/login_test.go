package desktop

import (
	"context"
	"encoding/json"
	"maps"
	"testing"
	"testing/synctest"

	"hw-music/internal/huawei"
)

func TestLoginShutdownDuringAuthorization(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		closed := 0
		s := &sessionManager{
			loginConfig: loginConfig{id: "app", redirect: "hms://redirect_uri"},
			authorize: func(ctx context.Context, _ *huawei.Attempt, keepSSO bool) (authorizationResult, *ssoBrowser) {
				if !keepSSO {
					t.Error("scan without a client secret did not request a reusable browser")
				}
				<-ctx.Done()
				return authorizationResult{message: "late callback"}, &ssoBrowser{close: func() { closed++ }}
			},
		}
		defer s.shutdown()
		if err := s.login(false); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if s.login(false) == nil || !s.status().Pending {
			t.Fatal("pending scan was replaced")
		}
		s.shutdown()
		synctest.Wait()
		status := s.status()
		if closed != 1 || status.Pending || status.LoggedIn || status.Message == "late callback" {
			t.Fatal("obsolete authorization retained its browser or changed the login")
		}
	})
}

func TestStatusDuringRestore(t *testing.T) {
	s := &sessionManager{
		loginConfig:  loginConfig{id: "app", redirect: "hms://redirect_uri", clientSecret: "private"},
		restoreState: restoreChecking,
		message:      "checking saved login",
	}
	data, err := json.Marshal(s.status())
	if err != nil {
		t.Fatal(err)
	}
	var status map[string]any
	if err := json.Unmarshal(data, &status); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"configured": true, "loggedIn": false, "sessionVersion": float64(0), "reauthorize": false,
		"pending": true, "restore": "checking", "message": "checking saved login",
	}
	if !maps.Equal(status, want) {
		t.Fatalf("unexpected public status: %s", data)
	}
}

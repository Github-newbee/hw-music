package desktop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"hw-music/internal/huawei"
)

type validationResponse int

func (code validationResponse) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "api-drcn.music.dbankcloud.cn" || !strings.HasSuffix(r.Header.Get("Authorization"), "token=fixture") {
		return nil, errors.New("unexpected validation request")
	}
	return &http.Response{StatusCode: int(code), Body: io.NopCloser(strings.NewReader(`{"result":{"resultCode":"000000"}}`)), Header: make(http.Header)}, nil
}

func waitRestore(t *testing.T, s *musicService) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !s.status().(map[string]any)["pending"].(bool) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("restore did not finish")
}

// Opt in to exercising the actual current-user Windows vault. Every run owns
// a unique test entry; the normal test suite never needs a desktop login.
func TestWindowsCredentialLifecycle(t *testing.T) {
	if os.Getenv("HW_MUSIC_TEST_VAULT") != "1" {
		t.Skip("requires current-user Windows vault")
	}
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = validationResponse(200)
	target := os.Getenv("HW_MUSIC_TEST_CHILD_TARGET")
	const prefix = "HW Music Test/"
	if target != "" {
		if !strings.HasPrefix(target, prefix) {
			t.Fatal("unexpected test target")
		}
		s := &musicService{vault: credentialStore(target)}
		s.startRestore()
		waitRestore(t, s)
		if s.session == nil {
			t.Fatal("fresh process failed to restore")
		}
		if err := s.logout(); err != nil {
			t.Fatal(err)
		}
		return
	}
	var key [16]byte
	rand.Read(key[:])
	vault := credentialStore(prefix + hex.EncodeToString(key[:]))
	t.Cleanup(func() {
		if err := vault.remove(); err != nil {
			t.Error(err)
		}
	})
	session, err := huawei.RestoreSession(context.Background(), []byte(`{"token":"fixture","userId":"owner"}`))
	if err != nil {
		t.Fatal(err)
	}
	a := huawei.NewAttempt("test", "hms://redirect_uri")
	s := &musicService{vault: vault, attempt: a}
	s.finish(a, session, "", nil)
	http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"result":{"resultCode":"000000"}}`))}, nil
	})
	renewed, err := huawei.RestoreSession(context.Background(), []byte(`{"token":"renewed","userId":"owner"}`))
	if err != nil {
		t.Fatal(err)
	}
	s.session = renewed
	s.saveRefreshedSession(renewed, session)
	if blob, err := vault.load(); err != nil || string(blob) != `{"token":"renewed","userId":"owner"}` {
		t.Fatal("renewed credential was not saved")
	}
	s.session = session
	s.saveRefreshedSession(session, renewed)
	s.saveRefreshedSession(renewed, session) // callback from an obsolete login
	http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"result":{"resultCode":"990000"}}`))}, nil
	})
	version := s.sessionVersion
	_, err = session.Play(context.Background(), "42")
	if err == nil || s.expireSession(session, err) || s.session != session || s.sessionVersion != version {
		t.Fatal("repeated refusal signed out the current account")
	}
	s.updateReauthorization(session, err)
	if !s.reauthorize {
		t.Fatal("missing reauthorization action")
	}
	s.attempt = a
	s.finish(a, renewed, "", nil)
	if blob, err := vault.load(); err != nil || string(blob) != `{"token":"renewed","userId":"owner"}` || s.session != renewed || s.sessionVersion != version || s.reauthorize {
		t.Fatal("same-account authorization lost the queue identity or failed to replace the credential")
	}
	if err := vault.save(session); err != nil {
		t.Fatal(err)
	}
	s = &musicService{vault: vault}
	s.startRestore()
	waitRestore(t, s)
	if blob, err := vault.load(); err != nil || string(blob) != `{"token":"fixture","userId":"owner"}` || s.restoreState != "retry" || s.session != nil {
		t.Fatal("one startup refusal must preserve the credential for retry")
	}
	if !s.reauthorize {
		t.Fatal("saved login cannot be reauthorized")
	}
	s.attempt = a
	s.finish(a, nil, "取消", nil)
	if blob, err := vault.load(); err != nil || !session.MatchesCredential(blob) || s.restoreState != "retry" {
		t.Fatal("canceled reauthorization lost the saved login")
	}
	s.attempt = a
	s.finish(a, renewed, "", nil)
	if blob, err := vault.load(); err != nil || string(blob) != `{"token":"renewed","userId":"owner"}` || s.session != renewed || s.restoreState != "" || s.reauthorize {
		t.Fatal("reauthorization did not recover the saved login")
	}
	if err := vault.save(session); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		code  validationResponse
		state string
		valid bool
	}{{503, "retry", false}, {200, "", true}, {401, "", false}} {
		http.DefaultTransport = tc.code
		s = &musicService{vault: vault}
		s.startRestore()
		waitRestore(t, s)
		if s.restoreState != tc.state || (s.session != nil) != tc.valid {
			t.Fatal("incorrect restoration status")
		}
	}
	if blob, err := vault.load(); err != nil || blob != nil {
		t.Fatal("expired credential still present")
	}
	http.DefaultTransport = validationResponse(200)
	other, err := huawei.RestoreSession(context.Background(), []byte(`{"token":"fixture","userId":"other"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := vault.save(other); err != nil {
		t.Fatal(err)
	}
	s = &musicService{vault: vault, session: session}
	if !s.expireSession(session, huawei.ErrInvalidSession) {
		t.Fatal("current session did not expire")
	}
	expected, err := other.Credential()
	if err != nil {
		t.Fatal(err)
	}
	if blob, err := vault.load(); err != nil || string(blob) != string(expected) {
		t.Fatal("expiration affected another instance's credentials")
	}
	s = &musicService{vault: vault, session: other}
	if !s.expireSession(other, huawei.ErrInvalidSession) {
		t.Fatal("second session did not expire")
	}
	if blob, err := vault.load(); err != nil || blob != nil {
		t.Fatal("expired runtime credential still present")
	}
	s = &musicService{vault: vault, attempt: a}
	s.finish(a, session, "", nil)
	child := exec.Command(os.Args[0], "-test.run=^TestWindowsCredentialLifecycle$")
	child.Env = append(os.Environ(), "HW_MUSIC_TEST_CHILD_TARGET="+string(vault))
	if out, err := child.CombinedOutput(); err != nil {
		t.Fatalf("reopen: %v %s", err, out)
	}
	if blob, err := vault.load(); err != nil || blob != nil {
		t.Fatal("credential still present after logout")
	}
	s = &musicService{vault: vault, restoreState: "checking", restoreID: 1, attempt: a}
	if err := s.logout(); err != nil {
		t.Fatal(err)
	}
	s.finishRestore(1, nil, session, nil)
	s.finish(a, session, "", nil)
	if blob, err := vault.load(); err != nil || blob != nil || s.session != nil {
		t.Fatal("obsolete login or restore undid logout")
	}
	synctest.Test(t, func(t *testing.T) {
		checks := 0
		http.DefaultTransport = favoriteTransport(func(r *http.Request) (*http.Response, error) {
			checks++
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"result":{"resultCode":"000000"}}`))}, nil
		})
		service := &musicService{vault: vault, attempt: a, onSessionExpired: func(uint64) { t.Error("unexpected expiry") }}
		defer service.shutdown()
		service.finish(a, session, "", nil)
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if checks != 1 {
			t.Fatal("login did not start periodic verification")
		}
		if err := service.logout(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		if checks != 1 {
			t.Fatal("periodic verification continued after logout")
		}
	})
}

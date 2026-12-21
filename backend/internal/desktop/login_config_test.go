package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"hw-music/internal/huawei"
)

func TestReadLoginConfig(t *testing.T) {
	t.Setenv("HW_MUSIC_CLIENT_SECRET", "")
	for _, key := range []string{"HW_MUSIC_CLIENT_ID", "HW_MUSIC_REDIRECT_URI"} {
		t.Setenv(key, "") // Restore the original value after explicitly unsetting it.
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), ".env")
	if cfg := readLoginConfig(path); cfg.err != nil || huawei.Configured(cfg.id, cfg.redirect) {
		t.Fatal("missing .env must leave login unconfigured without a startup error")
	}
	if err := os.WriteFile(path, []byte("\xef\xbb\xbf# desktop config\r\nHW_MUSIC_CLIENT_ID='file-client'\r\nHW_MUSIC_REDIRECT_URI=hms://redirect_uri\r\nHW_MUSIC_CLIENT_SECRET=not-allowed\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if cfg := readLoginConfig(path); cfg.err != nil || cfg.id != "file-client" || cfg.redirect != "hms://redirect_uri" || cfg.clientSecret != "" || !huawei.Configured(cfg.id, cfg.redirect) {
		t.Fatal("could not configure login from the local Windows .env", cfg.err)
	}
	t.Setenv("HW_MUSIC_CLIENT_ID", "process-client")
	t.Setenv("HW_MUSIC_CLIENT_SECRET", "process-secret")
	if cfg := readLoginConfig(path); cfg.clientSecret != "process-secret" || os.Getenv("HW_MUSIC_CLIENT_SECRET") != "" {
		t.Fatal("application secret must not be inherited by child processes")
	}
	if cfg := readLoginConfig(path); cfg.err != nil || cfg.id != "process-client" || cfg.redirect != "hms://redirect_uri" {
		t.Fatal("process environment must override only the provided value", cfg.err)
	}
	if err := os.WriteFile(path, []byte("HW_MUSIC_REDIRECT_URI='unterminated"), 0600); err != nil {
		t.Fatal(err)
	}
	if cfg := readLoginConfig(path); cfg.err == nil {
		t.Fatal("invalid .env should report a login configuration error")
	}
	t.Setenv("HW_MUSIC_REDIRECT_URI", "https://client.example/oauth")
	if cfg := readLoginConfig(path); cfg.err != nil || cfg.id != "process-client" || cfg.redirect != "https://client.example/oauth" {
		t.Fatal("complete process configuration must not depend on the .env file", cfg.err)
	}
}

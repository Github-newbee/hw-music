package desktop

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"hw-music/internal/huawei"
	"hw-music/internal/playlog"

	"github.com/egoist/mygo"
)

func newWindow(options mygo.WindowOptions) *mygo.Window {
	window := mygo.NewWindow(options)
	if !mygo.IsDev() {
		window.Page().OnContextMenu(func(e *mygo.ContextMenuEvent) { e.PreventDefault() })
	}
	return window
}

var sessionExpired = mygo.NewEvent[uint64]("session-expired")
var sessionReauthorize = mygo.NewEvent[uint64]("session-reauthorize")

func Run(files fs.FS) {
	var envPath string
	if exe, err := os.Executable(); err == nil {
		envPath = filepath.Join(filepath.Dir(exe), ".env")
	}
	playbackLog, closeLog := playlog.New(mygo.App.Version())
	defer closeLog()
	service := &sessionManager{
		loginConfig: readLoginConfig(envPath),
		vault:       credentialStore("HW Music/Huawei Music Session"),
		sessionLog:  playbackLog,
	}
	playbackLog.Info("sso.config", "enabled", service.loginConfig.useSSO())
	cache := newAudioCache()
	mygo.App.SetName("HW Music")
	mygo.App.WhenReady(func() {
		mux := http.NewServeMux()
		window := newWindow(mygo.WindowOptions{
			Title: "HW Music", URL: "about:blank",
			Width: 1120, Height: 760, MinWidth: 760, MinHeight: 540,
			BackgroundColor: "#3b4149",
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  48,
		})
		window.SetWindowButtonsTheme(mygo.ThemeDark)
		lyrics := &lyricsWindow{player: window}
		service.authorize = windowAuthorizer(window)
		service.onSessionExpired = func(version uint64) {
			mygo.RunOnMain(func() {
				if !window.IsDestroyed() {
					_ = sessionExpired.Emit(window, version)
				}
			})
		}
		service.onReauthorize = func(version uint64) {
			mygo.RunOnMain(func() {
				if !window.IsDestroyed() {
					_ = sessionReauthorize.Emit(window, version)
				}
			})
		}
		window.OnClosed(func() {
			service.shutdown()
			cache.closeStreams()
			lyrics.close()
		})
		service.startRestore()
		window.Page().OnDidNavigate(func(string) {
			cache.closeStreams()
			lyrics.close()
		})
		mux.Handle("/", mygo.FileServer(files))
		// A media element cannot set the API request header. Only the player
		// may redeem a random resource URL issued by authenticated /api/play.
		mux.HandleFunc("GET /media/{ticket}", func(w http.ResponseWriter, r *http.Request) {
			// WebView2 may intercept a media range before adding fetch metadata.
			dest := r.Header.Get("Sec-Fetch-Dest")
			if mygo.CallerWindow(r.Context()) != window || !(dest == "audio" || dest == "" && r.Header.Get("Range") != "") {
				playbackLog.Warn("media.denied", "mainWindow", mygo.CallerWindow(r.Context()) == window, "hasDest", dest != "", "range", r.Header.Get("Range") != "")
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			cache.serveStream(w, r, service.snapshot().session)
		})
		var pending pendingRequests
		mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
			if mygo.CallerWindow(r.Context()) != window || r.Header.Get("X-HW-Music") != "desktop" {
				http.Error(w, "Forbidden", 403)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			var result any
			var err error
			route := r.Method + " " + r.URL.Path
			if (route == "GET /api/play" || route == "GET /api/search") && r.Header.Get("X-HW-Request") != "" {
				var finish func()
				r, finish = pending.track(r)
				defer finish()
			}
			switch route {
			case "POST /api/cancel":
				pending.cancel(r.URL.Query().Get("id"))
				w.WriteHeader(http.StatusNoContent)
				return
			case "GET /api/status":
				result = service.status()
			case "POST /api/desktop-lyrics":
				params := r.URL.Query()
				err = lyrics.update(params.Get("action"), params.Get("channel"), params.Get("region"))
				result = struct{}{}
			case "POST /api/login":
				err = service.login(r.URL.Query().Get("reauthorize") == "1")
				result = service.status()
			case "POST /api/logout":
				err = service.logout()
				if err == nil {
					cache.closeStreams()
				}
				result = service.status()
			case "GET /api/search":
				offset, _ := strconv.Atoi(r.URL.Query().Get("start"))
				result, err = huawei.Search(r.Context(), r.URL.Query().Get("q"), offset)
			case "GET /api/favorites", "POST /api/favorites":
				result, err = favorites(service, r, playbackLog)
			case "GET /api/lyrics":
				var body []byte
				body, err = huawei.LyricText(r.Context(), r.URL.Query().Get("url"))
				if err == nil {
					w.Header().Set("Content-Type", "application/octet-stream")
					w.Write(body)
					return
				}
			case "POST /api/media-release":
				cache.release(r.URL.Query().Get("ticket"))
				w.WriteHeader(http.StatusNoContent)
				return
			case "POST /api/playback-event":
				if !recordMediaEvent(playbackLog, r.URL.Query()) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			case "GET /api/play":
				var media *huawei.Playback
				media, err = cache.play(w, r, service, playbackLog)
				if media == nil && err == nil {
					return // Cache hit already wrote the multipart response.
				}
				result = media
			default:
				http.NotFound(w, r)
				return
			}
			if errors.Is(err, huawei.ErrInvalidSession) {
				w.WriteHeader(http.StatusUnauthorized)
				result = struct {
					Error  string        `json:"error"`
					Status sessionStatus `json:"status"`
				}{err.Error(), service.status()}
			} else if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				result = map[string]string{"error": err.Error()}
			}
			json.NewEncoder(w).Encode(result)
		})
		if err := mygo.Protocol.Handle("mygo", mux); err != nil {
			log.Fatal(err)
		}

		if err := window.Page().LoadURL("/"); err != nil {
			log.Fatal(err)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

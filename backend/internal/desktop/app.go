package desktop

import (
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"hw-music/internal/huawei"

	"github.com/egoist/mygo"
)

func newWindow(options mygo.WindowOptions) *mygo.Window {
	window := mygo.NewWindow(options)
	if !mygo.IsDev() {
		window.Page().OnContextMenu(func(e *mygo.ContextMenuEvent) { e.PreventDefault() })
	}
	return window
}

func Run(files fs.FS) {
	var envPath string
	if exe, err := os.Executable(); err == nil {
		envPath = filepath.Join(filepath.Dir(exe), ".env")
	}
	service := &musicService{loginConfig: readLoginConfig(envPath), vault: credentialStore("HW Music/Huawei Music Session")}
	cache := newAudioCache()
	service.startRestore()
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
		window.OnClosed(lyrics.close)
		window.Page().OnDidNavigate(func(string) { lyrics.close() })
		mux.Handle("/", mygo.FileServer(files))
		mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
			if mygo.CallerWindow(r.Context()) != window || r.Header.Get("X-HW-Music") != "desktop" {
				http.Error(w, "Forbidden", 403)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			var result any
			var err error
			switch r.Method + " " + r.URL.Path {
			case "GET /api/status":
				result = service.status()
			case "POST /api/desktop-lyrics":
				params := r.URL.Query()
				err = lyrics.update(params.Get("action"), params.Get("channel"), params.Get("region"))
				result = struct{}{}
			case "POST /api/login":
				err = service.login(window)
				result = service.status()
			case "POST /api/logout":
				err = service.logout()
				result = service.status()
			case "GET /api/search":
				offset, _ := strconv.Atoi(r.URL.Query().Get("start"))
				result, err = huawei.Search(r.Context(), r.URL.Query().Get("q"), offset)
			case "GET /api/favorites":
				start, _ := strconv.Atoi(r.URL.Query().Get("start"))
				service.mu.Lock()
				session := service.session
				service.mu.Unlock()
				result, err = session.Favorites(r.Context(), start)
			case "GET /api/lyrics":
				var body []byte
				body, err = huawei.LyricText(r.Context(), r.URL.Query().Get("url"))
				if err == nil {
					w.Header().Set("Content-Type", "application/octet-stream")
					w.Write(body)
					return
				}
			case "GET /api/play":
				service.mu.Lock()
				session := service.session
				service.mu.Unlock()
				id := r.URL.Query().Get("id")
				key := session.AudioCacheKey(id)
				if !r.URL.Query().Has("refresh") && cache.serve(w, key) {
					return
				}
				var media *huawei.Playback
				media, err = session.Play(r.Context(), id)
				if err == nil {
					cache.fill(key, *media)
					result = media
				}
			default:
				http.NotFound(w, r)
				return
			}
			if err != nil {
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

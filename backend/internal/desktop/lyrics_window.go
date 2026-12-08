package desktop

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"time"

	"github.com/egoist/mygo"
)

var lyricsClosed = mygo.NewEvent[string]("desktop-lyrics-closed")
var lyricsHover = mygo.NewEvent[bool]("desktop-lyrics-hover")

// Accessed only on the UI thread. The overlay stays visible when the player is minimized.
type lyricsWindow struct {
	player     *mygo.Window
	window     *mygo.Window
	channel    string
	hoverTimer *time.Timer
}

func (l *lyricsWindow) close() {
	if l.window != nil {
		l.stopHover()
		l.window.Close()
	}
}

// The WebView measures the button as a fraction of its viewport. MyGo uses
// content-relative DIPs, including when the page or the display is scaled.
func unlockButtonRegion(raw string, bounds mygo.Rectangle) (mygo.Rectangle, error) {
	var r struct{ Left, Top, Right, Bottom float64 }
	if err := json.Unmarshal([]byte(raw), &r); err != nil ||
		r.Left < 0 || r.Right > 1 || r.Left >= r.Right ||
		r.Top < 0 || r.Bottom > 1 || r.Top >= r.Bottom {
		return mygo.Rectangle{}, errors.New("歌词解锁按钮位置无效。")
	}
	x := int(math.Floor(r.Left * float64(bounds.Width)))
	y := int(math.Floor(r.Top * float64(bounds.Height)))
	return mygo.Rectangle{X: x, Y: y,
		Width:  int(math.Ceil(r.Right*float64(bounds.Width))) - x,
		Height: int(math.Ceil(r.Bottom*float64(bounds.Height))) - y,
	}, nil
}

func (l *lyricsWindow) stopHover() {
	if l.hoverTimer != nil {
		l.hoverTimer.Stop()
		l.hoverTimer = nil
	}
}

// The WebView receives no pointer moves over the click-through lyrics. Report
// native enter/leave changes only, keeping the button itself interactive.
func (l *lyricsWindow) watchHover(w *mygo.Window) {
	if l.hoverTimer != nil {
		return
	}
	cursorInside := func() bool {
		p := mygo.Screen.CursorScreenPoint()
		b := w.ContentBounds()
		return p.X >= b.X && p.X < b.X+b.Width && p.Y >= b.Y && p.Y < b.Y+b.Height
	}
	hovered := cursorInside()
	_ = lyricsHover.Emit(w, hovered)
	const interval = 60 * time.Millisecond
	var timer *time.Timer
	timer = time.AfterFunc(interval, func() {
		mygo.RunOnMain(func() {
			if l.hoverTimer != timer {
				return
			}
			if inside := cursorInside(); inside != hovered {
				hovered = inside
				_ = lyricsHover.Emit(w, inside)
			}
			timer.Reset(interval)
		})
	})
	l.hoverTimer = timer
}

func (l *lyricsWindow) update(action, channel, region string) error {
	var err error
	mygo.RunOnMain(func() {
		if l.player.IsDestroyed() {
			err = errors.New("播放器已关闭。")
			return
		}
		if action != "open" && channel != l.channel {
			err = errors.New("桌面歌词窗口已关闭。")
			return
		}
		switch action {
		case "open":
			if channel == "" || len(channel) > 64 {
				err = errors.New("桌面歌词窗口标识无效。")
				return
			}
			l.close()
			area := mygo.Screen.DisplayMatching(l.player.Bounds()).WorkArea
			width, height := min(640, area.Width), 184
			w := newWindow(mygo.WindowOptions{
				Title: "桌面歌词", URL: "/?desktop-lyrics=" + url.QueryEscape(channel),
				Width: width, Height: height,
				Position:    &mygo.Point{X: area.X + (area.Width-width)/2, Y: area.Y + max(0, area.Height-height-32)},
				AlwaysOnTop: true, SkipTaskbar: true, Frameless: true, Transparent: true,
				DisableResize: true, DisableMaximize: true, DisableMinimize: true, DisableShadow: true,
				Hidden: true,
			})
			l.window = w
			l.channel = channel
			w.OnReadyToShow(w.ShowInactive)
			w.OnClosed(func() {
				if l.window == w {
					l.stopHover()
					l.window = nil
					l.channel = ""
				}
				if !l.player.IsDestroyed() {
					_ = lyricsClosed.Emit(l.player, channel)
				}
			})
		case "close":
			l.close()
		case "lock", "unlock":
			if l.window == nil {
				err = errors.New("桌面歌词窗口已关闭。")
				return
			}
			if action == "unlock" {
				l.stopHover()
				l.window.SetInputRegion(nil)
				return
			}
			button, regionErr := unlockButtonRegion(region, l.window.ContentBounds())
			if regionErr != nil {
				err = regionErr
				return
			}
			l.window.SetInputRegion([]mygo.Rectangle{button})
			l.watchHover(l.window)
		default:
			err = errors.New("桌面歌词操作无效。")
		}
	})
	return err
}

// Package playlog scopes local diagnostics to playback and favorites requests.
package playlog

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	maxSize    = 2 << 20
	maxPending = 256 << 10
	batchSize  = 32 << 10
	flushDelay = 250 * time.Millisecond
)

var discard = slog.New(slog.DiscardHandler)

type contextKey struct{}

func With(ctx context.Context, log *slog.Logger) context.Context {
	return context.WithValue(ctx, contextKey{}, log)
}

func From(ctx context.Context) *slog.Logger {
	if log, ok := ctx.Value(contextKey{}).(*slog.Logger); ok {
		return log
	}
	return discard
}

func Song(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// New returns a best-effort logger and a function that drains pending events on shutdown.
func New(version string) (*slog.Logger, func()) {
	root, err := os.UserCacheDir()
	if err != nil {
		return discard, func() {}
	}
	dir := filepath.Join(root, "HW Music", "logs")
	if os.MkdirAll(dir, 0700) != nil {
		return discard, func() {}
	}
	w := newBatchWriter(logFile(filepath.Join(dir, "playback.log")))
	log := slog.New(slog.NewJSONHandler(w, nil))
	return log.With("appVersion", version, "pid", os.Getpid(), "instanceId", rand.Text()), w.close
}

type batchWriter struct {
	mu      sync.Mutex
	pending []byte
	timer   *time.Timer
	closed  bool
	done    chan struct{}
}

func newBatchWriter(dst io.Writer) *batchWriter {
	w := &batchWriter{timer: time.NewTimer(flushDelay), done: make(chan struct{})}
	w.timer.Stop()
	go w.run(dst)
	return w
}

// Drop whole events on overload or after shutdown rather than block playback.
func (w *batchWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(w.pending)
	if w.closed || len(p) > maxPending-n {
		return len(p), nil
	}
	w.pending = append(w.pending, p...)
	switch {
	case n < batchSize && len(w.pending) >= batchSize:
		w.timer.Reset(0)
	case n == 0:
		w.timer.Reset(flushDelay)
	}
	return len(p), nil
}

func (w *batchWriter) run(dst io.Writer) {
	defer close(w.done)
	defer w.timer.Stop()
	var batch []byte
	for range w.timer.C {
		w.mu.Lock()
		batch, w.pending = w.pending, batch[:0]
		closed := w.closed
		w.mu.Unlock()

		if len(batch) != 0 {
			_, _ = dst.Write(batch)
		}
		if closed {
			return
		}
	}
}

func (w *batchWriter) close() {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		w.timer.Reset(0)
	}
	w.mu.Unlock()
	<-w.done
}

// Close between batches so other processes can rename the file on Windows.
type logFile string

func (path logFile) Write(p []byte) (int, error) {
	name := string(path)
	if info, err := os.Stat(name); err == nil && info.Size()+int64(len(p)) > maxSize {
		if err := os.Rename(name, name+".1"); err != nil {
			return 0, err
		}
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return f.Write(p)
}

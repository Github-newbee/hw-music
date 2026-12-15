package playlog

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type batches chan string

func (dst batches) Write(p []byte) (int, error) {
	dst <- string(p)
	return len(p), nil
}

func TestBatchDelayAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dst := make(batches, 4)
		w := newBatchWriter(dst)
		defer w.close()
		event := []byte("first\n")
		w.Write(event)
		event[0] = 'x' // JSONHandler reuses its buffer after Write.
		time.Sleep(flushDelay / 2)
		w.Write([]byte("second\n"))
		synctest.Wait()
		if len(dst) != 0 {
			t.Fatal("flushed before the batch deadline")
		}
		time.Sleep(flushDelay / 2)
		synctest.Wait()
		if len(dst) != 1 || <-dst != "first\nsecond\n" {
			t.Fatal("expected a single batch at the first event's deadline")
		}

		w.Write([]byte("tail\n"))
		w.close()
		w.Write([]byte("late\n"))
		w.close()
		if len(dst) != 1 || <-dst != "tail\n" {
			t.Fatal("shutdown must drain the tail and ignore later events")
		}
	})
}

func TestBlockedDestinationDropsWholeOverflowEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r, dst := io.Pipe()
		defer r.Close()
		w := newBatchWriter(dst)
		first := bytes.Repeat([]byte("a"), batchSize)
		w.Write(first)
		time.Sleep(time.Nanosecond) // Advance past the immediate batch deadline.
		synctest.Wait()             // The worker is blocked on the unread pipe.
		next := bytes.Repeat([]byte("b"), maxPending-1)
		w.Write(next)
		w.Write([]byte("overflow"))
		w.Write([]byte("\n"))
		go func() {
			w.close()
			dst.Close()
		}()
		got, err := io.ReadAll(r)
		if err != nil || len(got) != len(first)+len(next)+1 || !bytes.HasPrefix(got, first) ||
			!bytes.HasSuffix(got[:len(got)-1], next) || got[len(got)-1] != '\n' {
			t.Fatalf("wrong events after overload: %d bytes, err=%v", len(got), err)
		}
	})
}

func TestConcurrentCloseAndWrite(t *testing.T) {
	var dst bytes.Buffer
	w := newBatchWriter(&dst)
	w.Write([]byte("start\n"))
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { w.Write([]byte("event\n")) })
		wg.Go(w.close)
	}
	wg.Wait()
	tail, ok := bytes.CutPrefix(dst.Bytes(), []byte("start\n"))
	if !ok {
		t.Fatal("lost event queued before shutdown")
	}
	for len(tail) > 0 {
		tail, ok = bytes.CutPrefix(tail, []byte("event\n"))
		if !ok {
			t.Fatalf("incomplete concurrent event: %q", tail)
		}
	}
}

func TestRotationKeepsLastFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "playback.log")
	for _, marker := range []string{"first", "second"} {
		if err := os.WriteFile(name, []byte(marker), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(name, maxSize-1); err != nil {
			t.Fatal(err)
		}
		if _, err := logFile(name).Write([]byte("\n")); err != nil {
			t.Fatal(err)
		}
		w := newBatchWriter(logFile(name))
		w.Write([]byte("latest\n"))
		w.close()
	}
	current, err := os.ReadFile(name)
	if err != nil || string(current) != "latest\n" {
		t.Fatal("new event missing", err)
	}
	previous, err := os.ReadFile(name + ".1")
	if err != nil || len(previous) != maxSize || string(previous[:6]) != "second" {
		t.Fatal("wrong backup", err)
	}
}

package desktop

import (
	"context"
	"net/http"
	"sync"
)

// WebView2 can keep a custom scheme deferral alive after fetch is aborted.
// Track only read requests, never grants shared by several callers.
type pendingRequests struct {
	mu       sync.Mutex
	requests map[string]context.CancelFunc
}

func (p *pendingRequests) track(r *http.Request) (*http.Request, func()) {
	id := r.Header.Get("X-HW-Request")
	ctx, cancel := context.WithCancel(r.Context())
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.requests[id] != nil {
		cancel()
		return r.WithContext(ctx), cancel
	}
	if p.requests == nil {
		p.requests = make(map[string]context.CancelFunc)
	}
	p.requests[id] = cancel
	return r.WithContext(ctx), func() {
		p.mu.Lock()
		delete(p.requests, id)
		p.mu.Unlock()
		cancel()
	}
}

func (p *pendingRequests) cancel(id string) {
	p.mu.Lock()
	cancel := p.requests[id]
	p.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

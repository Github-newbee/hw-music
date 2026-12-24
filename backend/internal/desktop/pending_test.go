package desktop

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestCancelOnlyMatchingRead(t *testing.T) {
	var pending pendingRequests
	search := httptest.NewRequest("GET", "/api/search?q=old", nil)
	search.Header.Set("X-HW-Request", "search")
	play := httptest.NewRequest("GET", "/api/play?id=42", nil)
	play.Header.Set("X-HW-Request", "play")
	search, finishSearch := pending.track(search)
	play, finishPlay := pending.track(play)
	defer finishPlay()
	pending.cancel("search")
	if search.Context().Err() != context.Canceled || play.Context().Err() != nil {
		t.Fatal("a canceled search must not affect playback")
	}
	finishSearch()
	pending.cancel("search")
	if play.Context().Err() != nil {
		t.Fatal("late cancellation stopped playback")
	}
	pending.cancel("play")
	if play.Context().Err() != context.Canceled {
		t.Fatal("playback lookup was not canceled")
	}
}

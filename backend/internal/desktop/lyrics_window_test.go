package desktop

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestUnlockButtonRegion(t *testing.T) {
	// The input region uses local DIPs even on an offset display. Round the
	// edges outwards so the entire rendered button remains clickable at zoom.
	bounds := mygo.Rectangle{X: -900, Y: 200, Width: 640, Height: 184}
	got, err := unlockButtonRegion(`{"left":0.86,"top":0.05,"right":0.91,"bottom":0.23}`, bounds)
	if err != nil || got != (mygo.Rectangle{X: 550, Y: 9, Width: 33, Height: 34}) {
		t.Fatalf("unexpected unlock region %v, error %v", got, err)
	}
	for _, invalid := range []string{"", "{}", `{"right":1.2,"bottom":1}`, `{"left":0.5,"right":0.1,"bottom":1}`} {
		if _, err := unlockButtonRegion(invalid, bounds); err == nil {
			t.Errorf("accepted invalid region %q", invalid)
		}
	}
}

package mixes

import (
	"reflect"
	"testing"
)

// #503931: with "Number of Daily Mixes" above "Number of Artist Radios" the
// daily mixes need more anchors than the artist window holds. The extra ones
// continue the same window, so the artist radios do not move.
func TestRotateWideStartsWhereRotateDoes(t *testing.T) {
	pool := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t"}
	for week := 0; week < 30; week++ {
		window := Rotate(pool, week, 5)
		if got := RotateWide(pool, week, 5, 5); !reflect.DeepEqual(got, window) {
			t.Fatalf("week %d: RotateWide(5,5) = %v, Rotate = %v", week, got, window)
		}
		wide := RotateWide(pool, week, 5, 8)
		if len(wide) != 8 || !reflect.DeepEqual(wide[:5], window) {
			t.Fatalf("week %d: wide = %v, want it to start with %v", week, wide, window)
		}
		seen := map[string]bool{}
		for _, x := range wide {
			if seen[x] {
				t.Fatalf("week %d: %v repeats %s", week, wide, x)
			}
			seen[x] = true
		}
	}
}

func TestRotateWideNeverRepeatsOnASmallPool(t *testing.T) {
	if got := RotateWide([]string{"a", "b", "c"}, 4, 5, 9); len(got) != 3 {
		t.Fatalf("got %v, want the three there are", got)
	}
	if got := RotateWide([]string{}, 4, 5, 9); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
	if got := RotateWide([]string{"a", "b", "c"}, 4, 2, 1); !reflect.DeepEqual(got, Rotate([]string{"a", "b", "c"}, 4, 2)) {
		t.Fatalf("a narrower want should still give the window, got %v", got)
	}
}

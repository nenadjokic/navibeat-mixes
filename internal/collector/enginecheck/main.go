// Command enginecheck moves a listening record to every clock offset and
// checks each hour. It is compiled to WASM and run by dev/enginetest, inside
// the engine Navidrome runs plugins in (make test-engine). See #504184 there.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/nenadjokic/navibeat-mixes/internal/collector"
)

func try(off, n int) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint("PANIC ", r)
		}
	}()
	s := collector.NewState()
	for i := 0; i < n; i++ {
		s.Accept(collector.Event{TrackID: fmt.Sprint("t", i), At: time.Date(2026, 12, 1+i%20, i%7, 0, 0, 0, time.UTC)})
	}
	was := s.Hours
	data, _ := json.Marshal(s)
	s = collector.Unmarshal(data)
	s.Rebucket(off)
	h := off
	if h < 0 {
		h = -((-h + 30) / 60)
	} else {
		h = (h + 30) / 60
	}
	for i := 0; i < 24; i++ {
		if s.Hours[((i+h)%24+24)%24] != was[i] {
			return fmt.Sprint("WRONG ", s.Hours, " was ", was)
		}
	}
	return ""
}

func main() {
	bad := 0
	for off := -645; off <= 780; off += 15 {
		for _, n := range []int{1, 100, 1500} {
			if m := try(off, n); m != "" {
				bad++
				if bad < 4 {
					fmt.Println(off, n, m)
				}
			}
		}
	}
	if bad > 0 {
		fmt.Println(bad, "offsets failed")
		os.Exit(1)
	}
}

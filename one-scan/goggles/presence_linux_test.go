// SPDX-License-Identifier: MIT
package main

import (
	"testing"
	"time"
)

func TestStationStatus(t *testing.T) {
	for _, raw := range []string{"", "state=ENABLED\nnum_sta_non_erp=3", "state=DISABLED\nnum_sta[0]=0", "state=ENABLED\nnum_sta[0]=-1", "num_sta[0]=0"} {
		if _, ok := stationCount(raw); ok {
			t.Fatal("unknown status is not empty")
		}
	}
	if n, ok := stationCount("state=ENABLED\nnum_sta_ht=0\nnum_sta[0]=2\n"); n != 2 || !ok {
		t.Fatal("client count")
	}
}
func TestConnectedIdle(t *testing.T) {
	start := time.Unix(1111, 0)
	count, known := 0, true
	var o occupancy
	expired := func(s int) bool {
		return o.expired(start.Add(time.Duration(s)*time.Second), start, 0, idleExit, true, func() (int, bool) { return count, known })
	}
	if expired(0) || expired(299) {
		t.Fatal("early exit")
	}
	count = 2
	if expired(300) || expired(600) || expired(1800) {
		t.Fatal("connected phones must keep the hotspot alive")
	}
	count = 1
	if expired(2100) {
		t.Fatal("one idle station must be enough")
	}
	known = false
	if expired(2500) {
		t.Fatal("unknown count")
	}
	count, known = 0, true
	if expired(2510) || expired(2809) || !expired(2810) {
		t.Fatal("expected 5 minutes after final disconnection")
	}
	var home occupancy
	if !home.expired(start.Add(idleExit), start, 0, idleExit, false, nil) {
		t.Fatal("home network mode should follow viewer activity")
	}
	if home.expired(start.Add(20*idleExit), start, 1, idleExit, true, nil) {
		t.Fatal("viewer active")
	}
}

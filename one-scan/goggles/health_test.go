// SPDX-License-Identifier: MIT
package main

import (
	"testing"
	"time"
)

func TestReports(t *testing.T) {
	m := newFeed("test")
	b := make([]byte, 52)
	for i := 0; i < 11; i++ {
		be.PutUint32(b[8+4*i:], uint32(i+1))
	}
	now := time.Now()
	for _, n := range []int{0, 4, 51, 53, 100} {
		m.readReport(make([]byte, n), now)
	}
	if !m.health.at.IsZero() {
		t.Fatal("bad length accepted")
	}
	m.readReport(b, now)
	if m.health.cast != (castReport{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}) {
		t.Fatal(m.health.cast)
	}
	for _, age := range []int{1, 4} {
		r := m.status(true)
		m.metrics(r, "test", now.Add(time.Duration(age)*time.Second))
		if (r["cast"] != nil) != (age == 1) {
			t.Fatal(r)
		}
	}
	m.reset("new")
	if !m.health.at.IsZero() {
		t.Fatal("stale report")
	}
}
func TestSustainedDebt(t *testing.T) {
	m := newFeed("test")
	now := time.Now()
	for _, k := range []string{"slow", "fast"} {
		m.touchLocked(k, now)
	}
	m.edge = []*piece{{first: clockHz, end: clockHz * 2, key: true}}
	for _, ms := range []int{0, 100, 500, 600, 1200} {
		t1 := now.Add(time.Duration(ms) * time.Millisecond)
		if m.sent("fast", m.generation, clockHz*2, t1, t1) {
			t.Fatal("healthy client reset")
		}
		if m.sent("slow", m.generation, clockHz/2, t1.Add(-time.Millisecond), t1) != (ms == 500) {
			t.Fatal("bad cut", ms)
		}
	}
	if m.delivery["slow"].Cuts != 1 || m.delivery["fast"].Cuts != 0 {
		t.Fatal(m.delivery)
	}
	m.edge[0].key = false
	if m.sent("slow", m.generation, clockHz/2, now, now.Add(4*time.Second)) {
		t.Fatal("rejoined without keyframe")
	}
	m.guestsLocked(now.Add(time.Minute))
	if len(m.delivery) > 0 {
		t.Fatal("retained history")
	}
}

// SPDX-License-Identifier: MIT
package main

import "time"

// v5 Screen Cast interval report. The bridge clock starts at its callback,
// after encoding. Never compare its absolute timestamp to phone wall time.
type castReport struct {
	IntervalMS, Input, Sent, Dropped, Queue, Bytes, Smallest, Largest, Keys, MeanUS, MaxWriteUS uint32
}
type health struct {
	cast    castReport
	at      time.Time
	driftMS int64
	keyMS   uint64
}
type delivery struct {
	WriteMS, PeakMS, Cuts int64
	slow, cut, last       time.Time
}

func (m *feed) readReport(b []byte, now time.Time) {
	if len(b) != 52 || be.Uint32(b[8:]) == 0 {
		return
	}
	var s castReport
	for i, p := range []*uint32{&s.IntervalMS, &s.Input, &s.Sent, &s.Dropped, &s.Queue, &s.Bytes, &s.Smallest, &s.Largest, &s.Keys, &s.MeanUS, &s.MaxWriteUS} {
		*p = be.Uint32(b[8+4*i:])
	}
	m.Lock()
	m.health.cast = s
	m.health.at = now
	m.Unlock()
}
func (m *feed) metrics(reply map[string]any, key string, now time.Time) {
	m.Lock()
	defer m.Unlock()
	if reply["generation"] != m.generation {
		return
	}
	h := m.health
	if !h.at.IsZero() && now.Sub(h.at) < 3*time.Second {
		reply["cast"] = h.cast
		reply["castAgeMS"] = now.Sub(h.at).Milliseconds()
	}
	if !m.last.IsZero() && now.Sub(m.last) < 2*time.Second {
		reply["driftMS"] = h.driftMS
		if h.keyMS > 0 {
			reply["keyMS"] = h.keyMS
		}
	}
	if d, ok := m.delivery[key]; ok {
		reply["cuts"] = d.Cuts
		if now.Sub(d.last) < 3*time.Second {
			reply["writeMS"] = d.WriteMS
			reply["peakWriteMS"] = d.PeakMS
		}
	}
}

// Only shed this response when a newer independent frame is available.
// A single slow flush, or the first large keyframe, should not cause a loop.
func (m *feed) sent(key string, g int, end uint64, start, now time.Time) bool {
	m.Lock()
	defer m.Unlock()
	if g != m.generation {
		return true
	}
	if _, ok := m.recent[key]; !ok {
		return false
	}
	if m.delivery == nil {
		m.delivery = make(map[string]delivery)
	}
	d := m.delivery[key]
	d.last = now
	d.WriteMS = now.Sub(start).Milliseconds()
	d.PeakMS = max(d.PeakMS, d.WriteMS)
	stop := false
	if len(m.edge) == 0 || m.edge[len(m.edge)-1].end <= end+clockHz*400/1000 {
		d.slow = time.Time{}
	} else {
		if d.slow.IsZero() {
			d.slow = now
		}
		if now.Sub(d.slow) >= 400*time.Millisecond && now.Sub(d.cut) > 2*time.Second {
			for j := len(m.edge) - 1; j >= 0 && m.edge[j].first >= end; j-- {
				if m.edge[j].key {
					d.Cuts++
					d.cut = now
					d.slow = time.Time{}
					stop = true
					break
				}
			}
		}
	}
	m.delivery[key] = d
	return stop
}

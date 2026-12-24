// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"time"
)

const holdSeconds = 8
const activeLifetime = 9 * time.Second
const audience = 3

// There is one producer and a shared rolling timeline for all viewers.
type feed struct {
	health   health
	delivery map[string]delivery
	windows  map[string]viewer
	sync.Mutex
	pool                                               blockPool
	origin, last, started                              time.Time
	name, note, codec                                  string
	init                                               []byte
	items                                              []*fragment
	generation, serial, target, totalTicks, totalBytes int
	base                                               uint64
	width, height                                      int
	rate, mbps                                         float64
	sampleBytes                                        int
	frames                                             int
	recent                                             map[string]time.Time
	lastGuest                                          time.Time
	wake                                               chan struct{}
	edge                                               []*piece
	change                                             chan struct{}
	number                                             int
}

func newFeed(name string) *feed {
	return &feed{name: name, note: "Waiting for a viewer", generation: 1, target: 1, lastGuest: time.Now(), wake: make(chan struct{}, 1), recent: make(map[string]time.Time), change: make(chan struct{})}
}
func (m *feed) clearLocked() {
	for _, item := range m.edge {
		item.owner.release()
	}
	m.edge = nil
	m.number = 0
	m.health = health{}
	m.delivery = nil
	m.notifyLocked()
	for _, f := range m.items {
		f.release()
	}
	m.items = nil
	m.base = 0
	m.totalBytes = 0
	m.totalTicks = 0
	m.target = 1
	m.generation++
	m.init = nil
	m.codec = ""
	m.last = time.Time{}
	m.rate, m.mbps, m.sampleBytes = 0, 0, 0
	m.frames = 0
}
func (m *feed) reset(note string) {
	m.Lock()
	m.clearLocked()
	m.note = note
	m.Unlock()
}
func (m *feed) ready() bool { return len(m.items) > 0 && time.Since(m.last) < 3200*time.Millisecond }
func (m *feed) hls() bool {
	// The optional native HLS playlist stays compliant with Apple's six-item
	// minimum. The primary player can start on the first short piece instead.
	return m.ready() && len(m.items) >= 6 && m.totalTicks >= 3*clockHz*m.target
}
func (m *feed) guestsLocked(now time.Time) int {
	for id, t := range m.recent {
		if now.Sub(t) > activeLifetime {
			delete(m.recent, id)
			delete(m.delivery, id)
		}
	}
	for ip, v := range m.windows {
		if _, ok := m.recent[v.key]; !ok {
			delete(m.windows, ip)
		}
	}
	return len(m.recent)
}
func (m *feed) guests() (int, time.Time) {
	m.Lock()
	defer m.Unlock()
	return m.guestsLocked(time.Now()), m.lastGuest
}
func (m *feed) touch(id string) bool {
	now := time.Now()
	m.Lock()
	defer m.Unlock()
	m.guestsLocked(now)
	return m.touchLocked(id, now)
}
func (m *feed) touchLocked(id string, now time.Time) bool {
	n := len(m.recent)
	if _, ok := m.recent[id]; !ok && n >= audience {
		return false
	}
	m.recent[id] = now
	m.lastGuest = now
	if n == 0 {
		select {
		case m.wake <- struct{}{}:
		default:
		}
	}
	return true
}
func (m *feed) status(allowed bool) map[string]any {
	m.Lock()
	defer m.Unlock()
	note := m.note
	first := 0
	if len(m.items) > 0 {
		first = m.items[0].serial
		if !m.ready() {
			note = "Waiting for fresh video"
		}
	}
	if !allowed {
		note = "Three screens are watching. Waiting for a place."
	}
	// A snapshot of the current encoded timeline lets the player spot
	// video still queued in transit, even when its own buffer looks empty.
	var edgeEnd, edgeKey uint64
	if n := len(m.edge); allowed && n > 0 {
		edgeEnd = m.edge[n-1].end
		for j := n - 1; j >= 0; j-- {
			if m.edge[j].key {
				edgeKey = m.edge[j].first
				break
			}
		}
	}
	return map[string]any{"edgeEnd": edgeEnd, "edgeKey": edgeKey, "ready": allowed && m.ready(), "fastReady": allowed && m.fastReady(), "source": m.name, "note": note, "generation": m.generation,
		"segments": len(m.items), "width": m.width, "height": m.height, "first": first, "last": m.serial, "fps": m.rate, "mbps": m.mbps, "hlsReady": allowed && m.hls(),
		"windowSeconds": float64(m.totalTicks) / clockHz, "viewers": m.guestsLocked(time.Now()), "codec": m.codec}
}
func (m *feed) playlist(g int) []byte {
	m.Lock()
	defer m.Unlock()
	if m.generation != g || !m.hls() {
		return nil
	}
	first := m.origin.Add(time.Duration(m.base-uint64(m.totalTicks)) * time.Second / clockHz)
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:%d\n#EXT-X-INDEPENDENT-SEGMENTS\n#EXT-X-MAP:URI=\"init.mp4\"\n#EXT-X-PROGRAM-DATE-TIME:%s\n", m.target, m.items[0].serial, first.UTC().Format("2006-01-02T15:04:05.000Z"))
	for _, it := range m.items {
		fmt.Fprintf(&b, "#EXTINF:%.6f,\n%d.m4s\n", float64(it.duration)/clockHz, it.serial)
	}
	return []byte(b.String())
}
func (m *feed) item(g, seq int) ([]byte, *fragment) {
	m.Lock()
	defer m.Unlock()
	if g != m.generation || !(m.ready() || (seq == 0 && m.fastReady())) {
		return nil, nil
	}
	if seq == 0 {
		return m.init, nil
	}
	for _, it := range m.items {
		if it.serial == seq {
			it.refs.Add(1)
			return it.header, it
		}
	}
	return nil, nil
}

type producer struct {
	m                                *feed
	frame                            access
	sps, pps                         []byte
	w, h, fps                        int
	part                             *fragment
	stamp                            uint64
	sizes                            []int
	sentBytes, sentFrames, sentTicks int
}

func (p *producer) close() {
	if p.part != nil {
		p.part.release()
		p.part = nil
	}
}
func (p *producer) start(pts uint64) error {
	m := p.m
	a := &p.frame
	// The v5 contract repeats SPS and PPS on every IDR.
	if len(a.sps) < 4 || len(a.pps) < 2 {
		return badInput
	}
	if !bytes.Equal(p.sps, a.sps) || !bytes.Equal(p.pps, a.pps) {
		init, codec, err := movieInit(p.w, p.h, a.sps, a.pps)
		if err != nil {
			return err
		}
		p.close()
		p.sps = bytes.Clone(a.sps)
		p.pps = bytes.Clone(a.pps)
		m.Lock()
		m.clearLocked()
		m.init = init
		m.codec = codec
		m.width = p.w
		m.height = p.h
		m.started = time.Now()
		m.origin = m.started
		m.note = "Buffering the first frames"
		m.Unlock()
	}
	if p.part != nil {
		n := len(p.sizes)
		if n == 0 || pts <= p.stamp {
			return badInput
		}
		delta := pts - p.stamp
		if delta > 3_000_000 || delta < uint64(n)*2000 || delta > uint64(n)*200000 {
			return badInput
		}
		ticks := int((delta*clockHz + 500000) / 1000000)
		p.emit(ticks, true)
		target := max(1, (ticks+clockHz/2)/clockHz)
		m.Lock()
		if target > m.target {
			if len(m.items) > 0 {
				init, codec := m.init, m.codec
				m.clearLocked()
				m.init = init
				m.codec = codec
				m.started = time.Now()
				m.origin = m.started.Add(-time.Duration(delta) * time.Microsecond)
			}
			m.target = target
		}
		m.serial++
		p.part.finish(m.serial, ticks, m.base, p.sizes)
		m.base += uint64(ticks)
		m.totalTicks += ticks
		m.totalBytes += p.part.size
		m.items = append(m.items, p.part)
		p.part = nil
		for len(m.items) > 6 && (m.totalTicks > holdSeconds*clockHz || m.totalBytes > 19<<20 || len(m.items) > 32) {
			old := m.items[0]
			m.items[0] = nil
			m.items = m.items[1:]
			m.totalTicks -= old.duration
			m.totalBytes -= old.size
			old.release()
		}
		m.note = "Video received"
		m.Unlock()
	}
	p.part = m.pool.start()
	p.sizes = p.sizes[:0]
	p.sentBytes, p.sentFrames, p.sentTicks = 0, 0, 0
	p.stamp = pts
	return nil
}
func (p *producer) put(pts uint64, raw []byte) error {
	a := &p.frame
	if err := a.parse(raw); err != nil {
		return err
	}
	if !a.picture {
		return nil
	}
	if a.key {
		if err := p.start(pts); err != nil {
			return err
		}
	}
	if p.part == nil {
		return nil
	}
	if !a.key && pts > p.stamp && pts-p.stamp <= 3_000_000 {
		p.emit(int(((pts-p.stamp)*clockHz+500000)/1000000), false)
	}
	if len(p.sizes) >= maxPictures {
		return badInput
	}
	start := p.part.size
	var header [4]byte
	for _, unit := range a.units {
		be.PutUint32(header[:], uint32(len(unit)))
		if err := p.part.add(header[:]); err != nil {
			return err
		}
		if err := p.part.add(unit); err != nil {
			return err
		}
	}
	p.sizes = append(p.sizes, p.part.size-start)
	m := p.m
	m.Lock()
	m.last = time.Now()
	m.frames++
	m.sampleBytes += p.part.size - start
	if dt := m.last.Sub(m.started).Seconds(); dt >= 1 {
		m.rate = float64(m.frames) / dt
		m.mbps = float64(m.sampleBytes) * 8 / dt / 1e6
		m.sampleBytes = 0
		m.started = m.last
		m.frames = 0
	}
	m.Unlock()
	return nil
}

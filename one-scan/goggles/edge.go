// SPDX-License-Identifier: MIT
package main

import (
	"net/http"
	"strconv"
	"time"
)

// Each piece references immutable slices of the same pages used for HLS.
// The encoder and reader never wait for a browser. Only headers are new.
type piece struct {
	owner        *fragment
	header       []byte
	span         [][]byte
	number, size int
	first, end   uint64
	key          bool
}

func (m *feed) notifyLocked() {
	if m.change != nil {
		close(m.change)
	}
	m.change = make(chan struct{})
}

func (m *feed) fastReady() bool {
	return len(m.edge) > 0 && time.Since(m.last) < 2200*time.Millisecond
}

// A new frame supplies the exact end timestamp for the preceding pictures.
// Publish every completed picture. No target queue and no group timer.
func (p *producer) emit(ticks int, _ bool) {
	n := len(p.sizes) - p.sentFrames
	duration := ticks - p.sentTicks
	if n <= 0 || duration < n {
		return
	}
	f := p.part
	group := &piece{owner: f, key: p.sentFrames == 0, size: f.size - p.sentBytes}
	for offset := p.sentBytes; offset < f.size; {
		page := f.data[offset/pageBytes]
		lo := offset % pageBytes
		hi := len(page)
		group.span = append(group.span, page[lo:hi:hi])
		offset += hi - lo
	}
	m := p.m
	m.Lock()
	defer m.Unlock()
	m.number++
	group.number = m.number
	group.first = m.base + uint64(p.sentTicks)
	group.end = m.base + uint64(ticks)
	group.header = fragmentHeader(group.number, duration, group.first, p.sizes[p.sentFrames:], group.size, group.key, false)
	f.refs.Add(1)
	m.edge = append(m.edge, group)
	// A short resumption window always retains the newest complete IDR.
	// The frame pool remains a hard bound across both streaming paths.
	for len(m.edge) > 1 && (len(m.edge) > 256 || m.edge[0].end+4*clockHz < group.end) {
		m.edge[0].owner.release()
		m.edge[0] = nil
		m.edge = m.edge[1:]
	}
	p.sentFrames, p.sentBytes, p.sentTicks = len(p.sizes), f.size, ticks
	m.note = "Video received"
	m.notifyLocked()
}

// A join starts at the most recent keyframe. Polling the next sequence
// waits here, then returns all available adjacent pieces in one response.
func (m *feed) take(g, n int) ([]*piece, <-chan struct{}, int) {
	m.Lock()
	defer m.Unlock()
	if g != m.generation || !m.fastReady() {
		return nil, nil, 404
	}
	if n == m.number+1 {
		return nil, m.change, 0
	}
	start := n - m.edge[0].number
	if n == 0 {
		start = len(m.edge) - 1
		for start >= 0 && !m.edge[start].key {
			start--
		}
	}
	if start < 0 || start >= len(m.edge) {
		return nil, nil, 409
	}
	if n > 0 && m.edge[start].first+clockHz*135/100 < m.edge[len(m.edge)-1].end {
		return nil, nil, 409
	}
	batch := append([]*piece(nil), m.edge[start:]...)
	for _, v := range batch {
		v.owner.refs.Add(1)
	}
	return batch, nil, 200
}
func dropBatch(batch []*piece) {
	for _, v := range batch {
		v.owner.release()
	}
}
func (k *kiosk) edgeResponse(w http.ResponseWriter, r *http.Request, g, n int) {
	for {
		batch, wake, code := k.m.take(g, n)
		if wake != nil {
			select {
			case <-wake:
				continue
			case <-r.Context().Done():
				return
			case <-time.After(950 * time.Millisecond):
				w.WriteHeader(204)
				return
			}
		}
		if code != 200 {
			w.WriteHeader(code)
			return
		}
		defer dropBatch(batch)
		total := 0
		for _, v := range batch {
			total += len(v.header) + v.size
		}
		tail := batch[len(batch)-1]
		h := w.Header()
		h.Set("Content-Type", "video/iso.segment")
		h.Set("Content-Length", strconv.Itoa(total))
		h.Set("X-Fpv-Next", strconv.Itoa(tail.number+1))
		h.Set("X-Fpv-Start", strconv.FormatUint(batch[0].first, 10))
		h.Set("X-Fpv-End", strconv.FormatUint(tail.end, 10))
		w.WriteHeader(http.StatusOK)
		for _, v := range batch {
			if _, e := w.Write(v.header); e != nil {
				return
			}
			for _, chunk := range v.span {
				if _, e := w.Write(chunk); e != nil {
					return
				}
			}
		}
		return
	}
}

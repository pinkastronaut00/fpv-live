// SPDX-License-Identifier: MIT
package main

import (
	"io"
	"net/http"
	"time"
)

// One local response per player carries complete fMP4 pieces. Its 20-byte
// framing contains payload size, next cursor, first decode tick and duration.
// No frame copy or timer. Only write a new batch after the previous flush.
// Backpressure cannot block the source. Slow readers can rejoin at an IDR.
func writeBatch(w io.Writer, batch []*piece) error {
	size := 0
	for _, item := range batch {
		size += len(item.header) + item.size
	}
	tail := batch[len(batch)-1]
	start := batch[0].first
	var header [20]byte
	be.PutUint32(header[0:4], uint32(size))
	be.PutUint32(header[4:8], uint32(tail.number+1))
	be.PutUint64(header[8:16], start)
	be.PutUint32(header[16:20], uint32(tail.end-start))
	if _, e := w.Write(header[:]); e != nil {
		return e
	}
	for _, it := range batch {
		if _, e := w.Write(it.header); e != nil {
			return e
		}
		for _, data := range it.span {
			if _, e := w.Write(data); e != nil {
				return e
			}
		}
	}
	return nil
}
func (k *kiosk) frames(w http.ResponseWriter, r *http.Request, g int, ip, id string, next int) {
	ctl := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Cache-Control", "no-store, no-transform")
	started := false
	for r.Context().Err() == nil {
		if !k.m.allowedMedia(ip, id) {
			if !started {
				w.WriteHeader(404)
			}
			return
		}
		batch, wake, code := k.m.take(g, next)
		if wake != nil {
			// Client loss and upstream resets both wake this select.
			// One shared notification per frame, no per-viewer ticker.
			select {
			case <-r.Context().Done():
				return
			case <-wake:
				continue
			}
		}
		if code != 200 {
			if !started {
				w.WriteHeader(code)
			}
			return
		}
		tail := batch[len(batch)-1]
		next = tail.number + 1
		started = true
		// Renew only while video is moving. Limit write time on a weak link.
		_ = ctl.SetWriteDeadline(time.Now().Add(2200 * time.Millisecond))
		began := time.Now()
		end := tail.end
		err := writeBatch(w, batch)
		dropBatch(batch)
		if err != nil || ctl.Flush() != nil || k.m.sent(ip+" "+id, g, end, began, time.Now()) {
			return
		}
	}
}

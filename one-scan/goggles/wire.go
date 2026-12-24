// SPDX-License-Identifier: MIT
// Documented Screen Cast v5 H.264 liveview protocol. All access is read-only.
// The address comes from the Network mod, and is the same local IP we bind to.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"time"
)

var idle = errors.New("no active viewers")
var noFrames = errors.New("no video")

func record(c net.Conn, tag string, data []byte) error {
	p := be.AppendUint32(nil, uint32(4+len(data)))
	p = append(p, tag...)
	p = append(p, data...)
	c.SetWriteDeadline(time.Now().Add(time.Second))
	_, err := c.Write(p)
	return err
}
func readLink(ctx context.Context, m *feed, address string) error {
	d := net.Dialer{Timeout: 1800 * time.Millisecond}
	c, err := d.DialContext(ctx, "tcp4", address)
	if err != nil {
		return err
	}
	defer c.Close()
	cancel := context.AfterFunc(ctx, func() { c.Close() })
	defer cancel()
	nonce := make([]byte, 4)
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	if be.Uint32(nonce) == 0 {
		nonce[3] = 1
	}
	req := append(u32(5), nonce...)
	req = append(req, u32(1)...)
	req = append(req, make([]byte, 8)...)
	if err = record(c, "HELO", req); err != nil {
		return err
	}
	m.Lock()
	m.note = "Waiting for H.264 liveview"
	m.Unlock()
	p := &producer{m: m}
	defer p.close()
	var seq uint32
	var firstAt time.Time
	var firstPTS, lastKey uint64
	lastGen := -1
	var synced, seen bool
	var header [8]byte
	var buf []byte
	last := time.Now()
	ping := last
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		if n, _ := m.guests(); n == 0 {
			return idle
		}
		if time.Since(last) > 6*time.Second {
			return noFrames
		}
		c.SetReadDeadline(time.Now().Add(1800 * time.Millisecond))
		n, e := io.ReadFull(c, header[:])
		if e != nil {
			if t, ok := e.(net.Error); ok && t.Timeout() && n == 0 {
				continue
			}
			return e
		}
		size := int(be.Uint32(header[:4])) - 4
		if size < 0 || size > frameLimit+12 {
			return badInput
		}
		if cap(buf) < size {
			buf = make([]byte, size, min(frameLimit+12, max(size, 2*size)))
		}
		body := buf[:size]
		if _, err = io.ReadFull(c, body); err != nil {
			return err
		}
		switch string(header[4:]) {
		case "INFO":
			if size != 24 {
				return badInput
			}
			if !bytes.Equal(body[4:8], nonce) {
				continue
			}
			if be.Uint32(body) != 5 || be.Uint32(body[20:]) != 1 {
				return badInput
			}
			if synced {
				return badInput
			}
			p.w = int(be.Uint32(body[8:]))
			p.h = int(be.Uint32(body[12:]))
			p.fps = int(be.Uint32(body[16:]))
			if p.w < 16 || p.w > 4096 || p.h < 16 || p.h > 2304 || p.fps > 1000 {
				return badInput
			}
			synced = true
			defer record(c, "QUIT", nil)
		case "FRAM":
			if !synced {
				continue
			}
			if size <= 12 {
				return badInput
			}
			next := be.Uint32(body[8:])
			if seen && next != seq+1 {
				return badInput
			}
			seen = true
			seq = next
			if err = p.put(be.Uint64(body), body[12:]); err != nil {
				return err
			}
			if p.part != nil {
				last = time.Now()
				pts := be.Uint64(body)
				m.Lock()
				if lastGen != m.generation || pts < firstPTS {
					firstAt = last
					firstPTS = pts
					lastKey = 0
					lastGen = m.generation
				}
				m.health.driftMS = last.Sub(firstAt).Milliseconds() - int64((pts-firstPTS)/1000)
				if len(p.sizes) == 1 {
					if lastKey > 0 && pts > lastKey {
						m.health.keyMS = (pts - lastKey) / 1000
					}
					lastKey = pts
				}
				m.Unlock()
			}
		case "STAT":
			if synced {
				m.readReport(body, time.Now())
			}
		case "PONG":
		case "DONE":
			return noFrames
		default:
			return badInput
		}
		if synced && time.Since(ping) > 2*time.Second {
			ping = time.Now()
			if err = record(c, "PING", u64(uint64(ping.UnixMicro()))); err != nil {
				return err
			}
		}
	}
}
func (m *feed) serveSource(ctx context.Context, source string) {
	retry := 300 * time.Millisecond
	for ctx.Err() == nil {
		if n, _ := m.guests(); n == 0 {
			retry = 300 * time.Millisecond
			m.reset("Waiting for a viewer")
			m.pool.trim()
			select {
			case <-ctx.Done():
				return
			case <-m.wake:
				continue
			}
		}
		start := time.Now()
		err := readLink(ctx, m, source)
		if time.Since(start) > 6*time.Second {
			retry = 300 * time.Millisecond
		}
		if ctx.Err() != nil {
			m.reset("Stopped")
			m.pool.trim()
			return
		}
		if errors.Is(err, idle) {
			continue
		}
		note := "Check Network and Screen Cast on the goggles"
		if errors.Is(err, noFrames) {
			note = "Check the camera. Waiting for video."
		}
		if errors.Is(err, badInput) {
			note = "Waiting for a clean Screen Cast v5 picture"
		}
		if errors.Is(err, busyBuffer) {
			note = "Video buffer busy. Reconnecting…"
		}
		m.reset(note)
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
			retry = min(2500*time.Millisecond, retry*2)
		}
	}
}

// SPDX-License-Identifier: MIT
// A small, video-only fragmented MP4 writer. The H.264 payload is never decoded.
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

const (
	clockHz      = 90000
	pageBytes    = 64 << 10
	payloadLimit = 24 << 20
	groupLimit   = 4 << 20
	frameLimit   = 3 << 20
	maxPictures  = 240
)

var be = binary.BigEndian
var badInput = errors.New("unsupported or incomplete liveview")
var busyBuffer = errors.New("video buffer busy")

func u16(n int) []byte    { return be.AppendUint16(nil, uint16(n)) }
func u32(n int) []byte    { return be.AppendUint32(nil, uint32(n)) }
func u64(n uint64) []byte { return be.AppendUint64(nil, n) }
func box(tag string, data ...[]byte) []byte {
	total := 8
	for _, b := range data {
		total += len(b)
	}
	b := make([]byte, 8, total)
	be.PutUint32(b, uint32(total))
	copy(b[4:], tag)
	for _, s := range data {
		b = append(b, s...)
	}
	return b
}
func full(tag string, flags int, data ...[]byte) []byte {
	return box(tag, append([][]byte{u32(flags)}, data...)...)
}
func movieInit(w, h int, sps, pps []byte) ([]byte, string, error) {
	if w < 16 || w > 4096 || h < 16 || h > 2304 || len(sps) < 4 || len(pps) < 2 || len(sps) > 65535 || len(pps) > 65535 {
		return nil, "", badInput
	}
	z := make([]byte, 32)
	matrix := make([]byte, 36)
	be.PutUint32(matrix, 65536)
	be.PutUint32(matrix[16:], 65536)
	be.PutUint32(matrix[32:], 1<<30)
	config := box("avcC", []byte{1}, sps[1:4], []byte{255, 225}, u16(len(sps)), sps, []byte{1}, u16(len(pps)), pps)
	avc := box("avc1", z[:6], u16(1), z[:16], u16(w), u16(h), u32(0x480000), u32(0x480000), z[:4], u16(1), z, u16(24), u16(65535), config)
	stbl := box("stbl", full("stsd", 0, u32(1), avc), full("stts", 0, z[:4]), full("stsc", 0, z[:4]), full("stsz", 0, z[:8]), full("stco", 0, z[:4]))
	dref := full("dref", 0, u32(1), full("url ", 1))
	minf := box("minf", full("vmhd", 1, z[:8]), box("dinf", dref), stbl)
	mdia := box("mdia", full("mdhd", 0, z[:8], u32(clockHz), z[:4], u16(0x55c4), z[:2]), full("hdlr", 0, z[:4], []byte("vide"), z[:12], []byte("FPV Live\x00")), minf)
	tk := full("tkhd", 7, z[:8], u32(1), z[:24], matrix, u32(w<<16), u32(h<<16))
	mv := full("mvhd", 0, z[:8], u32(clockHz), z[:4], u32(65536), u16(256), z[:10], matrix, z[:24], u32(2))
	ex := box("mvex", full("trex", 0, u32(1), u32(1), z[:12]))
	init := append(box("ftyp", []byte("iso6"), u32(1), []byte("iso6isomavc1mp41")), box("moov", mv, box("trak", tk, mdia), ex)...)
	return init, fmt.Sprintf("avc1.%X", sps[1:4]), nil
}

// A bounded pool includes buffers held by slow HTTP readers. If exhausted, the
// source drops out and resyncs instead of blocking a flight-related process.
type blockPool struct {
	mu        sync.Mutex
	available [][]byte
	count     int
}

func (p *blockPool) get() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(p.available); n > 0 {
		b := p.available[n-1]
		p.available[n-1] = nil
		p.available = p.available[:n-1]
		return b[:0]
	}
	if p.count >= payloadLimit/pageBytes {
		return nil
	}
	p.count++
	return make([]byte, 0, pageBytes)
}
func (p *blockPool) trim() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count -= len(p.available)
	p.available = nil
}

type fragment struct {
	refs                   atomic.Int32
	pool                   *blockPool
	data                   [][]byte
	header                 []byte
	size, serial, duration int
}

func (p *blockPool) start() *fragment {
	f := &fragment{pool: p}
	f.refs.Store(1)
	return f
}
func (f *fragment) release() {
	if f.refs.Add(-1) == 0 {
		f.pool.mu.Lock()
		f.pool.available = append(f.pool.available, f.data...)
		f.pool.mu.Unlock()
	}
}
func (f *fragment) add(b []byte) error {
	if len(b)+f.size > groupLimit {
		return badInput
	}
	f.size += len(b)
	for len(b) > 0 {
		i := len(f.data) - 1
		if i < 0 || len(f.data[i]) == pageBytes {
			page := f.pool.get()
			if page == nil {
				return busyBuffer
			}
			f.data = append(f.data, page)
			i++
		}
		n := min(len(b), pageBytes-len(f.data[i]))
		f.data[i] = append(f.data[i], b[:n]...)
		b = b[n:]
	}
	return nil
}
func (f *fragment) finish(seq, ticks int, base uint64, sizes []int) {
	f.serial = seq
	f.duration = ticks
	f.header = fragmentHeader(seq, ticks, base, sizes, f.size, true, true)
}

func fragmentHeader(seq, ticks int, base uint64, sizes []int, size int, key, segment bool) []byte {
	n := len(sizes)
	samples := make([]byte, 0, 12*n)
	for i, l := range sizes {
		dur := ticks / n
		if i < ticks%n {
			dur++
		}
		flags := uint32(0x01010000)
		if i == 0 && key {
			flags = 0x02000000
		}
		samples = be.AppendUint32(samples, uint32(dur))
		samples = be.AppendUint32(samples, uint32(l))
		samples = be.AppendUint32(samples, flags)
	}
	tfhd := full("tfhd", 0x020000, u32(1))
	tfdt := full("tfdt", 0x01000000, u64(base))
	// Final trun offset is relative to the start of moof, including mdat header.
	trun := full("trun", 0x701, u32(n), u32(0), samples)
	moof := box("moof", full("mfhd", 0, u32(seq)), box("traf", tfhd, tfdt, trun))
	be.PutUint32(moof[len(moof)-len(samples)-4:], uint32(len(moof)+8))
	header := moof
	if segment {
		header = append(box("styp", []byte("msdh"), u32(0), []byte("msdhmsix")), moof...)
	}
	header = be.AppendUint32(header, uint32(size+8))
	return append(header, "mdat"...)
}

// Only start codes, configuration and picture boundaries are inspected.
type access struct {
	sps, pps     []byte
	key, picture bool
	units        [][]byte
}

func (a *access) parse(b []byte) error {
	a.sps = nil
	a.pps = nil
	a.key = false
	a.picture = false
	a.units = a.units[:0]
	if len(b) == 0 || len(b) > frameLimit {
		return badInput
	}
	prefix := []byte{0, 0, 1}
	pos := bytes.Index(b, prefix)
	if pos < 0 || pos > 4 {
		return badInput
	}
	count := 0
	for pos >= 0 {
		b = b[pos+3:]
		pos = bytes.Index(b, prefix)
		end := pos
		if end < 0 {
			end = len(b)
		} else if end > 0 && b[end-1] == 0 {
			end--
		}
		count++
		if count > 512 {
			return badInput
		}
		if end == 0 {
			continue
		}
		u := b[:end]
		switch u[0] & 31 {
		case 7:
			a.sps = u
		case 8:
			a.pps = u
		case 5, 1, 6:
			if u[0]&31 == 5 {
				a.key = true
			}
			if u[0]&31 != 6 {
				a.picture = true
			}
			a.units = append(a.units, u)
		}
	}
	return nil
}

// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestFirstPictureAndRevocation(t *testing.T) {
	m := newFeed("camera")
	p := &producer{m: m, w: 1920, h: 1080}
	defer p.close()
	put := func(i int) {
		if err := p.put(uint64(1000000+33333*i), mockFrame(i%30 == 0)); err != nil {
			t.Fatal(err)
		}
	}
	put(0)
	put(1)
	if !m.fastReady() || m.hls() {
		t.Fatal("first completed picture unavailable")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	server := &http.Server{Handler: newKiosk(m, addr, "/")}
	go server.Serve(ln)
	defer server.Close()
	client := http.Client{Timeout: 4 * time.Second}
	get := func(path string, code int) io.ReadCloser {
		r, err := client.Get("http://" + addr + "/" + path)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != code {
			r.Body.Close()
			t.Fatalf("wanted %d received %d", code, r.StatusCode)
		}
		return r.Body
	}
	get("status.json?v=window1&role=welcome&phase=join", 200).Close()
	prefix := "v/" + strconv.Itoa(m.generation) + "/"
	src := get(prefix+"window1/frames.bin", 200)
	defer src.Close()
	read := func(cursor int, base uint64) {
		var header [20]byte
		if _, err := io.ReadFull(src, header[:]); err != nil {
			t.Fatal(err)
		}
		size, got := be.Uint32(header[0:4]), be.Uint32(header[4:8])
		if size == 0 || size > 100000 || got != uint32(cursor) || be.Uint64(header[8:16]) != base || be.Uint32(header[16:]) != 3000 {
			t.Fatal(fmt.Sprintf("size=%d cursor=%d base=%d span=%d", size, got, be.Uint64(header[8:16]), be.Uint32(header[16:])))
		}
		b := make([]byte, size)
		if _, err := io.ReadFull(src, b); err != nil {
			t.Fatal(err)
		}
		if string(b[4:8]) != "moof" || !bytes.Contains(b, []byte("mdat")) {
			t.Fatal("missing media")
		}
	}
	read(2, 0)
	put(2)
	read(3, 3000)
	get("status.json?v=window2&role=direct&phase=join", 200).Close()
	put(3)
	var one [1]byte
	if n, err := src.Read(one[:]); n != 0 || err != io.EOF {
		t.Fatal("old live response after handoff", n, err)
	}
	get(prefix+"window1/frames.bin", 404).Close()
	get(prefix+"window2/frames.bin?unexpected", 404).Close()
	get(prefix+"window2/frames.bin?n=0", 404).Close()
	get(prefix+"window2/frames.bin?n=3&n=2", 404).Close()
	get(prefix+"window2/frames.bin?n=9", 409).Close()
	get(prefix+"window1/frames.bin?n=3", 404).Close()
	src = get(prefix+"window2/frames.bin?n=3", 200)
	read(4, 6000)
	src.Close()
	snap := m.status(true)
	if snap["edgeEnd"] != uint64(9000) || snap["edgeKey"] != uint64(0) {
		t.Fatalf("bad timeline %v", snap)
	}
	for i := 4; i <= 68; i++ {
		put(i)
	}
	get(prefix+"window2/frames.bin?n=4", 409).Close()
	snap = m.status(true)
	// 30 * 33333 us is 89999 ticks after rounding, not exactly one second.
	if snap["edgeKey"] != uint64(2*89999) || snap["edgeEnd"] != uint64(2*89999+24000) {
		t.Fatalf("bad keyframe %v", snap)
	}
	fallback := get(prefix+"window2/near.m4s?n=0", 200)
	if n, err := io.Copy(io.Discard, fallback); err != nil || n < 100000 {
		t.Fatal("missing fallback frames", n, err)
	}
	fallback.Close()
	// Wait for the HTTP handlers to release their active response refs.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	m.reset("done")
	p.close()
	m.pool.trim()
	if m.pool.count != 0 {
		t.Fatal("frame block leak")
	}
}

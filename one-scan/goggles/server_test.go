// SPDX-License-Identifier: MIT
package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSessionLimits(t *testing.T) {
	m := newFeed("camera")
	s := newKiosk(m, "127.0.0.1:8787", "/")
	hit := func(route, host string, expect int) string {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://"+host+route, nil)
		r.RemoteAddr = "127.0.0.1:1222"
		s.ServeHTTP(w, r)
		if w.Code != expect {
			t.Errorf("bad HTTP status %d for %s", w.Code, route)
		}
		return w.Body.String()
	}
	const host = "127.0.0.1:8787"
	hit("/", "example.invalid", 404)
	hit("/status.json", host, 404)
	hit("/../", host, 404)
	hit("/status.json?v=bad!", host, 404)
	hit("/v/1/init.mp4", host, 404)
	for _, path := range []string{"/", "/viewer.js", "/qr.js", "/viewer.css"} {
		hit(path, host, 200)
	}
	if n, _ := m.guests(); n != 0 {
		t.Fatal("static files requested video")
	}
	for i := 0; i < 3; i++ {
		hit("/status.json?v=client"+strconv.Itoa(i), host, 200)
	}
	if !strings.Contains(hit("/status.json?v=client4", host, 200), "Waiting for a place") {
		t.Fatal("excess viewer accepted")
	}
	for k := range m.recent {
		m.recent[k] = time.Now().Add(-activeLifetime - time.Second)
	}
	if n, _ := m.guests(); n != 0 {
		t.Fatal("activity did not age out")
	}
}
func TestHeaders(t *testing.T) {
	for in, want := range map[string][2]int{"bytes=0-1": {0, 2}, "bytes=5-": {5, 10}, "bytes=-1": {9, 10}, "bytes=1-11": {1, 10}} {
		a, b, ok := byteRange(in, 10)
		if !ok || a != want[0] || b != want[1] {
			t.Fatal(in)
		}
	}
	for _, in := range []string{"bad", "bytes=1-0", "bytes=22-", "bytes=1-3,8-9", "bytes=--", "bytes=-0"} {
		if _, _, ok := byteRange(in, 10); ok {
			t.Fatal(in)
		}
	}
	var a access
	if a.parse([]byte("nonsense")) == nil {
		t.Fatal("invalid NAL")
	}
	if _, _, e := movieInit(1920, 1080, []byte{1}, nil); e == nil {
		t.Fatal("invalid init")
	}
}
func TestRAM(t *testing.T) {
	p := &blockPool{}
	var fragments []*fragment
	for i := 0; i < payloadLimit/groupLimit; i++ {
		f := p.start()
		fragments = append(fragments, f)
		if e := f.add(make([]byte, groupLimit)); e != nil {
			t.Fatal(e)
		}
	}
	if err := p.start().add([]byte{42}); err != busyBuffer {
		t.Fatal("no RAM guard")
	}
	for _, f := range fragments {
		f.release()
	}
	p.trim()
	if p.count != 0 {
		t.Fatal("payload still allocated")
	}
}

// Only built by go test. No synthetic traffic or debug endpoint in the device executable.
func TestLoopback(t *testing.T) {
	port, e := strconv.Atoi(os.Getenv("FPV_TEST_PORT"))
	if e != nil || port < 1024 || port > 65535 {
		t.Skip("use tests/bench.py")
	}
	runtime.GOMAXPROCS(1)
	debug.SetMemoryLimit(38 << 20)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	m := newFeed("practice")
	done := make(chan error, 1)
	go func() { done <- serve(ctx, l, m, "/", "127.0.0.1:"+strconv.Itoa(port)) }()
	fmt.Println("READY http://" + l.Addr().String() + "/")
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			if scanner.Text() == "stats" {
				var mem runtime.MemStats
				runtime.ReadMemStats(&mem)
				m.pool.mu.Lock()
				accounted := m.pool.count * pageBytes
				m.pool.mu.Unlock()
				fmt.Printf("STATS %d %d %d %d\n", mem.HeapAlloc, mem.HeapInuse, accounted, mem.NumGC)
			} else {
				break
			}
		}
		cancel()
	}()
	select {
	case <-ctx.Done():
	case <-time.After(30 * time.Minute):
		cancel()
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

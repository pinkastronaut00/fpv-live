// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

func mockFrame(key bool) []byte {
	data := []byte{0, 0, 1, 0x41}
	if key {
		data = []byte{0, 0, 1, 0x67, 0x42, 0xc0, 0x1f, 0xaa, 0, 0, 1, 0x68, 1, 0, 0, 1, 0x65}
	}
	return append(data, bytes.Repeat([]byte{0xab}, 35000)...)
}
func TestEarlyPlayback(t *testing.T) {
	m := newFeed("practice")
	m.touch("127.0.0.1 client11")
	p := &producer{m: m, w: 1920, h: 1080}
	put := func(i int) {
		if err := p.put(1_000_000+uint64(i)*33333, mockFrame(i%30 == 0)); err != nil {
			t.Fatal(err)
		}
	}
	put(0)
	put(1)
	if !m.fastReady() || len(m.edge) != 1 {
		t.Fatal("first frame was held back")
	}
	put(2)
	if m.ready() || !m.fastReady() {
		t.Fatal("first chunk should precede HLS")
	}
	k := newKiosk(m, "127.0.0.1:8787", "/")
	req := func(n string, code int) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://127.0.0.1:8787/v/"+strconv.Itoa(m.generation)+"/near.m4s?n="+n, nil)
		r.RemoteAddr = "127.0.0.1:4040"
		k.ServeHTTP(w, r)
		if w.Code != code {
			t.Errorf("got %d instead of %d", w.Code, code)
		}
		return w
	}
	req("-1", 404)
	req("7", 409)
	claim := req("0", 200)
	if claim.Header().Get("X-Fpv-Next") != "3" || !bytes.Contains(claim.Body.Bytes(), []byte("mdat")) {
		t.Fatal("first fragment")
	}
	var w sync.WaitGroup
	w.Add(1)
	go func() {
		defer w.Done()
		r := req("3", 200)
		if r.Header().Get("X-Fpv-Start") != claim.Header().Get("X-Fpv-End") {
			t.Error("time gap")
		}
	}()
	time.Sleep(time.Millisecond * 10)
	put(3)
	put(4)
	w.Wait()
	joined, _, code := m.take(m.generation, 0)
	if code != 200 || len(joined) != 4 || !joined[0].key || joined[1].key {
		t.Fatal("join flags")
	}
	for i := 5; i < 200; i++ {
		put(i)
	}
	if !m.hls() {
		t.Fatal("no fallback playlist")
	}
	req("1", 409)
	latest, _, _ := m.take(m.generation, 0)
	if !latest[0].key || latest[0].number <= joined[1].number {
		t.Fatal("late join did not start at newest IDR")
	}
	dropBatch(latest)
	m.reset("cut")
	p.close()
	m.pool.trim()
	if m.pool.count == 0 {
		t.Fatal("unreleased client did not hold pages")
	}
	dropBatch(joined)
	m.pool.trim()
	if m.pool.count != 0 {
		t.Fatal("page leak", m.pool.count)
	}
}

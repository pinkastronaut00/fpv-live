// SPDX-License-Identifier: MIT
package main

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestSamePhoneAndThreeSpectators(t *testing.T) {
	m := newFeed("camera")
	k := newKiosk(m, "127.0.0.1:8787", "/")
	p := &producer{m: m, w: 1920, h: 1080}
	defer p.close()
	for i := 0; i <= 210; i++ {
		if err := p.put(1000000+uint64(i)*33333, mockFrame(i%30 == 0)); err != nil {
			t.Fatal(err)
		}
	}
	get := func(ip, path string, code int) []byte {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://127.0.0.1:8787/"+path, nil)
		r.RemoteAddr = ip + ":6300"
		k.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s got %d want %d", ip, path, w.Code, code)
		}
		return w.Body.Bytes()
	}
	beat := func(ip, id, role, phase string, accepted, other bool, want float64) {
		var resp struct {
			Ready, Elsewhere bool
			Viewers          float64
		}
		body := get(ip, "status.json?v="+id+"&role="+role+"&phase="+phase, 200)
		if err := json.Unmarshal(body, &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Ready != accepted || resp.Elsewhere != other || resp.Viewers != want {
			t.Fatalf("bad state %s", string(body))
		}
	}
	ip := "192.168.4.20"
	stream := "v/" + strconv.Itoa(m.generation) + "/"
	beat(ip, "portal1", "welcome", "start", true, false, 1)
	get(ip, stream+"portal1/live.m3u8", 200)
	get(ip, stream+"portal1/init.mp4", 200)
	get(ip, stream+"portal1/near.m4s?n=0", 200)
	beat(ip, "safari1", "direct", "fast", true, false, 1)
	if m.playerDetail() != "Playing · Low delay" {
		t.Fatal("phone phase")
	}
	get(ip, stream+"portal1/live.m3u8", 404)
	get(ip, stream+"portal1/near.m4s?n=0", 404)
	get(ip, stream+"init.mp4", 404)
	get(ip, stream+"safari1/init.mp4", 200)
	beat(ip, "portal1", "keep", "start", false, true, 1)
	beat(ip, "portal2", "welcome", "start", false, true, 1)
	beat(ip, "portal1", "take", "stable", true, false, 1)
	beat(ip, "safari1", "keep", "fast", false, true, 1)
	if m.playerDetail() != "Playing · Stable" {
		t.Fatal("fallback phase")
	}
	beat("192.168.4.21", "phone222", "direct", "fast", true, false, 2)
	beat("192.168.4.22", "phone333", "direct", "fast", true, false, 3)
	beat("192.168.4.23", "phone444", "direct", "fast", false, false, 3)
	beat(ip, "safari1", "direct", "fast", true, false, 3)
	get(ip, stream+"safari1/live.m3u8", 200)
	get("192.168.4.21", stream+"phone222/near.m4s?n=0", 200)
	get("192.168.4.22", stream+"phone333/live.m3u8", 200)
	get("192.168.4.22", stream+"phone222/init.mp4", 404)
	get(ip, "status.json?v=safari1&role=direct&phase=unknown", 404)
	get(ip, "status.json?v=safari1&role=direct&phase=fast&another=yes", 404)
	m.recent[ip+" safari1"] = time.Now().Add(-2 * activeLifetime)
	beat("192.168.4.23", "phone444", "keep", "stable", true, false, 3)
	if _, ok := m.windows[ip]; ok {
		t.Fatal("owner was not released")
	}
}

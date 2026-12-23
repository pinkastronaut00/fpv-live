// SPDX-License-Identifier: MIT
package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWelcome(t *testing.T) {
	for _, x := range []struct {
		url, ip, method string
		code            int
	}{
		{"captive.apple.com/hotspot-detect.html", "192.168.4.51", "GET", 302},
		{"captive.apple.com/library/test/success.html", "192.168.4.50", "HEAD", 302},
		{"connectivitycheck.gstatic.com/generate_204?test=local", "192.168.4.150", "GET", 302},
		{"connectivitycheck.android.com/generate_204", "192.168.4.50", "GET", 302},
		{"clients3.google.com/gen_204", "192.168.4.50", "GET", 302},
		{"192.168.4.1/", "192.168.4.99", "GET", 302},
		{"fpv.home.arpa:80/", "192.168.4.52", "GET", 302},
		{"captive.apple.com/login", "192.168.4.50", "GET", 404},
		{"captive.apple.com.evil.example/hotspot-detect.html", "192.168.4.50", "GET", 404},
		{"example.com/", "192.168.4.50", "GET", 404},
		{"192.168.4.1/", "10.0.0.25", "GET", 404},
		{"192.168.4.1/", "192.168.4.1", "GET", 404},
		{"192.168.4.1/", "192.168.4.99", "POST", 405},
	} {
		parts := strings.SplitN(x.url, "/", 2)
		r := httptest.NewRequest(x.method, "/"+parts[1], nil)
		r.Host = parts[0]
		r.RemoteAddr = x.ip + ":35123"
		w := httptest.NewRecorder()
		welcome(w, r)
		expected := videoURL
		if parts[0] != "192.168.4.1" && parts[0] != "fpv.home.arpa:80" {
			expected += "?welcome=1"
		}
		if w.Code != x.code || (w.Code == 302 && w.Header().Get("Location") != expected) || (w.Code != 302 && w.Header().Get("Location") != "") || strings.Contains(w.Body.String(), "test=local") {
			t.Fatal(x, w.Code)
		}
	}
}

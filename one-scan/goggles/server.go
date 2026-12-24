// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed site/index.html site/viewer.css site/viewer.js site/qr.js site/source.zip
var site embed.FS

type asset struct {
	typ  string
	data []byte
}
type kiosk struct {
	m               *feed
	authority, base string
	assets          map[string]asset
}

func newKiosk(m *feed, authority, base string) *kiosk {
	k := &kiosk{m, authority, base, map[string]asset{}}
	for file, kind := range map[string]string{"index.html": "text/html", "viewer.css": "text/css", "viewer.js": "text/javascript", "qr.js": "text/javascript"} {
		body, e := site.ReadFile("site/" + file)
		if e != nil {
			panic("embedded page unavailable")
		}
		if file == "index.html" {
			file = ""
		}
		k.assets[file] = asset{kind + "; charset=utf-8", body}
	}
	source, e := site.ReadFile("site/source.zip")
	if e != nil {
		panic("source archive unavailable")
	}
	k.assets["source.zip"] = asset{"application/zip", source}
	return k
}
func pageClient(id string) bool {
	if len(id) < 6 || len(id) > 20 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
func (k *kiosk) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store, max-age=0")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; media-src 'self' blob:; style-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	peer, e := netip.ParseAddrPort(r.RemoteAddr)
	if e != nil || (!peer.Addr().IsPrivate() && !peer.Addr().IsLoopback()) || !peer.Addr().Is4() ||
		len(r.RequestURI) > 240 || r.Host != k.authority || r.URL.RawPath != "" || !strings.HasPrefix(r.URL.Path, k.base) {
		w.WriteHeader(404)
		return
	}
	addr := peer.Addr().String()
	name := r.URL.Path[len(k.base):]
	if a, ok := k.assets[name]; ok {
		h.Set("Content-Type", a.typ)
		h.Set("Content-Length", strconv.Itoa(len(a.data)))
		if r.Method == "GET" {
			w.Write(a.data)
		} else {
			w.WriteHeader(200)
		}
		return
	}
	if name == "status.json" {
		q := r.URL.Query()
		id, role, phase := q.Get("v"), q.Get("role"), q.Get("phase")
		ok := r.URL.RawQuery == "v="+id || ((role == "direct" || role == "welcome" || role == "keep" || role == "take") && validPhase(phase) && r.URL.RawQuery == "v="+id+"&role="+role+"&phase="+phase)
		if r.Method != "GET" || !ok || !pageClient(id) {
			w.WriteHeader(404)
			return
		}
		accepted, elsewhere := k.m.enter(addr, id, role, phase)
		h.Set("Content-Type", "application/json")
		reply := k.m.status(accepted)
		if accepted {
			k.m.metrics(reply, addr+" "+id, time.Now())
		}
		if elsewhere {
			reply["elsewhere"] = true
			reply["note"] = "Video is open in another window"
		}
		json.NewEncoder(w).Encode(reply)
		return
	}
	parts := strings.Split(name, "/")
	id := ""
	if len(parts) == 4 {
		id = parts[2]
		if !pageClient(id) {
			w.WriteHeader(404)
			return
		}
		parts[2] = parts[3]
		parts = parts[:3]
	}
	if len(parts) != 3 || parts[0] != "v" || !k.m.allowedMedia(addr, id) {
		w.WriteHeader(404)
		return
	}
	gen, err := strconv.Atoi(parts[1])
	if err != nil || gen <= 0 {
		w.WriteHeader(404)
		return
	}
	file := parts[2]
	if file == "frames.bin" {
		if r.Method != "GET" || id == "" {
			w.WriteHeader(404)
			return
		}
		next := 0
		if q := r.URL.RawQuery; q != "" {
			n, err := strconv.ParseUint(strings.TrimPrefix(q, "n="), 10, 31)
			if err != nil || !strings.HasPrefix(q, "n=") || n == 0 {
				w.WriteHeader(404)
				return
			}
			next = int(n)
		}
		k.frames(w, r, gen, addr, id, next)
		return
	}
	if file == "near.m4s" {
		if r.Method != "GET" || !strings.HasPrefix(r.URL.RawQuery, "n=") {
			w.WriteHeader(404)
			return
		}
		n, err := strconv.ParseUint(r.URL.RawQuery[2:], 10, 31)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		k.edgeResponse(w, r, gen, int(n))
		return
	}
	if file == "live.m3u8" {
		pl := k.m.playlist(gen)
		if pl == nil {
			w.WriteHeader(404)
			return
		}
		h.Set("Content-Type", "application/vnd.apple.mpegurl")
		h.Set("Content-Length", strconv.Itoa(len(pl)))
		if r.Method == "GET" {
			w.Write(pl)
		} else {
			w.WriteHeader(200)
		}
		return
	}
	var seq int
	kind := "video/mp4"
	if file != "init.mp4" {
		if !strings.HasSuffix(file, ".m4s") {
			w.WriteHeader(404)
			return
		}
		seq, err = strconv.Atoi(strings.TrimSuffix(file, ".m4s"))
		if err != nil || seq <= 0 {
			w.WriteHeader(404)
			return
		}
		kind = "video/iso.segment"
	}
	head, f := k.m.item(gen, seq)
	if head == nil {
		w.WriteHeader(404)
		return
	}
	size := len(head)
	if f != nil {
		defer f.release()
		size += f.size
	}
	lo, hi := 0, size
	status := 200
	h.Set("Accept-Ranges", "bytes")
	if value := r.Header.Get("Range"); value != "" {
		var ok bool
		lo, hi, ok = byteRange(value, size)
		if !ok {
			h.Set("Content-Range", "bytes */"+strconv.Itoa(size))
			w.WriteHeader(416)
			return
		}
		status = 206
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", lo, hi-1, size))
	}
	h.Set("Content-Type", kind)
	h.Set("Content-Length", strconv.Itoa(hi-lo))
	w.WriteHeader(status)
	if r.Method == "HEAD" {
		return
	}
	// Page-sized writes avoid duplicating a segment for each viewer.
	off := 0
	write := func(b []byte) bool {
		from, to := max(0, lo-off), min(len(b), hi-off)
		off += len(b)
		if from < to {
			if _, err := w.Write(b[from:to]); err != nil {
				return false
			}
		}
		return off < hi
	}
	if !write(head) || f == nil {
		return
	}
	for _, b := range f.data {
		if !write(b) {
			return
		}
	}
}
func byteRange(value string, n int) (int, int, bool) {
	if !strings.HasPrefix(value, "bytes=") || len(value) > 40 {
		return 0, 0, false
	}
	left, right, ok := strings.Cut(value[6:], "-")
	if !ok {
		return 0, 0, false
	}
	num := func(s string) int {
		if s == "" || len(s) > 12 {
			return -1
		}
		for _, r := range s {
			if r < '0' || r > '9' {
				return -1
			}
		}
		i, e := strconv.Atoi(s)
		if e != nil {
			return -1
		}
		return i
	}
	if left == "" {
		suffix := num(right)
		return max(0, n-suffix), n, suffix > 0
	}
	lo := num(left)
	hi := n
	if right != "" {
		hi = min(n, num(right)+1)
	}
	return lo, hi, lo >= 0 && lo < hi
}

type counted struct {
	net.Conn
	once  sync.Once
	slots chan struct{}
}

func (c *counted) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { <-c.slots })
	return err
}

type limited struct {
	net.Listener
	slots chan struct{}
}

func (l *limited) Accept() (net.Conn, error) {
	for {
		c, e := l.Listener.Accept()
		if e != nil {
			return nil, e
		}
		select {
		case l.slots <- struct{}{}:
			return &counted{Conn: c, slots: l.slots}, nil
		default:
			c.Close()
		}
	}
}
func serve(ctx context.Context, l net.Listener, m *feed, base, source string) error {
	k := newKiosk(m, l.Addr().String(), base)
	// Limit how much stale video a temporarily slow Wi-Fi link can
	// accumulate in the TCP sender. A slow client cannot stall ingestion.
	srv := &http.Server{Handler: k, ConnContext: func(ctx context.Context, c net.Conn) context.Context {
		if held, ok := c.(*counted); ok {
			if tcp, ok := held.Conn.(*net.TCPConn); ok {
				_ = tcp.SetWriteBuffer(192 << 10)
			}
		}
		return ctx
	}, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 6 * time.Second, IdleTimeout: 6 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	scope, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); m.serveSource(scope, source) }()
	stop := context.AfterFunc(scope, func() { srv.Close() })
	defer stop()
	e := srv.Serve(&limited{l, make(chan struct{}, 18)})
	cancel()
	srv.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
	if e == http.ErrServerClosed {
		return nil
	}
	return e
}

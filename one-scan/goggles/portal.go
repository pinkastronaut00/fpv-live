// SPDX-License-Identifier: MIT
// Welcome page for this specific offline hotspot. No general HTTP proxy, TLS
// listener, credentials, form collection, client log or Internet forwarding.
package main

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

const hotIP = "192.168.4.1"
const videoURL = "http://192.168.4.1:8787/"

var fieldLAN = netip.MustParsePrefix("192.168.4.0/24")

func welcome(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store, max-age=0")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	ip, e := netip.ParseAddrPort(r.RemoteAddr)
	if e != nil || !fieldLAN.Contains(ip.Addr()) || ip.Addr().String() == hotIP || r.URL.IsAbs() || r.URL.RawPath != "" || len(r.RequestURI) > 256 {
		w.WriteHeader(404)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	host := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(r.Host), ":80"), ".")
	path := r.URL.Path
	allowed := false
	switch host {
	case hotIP, "fpv.home.arpa":
		allowed = path == "/" || path == "/watch"
	case "captive.apple.com":
		allowed = path == "/hotspot-detect.html" || path == "/library/test/success.html" || path == "/"
	case "connectivitycheck.gstatic.com", "connectivitycheck.android.com", "clients3.google.com":
		allowed = path == "/generate_204" || path == "/gen_204" || path == "/"
	}
	if !allowed {
		w.WriteHeader(404)
		return
	}
	target := videoURL
	if host != hotIP && host != "fpv.home.arpa" {
		target += "?welcome=1"
	}
	h.Set("Location", target)
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusFound)
	if r.Method == "GET" {
		io.WriteString(w, "<!doctype html><html lang=en><meta charset=utf-8><meta name=viewport content='width=device-width, initial-scale=1'><title>FPV Live</title><h1>FPV Live</h1><p>Wi-Fi connected. Opening video…</p><p><a href='"+target+"'>Watch video</a></p></html>")
	}
}
func serveWelcome(ctx context.Context, l net.Listener) {
	srv := &http.Server{Handler: http.HandlerFunc(welcome), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 3 * time.Second, MaxHeaderBytes: 4096, ErrorLog: log.New(io.Discard, "", 0)}
	srv.SetKeepAlivesEnabled(false)
	defer srv.Close()
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()
	_ = srv.Serve(&limited{l, make(chan struct{}, 8)})
}

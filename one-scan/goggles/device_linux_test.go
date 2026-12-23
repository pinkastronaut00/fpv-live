// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func mockDir(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	for _, sub := range []string{"network", "screencast"} {
		if e := os.Mkdir(filepath.Join(root, sub), 0700); e != nil {
			t.Fatal(e)
		}
	}
	who := fmt.Sprintf("pid=%d\nstart=%s\n", os.Getpid(), birth(os.Getpid()))
	return root, filepath.Join(root, modID), who
}
func put(t *testing.T, path, data string) {
	t.Helper()
	if e := os.WriteFile(path, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestGuard(t *testing.T) {
	root, dir, who := mockDir(t)
	ctx := context.Background()
	if e := runDevice(ctx, dir, root, false); e != nil {
		t.Fatal(e)
	}
	if field(readSmall(filepath.Join(dir, "status")), "value") != "Off" {
		t.Fatal("expected idle")
	}
	state := filepath.Join(root, "network", "network.state")
	src := filepath.Join(root, "screencast", "status")
	put(t, state, who+"state=up\nlink=wifi\nmode=hotspot\ninterface=wlan0\naddress=192.168.4.1\n")
	if _, why := current(root, false); why == "" {
		t.Fatal("no Screen Cast should block")
	}
	put(t, src, who+"value=USB\n")
	if _, why := current(root, false); why == "" {
		t.Fatal("USB must not work")
	}
	put(t, src, who+"value=LAN\n")
	if x, w := current(root, false); w != "" || x.address != "192.168.4.1" {
		t.Fatalf("valid hotspot %q,%v", w, x)
	}
	put(t, state, who+"state=up\nlink=wifi\nmode=join\ninterface=wlan0\naddress=10.1.2.43\n")
	if _, why := current(root, false); why == "" {
		t.Fatal("home needs opt in")
	}
	if _, why := current(root, true); why != "" {
		t.Fatal(why)
	}
	put(t, state, who+"state=up\nlink=wifi\nmode=join\ninterface=wlan0\naddress=192.0.2.1\n")
	if _, why := current(root, true); why == "" {
		t.Fatal("public IP not permitted")
	}
	put(t, state, "start=0\n"+who+"state=up\nlink=wifi\nmode=hotspot\ninterface=wlan0\naddress=192.168.4.1\n")
	if _, why := current(root, true); why == "" {
		t.Fatal("stale holder should not work")
	}
}
func TestMenu(t *testing.T) {
	for _, action := range []string{"off", "disconnect", "idle"} {
		t.Run(action, func(t *testing.T) {
			root, dir, who := mockDir(t)
			netFile := filepath.Join(root, "network", "network.state")
			put(t, netFile, who+"state=up\nlink=wifi\nmode=hotspot\ninterface=wlan0\naddress=192.168.4.1\n")
			put(t, filepath.Join(root, "screencast", "status"), who+"value=LAN\n")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			status := filepath.Join(dir, "status")
			start := func() error {
				timeout := idleExit
				if action == "idle" {
					timeout = 350 * time.Millisecond
				}
				// Test sandbox uses ephemeral loopback only, independent of the mock state.
				return runSession(ctx, dir, root, false, func(s, ip string) (net.Listener, error) {
					if ip != "192.168.4.1:8787" {
						return nil, fmt.Errorf("wrong interface")
					}
					return net.Listen("tcp4", "127.0.0.1:0")
				}, timeout)
			}
			go func() { done <- start() }()
			for i := 0; i < 120 && !alive(readSmall(status)); i++ {
				time.Sleep(10 * time.Millisecond)
			}
			if !alive(readSmall(status)) || field(readSmall(status), "detail") != "http://192.168.4.1:8787/" {
				t.Fatal("status missing")
			}
			if action == "off" {
				if err := start(); err != nil {
					t.Fatal(err)
				}
			}
			if action == "disconnect" {
				if e := os.Remove(netFile); e != nil {
					t.Fatal(e)
				}
			}
			select {
			case e := <-done:
				if e != nil {
					t.Fatal(e)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("didn't exit")
			}
			if readSmall(status) != "" {
				t.Fatal("status left behind")
			}
		})
	}
}

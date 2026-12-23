// SPDX-License-Identifier: MIT
// Android and Linux share this file. Starts only on a local Tinkerglass
// menu action. No preload, boot action, remote controls or filesystem server.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const modID = "local_fpv"
const idleExit = 5 * time.Minute
const watchPort = "8787"
const liveviewPort = "47800"

func readSmall(name string) string {
	fd, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer fd.Close()
	info, err := fd.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(fd, 4097))
	if err != nil || len(b) > 4096 {
		return ""
	}
	return string(b)
}
func field(data, key string) string {
	k := key + "="
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, k) {
			return strings.TrimSpace(line[len(k):])
		}
	}
	return ""
}
func birth(pid int) string {
	if pid < 1 {
		return ""
	}
	raw := readSmall("/proc/" + strconv.Itoa(pid) + "/stat")
	i := strings.LastIndex(raw, ")")
	if i < 0 {
		return ""
	}
	parts := strings.Fields(raw[i+1:])
	if len(parts) < 20 {
		return ""
	}
	if n, e := strconv.ParseUint(parts[19], 10, 64); e == nil && n > 0 {
		return parts[19]
	}
	return ""
}
func alive(b string) bool {
	p, err := strconv.Atoi(field(b, "pid"))
	t := field(b, "start")
	return err == nil && p > 1 && t != "" && birth(p) == t
}

type link struct{ address, mode, iface, holder, bridge string }

func current(root string, allowJoin bool) (link, string) {
	n := readSmall(filepath.Join(root, "network", "network.state"))
	if field(n, "state") != "up" || field(n, "link") != "wifi" || !alive(n) {
		return link{}, "Turn Network on first"
	}
	mode := field(n, "mode")
	if mode == "join" && !allowJoin {
		return link{}, "Use Hotspot or opt in to home Wi-Fi"
	}
	raw := field(n, "address")
	ip, e := netip.ParseAddr(raw)
	if e != nil || !ip.Is4() || !ip.IsPrivate() || field(n, "interface") == "" ||
		(mode != "hotspot" && mode != "join") || mode == "hotspot" && raw != "192.168.4.1" {
		return link{}, "Waiting for a private Wi-Fi address"
	}
	sc := readSmall(filepath.Join(root, "screencast", "status"))
	if field(sc, "value") != "LAN" || !alive(sc) {
		return link{}, "Turn Screen Cast on after Network"
	}
	return link{raw, mode, field(n, "interface"), field(n, "pid") + "-" + field(n, "start"), field(sc, "pid") + "-" + field(sc, "start")}, ""
}
func publish(dir, identity, tone, value, detail string) error {
	s := identity + "tone=" + tone + "\nvalue=" + value + "\ndetail=" + detail + "\nshort=" + value + "\n"
	tmp, e := os.CreateTemp(dir, ".fpvlive-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if e = tmp.Chmod(0644); e == nil {
		_, e = io.WriteString(tmp, s)
	}
	if ce := tmp.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "status"))
}
func validDir(s string) bool {
	st, e := os.Lstat(s)
	return e == nil && st.IsDir() && st.Mode()&os.ModeSymlink == 0
}

// The second menu tap leaves a stop request while the first owns a lock.
func runDevice(ctx context.Context, dir, root string, allowJoin bool) error {
	return runSession(ctx, dir, root, allowJoin, net.Listen, idleExit)
}
func runSession(ctx context.Context, dir, root string, allowJoin bool, listen func(string, string) (net.Listener, error), idleTimeout time.Duration) error {
	if !filepath.IsAbs(root) || filepath.Clean(dir) != filepath.Join(root, modID) || !validDir(root) {
		return badInput
	}
	if e := os.Mkdir(dir, 0755); e != nil && !os.IsExist(e) {
		return e
	}
	if !validDir(dir) {
		return badInput
	}
	lock, e := os.OpenFile(filepath.Join(dir, "session.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	st, e := lock.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return badInput
	}
	request := filepath.Join(dir, "stop.request")
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		if e != syscall.EWOULDBLOCK {
			return e
		}
		f, e := os.OpenFile(request, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
		if e != nil {
			return e
		}
		return f.Close()
	}
	os.Remove(request)
	defer os.Remove(request)
	start := birth(os.Getpid())
	if start == "" {
		return badInput
	}
	identity := "pid=" + strconv.Itoa(os.Getpid()) + "\nstart=" + start + "\n"
	fail := func(reason string) error { return publish(dir, "", "amber", "Off", reason) }
	fieldMode := root == runRoot && !allowJoin
	var ours fieldSession
	if fieldMode {
		if e = publish(dir, identity, "blue", "Starting", "Private hotspot and video"); e != nil {
			return e
		}
		defer ours.close()
		if reason := ours.start(ctx, dir); reason != "" {
			return fail(reason)
		}
	}
	initial, why := current(root, allowJoin)
	if why != "" {
		return fail(why)
	}
	addr := net.JoinHostPort(initial.address, watchPort)
	ln, e := listen("tcp4", addr)
	if e != nil {
		return fail("Check Wi-Fi or port 8787")
	}
	defer ln.Close()
	detail := "http://" + addr + "/"
	parent, cancel := context.WithCancel(ctx)
	defer cancel()
	if fieldMode {
		welcomeSock, err := listen("tcp4", net.JoinHostPort(hotIP, "80"))
		if err != nil {
			return fail("Welcome page port busy")
		}
		defer welcomeSock.Close()
		go serveWelcome(parent, welcomeSock)
		detail = "Scan Wi-Fi QR or http://192.168.4.1"
	}
	if e = publish(dir, identity, "blue", "Ready", detail); e != nil {
		return e
	}
	defer os.Remove(filepath.Join(dir, "status"))
	m := newFeed("camera")
	finished := make(chan error, 1)
	go func() { finished <- serve(parent, ln, m, "/", net.JoinHostPort(initial.address, liveviewPort)) }()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := "Ready"
	lastDetail := detail
	var present occupancy
	checkAP := root == runRoot && initial.mode == "hotspot" && initial.iface == "wlan0"
	// Publish state changes only. Never write frames, viewer identities or settings.
	lastWrite := time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-finished:
			return e
		case <-tick.C:
			if _, e := os.Lstat(request); e == nil || !os.IsNotExist(e) {
				return nil
			}
			now, why := current(root, allowJoin)
			if why != "" || now != initial {
				return nil
			}
			count, seen := m.guests()
			if present.expired(time.Now(), seen, count, idleTimeout, checkAP, func() (int, bool) { return queryStations(ctx) }) {
				return nil
			}
			value, tone := "Ready", "blue"
			hint := detail
			if checkAP && count == 0 {
				if !present.certain {
					hint = "Wi-Fi on · Press to stop"
				} else if present.clients > 0 {
					hint = fmt.Sprintf("%d on Wi-Fi · http://192.168.4.1", present.clients)
				}
			}
			if count > 0 {
				m.Lock()
				playing := m.fastReady() || m.ready()
				m.Unlock()
				if playing {
					tone = "green"
					value = fmt.Sprintf("%d watching", count)
					if what := m.playerDetail(); what != "" {
						hint = what
					}
				} else {
					tone = "amber"
					value = "Waiting for video"
				}
			}
			if (last != value || lastDetail != hint) && time.Since(lastWrite) > 2*time.Second {
				if e = publish(dir, identity, tone, value, hint); e != nil {
					return e
				}
				last = value
				lastDetail = hint
				lastWrite = time.Now()
			}
		}
	}
}

func main() {
	by := os.Getenv("TG_LAUNCHED_BY")
	if os.Getenv("TG_MOD_ID") != modID || (by != "menu" && by != "request") {
		return
	}
	runtime.GOMAXPROCS(1)
	debug.SetMemoryLimit(38 << 20)
	dir := filepath.Clean(os.Getenv("TG_RUN_DIR"))
	root := filepath.Clean(os.Getenv("TG_RUN_ROOT"))
	if root != runRoot || dir != runRoot+"/"+modID {
		return
	}
	conf := readSmall(os.Getenv("TG_CONFIG_FILE"))
	allow := field(conf, "home_wifi")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if runDevice(ctx, dir, root, allow == "1" || allow == "true") != nil {
		os.Exit(1)
	}
}

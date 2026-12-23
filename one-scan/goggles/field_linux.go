// SPDX-License-Identifier: MIT
// A field session starts only its own private 2.4 GHz hotspot. It never
// interrupts an existing cast or rides onto a home Wi-Fi link without consent.
package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const runRoot = "/data/tinkerglass/run"
const configRoot = "/data/tinkerglass/config"
const installed = "/vendor/tinkerglass/current/mods/"
const netBin = installed + "local_fpv/bin/network"
const castBin = installed + "screencast/bin/screencast_bridge"

func envFor(name string) []string {
	e := []string{"PATH=/system/bin:/system/xbin:/vendor/bin", "TG_LAUNCHED_BY=request",
		"TG_RUN_ROOT=" + runRoot, "TG_MOD_ID=" + name, "TG_RUN_DIR=" + runRoot + "/" + name,
		"TG_CONFIG_FILE=" + configRoot + "/" + name + ".conf", "TG_DATA_DIR=/data/tinkerglass/data/" + name,
		"FIELD_OWNER_PID=" + strconv.Itoa(os.Getpid()), "FIELD_OWNER_START=" + birth(os.Getpid())}
	for _, key := range []string{"ANDROID_ROOT", "ANDROID_DATA", "ANDROID_STORAGE", "LD_LIBRARY_PATH", "TZ"} {
		if v := os.Getenv(key); v != "" {
			e = append(e, key+"="+v)
		}
	}
	return e
}
func fieldConfig(c string) bool {
	pass, s := field(c, "ap_psk"), field(c, "ap_ssid")
	band := field(c, "hotspot_5g")
	ch, _ := strconv.Atoi(field(c, "channel"))
	return field(c, "mode") == "hotspot" && len(pass) >= 12 && len(pass) <= 63 && pass != "tinkerglass" && s != "" && s != "tinkerglass" &&
		(band == "0" || band == "off" || band == "false") && (ch >= 1 && ch <= 11)
}
func bridgeInUse() bool {
	if alive(readSmall(runRoot + "/screencast/status")) {
		return true
	}
	f, e := os.OpenFile(runRoot+"/screencast/bridge.lock", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return !os.IsNotExist(e)
	}
	defer f.Close()
	fl := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: 0}
	return syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &fl) != nil || fl.Type != syscall.F_UNLCK
}

type fieldSession struct {
	holder string
	child  *exec.Cmd
	ended  chan struct{}
}

func (s *fieldSession) close() {
	if s.child != nil {
		select {
		case <-s.ended:
		default:
			// Only signal the exact child this process launched.
			_ = s.child.Process.Signal(syscall.SIGTERM)
			select {
			case <-s.ended:
			case <-time.After(4 * time.Second):
			}
		}
	}
	if s.holder != "" {
		// Network verifies this PID and start time while holding the state lock.
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		down := exec.CommandContext(ctx, netBin, "down", "--holder="+s.holder)
		down.Env = envFor("network")
		_ = down.Run()
	}
}
func waitingStop(ctx context.Context, dir string) bool {
	if ctx.Err() != nil {
		return true
	}
	_, e := os.Lstat(filepath.Join(dir, "stop.request"))
	return e == nil || !os.IsNotExist(e)
}
func (s *fieldSession) start(ctx context.Context, dir string) string {
	if strings.TrimSpace(readSmall("/proc/sys/net/ipv4/ip_forward")) != "0" {
		return "Hotspot unavailable. Check routing"
	}
	if !validDir(runRoot+"/network") || !validDir(runRoot+"/screencast") {
		return "Check Network and Screen Cast"
	}
	if !fieldConfig(readSmall(configRoot + "/network.conf")) {
		return "Set private 2.4 GHz hotspot first"
	}
	if alive(readSmall(runRoot+"/network/network.state")) || bridgeInUse() {
		return "Turn off Network and Screen Cast first"
	}
	if port := field(readSmall(configRoot+"/screencast.conf"), "port"); port != "" && port != liveviewPort {
		return "Use Screen Cast port 47800"
	}
	if waitingStop(ctx, dir) {
		return "Stopped"
	}
	// The helper has the upstream timeouts, radio ownership checks and cleanup.
	// An interrupted up is allowed to complete, then we release its exact holder.
	cmd := exec.Command(netBin, "up", "hotspot")
	cmd.Env = envFor("network")
	data, err := cmd.Output()
	if err != nil {
		return "Check Network. Turn DJI Wi-Fi off"
	}
	state := string(data)
	if field(state, "changed") != "1" || !alive(state) {
		return "Network busy. Restart sharing"
	}
	s.holder = field(state, "pid") + ":" + field(state, "start")
	if field(state, "address") != hotIP || field(state, "mode") != "hotspot" || field(state, "link") != "wifi" {
		return "Check hotspot address"
	}
	if waitingStop(ctx, dir) {
		return "Stopped"
	}
	if bridgeInUse() {
		return "Screen Cast in use"
	}
	sc := exec.Command(castBin, "--network")
	sc.Env = envFor("screencast")
	sc.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if sc.Start() != nil {
		return "Could not start Screen Cast"
	}
	s.child = sc
	s.ended = make(chan struct{})
	go func() { _ = sc.Wait(); close(s.ended) }()
	until := time.Now().Add(9 * time.Second)
	for time.Now().Before(until) {
		if waitingStop(ctx, dir) {
			return "Stopped"
		}
		select {
		case <-s.ended:
			return "Check Screen Cast status"
		case <-time.After(45 * time.Millisecond):
		}
		scStatus := readSmall(runRoot + "/screencast/status")
		if field(scStatus, "pid") == strconv.Itoa(sc.Process.Pid) && field(scStatus, "value") == "LAN" && alive(scStatus) {
			if v, why := current(runRoot, false); why == "" && strings.Replace(v.holder, "-", ":", 1) == s.holder {
				return ""
			}
		}
	}
	return "Screen Cast did not open"
}

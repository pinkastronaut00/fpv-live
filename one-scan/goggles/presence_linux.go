// SPDX-License-Identifier: MIT
package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"time"
)

const apSocketDir = runRoot + "/network/sockets"

// STATUS is local and read-only. Unlike DHCP leases and ARP cache entries,
// the AP's own association count goes away when the radio drops a client.
// No network names, addresses or identities are logged or persisted.
func stationCount(raw string) (int, bool) {
	if field(raw, "state") != "ENABLED" {
		return 0, false
	}
	n, err := strconv.Atoi(field(raw, "num_sta[0]"))
	if err != nil || n < 0 || n > 4096 {
		return 0, false
	}
	return n, true
}

func queryStations(ctx context.Context) (int, bool) {
	self := &net.UnixAddr{Name: "@fpvlive_ap_" + strconv.Itoa(os.Getpid()), Net: "unixgram"}
	server := &net.UnixAddr{Name: apSocketDir + "/wlan0", Net: "unixgram"}
	if c, err := net.DialUnix("unixgram", self, server); err == nil {
		defer c.Close()
		c.SetDeadline(time.Now().Add(180 * time.Millisecond))
		if _, err := c.Write([]byte("STATUS")); err == nil {
			var data [8192]byte
			if n, err := c.Read(data[:]); err == nil {
				if total, ok := stationCount(string(data[:n])); ok {
					return total, true
				}
			}
		}
	}
	// Some Android builds restrict abstract sockets. The bundled client
	// can use its own compatible address format in that case.
	short, cancel := context.WithTimeout(ctx, 650*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(short, "/system/bin/hostapd_cli", "-p", apSocketDir, "-i", "wlan0", "status").Output()
	if err != nil {
		return 0, false
	}
	return stationCount(string(out))
}

type occupancy struct {
	nextProbe, emptySince time.Time
	clients               int
	certain               bool
}

// The link/owner checks and manual stop always take priority. Unknown AP
// status cannot prove an empty hotspot. Retry without starting the encoder.
func (o *occupancy) expired(now, lastPage time.Time, pages int, limit time.Duration, ap bool, read func() (int, bool)) bool {
	if !ap {
		return pages == 0 && now.Sub(lastPage) >= limit
	}
	if pages > 0 {
		o.nextProbe = time.Time{}
		o.emptySince = time.Time{}
		return false
	}
	if o.emptySince.IsZero() && o.nextProbe.IsZero() {
		o.emptySince = lastPage
	}
	due := !o.emptySince.IsZero() && now.Sub(o.emptySince) >= limit
	if now.Before(o.nextProbe) && !due {
		return false
	}
	n, ok := read()
	o.clients, o.certain = n, ok
	o.nextProbe = now.Add(8 * time.Second)
	if !ok || n > 0 {
		o.emptySince = time.Time{}
		return false
	}
	if o.emptySince.IsZero() {
		o.emptySince = now
	}
	if lastPage.After(o.emptySince) {
		o.emptySince = lastPage
	}
	return now.Sub(o.emptySince) >= limit
}

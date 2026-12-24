// SPDX-License-Identifier: MIT
package main

import (
	"strings"
	"time"
)

// Keep one active player per address on this private link. An iOS welcome
// sheet can keep running even after Safari opens. An explicit Play wins,
// a new browser can take over, and a background poll never takes it back.
// The only state is brief, in memory, and never includes names or media.
type viewer struct{ key, phase string }

func validPhase(phase string) bool {
	switch phase {
	case "join", "wait", "start", "tap", "fast", "stable", "catch", "buffer", "error":
		return true
	}
	return false
}

func (m *feed) enter(ip, id, role, phase string) (accepted, elsewhere bool) {
	m.Lock()
	defer m.Unlock()
	now := time.Now()
	m.guestsLocked(now)
	key := ip + " " + id
	if owner, ok := m.windows[ip]; ok && owner.key != key {
		if role != "direct" && role != "take" {
			return false, true
		}
	}
	if role != "" {
		// Discard stale entries from a page left open during an upgrade.
		for old := range m.recent {
			if old != key && strings.HasPrefix(old, ip+" ") {
				delete(m.recent, old)
				delete(m.delivery, old)
			}
		}
	}
	if !m.touchLocked(key, now) {
		return false, false
	}
	if role != "" {
		if m.windows == nil {
			m.windows = make(map[string]viewer)
		}
		m.windows[ip] = viewer{key, phase}
	}
	return true, false
}

func (m *feed) playerDetail() string {
	m.Lock()
	defer m.Unlock()
	if len(m.windows) != 1 {
		return ""
	}
	for _, v := range m.windows {
		switch v.phase {
		case "tap":
			return "Tap Play on the phone"
		case "fast":
			return "Playing · Low delay"
		case "stable":
			return "Playing · Stable"
		case "catch":
			return "Catching up"
		case "buffer":
			return "Buffering on phone"
		case "error":
			return "Tap Retry on the phone"
		default:
			return "Opening video on phone"
		}
	}
	return ""
}

func (m *feed) allowedMedia(ip, id string) bool {
	m.Lock()
	defer m.Unlock()
	m.guestsLocked(time.Now())
	if v, ok := m.windows[ip]; ok {
		return id != "" && v.key == ip+" "+id
	}
	if id != "" {
		return false
	}
	// The legacy URL is only for clients with no current browser player.
	for key := range m.recent {
		if strings.HasPrefix(key, ip+" ") {
			return true
		}
	}
	return false
}

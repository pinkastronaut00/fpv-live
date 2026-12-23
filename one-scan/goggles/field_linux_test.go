// SPDX-License-Identifier: MIT
package main

import (
	"strings"
	"testing"
)

func TestFieldProfile(t *testing.T) {
	v := "mode=hotspot\nap_ssid=FPV Test\nap_psk=notarealpass2026\nchannel=6\nhotspot_5g=0\n"
	if !fieldConfig(v) {
		t.Fatal("valid")
	}
	for _, k := range [][2]string{{"hotspot\n", "join\n"}, {"notarealpass2026", "tinkerglass"}, {"FPV Test", "tinkerglass"}, {"=0", "=1"}, {"channel=6", "channel=36"}, {"notarealpass2026", ""}} {
		if fieldConfig(strings.Replace(v, k[0], k[1], 1)) {
			t.Fatal(k[0])
		}
	}
}

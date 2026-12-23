# FPV Live

Watch the DJI Goggles 3 picture on a nearby phone over local Wi-Fi. The goggles host the page and relay the video they already encode. The spectator sees the selected digital or analog picture with the goggles' on-screen display.

**Spectators only.** Video can freeze or arrive late. Use the goggles to pilot. Start and stop sharing on the ground. Anyone on the hotspot can view the unencrypted feed. Keep the Wi-Fi card private.

## Which version?

| Component | Status |
| --- | --- |
| [FPV Live 0.3.5 preview](one-scan/) | Based on the ground-tested 0.3.4 viewer. Adds upstream attribution in the footer and source download. This build has not been tested on hardware. |
| [Next version — camera banner preference](next/) | Experimental companion patch for Tinkerglass Analog FPV. Host-tested and linked for ARM64. No hardware validation yet. The viewer by itself cannot change a pilot HUD. |

## Watch

The tested combination was Goggles 3 on 01.00.1600 with [Tinkerglass 0.4.0](https://github.com/tinkerglass-org/tinkerglass/tree/b461e9a6ed587f899e88f810715de9ff340b8ae5), Network 0.3.0, Screen Cast 0.4.0 and the optional Analog FPV mod. This project assumes an existing compatible Tinkerglass installation. It does not include DJI firmware.

1. Configure a private 2.4 GHz network in Network with a unique password. Leave Network, Screen Cast and Use existing link off. In the goggles select **Mods → FPV Live → FPV Live** once and wait for Ready.
2. Join that Wi-Fi network on the phone. Watch in the welcome window or choose **Use Without Internet** if offered and open [the viewer](http://192.168.4.1:8787/) in Safari. For diagnostics append `?stats=1`.
3. Use **Low delay**. Stable can add several seconds. If the picture gets old, tap the circular arrow. After hotspot loss, reselect the network if necessary.
4. Press FPV Live again to stop. A connected phone can keep the hotspot running even when the viewer is closed.

A thin rectangle 5% inside every edge can come from **Settings → Camera → Safe Zone → Status**. Turning it off with the O4 Air Unit Pro connected also cleared the analog view on the tested setup. This framing guide is separate from the camera calibration warning.

## Build and test

Use Python 3.12, Go 1.27.5, Node.js and the Android NDK r27d. From this directory run the following with the NDK host directory for your system.

```sh
python one-scan/build.py --llvm "$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64" --out build
(cd one-scan/goggles && go test -count=1 .)
node tests/viewer_controls.cjs
cc -std=c11 -Wall -Wextra -Werror tests/banner.c -o build/banner-test
./build/banner-test
```

The builder generates the embedded source archive before Go compilation. On Windows use `windows-x86_64` and a native C compiler for the last test. The unsigned viewer package is `build/fpv.zip`. Use the matching Tinkerglass mod tooling and review its device checks. The source ZIP and this repository ZIP are not install packages.

See [ground tests and limitations](docs/verification.md) and [license information](NOTICE.md). This is an independent project.

## Upstream credits

FPV Live is an independent companion to [Tinkerglass](https://github.com/tinkerglass-org/tinkerglass) by Zuim and contributors. The network helper adapts Network by dmitrii-galantsev. Video comes from Screen Cast by rodrigoniebla-cyber. Analog FPV is by MacieGx, yi5, LAP87 and contributors. The QR generator is by Project Nayuki.

Tinkerglass credits grom-labs for toolya — https://toolya.dev and natartos. See the [original upstream notice](one-scan/NOTICE).

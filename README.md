# FPV Live

**Scan a QR code and watch the pilot’s view on your phone.** No spectator app, account or internet connection required.

![1. Scan the pilot’s Wi-Fi QR with your phone camera. 2. Join the goggles’ network. 3. Watch in the welcome window and tap Play if prompted.](docs/watch.svg)

When the pilot starts sharing, scan their Wi-Fi QR on your **iPhone or Android phone**. Tap **Join** or **Connect** and stay connected even if you see “No internet.” Watch the HD or analog feed from DJI Goggles 3 in the welcome window.

![FPV Live welcome screen in demo mode showing video, Full screen, Low delay and Open in browser controls](docs/viewer.jpg)

Choose **Low delay**, tap **Full screen** and turn your phone sideways. The screenshot shows the actual 0.3.5 viewer in Chrome’s mobile layout with an AI-generated sample scene.

**No welcome window?** Open [the viewer](http://192.168.4.1:8787/) in Safari or Chrome while connected to the goggles. [iPhone ground tests](docs/verification.md) covered version 0.3.4. Android playback still needs device testing.

**Spectators only.** Pilot through the goggles. The phone picture can freeze or arrive late. Start and stop sharing on the ground.

[First setup](#first-setup) · [Watch on a phone](#watch-on-a-phone) · [Troubleshooting](#troubleshooting) · [Field notes](#field-notes) · [Build and test](#build-and-test)

## First setup

![Aircraft sends HD or analog video to Goggles 3. The goggles relay it over a 2.4 GHz hotspot to a phone browser.](docs/signal.svg)

**This beta ships as source code.** Neither GitHub’s repository ZIP nor the release source ZIP can be flashed to the goggles. If FPV Live is already installed, skip to [Watch on a phone](#watch-on-a-phone).

1. **Check compatibility.** FPV Live 0.4.0 beta was installed on Goggles 3 firmware 01.00.1600 with [Tinkerglass 0.5.0-dev](https://github.com/tinkerglass-org/tinkerglass/tree/2bf589a68ebe3ebdb151653645c7c86cebe62ace), Network 0.3.0 and Screen Cast 0.6.1. Analog FPV and OpenOFDM are separate receiver mods.
2. **Install the viewer.** [Build and test](#build-and-test) the source. Use the matching Tinkerglass mod tooling to install `build/fpv.zip` after its device checks pass. The experimental camera patch is optional and separate.
3. **Configure Network.** Pick **Hotspot**, a unique network name, a dedicated password of at least 12 characters and a locally permitted 2.4 GHz channel from 1 to 11. Keep the Screen Cast port at `47800`.
4. **Leave Network, Screen Cast and Use existing link off.** FPV Live starts the services it needs in this mode. Keep the Wi-Fi QR private. Anyone on the hotspot can view the unencrypted feed, including any location information in the OSD.

## Watch on a phone

1. **Pilot — start sharing.** With the aircraft disarmed, check the picture in the goggles. Select **Mods → FPV Live → FPV Live** once. Wait for **Ready**.
2. **Spectator — join Wi-Fi.** Scan the Wi-Fi QR with the phone camera and accept **Join**. If iOS offers **Use Without Internet**, choose it to stay connected.
3. **Open the picture.** Watch in the welcome window and tap **Play** if needed. If the window never appears, open Safari or Chrome and enter **`http://192.168.4.1:8787/`** while connected to the goggles.
4. **Choose Low delay.** Tap **Full screen** and turn the phone sideways. Try **Stable** if the phone struggles to play the stream and you can tolerate more delay.
5. **Pilot — stop sharing.** On the ground, press **FPV Live** again. Closing the browser or locking the phone can leave the hotspot running.

## Video System in 0.4.0

With the aircraft disarmed, open **Apps → Video System**. Exit the active receiver with **Back** before switching. **DJI Digital** returns you to the stock controls, where you can use **Select Aircraft**. **Analog** and **HDZero** open the installed receiver’s channel picker. HDZero is experimental and observer-only. Only video that reaches DJI Liveview can appear on a phone. Check for motion on both displays before relying on sharing.

## Troubleshooting

| What you see | What to try |
| --- | --- |
| Wi-Fi connected but no viewer | Check the selected network and automatic IP assignment. Type the full HTTP address above, including port 8787. |
| “Loading the first frames” persists | Check for a live picture in the goggles and **Ready** in FPV Live. Try Safari directly, then **Stable** if decoding fails. |
| Picture plays several seconds behind | Check whether **Stable** is selected. Select **Low delay** and tap the circular arrow to catch up. |
| Hotspot restarted and the picture disappeared | Manually reselect the hotspot in Wi-Fi settings, even with Auto-Join enabled. Reopen the viewer. |
| Browser shortcut does nothing | Tap **Watch here** in the welcome window or enter the address manually in Safari. |
| Thin rectangle inside the image | Check **Settings → Camera → Safe Zone → Status**. On our setup, turning this off with the O4 Air Unit Pro connected also cleared it on analog. The calibration warning is separate. |

## Field notes

![Analog ground tests. Welcome window median 0.41 s and maximum 0.85 s. Safari after rejoining median 0.31 s and maximum 0.42 s.](docs/timing.svg)

One iPhone showed all 21 marker changes in each run. These are estimates from different test conditions, so the gap between medians doesn’t establish which browser is faster. The HD clock check showed about 0.4 seconds of typical delay and one freeze that skipped two ticks. [Test method and limitations](docs/verification.md)

**Three clocks tell different stories.** Safari took 1.72 and 2.54 seconds to show its first frame in two runs. Once playing, the buffer only tells you how much video is queued ahead. The camera, radio link and goggles can already have added delay. To check the whole path, point the camera at a changing marker and compare it with the phone picture in the same recording.

**A useful diagnostic trick.** Open `http://192.168.4.1:8787/?stats=1`. A growing **Delivery gap** means the browser is falling behind the goggles’ latest media. If the gap stays small while **Last picture** keeps climbing, frames may be arriving without the player advancing. [Timing counters and recovery behavior](one-scan/README.md)

**One phone gets one seat.** Safari takes over the welcome player’s slot when it reaches the goggles. Seeing the old player close is expected. Up to three phones can watch, but each receives the full stream. If adding viewers causes stalls, try one phone again.

**A locked phone still counts.** The five-minute hotspot shutdown timer starts after the last device disconnects. Auto-Join can keep a phone associated long after the spectator puts it away. Use the goggles switch for a definite stop.

## Which version?

| Component | Status |
| --- | --- |
| [FPV Live 0.4.0 beta](one-scan/) | Adds Video System controls, playback timing and recovery for slow viewers. Startup and analog reception were checked on the ground. Phone playback on this build and HDZero sharing remain unverified. |
| [Next version â€” camera banner preference](next/) | Experimental companion patch for Tinkerglass Analog FPV. Host-tested and linked for ARM64. No hardware validation yet. The viewer by itself cannot change a pilot HUD. |

## Build and test

Use Python 3.12, Go 1.27.5, Node.js and the Android NDK r27d. From this directory run the following with the NDK host directory for your system.

```sh
git clone https://github.com/tinkerglass-org/tinkerglass.git build/tinkerglass
git -C build/tinkerglass checkout --detach 2bf589a68ebe3ebdb151653645c7c86cebe62ace
python one-scan/build.py --tg build/tinkerglass --llvm "$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64" --out build
(cd one-scan/goggles && go test -count=1 .)
node tests/viewer_controls.cjs
cc -std=c11 -Wall -Wextra -Werror tests/banner.c -o build/banner-test
./build/banner-test
```

The Video System executable links the UI and runtime sources from the pinned Tinkerglass checkout. The builder generates the embedded source archive before Go compilation. On Windows use `windows-x86_64` and a native C compiler for the last test. The unsigned viewer package is `build/fpv.zip`. Use the matching Tinkerglass mod tooling and review its device checks. The source ZIP and this repository ZIP are not install packages.

See [ground tests and limitations](docs/verification.md) and [license information](NOTICE.md). This is an independent project.

## Upstream credits

FPV Live is an independent companion to [Tinkerglass](https://github.com/tinkerglass-org/tinkerglass) by Zuim and contributors. The network helper adapts Network by dmitrii-galantsev. Video comes from Screen Cast by rodrigoniebla-cyber. Analog FPV is by MacieGx, yi5, LAP87 and contributors. The QR generator is by Project Nayuki.

Tinkerglass credits grom-labs for toolya â€” https://toolya.dev and natartos. See the [original upstream notice](one-scan/NOTICE).

# Bench evidence

One Goggles 3 and one iPhone running iOS 27.2.1 were tested on the ground. These observations do not predict flight range or other devices.

| 0.3.4 check | Observation |
| --- | --- |
| O4 Air Unit Pro, Low delay | Around 0.4 s typical against a seconds clock. One gap skipped two ticks in 65 s. |
| Stable playback | About 4–5 s behind in a short check. |
| Analog full-screen welcome window | 21 of 21 marker changes observed. Estimated median 0.41 s, maximum 0.85 s. |
| Analog Safari after reconnect | 21 of 21 observed. Estimated median 0.31 s, maximum 0.42 s. |
| Safari navigation to first frame | 1.72 s and 2.54 s in separate runs. |
| Hotspot restart | Manual rejoin was necessary even with Auto-Join enabled. Video returned about 1.8 s after Safari became visible. |

The analog marker changed sides at irregular intervals. Capture brackets were about 0.26 s wide. Estimates use bracket midpoints. Different conditions prevent a controlled browser comparison. The viewer buffer and first-picture counters measure separate parts of playback.

The native Safe Zone rectangle disappeared from HD and analog output after disabling it. No recorded-file check. No new calibration warning option was installed during this test.

## Reproduction on Windows

These hashes identify the original 0.3.4 build only. The public preview includes notice and version changes. The archived viewer built with Go 1.27.5 and Android NDK r27d. The expected SHA-256 for the viewer mod archive is `6eb961fc98d8b0a742bb56e50a18d8086743ce31f253811fa5a0cef9b8091407`. The expected SHA-256 for its embedded source archive is `0e97f737b5ac9119c4cbab6d5f42d9168da8271e9a8e7618688dd945ddeb6a1f`.

The next-version patch passed the upstream manifest validator, an apply check and a separate ARM64 shared-library link against the eight upstream Analog FPV preload sources. The host matcher tests passed. Neither a full upstream bundle nor live HUD behavior was verified.

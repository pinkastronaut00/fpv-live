# Camera calibration banner preference

**Experimental. Default off.** This source patch adds **Hide camera calibration banner** to the Analog FPV mod's settings. The mod already handles HUD captions while the goggles run. This option targets the digital view, where the camera alert occurs. It leaves analog notification handling alone.

The option requests hiding only the short English caption **Camera calibration error**. The underlying error remains, as does its entry in Status. Turning the option off requests a refresh. It is a saved preference, so the same warning could also be hidden on a later connection. Leave it off while investigating a fault. The goggles direct users to DJI Assistant 2 (Consumer Drones Series) for camera calibration.

## Build in a separate checkout

Start with a clean [Tinkerglass checkout](https://github.com/tinkerglass-org/tinkerglass/tree/b461e9a6ed587f899e88f810715de9ff340b8ae5) at commit `b461e9a6ed587f899e88f810715de9ff340b8ae5`. Follow its developer setup. From the FPV Live repository in a POSIX shell:

```sh
export TG=/path/to/tinkerglass
test "$(git -C "$TG" rev-parse HEAD)" = b461e9a6ed587f899e88f810715de9ff340b8ae5 || exit 1
git -C "$TG" apply --check "$PWD/next/camera-banner.patch" || exit 1
test ! -e "$TG/mods/analog/camera_banner.h" || exit 1
git -C "$TG" apply "$PWD/next/camera-banner.patch" || exit 1
cp next/camera_banner.h "$TG/mods/analog/"
(cd "$TG" && ./tg dev build --no-cache)
```

This modifies two source files and adds a header. It does not install anything. Keep the original checkout and the previous working bundle for rollback. Avoid loading two copies of the Analog FPV mod.

## Validation gate

The test in `tests/banner.c` uses a mock comparator. The UI integration depends on the firmware's existing caption field and the runtime exporting EwCompString with the expected equality semantics. If comparison is unavailable, the original caption should stay visible. A successful link cannot verify dynamically resolved functions.

Before any release, use a reversible ground trial on the supported firmware with the aircraft disarmed. Verify the warning initially shows, enable the option, verify Status still reports the fault, check the next unrelated banner and restore the original warning by switching off. Repeat after disconnect, reconnect and switching between analog and HD. Confirm actual goggles and spectator output. Do not distribute a patched binary as tested until those checks pass.

// SPDX-License-Identifier: AGPL-3.0-or-later
#ifndef FPV_CAMERA_BANNER_H
#define FPV_CAMERA_BANNER_H
/* Compare via the UI runtime. Never dereference a string as a guessed layout. */
static inline int camera_banner_match(int enabled, int analog, void *caption,
                                     void *(*make)(const char *), int (*compare)(void *, void *))
{
    if (!enabled || analog || !caption || !make || !compare) return 0;
    void *expected = make("Camera calibration error");
    return expected && compare(caption, expected) == 0;
}
#endif

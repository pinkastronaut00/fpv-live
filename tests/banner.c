// SPDX-License-Identifier: AGPL-3.0-or-later
#include "../next/camera_banner.h"
static void *literal(const char *s) { return (void *)s; }
static void *failed(const char *s) { (void)s; return 0; }
static int cmp(void *a, void *b) {
    const char *x=a, *y=b;
    while (*x && *x==*y) { ++x; ++y; }
    return (unsigned char)*x-(unsigned char)*y;
}
int banner_tests(void) {
    char target[] = "Camera calibration error";
    if (!camera_banner_match(1,0,target,literal,cmp)) return 1;
    if (camera_banner_match(0,0,target,literal,cmp)) return 2;
    if (camera_banner_match(1,1,target,literal,cmp)) return 3;
    if (camera_banner_match(1,0,0,literal,cmp)) return 4;
    if (camera_banner_match(1,0,target,failed,cmp)) return 5;
    if (camera_banner_match(1,0,target,0,cmp)) return 6;
    if (camera_banner_match(1,0,target,literal,0)) return 7;
    const char *other[]={"Camera calibration error!","Camera calibration","Camera Calibration Error",
        "Low battery","No image transmission signal","Overheating","Goggles compass interference",
        "Camera calibration error. Land now","", "Camera sensor error"};
    for (unsigned i=0;i<sizeof other/sizeof other[0];i++)
        if (camera_banner_match(1,0,(void *)other[i],literal,cmp)) return 8+i;
    return 0;
}
int main(void) { return banner_tests(); }

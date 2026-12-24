// SPDX-License-Identifier: AGPL-3.0-or-later
// Ground setup only. Use stock radio handoff and the original channel pickers.
#include <stdio.h>
#include <string.h>
#include "tg_ui.h"
#include "tg_contract.h"
#include "tg_status.h"
#include "tg_request.h"

static int live(const char *mod, tg_status *s, char *buf) {
    char path[192];
    snprintf(path, sizeof path, "%s/%s/status", TG_PATH_RUN, mod);
    if (tg_status_read(path, buf, 4096)) return 0;
    tg_status_parse(buf, s);
    return s->pid > 1 && tg_status_writer_alive(s) && strcmp(s->value,"Off");
}
static void label(tg_ui *u, int y, const char *text, unsigned color) {
    tg_ui_text(u, TG_FONT_SMALL, 480, y, text, color);
}
int main(void) {
    tg_ui *u=tg_ui_open_popup_at("fpv_video",400,180,1120,720);
    if (!u) return 1;
    const char *title[]={"DJI Digital","Analog","HDZero","FPV Live"};
    const char *target[]={"","analog.0\n","open_ofdm.0\n","local_fpv.0\n"};
    int row=0, action=-1, idle=0;
    while (idle<30) {
        tg_status a={0},h={0},f={0};
        char ab[4096], hb[4096], fb[4096], line[160];
        int analog=live("analog",&a,ab), hd=live("open_ofdm",&h,hb);
        int sharing=live("local_fpv",&f,fb);
        int available=access(TG_PATH_CURRENT "/mods/open_ofdm/bin/channels",X_OK)==0;
        const char *detail[]={"O3 / O4   >   Select Aircraft",analog?a.value:"5.8 GHz channels",
            !available?"Unavailable":hd?h.value:"720p60 / 540p90   -   Bench only",
            sharing?f.value:"Off   -   Press to share"};
        tg_ui_rect(u,400,180,1120,720,24,0xff101927);
        tg_ui_text(u,TG_FONT_TITLE,480,227,"Video System",0xfff4f7fb);
        label(u,310,"GROUND SETUP     /     FPV LIVE  0.4.0",0xff63e5c2);
        for(int i=0;i<4;i++){
            int y=375+i*89;
            if (row==i) tg_ui_rect(u,452,y-13,1016,78,13,0xff204b58);
            tg_ui_text(u,TG_FONT_STRONG,480,y,title[i],0xffffffff);
            tg_ui_text(u,TG_FONT_SMALL,845,y+5,detail[i],0xffc7ebe5);
        }
        const char *rec=hd&&strstr(hb,"\nrecord=1\n")?"On":hd&&strstr(hb,"\nrecord=0\n")?"Off":"Unknown";
        snprintf(line,sizeof line,"Viewers   %.32s       /       DVR   %s",!sharing?"0":strstr(f.value,"watching")?f.value:!strcmp(f.value,"Ready")?"0":"Pending",rec);
        label(u,757,line,0xffc1d3e6);
        label(u,818,row==0?"Exit receiver with BACK, then use DJI Select Aircraft":row==2?"Observer only. Choose video mode in OpenOFDM settings.":"Press to select     /     BACK to close",0xff9aafc9);
        if(tg_ui_present(u)<0) break;
        int k=tg_ui_key(u,1000);
        if(k==TG_UI_BACK||k==TG_UI_EXIT) break;
        if(k==TG_UI_UP||k==TG_UI_DOWN){row=(row+(k==TG_UI_UP?3:1))%4;idle=0;}
        else if(k==TG_UI_OK){
            if (row==2&&!available) continue;
            if (row==1&&hd){tg_ui_dialog(u,"HDZero active","Exit with BACK before starting Analog.","Close","Back",0);break;}
            action=row;break;
        } else idle++;
    }
    tg_ui_close(u);
    if(action<=0) return 0;
    char path[TG_REQUEST_PATH];
    return tg_request_put(TG_PATH_RUN "/" TG_FILE_LAUNCH,"video",target[action],strlen(target[action]),path,sizeof path)!=0;
}

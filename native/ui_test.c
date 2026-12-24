/* The real bridge, with only firmware functions stubbed. */
#define BREAD_UI_FIXTURE
#include "ui.c"
#include <assert.h>

static uint32_t top=GAME;
static unsigned inserts,removes,labels,cursors,clears,value_flags;
static size_t last_cursor;
static const char *field_value="newer draft";
static char status_text[512];
#define NOOP(name,args) int name args {assert(!"unexpected SDK call");return -1;}
NOOP(bread_app_home,(BreadApp *a))
NOOP(bread_app_rows,(BreadApp *a,uint32_t s,const BrtRow *r,size_t n))
NOOP(bread_app_push,(BreadApp *a,uint32_t s,unsigned f))
NOOP(bread_app_pop,(BreadApp *a,uint32_t s))
NOOP(bread_app_add_status,(BreadApp *a,uint32_t s,uint32_t i,const char *t,unsigned f))
NOOP(bread_app_add_text,(BreadApp *a,uint32_t s,uint32_t i,const char *l,const char *v,unsigned f))
NOOP(bread_app_message,(BreadApp *a,uint32_t s,const char *t,unsigned m,int f))
NOOP(bread_app_ask,(BreadApp *a,uint32_t s,const char *q,const char *y,const char *n,int f))
NOOP(bread_app_ask_choice,(BreadApp *a,uint32_t s,const BrtRow *r,size_t n,size_t i))
int bread_app_value(BreadApp *a,uint32_t s,const char *l,const char *v,const char *y,const char *n,unsigned f) {
    assert(s==CREDENTIAL&&!strcmp(l,"Credential")&&!*v);value_flags=f;return 0;
}
int bread_app_value_text(BreadApp *a,uint32_t s,char *b,size_t n) {
    assert(s==CREDENTIAL);return snprintf(b,n,"test-credential");
}
uint32_t bread_app_top(BreadApp *a){return top;}
int bread_app_state(BreadApp *a,BrtState *s){*s=(BrtState){.focused=1,.current=top};return 0;}
int bread_app_insert_row(BreadApp *a,uint32_t s,size_t i,uint32_t r,const char *t){assert(s==GAME&&i>=BASE);inserts++;return 0;}
int bread_app_remove_row(BreadApp *a,uint32_t s,size_t i){assert(s==GAME&&i>=BASE);removes++;return 0;}
int bread_app_label(BreadApp *a,uint32_t s,size_t i,const char *t){assert(s==GAME&&i>=BASE);labels++;return 0;}
int bread_app_cursor(BreadApp *a,uint32_t s,size_t i){assert(s==GAME);cursors++;last_cursor=i;return 0;}
int bread_app_set_status(BreadApp *a,uint32_t s,uint32_t i,const char *t,int announce){assert(s==GAME&&i==STATUS&&!announce);snprintf(status_text,sizeof status_text,"%s",t);return 0;}
int bread_app_text_value(BreadApp *a,uint32_t s,uint32_t i,char *b,size_t n){assert(s==GAME&&i==FIELD);return snprintf(b,n,"%s",field_value);}
int bread_app_set_text(BreadApp *a,uint32_t s,uint32_t i,const char *t){assert(s==GAME&&i==FIELD&&!*t);clears++;return 0;}
static void cmd(const char *s){char b[128];assert(snprintf(b,sizeof b,"%s",s)<(int)sizeof b);assert(command(b)==0);assert(paint(jump_requested)==0);}
int main(void){
 game_open=1;
 cmd("value 15 43726564656e7469616c -");assert(value_flags==BRT_TEXT_SILENT);
 deliver((BreadEvent){BREAD_EVENT_ANSWERED,CREDENTIAL,0,1});
 cmd("status 2 5265616479");
 cmd("snapshot 0 1000 4f6c64 1001 50617274");assert(inserts==2&&!cursors&&!labels);
 deliver((BreadEvent){BREAD_EVENT_FOCUSED,GAME,1000,BASE});
 cmd("snapshot 0 1000 4f6c64 1001 50617274 1002 4e6577");assert(inserts==3&&!cursors&&!removes);
 cmd("snapshot 0 1001 50617274 1002 4e6577");assert(!removes&&!cursors&&strstr(status_text,"Jump to latest"));
 deliver((BreadEvent){BREAD_EVENT_FOCUSED,GAME,1001,BASE+1});assert(paint(0)==0&&removes==1&&!cursors);
 cmd("snapshot 0 1001 5061727469616c 1002 4e6577");assert(!labels);
 cmd("snapshot 1 1001 5061727469616c 1002 4e6577");assert(labels==1&&cursors==2&&last_cursor==BASE+1);
 deliver((BreadEvent){BREAD_EVENT_FOCUSED,GAME,FIELD,BASE+2});
 cmd("snapshot 0 1002 4e6577 1003 4d6f7265");assert(removes==2&&inserts==4&&cursors==2&&!clears);
 cmd("clear 2 6f6c64");assert(!clears);
 field_value="old";cmd("clear 2 6f6c64");assert(clears==1);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,FIELD,0});
 puts("Native bridge: pan anchor, jump, composer, and silent prompt assertions passed");return 0;
}

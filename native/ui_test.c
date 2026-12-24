/* The real bridge, with only firmware functions stubbed. */
#define BREAD_UI_FIXTURE
#include "ui.c"
#include <assert.h>

static uint32_t top=GAME;
static unsigned inserts,removes,labels,cursors,clears,value_flags,status_updates;
static size_t last_cursor,row_count;
static uint32_t rows[BASE+ROW_LIMIT+1];
static const char *field_value="newer draft";
static char status_text[512],field_text[INPUT_BYTES+1];
static int key_collision,key_error;
static uint32_t registered[2];
static size_t registered_count;
static unsigned menus;
#define NOOP(name,args) int name args {assert(!"unexpected SDK call");return -1;}
NOOP(bread_app_home,(BreadApp *a))
NOOP(bread_app_rows,(BreadApp *a,uint32_t s,const BrtRow *r,size_t n))
NOOP(bread_app_pop,(BreadApp *a,uint32_t s))
NOOP(bread_app_message,(BreadApp *a,uint32_t s,const char *t,unsigned m,int f))
NOOP(bread_app_ask,(BreadApp *a,uint32_t s,const char *q,const char *y,const char *n,int f))
int bread_app_ask_choice(BreadApp *a,uint32_t s,const BrtRow *r,size_t n,size_t i){
    assert(s==17&&n==3&&i==0);
    assert(r[0].id==10&&!strcmp(r[0].label,"Previous command block"));
    assert(r[1].id==11&&!strcmp(r[1].label,"Next command block"));
    assert(r[2].id==JUMP&&!strcmp(r[2].label,"Jump to latest"));
    menus++;top=s;return 0;
}
int bread_app_key_command(BreadApp *a,uint32_t code,const char *context,char *out,size_t size){
    assert(code==0xF806||code==0xF830);
    if(key_error&&code==0xF830)return -1;
    if(key_collision&&code==0xF806&&!strcmp(context,"Container")){
        snprintf(out,size,"NativeAction");return 1;
    }
    return 0;
}
int bread_app_keys(BreadApp *a,uint32_t s,const uint32_t *keys,size_t n,unsigned flags){
    assert(s==GAME&&n<=2&&!flags);
    registered_count=n;memcpy(registered,keys,n*sizeof *keys);return 0;
}
int bread_app_value(BreadApp *a,uint32_t s,const char *l,const char *v,const char *y,const char *n,unsigned f) {
    assert(s==CREDENTIAL&&!strcmp(l,"Credential")&&!*v);value_flags=f;return 0;
}
int bread_app_value_text(BreadApp *a,uint32_t s,char *b,size_t n) {
    assert(s==CREDENTIAL);return snprintf(b,n,"test-credential");
}
uint32_t bread_app_top(BreadApp *a){return top;}
int bread_app_state(BreadApp *a,BrtState *s){*s=(BrtState){.focused=1,.current=top};return 0;}
int bread_app_push(BreadApp *a,uint32_t s,unsigned f){assert(s==GAME&&f==BREAD_SCREEN_MANUAL_BACK&&!row_count);return 0;}
int bread_app_add_status(BreadApp *a,uint32_t s,uint32_t i,const char *t,unsigned f){assert(s==GAME&&i==STATUS&&!row_count);rows[row_count++]=i;return 0;}
int bread_app_add_text(BreadApp *a,uint32_t s,uint32_t i,const char *l,const char *v,unsigned f){
    assert(s==GAME&&i==FIELD&&row_count==BASE&&!strcmp(l,"Command")&&!*v&&!f);rows[row_count++]=i;return 0;
}
int bread_app_insert_row(BreadApp *a,uint32_t s,size_t i,uint32_t r,const char *t){
    assert(s==GAME&&i<=row_count&&row_count<sizeof rows/sizeof *rows);
    memmove(rows+i+1,rows+i,(row_count-i)*sizeof *rows);rows[i]=r;row_count++;
    if(r>=FIRST_LINE)inserts++;
    return 0;
}
int bread_app_remove_row(BreadApp *a,uint32_t s,size_t i){
    assert(s==GAME&&i>=BASE&&i+1<row_count);
    row_count--;memmove(rows+i,rows+i+1,(row_count-i)*sizeof *rows);removes++;return 0;
}
int bread_app_label(BreadApp *a,uint32_t s,size_t i,const char *t){assert(s==GAME&&i>=BASE);labels++;return 0;}
int bread_app_cursor(BreadApp *a,uint32_t s,size_t i){assert(s==GAME&&i<row_count);cursors++;last_cursor=i;return 0;}
int bread_app_set_status(BreadApp *a,uint32_t s,uint32_t i,const char *t,int announce){assert(s==GAME&&i==STATUS&&!announce);status_updates++;snprintf(status_text,sizeof status_text,"%s",t);return 0;}
int bread_app_text_value(BreadApp *a,uint32_t s,uint32_t i,char *b,size_t n){assert(s==GAME&&i==FIELD);return snprintf(b,n,"%s",field_value);}
int bread_app_set_text(BreadApp *a,uint32_t s,uint32_t i,const char *t){
    assert(s==GAME&&i==FIELD&&strlen(t)<sizeof field_text);
    strcpy(field_text,t);field_value=field_text;if(!*t)clears++;return 0;
}
static void cmd(const char *s){char b[128];assert(snprintf(b,sizeof b,"%s",s)<(int)sizeof b);assert(command(b)==0);assert(paint()==0);}
int main(void){
 cmd("game 2 0");assert(rows[row_count-1]==FIELD&&!cursors);
 assert(registered_count==2&&registered[0]==0xF806&&registered[1]==0xF830);
 cmd("value 15 43726564656e7469616c -");assert(value_flags==BRT_TEXT_SILENT);
 deliver((BreadEvent){BREAD_EVENT_ANSWERED,CREDENTIAL,0,1});
 cmd("status 2 5265616479");
 cmd("snapshot 0 1000 4f6c64 1001 50617274");assert(inserts==2&&!cursors&&!labels);
 deliver((BreadEvent){BREAD_EVENT_FOCUSED,GAME,1000,BASE});
 cmd("snapshot 0 1000 4f6c64 1001 50617274 1002 4e6577");assert(inserts==3&&!cursors&&!removes);
 cmd("snapshot 0 1001 50617274 1002 4e6577");assert(!removes&&!cursors&&strstr(status_text,"Jump to latest"));
 deliver((BreadEvent){BREAD_EVENT_FOCUSED,GAME,1001,BASE+1});assert(paint()==0&&removes==1&&!cursors);
 cmd("snapshot 0 1001 5061727469616c 1002 4e6577");assert(!labels);
 cmd("snapshot 1 1001 5061727469616c 1002 4e6577");assert(labels==1&&cursors==2&&last_cursor==BASE+1);
 deliver((BreadEvent){BREAD_EVENT_FOCUSED,GAME,FIELD,BASE+2});
 cmd("snapshot 0 1002 4e6577 1003 4d6f7265");assert(removes==2&&inserts==4&&cursors==2&&!clears);
 assert(rows[row_count-1]==FIELD&&anchor==FIELD);
 unsigned before_status=status_updates,before_cursor=cursors;
 field_value=" look ";
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,FIELD,0});
 assert(!strcmp(field_value," look ")&&clears==0);
 cmd("clear 2 206c6f6f6b20");assert(clears==1&&!*field_value);
 // A late completion is not a refocus, and cannot clear a different committed draft.
 field_value="newer draft";
 cmd("clear 2 206c6f6f6b20");
 assert(clears==1&&!strcmp(field_value,"newer draft")&&anchor==FIELD);
 deliver((BreadEvent){BREAD_EVENT_FOCUSED,GAME,1003,BASE+1});
 cmd("clear 2 206c6f6f6b20");
 assert(clears==1&&!strcmp(field_value,"newer draft")&&anchor==1003);
 assert(status_updates==before_status&&cursors==before_cursor);
 // Exercise the same Previous/Next frames as the Go loopback history test.
 assert(rows[5]==6&&rows[6]==7);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,rows[5],0});
 cmd("recall 2 736179206869");
 assert(!strcmp(field_value,"say hi")&&rows[last_cursor]==FIELD&&anchor==FIELD&&cursors==++before_cursor);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,rows[5],0});
 cmd("recall 2 6c6f6f6b");
 assert(!strcmp(field_value,"look")&&rows[last_cursor]==FIELD&&anchor==FIELD&&cursors==++before_cursor);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,rows[6],0});
 cmd("recall 2 736179206869");
 assert(!strcmp(field_value,"say hi")&&rows[last_cursor]==FIELD&&anchor==FIELD&&cursors==++before_cursor);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,rows[6],0});
 cmd("recall 2 -");
 assert(!*field_value&&rows[last_cursor]==FIELD&&anchor==FIELD&&cursors==++before_cursor);
 assert(status_updates==before_status);

 // A chord names the physically focused row, including a non-editing Command.
 deliver((BreadEvent){BREAD_EVENT_KEY,GAME,FIELD,0xF806});
 cmd("snapshot 1004 1003 4d6f7265 1004 5374617274 1005 4e6577");
 assert(rows[last_cursor]==1004&&anchor==1004&&cursors==++before_cursor);
 cmd("snapshot 0 1004 5374617274 1005 4e6577 1006 5461696c");
 assert(rows[BASE]==1004&&anchor==1004&&cursors==before_cursor);
 deliver((BreadEvent){BREAD_EVENT_KEY,GAME,1004,0xF830});
 field_value="keep draft";
 cmd("snapshot 9 1005 4e6577 1006 5461696c");
 assert(rows[last_cursor]==FIELD&&anchor==FIELD&&!strcmp(field_value,"keep draft"));
 before_cursor=cursors;

 // Menu navigation uses the origin captured when it opened, not a menu row.
 deliver((BreadEvent){BREAD_EVENT_MENU,GAME,1005,0});assert(menus==1&&top==17);
 deliver((BreadEvent){BREAD_EVENT_KEY,17,10,0xF806});
 top=GAME;deliver((BreadEvent){BREAD_EVENT_ANSWERED,17,10,0});
 cmd("snapshot 1005 1005 4e6577 1006 5461696c");
 assert(rows[last_cursor]==1005&&anchor==1005&&cursors==++before_cursor);
 deliver((BreadEvent){BREAD_EVENT_MENU,GAME,1005,0});assert(menus==2);
 top=GAME;deliver((BreadEvent){BREAD_EVENT_ANSWERED,17,JUMP,2});
 cmd("snapshot 1 1005 4e6577 1006 5461696c");
 assert(rows[last_cursor]==1006&&anchor==1006);

 // A bound or unknown native key is never taken, but the menu still works.
 key_collision=1;key_error=1;row_count=0;
 cmd("game 2 0");assert(registered_count==0);
 deliver((BreadEvent){BREAD_EVENT_MENU,GAME,FIELD,0});assert(menus==3);
 top=GAME;deliver((BreadEvent){BREAD_EVENT_CLOSED,17,0,0});
 puts("Native bridge: pan anchor, block navigation, menu, composer, and silent prompt assertions passed");return 0;
}

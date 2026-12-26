/* The real bridge, with only firmware functions stubbed. */
#define BREAD_UI_FIXTURE
#include "ui.c"
#include <assert.h>

static uint32_t top=GAME;
static unsigned inserts,removes,labels,cursors,clears,status_updates;
static size_t last_cursor,row_count;
static uint32_t rows[BASE+ROW_LIMIT+1];
static char row_text[BASE+ROW_LIMIT+1][ROW_BYTES+1];
static const char *field_value="newer draft";
static char status_text[512],field_text[INPUT_BYTES+1];
static int key_collision,key_error,history_collision,history_error;
static uint32_t registered[4];
static size_t registered_count;
static unsigned menus;
static uint32_t physical_row=STATUS;
static unsigned composer_reindexes;
static unsigned focused_relabels;
static const char *active_draft;
static uint32_t root_ids[4];
static char root_labels[4][ROW_BYTES+1],root_display[ROW_BYTES+1];
static size_t root_count,root_cursor;
static unsigned root_displays,root_cursor_writes;
static int root_visible;
static unsigned homes;
static uint32_t details_back_row;

/* The pinned SDK's setIndex is not a draw. rebuild_rows and set_cursor_now
   call displayCurrentItem only if the root is visible; the firmware also
   calls it on resume. An empty root can present the application title. */
static void root_draw(void){
    const char *label=root_count?root_labels[root_cursor]:"Bread MUD";
    snprintf(root_display,sizeof root_display,"%s",label);
    root_displays++;
}

#define NOOP(name,args) int name args {assert(!"unexpected SDK call");return -1;}
int bread_app_home(BreadApp *a){
    assert(top==ROOT&&root_visible);
    homes++;
    root_visible=0; /* SDK requests activity 0 and waits for native pause. */
    return 1;
}
int bread_app_rows(BreadApp *a,uint32_t s,const BrtRow *r,size_t n){
    if(s==DETAILS){
        assert(top==DETAILS&&n==5);
        assert(!strcmp(r[n-1].label,"Back"));
        details_back_row=r[n-1].id;
        return 0;
    }
    assert(s==ROOT&&n<=sizeof root_ids/sizeof *root_ids);
    for(size_t i=0;i<n;i++){
        root_ids[i]=r[i].id;
        snprintf(root_labels[i],sizeof root_labels[i],"%s",r[i].label);
    }
    root_count=n;
    if(root_count&&root_cursor>=root_count)root_cursor=root_count-1;
    if(root_count&&root_visible)root_draw();
    return 0;
}
int bread_app_pop(BreadApp *a,uint32_t s){assert(top==DETAILS&&s==DETAILS);top=ROOT;root_draw();return 0;}
NOOP(bread_app_message,(BreadApp *a,uint32_t s,const char *t,unsigned m,int f))
NOOP(bread_app_ask,(BreadApp *a,uint32_t s,const char *q,const char *y,const char *n,int f))
int bread_app_ask_choice(BreadApp *a,uint32_t s,const BrtRow *r,size_t n,size_t i){
    if(s==TLS){
        assert(n==4&&i<2&&r[0].id==1&&!strcmp(r[0].label,"Plain Telnet (not encrypted)"));
        assert(r[1].id==2&&!strcmp(r[1].label,"Direct TLS (verify certificate)"));
        assert(r[2].id==3&&!strcmp(r[2].label,"Cancel"));
        assert(r[3].id==4&&!strcmp(r[3].label,"Back"));
        top=s;return 0;
    }
    assert(s==17&&n==3&&i==0);
    assert(r[0].id==10&&!strcmp(r[0].label,"Previous command block"));
    assert(r[1].id==11&&!strcmp(r[1].label,"Next command block"));
    assert(r[2].id==12&&!strcmp(r[2].label,"Back"));
    menus++;top=s;return 0;
}
int bread_app_key_command(BreadApp *a,uint32_t code,const char *context,char *out,size_t size){
    assert(code==0xF806||code==0xF830||code==0xF805||code==0xF828);
    if(key_error&&code==0xF830)return -1;
    if(history_error&&code==0xF828&&!strcmp(context,"PlatformBaseApp"))return -1;
    if((key_collision&&code==0xF806&&!strcmp(context,"Container"))||
       (history_collision&&code==0xF805&&!strcmp(context,"EditPrompt"))){
        snprintf(out,size,"NativeAction");return 1;
    }
    return 0;
}
int bread_app_keys(BreadApp *a,uint32_t s,const uint32_t *keys,size_t n,unsigned flags){
    assert(s==GAME&&n<=sizeof registered/sizeof *registered&&!flags);
    registered_count=n;memcpy(registered,keys,n*sizeof *keys);return 0;
}
NOOP(bread_app_value,(BreadApp *a,uint32_t s,const char *l,const char *v,const char *y,const char *n,unsigned f))
NOOP(bread_app_value_text,(BreadApp *a,uint32_t s,char *b,size_t n))
uint32_t bread_app_top(BreadApp *a){return top;}
int bread_app_state(BreadApp *a,BrtState *s){*s=(BrtState){.focused=1,.current=top};return 0;}
int bread_app_push(BreadApp *a,uint32_t s,unsigned f){
    assert(f==BREAD_SCREEN_MANUAL_BACK);
    if(s==DETAILS){assert(top==ROOT&&root_visible);top=DETAILS;return 0;}
    assert(s==GAME&&!row_count);return 0;
}
int bread_app_add_status(BreadApp *a,uint32_t s,uint32_t i,const char *t,unsigned f){assert(s==GAME&&i==STATUS&&!row_count);rows[row_count++]=i;return 0;}
int bread_app_add_text(BreadApp *a,uint32_t s,uint32_t i,const char *l,const char *v,unsigned f){
    assert(s==GAME&&i==FIELD&&!strcmp(l,"Command")&&!*v&&!f);rows[row_count++]=i;return 0;
}
int bread_app_insert_row(BreadApp *a,uint32_t s,size_t i,uint32_t r,const char *t){
    assert(s==GAME&&i<=row_count&&row_count<sizeof rows/sizeof *rows);
    if(r<FIRST_LINE){
        assert(r!=2&&"obsolete Jump to latest row");
        assert(r!=5&&"obsolete Send credential row");
    }
    /* NativeRuntime's addPrompt can redraw the row taking the old index before
       keep_focus reindexes a focused composer. */
    if(physical_row==FIELD&&i<row_count)composer_reindexes++;
    memmove(row_text+i+1,row_text+i,(row_count-i)*sizeof *row_text);
    snprintf(row_text[i],sizeof row_text[i],"%s",t);
    memmove(rows+i+1,rows+i,(row_count-i)*sizeof *rows);rows[i]=r;row_count++;
    if(r>=FIRST_LINE)inserts++;
    return 0;
}
int bread_app_remove_row(BreadApp *a,uint32_t s,size_t i){
    assert(s==GAME&&i>=BASE&&i+1<row_count);
    assert(rows[i]!=physical_row&&"SDK would replace the focused row");
    if(physical_row==FIELD)composer_reindexes++;
    row_count--;memmove(rows+i,rows+i+1,(row_count-i)*sizeof *rows);
    memmove(row_text+i,row_text+i+1,(row_count-i)*sizeof *row_text);removes++;return 0;
}
int bread_app_label(BreadApp *a,uint32_t s,size_t i,const char *t){
    assert(s==GAME&&i>=BASE&&i<row_count);if(rows[i]==physical_row)focused_relabels++;
    snprintf(row_text[i],sizeof row_text[i],"%s",t);labels++;return 0;
}
int bread_app_cursor(BreadApp *a,uint32_t s,size_t i){
    if(s==ROOT){
        assert(i<root_count);root_cursor=i;root_cursor_writes++;
        if(root_visible)root_draw();
        return 0;
    }
    assert(s==GAME&&i<row_count);cursors++;last_cursor=i;physical_row=rows[i];return 0;
}
int bread_app_set_status(BreadApp *a,uint32_t s,uint32_t i,const char *t,int announce){assert(s==GAME&&i==STATUS&&!announce);status_updates++;snprintf(status_text,sizeof status_text,"%s",t);return 0;}
int bread_app_text_value(BreadApp *a,uint32_t s,uint32_t i,char *b,size_t n){assert(s==GAME&&i==FIELD);return snprintf(b,n,"%s",field_value);}
int bread_app_set_text(BreadApp *a,uint32_t s,uint32_t i,const char *t){
    assert(s==GAME&&i==FIELD&&strlen(t)<sizeof field_text);
    /* SDK changes only the committed value when an active edit differs. */
    assert(!active_draft||strcmp(active_draft,field_value));
    strcpy(field_text,t);field_value=field_text;if(!*t)clears++;return 0;
}
static void cmd(const char *s){char b[IPC_LIMIT];assert(snprintf(b,sizeof b,"%s",s)<(int)sizeof b);assert(command(b)>=0);assert(paint()==0);}
static void firmware_focus(uint32_t row, int index){
    assert(index>=0&&rows[index]==row);physical_row=row;
    deliver((BreadEvent){BREAD_EVENT_FOCUSED,GAME,row,index});
}
static size_t physical_index(void){
    size_t i=0;while(i<row_count&&rows[i]!=physical_row)i++;
    assert(i<row_count);return i;
}
static size_t firmware_up(uint32_t code){
    /* SDK does not emit KEY for uncaptured Space+dot 1. The firmware follows
       Container.PrevLine and displays its destination before FOCUSED. */
    assert(code==0xF801);
    for(size_t i=0;i<registered_count;i++)assert(registered[i]!=code);
    size_t from=physical_index();assert(from>0);
    firmware_focus(rows[from-1],(int)from-1);
    return from-1;
}
static void test_ordinary_up(int full){
    cmd("game 2 0");
    char old[2048]="snapshot 0", next[2048]="snapshot 0";
    unsigned first=1000, end=first+(full?ROW_LIMIT:2);
    for(unsigned id=first;id<end;id++){
        snprintf(old+strlen(old),sizeof old-strlen(old)," %u 4f6c64",id);
        if(!full||id>=first+2)snprintf(next+strlen(next),sizeof next-strlen(next)," %u 4f6c64",id);
    }
    snprintf(next+strlen(next),sizeof next-strlen(next)," %u 53656e74 %u 5265706c79",end,end+1);
    cmd(old);
    firmware_focus(FIELD,(int)row_count-1);
    unsigned before_cursor=cursors,before_status=status_updates,before_reindex=composer_reindexes;
    field_value="look";
    deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,FIELD,0});
    assert(finish_events()==0);
    active_draft="newer draft"; /* Re-enter edit and type before the write completes. */
    cmd("clear 2 6c6f6f6b");
    cmd(next);
    assert(physical_row==FIELD&&cursors==before_cursor&&status_updates==before_status);
    assert(composer_reindexes==before_reindex&&!strcmp(active_draft,"newer draft"));
    field_value=active_draft;active_draft=NULL; /* Native leave-edit keeps the draft. */
    size_t read=firmware_up(0xF801);
    assert(!strcmp(row_text[read],"Reply")&&"ordinary Up displayed the pre-send transcript tail");
    assert(finish_events()==0&&physical_index()==row_count-2);
    read=firmware_up(0xF801);
    assert(!strcmp(row_text[read],"Sent")&&finish_events()==0);
    assert(cursors==before_cursor&&status_updates==before_status&&!strcmp(field_value,"newer draft"));
    assert(row_count==BASE+(full?ROW_LIMIT:4)+1);
    for(size_t i=BASE;i<row_count-2;i++)assert(rows[i]==first+(full?2:0)+i-BASE);
}
static void test_enter_and_async_output(int wraps){
    cmd("game 2 0");
    cmd("status 2 436f6e6e65637465642c206e6f7420656e63727970746564");
    firmware_focus(FIELD,(int)row_count-1);
    field_value="look";
    /* NativeRuntime reports activation before stock validation, then hands
       out the settled batch, including a focus event if stock wraps to row 0. */
    deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,FIELD,0});
    if(wraps)firmware_focus(STATUS,0);
    assert(finish_events()==0);
    assert(physical_row==FIELD&&"stock Enter wrapped from Command to Connected");
    unsigned after_enter=cursors;
    assert(after_enter==(unsigned)wraps);
    cmd("clear 2 6c6f6f6b");
    cmd("snapshot 0 1000 53656e743a206c6f6f6b");
    cmd("snapshot 0 1000 53656e743a206c6f6f6b 1001 5265706c79");
    assert(physical_row==FIELD&&cursors==after_enter&&!composer_reindexes);
    assert(!strcmp(row_text[row_count-2],"Reply"));
    firmware_focus(STATUS,0);
    assert(paint()==0&&row_count==BASE+3&&physical_row==STATUS);

    /* Later motion in the same drain wins (FOCUSED may be coalesced), and a
       delayed clear for this send must not re-focus or erase a later draft. */
    firmware_focus(FIELD,BASE+2);
    field_value="look";
    deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,FIELD,0});
    uint32_t tail_row=rows[BASE+1];
    firmware_focus(tail_row,BASE+1);
    assert(finish_events()==0&&physical_row==tail_row&&cursors==after_enter);
    field_value="newer draft";
    cmd("clear 2 6c6f6f6b");
    unsigned relabels=focused_relabels;
    /* Same-ID streaming update and new row both wait while tail is being read. */
    cmd("snapshot 0 1000 53656e743a206c6f6f6b 1001 5265706c7920636f6e74696e756564");
    assert(!strcmp(row_text[BASE+1],"Reply"));
    cmd("snapshot 0 1000 53656e743a206c6f6f6b 1001 5265706c79 1002 4c617465");
    assert(physical_row==tail_row&&cursors==after_enter&&focused_relabels==relabels&&!strcmp(field_value,"newer draft"));
    assert(firmware_up(0xF801)==BASE&&finish_events()==0&&physical_row==1000);
    assert(!strcmp(row_text[row_count-2],"Late")&&cursors==after_enter);
}
static void root_resume(void){root_visible=1;root_draw();}
static void root_down(void){
    assert(root_visible&&root_cursor+1<root_count);
    root_cursor++;root_draw();
    deliver((BreadEvent){BREAD_EVENT_FOCUSED,ROOT,root_ids[root_cursor],(int)root_cursor});
}
static void test_initial_root_presentation(int saved,int resume_first){
    top=ROOT;
    root_count=root_cursor=root_displays=root_cursor_writes=0;
    root_display[0]=0;root_visible=0;
    if(resume_first){
        root_resume();
        assert(!strcmp(root_display,"Bread MUD")&&root_displays==1);
    }
    cmd(saved?"rows 0 100 4669727374 101 5365636f6e64 1 41646420776f726c64 2 436c6f7365"
             :"rows 0 1 41646420776f726c64 2 436c6f7365");
    cmd("cursor 0 0");
    assert(root_ids[root_cursor]==(saved?100u:1u)&&top==ROOT);
    if(!resume_first){
        assert(root_displays==0&&!*root_display);
        root_resume();
        assert(root_displays==1);
    }
    /* No key or activation required to replace the title. */
    assert(!strcmp(root_display,saved?"First":"Add world"));
    root_visible=0;root_resume(); /* Ordinary reopen, same initial row. */
    assert(!strcmp(root_display,saved?"First":"Add world"));
    root_down(); /* Explicit later navigation is a separate firmware draw. */
    assert(!strcmp(root_display,saved?"Second":"Close"));
    unsigned draws=root_displays;
    for(int i=0;i<4;i++)assert(finish_events()==0);
    assert(root_cursor==1&&root_cursor_writes==1&&root_displays==draws);
    root_visible=0;root_resume();
    assert(!strcmp(root_display,saved?"Second":"Close"));
    top=GAME;
}
static void test_transport_choices(void){
    for(uint32_t from=ROOT;from<=DETAILS;from++){
        top=from;
        cmd(from==ROOT?"tls 13 0":"tls 13 1");
        assert(top==TLS);
        top=from;deliver((BreadEvent){BREAD_EVENT_ANSWERED,TLS,3,2});
        cmd(from==ROOT?"tls 13 0":"tls 13 1");
        top=from;deliver((BreadEvent){BREAD_EVENT_ANSWERED,TLS,4,3});
        cmd(from==ROOT?"tls 13 0":"tls 13 1");
        top=from;deliver((BreadEvent){BREAD_EVENT_CLOSED,TLS,0,0});
    }
    top=GAME;
}
static void read_cmd(const char *want){
    char frame[IPC_LIMIT];
    assert(fgets(frame,sizeof frame,stdin));
    frame[strcspn(frame,"\r\n")]=0;
    size_t n=strlen(want);
    assert(n&&(want[n-1]==' '?!strncmp(frame,want,n):!strcmp(frame,want)));
    cmd(frame);
}
static void navigation_roundtrip(void){
    top=ROOT;
    read_cmd("rows 0 ");read_cmd("cursor 0 0");
    root_resume();
    assert(root_count==3&&!strcmp(root_display,"Saved")&&!strcmp(root_labels[2],"Close"));
    for(int native_back=0;native_back<=1;native_back++){
        deliver((BreadEvent){BREAD_EVENT_ACTIVATED,ROOT,root_ids[root_cursor],0});
        read_cmd("push 1 0");read_cmd("rows 1 ");
        assert(top==DETAILS&&details_back_row!=0);
        deliver((BreadEvent){native_back?BREAD_EVENT_BACK:BREAD_EVENT_ACTIVATED,DETAILS,details_back_row,0});
        read_cmd("pop 1 0");
        assert(top==ROOT&&root_visible&&!homes&&!strcmp(root_display,"Saved"));
    }
    root_down();root_down();
    for(int native_exit=0;native_exit<=1;native_exit++){
        assert(!strcmp(root_display,"Close"));
        deliver((BreadEvent){native_exit?BREAD_EVENT_BACK:BREAD_EVENT_ACTIVATED,ROOT,root_ids[root_cursor],0});
        read_cmd("home 0");
        assert(!root_visible&&homes==(unsigned)native_exit+1&&top==ROOT);
        root_resume();
    }
    assert(root_cursor==2&&root_cursor_writes==1&&!strcmp(root_display,"Close"));
    fputs("navigation-fixture-passed\n",stderr);
}
static int firmware_chord(uint32_t code){
    /* The pinned SDK list hook captures only registered press codes, emits
       the native focused row, and bypasses an active editor. */
    if(top!=GAME||active_draft)return 0;
    for(size_t i=0;i<registered_count;i++)if(registered[i]==code){
        deliver((BreadEvent){BREAD_EVENT_KEY,GAME,physical_row,(int32_t)code});
        return 1;
    }
    return 0;
}
static void expect_recall(const char *text){
    char frame[256];
    assert(fgets(frame,sizeof frame,stdin));
    frame[strcspn(frame,"\r\n")]=0;
    assert(!strncmp(frame,"recall 2 ",9));
    cmd(frame);
    assert(!strcmp(field_value,text)&&physical_row==FIELD);
}
static void history_key_roundtrip(void){
    cmd("game 2 0");
    firmware_focus(FIELD,(int)field_index());
    assert(firmware_chord(0xF828)); // Next at the newest position changes nothing.
    active_draft="unsent edit";
    assert(!firmware_chord(0xF805)&&!firmware_chord(0xF828));
    assert(!strcmp(active_draft,"unsent edit")&&!strcmp(field_value,"newer draft"));
    active_draft=NULL;
    firmware_focus(TAIL,BASE);
    (void)firmware_chord(0xF805); // Outside Command never recalls history.
    firmware_focus(FIELD,(int)field_index());
    assert(firmware_chord(0xF805)); // Previous with no history also changes nothing.
    puts("history-fixture-ready");fflush(stdout);
    assert(firmware_chord(0xF805));expect_recall("say hi");
    assert(firmware_chord(0xF805));expect_recall("look");
    assert(firmware_chord(0xF828));expect_recall("say hi");
    assert(firmware_chord(0xF828));expect_recall("");
    assert(rows[BASE-3]==PREVIOUS&&rows[BASE-2]==NEXT);
    firmware_focus(PREVIOUS,BASE-3);
    deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,PREVIOUS,0});expect_recall("say hi");
    firmware_focus(NEXT,BASE-2);
    deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,NEXT,0});expect_recall("");
    assert(!status_updates&&clears==2&&!menus);
    row_count=0;history_collision=history_error=1;
    cmd("game 2 0");
    firmware_focus(FIELD,(int)field_index());
    assert(!firmware_chord(0xF805)&&!firmware_chord(0xF828));
    assert(registered_count==2&&registered[0]==0xF806&&registered[1]==0xF830);
    deliver((BreadEvent){BREAD_EVENT_MENU,GAME,FIELD,0});assert(menus==1&&top==NAV_MENU);
    puts("history-fixture-passed");
}
int main(int argc,char **argv){
 if(argc==2&&!strcmp(argv[1],"--history-keys")){history_key_roundtrip();return 0;}
 if(argc==2&&!strcmp(argv[1],"--navigation")){navigation_roundtrip();return 0;}
 for(int saved=0;saved<=1;saved++)
     for(int resume_first=0;resume_first<=1;resume_first++)
         test_initial_root_presentation(saved,resume_first);
 puts("Native bridge: saved/empty first display, cold focus order, reopen and explicit later navigation passed");
 test_transport_choices();
 test_ordinary_up(0);
 row_count=inserts=removes=labels=cursors=clears=status_updates=composer_reindexes=0;physical_row=STATUS;
 test_ordinary_up(1);
 row_count=inserts=removes=labels=cursors=clears=status_updates=composer_reindexes=0;physical_row=STATUS;
 test_enter_and_async_output(1);
 row_count=inserts=removes=labels=cursors=clears=status_updates=composer_reindexes=0;physical_row=STATUS;
 test_enter_and_async_output(0);
 row_count=inserts=removes=labels=cursors=clears=status_updates=composer_reindexes=0;physical_row=STATUS;
 cmd("game 2 0");assert(rows[row_count-1]==FIELD&&!cursors);
 assert(rows[BASE-1]==GAME_BACK&&!strcmp(row_text[BASE-1],"Back"));
 assert(registered_count==4&&registered[0]==0xF806&&registered[1]==0xF830&&registered[2]==0xF805&&registered[3]==0xF828);
 char old_prompt[]="value 15 54657374 -", old_target[]="snapshot 1";
 assert(command(old_prompt)<0&&command(old_target)<0);
 cmd("status 2 5265616479");
 cmd("snapshot 0 1000 4f6c64 1001 50617274");assert(inserts==1&&!cursors&&labels==1);
 firmware_focus(1000,BASE);
 cmd("snapshot 0 1000 4f6c64 1001 50617274 1002 4e6577");assert(inserts==2&&!cursors&&!removes);
 cmd("snapshot 0 1001 50617274 1002 4e6577");assert(!removes&&!cursors&&!strcmp(status_text,"Ready"));
 firmware_focus(1001,BASE+1);assert(paint()==0&&removes==1&&!cursors);
 cmd("snapshot 0 1001 5061727469616c 1002 4e6577");assert(labels==2);
 cmd("snapshot 1002 1001 5061727469616c 1002 4e6577");assert(labels==3&&cursors==2&&last_cursor==BASE+1);
 firmware_focus(FIELD,BASE+2);
 cmd("snapshot 0 1002 4e6577 1003 4d6f7265");assert(removes==1&&inserts==2&&cursors==2&&!clears);
 firmware_focus(STATUS,0);
 assert(finish_events()==0&&removes==2&&inserts==3&&cursors==2);
 firmware_focus(FIELD,BASE+2);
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
 firmware_focus(rows[BASE+1],BASE+1);
 cmd("clear 2 206c6f6f6b20");
 assert(clears==1&&!strcmp(field_value,"newer draft")&&anchor==1003);
 assert(status_updates==before_status&&cursors==before_cursor);
 // Exercise the same Previous/Next frames as the Go loopback history test.
 assert(rows[BASE-3]==PREVIOUS&&rows[BASE-2]==NEXT);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,PREVIOUS,0});
 cmd("recall 2 736179206869");
 assert(!strcmp(field_value,"say hi")&&rows[last_cursor]==FIELD&&anchor==FIELD&&cursors==++before_cursor);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,PREVIOUS,0});
 cmd("recall 2 6c6f6f6b");
 assert(!strcmp(field_value,"look")&&rows[last_cursor]==FIELD&&anchor==FIELD&&cursors==++before_cursor);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,NEXT,0});
 cmd("recall 2 736179206869");
 assert(!strcmp(field_value,"say hi")&&rows[last_cursor]==FIELD&&anchor==FIELD&&cursors==++before_cursor);
 deliver((BreadEvent){BREAD_EVENT_ACTIVATED,GAME,NEXT,0});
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
 firmware_focus(rows[row_count-2],(int)row_count-2);
 deliver((BreadEvent){BREAD_EVENT_KEY,GAME,physical_row,0xF806}); /* IPC origin is logical ID 1006. */
 deliver((BreadEvent){BREAD_EVENT_MENU,GAME,physical_row,0});assert(menus==1&&top==17&&menu_origin==1006);
 deliver((BreadEvent){BREAD_EVENT_KEY,17,10,0xF806});
 top=GAME;deliver((BreadEvent){BREAD_EVENT_ANSWERED,17,10,0});
 cmd("snapshot 1005 1005 4e6577 1006 5461696c");
 assert(rows[last_cursor]==1005&&anchor==1005&&cursors==++before_cursor);
 deliver((BreadEvent){BREAD_EVENT_MENU,GAME,1005,0});assert(menus==2);
 top=GAME;deliver((BreadEvent){BREAD_EVENT_ANSWERED,17,NAV_NEXT,1});
 cmd("snapshot 9 1005 4e6577 1006 5461696c");
 assert(rows[last_cursor]==FIELD&&anchor==FIELD);

 // A bound or unknown native key is never taken, but the menu still works.
 key_collision=1;key_error=1;history_collision=1;history_error=1;row_count=0;
 cmd("game 2 0");assert(registered_count==0);
 deliver((BreadEvent){BREAD_EVENT_MENU,GAME,FIELD,0});assert(menus==3);
 top=GAME;deliver((BreadEvent){BREAD_EVENT_CLOSED,17,0,0});
 deliver((BreadEvent){BREAD_EVENT_MENU,GAME,FIELD,0});assert(menus==4&&menu_origin==FIELD);
 before_cursor=cursors;
 /* AskChoice has already returned to Game before reporting the answer. */
 top=GAME;deliver((BreadEvent){BREAD_EVENT_ANSWERED,17,12,2});
 assert(top==GAME&&game_open&&!menu_origin&&physical_row==FIELD&&cursors==before_cursor);
 puts("Native bridge: ordinary Up at normal/full capacity, Enter, async output, draft, history, and block shortcuts/menu (including Back) passed");return 0;
}

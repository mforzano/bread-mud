#define _POSIX_C_SOURCE 200809L
#include "app.h"
#ifndef BREAD_UI_FIXTURE
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <unistd.h>
#endif
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define IPC_LIMIT (80u*1024u)
#define ROW_LIMIT 64
#define ROW_BYTES 480
#define INPUT_BYTES 4096

enum {ROOT=0, DETAILS=1, GAME=2, NAME=10, HOST=11, PORT=12, TLS=13, REMOVE=14, NOTICE=16, NAV_MENU=17};
enum {STATUS=1,DISCONNECT=3,RECONNECT=4,PREVIOUS=6,NEXT=7,GAME_BACK=8,FIELD=9,TAIL=12,FIRST_LINE=1000};
enum {NAV_PREVIOUS=10,NAV_NEXT=11,NAV_BACK=12};
static const BrtRow controls[]={
    {DISCONNECT,"Disconnect"},{RECONNECT,"Reconnect"},{PREVIOUS,"Previous command"},
    {NEXT,"Next command"},{GAME_BACK,"Back"}
};
enum {BASE=1+sizeof controls/sizeof *controls};
/* Bread SDK native_runtime.h: Space chord = 0xF800 | dots (dot n is bit n-1). */
enum {KEY_PREVIOUS_BLOCK=0xF806,KEY_NEXT_BLOCK=0xF830,KEY_PREVIOUS=0xF805,KEY_NEXT=0xF828};
struct line {uint32_t id;char text[ROW_BYTES+1];};
static BreadApp *app;
static struct line shown[ROW_LIMIT-1],tail,wanted[ROW_LIMIT];
static const struct line empty_tail={0,"No transcript yet"};
static size_t shown_n,wanted_n;
static uint32_t anchor,focus_requested,menu_origin;
static int game_open,waiting,command_committed;

static void wipe(char *p,size_t n){volatile char *q=p;while(n--)*q++=0;}
static void event(const char *tag,unsigned screen,unsigned row){printf("%s %u %u\n",tag,screen,row);fflush(stdout);}
static void send_value(const char *tag,unsigned screen,unsigned row,const char *s){
    printf("%s %u %u ",tag,screen,row);
    if(!*s)putchar('-');
    for(;*s;s++)printf("%02x",(unsigned)(unsigned char)*s);
    putchar('\n');fflush(stdout);
}
static char *token(char **rest){
    char *s=*rest;
    while(*s==' ')s++;
    if(!*s){*rest=s;return NULL;}
    char *end=s;while(*end&&*end!=' ')end++;
    if(*end)*end++=0;
    *rest=end;return s;
}
static int digit(char c){return c>='0'&&c<='9'?c-'0':c>='a'&&c<='f'?c-'a'+10:-1;}
static char *unhex(char *s){
    if(!s)return NULL;
    if(!strcmp(s,"-")){*s=0;return s;}
    size_t n=strlen(s);if(n%2)return NULL;
    for(size_t i=0;i<n;i+=2){int a=digit(s[i]),b=digit(s[i+1]);if(a<0||b<0||(!a&&!b))return NULL;s[i/2]=(char)(a*16+b);}
    s[n/2]=0;return s;
}
static int number(char *s,uint32_t *out){
    if(!s||!*s)return -1;
    uint32_t v=0;
    for(;*s;s++){
        if(*s<'0'||*s>'9'||v>(UINT32_MAX-(unsigned)(*s-'0'))/10)return -1;
        v=v*10+(unsigned)(*s-'0');
    }
    *out=v;return 0;
}
static int text_token(char **p,char **text){*text=unhex(token(p));return *text?0:-1;}
static int id_token(char **p,uint32_t *id){return number(token(p),id);}

/* The final transcript prompt is permanent; convert its native widget ID
   to the visible line ID for focus tracking and the Go block navigator. */
static uint32_t tail_id(void){return tail.id?tail.id:TAIL;}
static size_t field_index(void){return BASE+shown_n+1;}

static int paint(void){
    if(!game_open||!waiting)return 0;
    BrtState state;
    if(bread_app_state(app,&state)<0)return -1;
    if(!state.focused||state.current!=GAME||state.focus_transition||state.native_depth||bread_app_top(app)!=GAME)return 0;
    size_t history_n=wanted_n?wanted_n-1:0;
    const struct line *latest=wanted_n?&wanted[history_n]:&empty_tail;
    int relabel_tail=strcmp(tail.text,latest->text)!=0;
    int change_tail=tail.id!=latest->id||relabel_tail;
    uint32_t target=focus_requested;
    size_t target_index=0;
    if(target==FIELD){
        target_index=BASE+history_n+1;
    }else if(target>=FIRST_LINE){
        size_t k=0;while(k<wanted_n&&wanted[k].id!=target)k++;
        /* A passive snapshot can evict the destination while a dialog closes. */
        if(k==wanted_n)target=0;
        else target_index=BASE+k;
    }
    if(anchor==FIELD&&!target){
        /* Native Up lands on this real row before the SDK reports FOCUSED.
           Relabel it in place: unlike insert/remove above Command, the SDK's
           focus-gated label update cannot redraw the focused editor. Catch
           up the older rows only when the reader leaves Command. */
        if(relabel_tail&&bread_app_label(app,GAME,BASE+shown_n,latest->text)<0)return -1;
        tail=*latest;
        return 0;
    }
    int reading_tail=anchor==tail_id();
    if(reading_tail&&change_tail){
        if(!target)return 0;
        if(bread_app_cursor(app,GAME,0)<0)return -1;
    }else if(!reading_tail&&anchor>=FIRST_LINE){
        const char *before=NULL,*after=NULL;
        for(size_t i=0;i<shown_n;i++)if(shown[i].id==anchor)before=shown[i].text;
        for(size_t i=0;i<history_n;i++)if(wanted[i].id==anchor)after=wanted[i].text;
        if(before&&(!after||strcmp(before,after))){
            /* Do not delete/relabel a row currently being read or panned. */
            if(!target)return 0;
            if(bread_app_cursor(app,GAME,0)<0)return -1;
        }
    }
    size_t i=0,j=0,index=BASE;
    while(i<shown_n||j<history_n){
        if(i<shown_n&&(j==history_n||shown[i].id<wanted[j].id)){
            if(bread_app_remove_row(app,GAME,index)<0)return -1;
            i++;
        }else if(j<history_n&&(i==shown_n||wanted[j].id<shown[i].id)){
            if(bread_app_insert_row(app,GAME,index,wanted[j].id,wanted[j].text)<0)return -1;
            index++;j++;
        }else{
            if(strcmp(shown[i].text,wanted[j].text)&&bread_app_label(app,GAME,index,wanted[j].text)<0)return -1;
            index++;i++;j++;
        }
    }
    if(relabel_tail&&bread_app_label(app,GAME,BASE+history_n,latest->text)<0)return -1;
    tail=*latest;
    memcpy(shown,wanted,history_n*sizeof(*wanted));shown_n=history_n;waiting=0;focus_requested=0;

    if(target){
        anchor=target;
        return bread_app_cursor(app,GAME,target_index);
    }
    return 0;
}
static int snapshot(char *p,uint32_t target){
    if(!game_open||(target&&target!=FIELD&&target<FIRST_LINE))return -1;
    size_t n=0;uint32_t id=0,last=FIRST_LINE-1;
    while(*p){
        char *t;
        if(n==ROW_LIMIT||id_token(&p,&id)<0||id<=last||text_token(&p,&t)<0||strlen(t)>ROW_BYTES)return -1;
        wanted[n].id=id;memcpy(wanted[n].text,t,strlen(t)+1);n++;last=id;
    }
    wanted_n=n;waiting=1;
    if(target)focus_requested=target;
    /* Apply explicit block navigation before a later frame can supersede it. */
    return target?paint():0;
}
static void bind_game_keys(void){
    static const uint32_t candidates[]={KEY_PREVIOUS_BLOCK,KEY_NEXT_BLOCK,KEY_PREVIOUS,KEY_NEXT};
    static const char *const contexts[]={"PlatformBaseApp","BaseApp","baker","Container","Prompt","BasicAction","BaseBookshelf"};
    uint32_t keys[sizeof candidates/sizeof *candidates];size_t n=0;
    for(size_t i=0;i<sizeof candidates/sizeof *candidates;i++){
        size_t j=0;char binding[96];
        while(j<sizeof contexts/sizeof *contexts&&bread_app_key_command(app,candidates[i],contexts[j],binding,sizeof binding)==0)j++;
        /* Never take an existing native binding or one we cannot verify. */
        if(j<sizeof contexts/sizeof *contexts)continue;
        /* Command is a single-line EditPrompt, not MultilineEditPrompt or a
           content reader. Only the latter own these chords on the NLS.
           The SDK bypasses capture in active editing. */
        if((candidates[i]==KEY_PREVIOUS||candidates[i]==KEY_NEXT)&&
           bread_app_key_command(app,candidates[i],"EditPrompt",binding,sizeof binding)!=0)continue;
        keys[n++]=candidates[i];
    }
    /* The buttons and block menu stay available if the runtime refuses the keys. */
    (void)bread_app_keys(app,GAME,keys,n,0);
}
static int start_game(void){
    shown_n=wanted_n=0;tail=empty_tail;anchor=STATUS;focus_requested=menu_origin=0;waiting=command_committed=0;
    if(bread_app_push(app,GAME,BREAD_SCREEN_MANUAL_BACK)<0||bread_app_add_status(app,GAME,STATUS,"Connecting",0)<0)return -1;
    for(size_t i=0;i<BASE-1;i++)if(bread_app_insert_row(app,GAME,i+1,controls[i].id,controls[i].label)<0)return -1;
    if(bread_app_insert_row(app,GAME,BASE,TAIL,tail.text)<0)return -1;
    /* Keep Command last; there is no ordinary successor after validation. */
    if(bread_app_add_text(app,GAME,FIELD,"Command","",0)<0)return -1;
    bind_game_keys();
    game_open=1;return 0;
}
static int clear_field(const char *sent){
    char b[INPUT_BYTES+1]={0};int n=bread_app_text_value(app,GAME,FIELD,b,sizeof b),r=0;
    if(n>=0&&(size_t)n<sizeof b&&!strcmp(b,sent))r=bread_app_set_text(app,GAME,FIELD,"");
    wipe(b,sizeof b);return r;
}
static int command(char *p){
    char *op=token(&p),*text=NULL,*initial=NULL;uint32_t id,option;
    if(!op||id_token(&p,&id)<0)return -1;
    if(!strcmp(op,"snapshot"))return snapshot(p,id);
    /* Leave the activity resumable; the SDK handles the native pause. */
    if(!strcmp(op,"home")&&id==ROOT)return bread_app_home(app);
    if(!strcmp(op,"cursor")&&id==ROOT&&id_token(&p,&option)==0&&!option&&!*p)return bread_app_cursor(app,ROOT,0);
    if(!strcmp(op,"push")&&id==DETAILS)return bread_app_push(app,id,BREAD_SCREEN_MANUAL_BACK);
    if(!strcmp(op,"pop")&&(id==DETAILS||id==GAME)){
        int r=bread_app_pop(app,id);if(r>=0&&id==GAME)game_open=0;return r;
    }
    if(!strcmp(op,"game")&&id==GAME)return start_game();
    if(!strcmp(op,"rows")&&(id==ROOT||id==DETAILS)){
        BrtRow rows[34];size_t n=0;
        while(*p){uint32_t row;if(n==sizeof rows/sizeof *rows||id_token(&p,&row)<0||text_token(&p,&text)<0)return -1;rows[n++]=(BrtRow){row,text};}
        return bread_app_rows(app,id,rows,n);
    }
    if(!strcmp(op,"tls")&&id==TLS){
        const BrtRow rows[]={{1,"Plain Telnet (not encrypted)"},{2,"Direct TLS (verify certificate)"},{3,"Cancel"},{4,"Back"}};
        if(id_token(&p,&option)<0||option>1)return -1;
        if(bread_app_ask_choice(app,id,rows,sizeof rows/sizeof *rows,option)<0)event("error",id,0);
        return 0;
    }
    if(text_token(&p,&text)<0)return -1;
    if(!strcmp(op,"value")&&(id==NAME||id==HOST||id==PORT)){
        if(text_token(&p,&initial)<0)return -1;
        if(bread_app_value(app,id,text,initial,BREAD_TEXT_OK,BREAD_TEXT_CANCEL,0)<0)event("error",id,0);
        return 0;
    }
    if(!strcmp(op,"message")&&id==NOTICE)return bread_app_message(app,id,text,0,0);
    if(!strcmp(op,"ask")&&id==REMOVE)return bread_app_ask(app,id,text,"Remove world",BREAD_TEXT_CANCEL,0);
    if(id!=GAME||!game_open)return -1;
    if(!strcmp(op,"status")&&strlen(text)<384)return bread_app_set_status(app,GAME,STATUS,text,0);
    if(!strcmp(op,"clear"))return clear_field(text);
    if(!strcmp(op,"recall")){
        if(bread_app_set_text(app,GAME,FIELD,text)<0)return -1;
        anchor=FIELD;return bread_app_cursor(app,GAME,field_index());
    }
    return -1;
}
static void navigation_menu(uint32_t origin){
    static const BrtRow choices[]={{NAV_PREVIOUS,"Previous command block"},{NAV_NEXT,"Next command block"},{NAV_BACK,"Back"}};
    if(bread_app_top(app)!=GAME)return;
    menu_origin=origin;
    if(bread_app_ask_choice(app,NAV_MENU,choices,sizeof choices/sizeof *choices,0)<0)menu_origin=0;
}
static void navigate(unsigned action,uint32_t origin){
    if(action==NAV_PREVIOUS)event("previous-block",GAME,origin);
    else if(action==NAV_NEXT)event("next-block",GAME,origin);
}
static void deliver(BreadEvent e){
    if(e.kind!=BREAD_EVENT_FOCUSED)command_committed=0;
    if(e.screen==GAME&&e.row==TAIL){
        if(e.kind==BREAD_EVENT_ACTIVATED)return; /* Transcript prompts are read-only. */
        e.row=tail_id();
    }
    switch(e.kind){
    case BREAD_EVENT_FOCUSED:
        if(e.screen==GAME)anchor=e.row;
        if(e.screen!=GAME||e.row!=STATUS||e.value!=0)command_committed=0;
        break;
    case BREAD_EVENT_ACTIVATED:
        if(e.screen==GAME&&e.row==FIELD){
            command_committed=anchor==FIELD;
            char b[INPUT_BYTES+1]={0};int n=bread_app_text_value(app,GAME,FIELD,b,sizeof b);
            if(n>=0&&(size_t)n<sizeof b)send_value("commit",GAME,FIELD,b);
            else (void)bread_app_set_status(app,GAME,STATUS,"Command is too long; nothing sent",0);
            wipe(b,sizeof b);
        }else if(e.screen!=GAME||e.row<FIRST_LINE)event("row",e.screen,e.row);
        break;
    case BREAD_EVENT_MENU:if(game_open&&e.screen==GAME)navigation_menu(e.row);break;
    case BREAD_EVENT_KEY:
        if(game_open&&e.screen==GAME&&bread_app_top(app)==GAME){
            if(e.value==KEY_PREVIOUS_BLOCK)navigate(NAV_PREVIOUS,e.row);
            if(e.value==KEY_NEXT_BLOCK)navigate(NAV_NEXT,e.row);
            if(e.row==FIELD&&e.value==KEY_PREVIOUS)event("row",GAME,PREVIOUS);
            if(e.row==FIELD&&e.value==KEY_NEXT)event("row",GAME,NEXT);
        }
        break;
    case BREAD_EVENT_BACK:event("back",e.screen,0);break;
    case BREAD_EVENT_CLOSED:if(e.screen==NAV_MENU)menu_origin=0;else event("closed",e.screen,0);break;
    case BREAD_EVENT_ANSWERED:
        if(e.screen==NAV_MENU){
            /* AskChoice has already closed to Game; Back only dismisses it. */
            if(game_open&&e.row!=NAV_BACK)navigate(e.row,menu_origin);
            menu_origin=0;break;
        }
        if(e.screen==TLS&&e.row){event("row",TLS,e.row);break;}
        if(e.screen==REMOVE&&e.value==1){send_value("value",REMOVE,0,"");break;}
        if(e.value==1&&(e.screen==NAME||e.screen==HOST||e.screen==PORT)){
            char b[INPUT_BYTES+1]={0};int n=bread_app_value_text(app,e.screen,b,sizeof b);
            if(n>=0&&(size_t)n<sizeof b)send_value("value",e.screen,0,b);
            else event("oversize",e.screen,0);
            wipe(b,sizeof b);
        }else event("closed",e.screen,0);
        break;
    default:break;
    }
}

static int finish_events(void){
    /* The runtime releases the commit and stock validation's focus event
       together. Correct the last-to-first wrap only in this drain, before any
       clear or transcript update. A newer focus, action or overlay wins. */
    int wrapped=command_committed&&anchor==STATUS;
    command_committed=0;
    if(wrapped&&game_open&&!focus_requested&&bread_app_top(app)==GAME){
        BrtState state;
        if(bread_app_state(app,&state)<0)return -1;
        if(state.focused&&state.current==GAME&&!state.focus_transition&&!state.native_depth){
            if(bread_app_cursor(app,GAME,field_index())<0)return -1;
            anchor=FIELD;
        }
    }
    return paint();
}

#ifndef BREAD_UI_FIXTURE
static volatile sig_atomic_t stopped;
static void stop(int sig){(void)sig;stopped=1;}
int main(void){
    if(bread_app_abi_version()!=BREAD_APP_ABI_VERSION)return 2;
    int cells=bread_app_cells();if(cells<=0||cells>128)return 2;
    char *line=malloc(IPC_LIMIT+1);if(!line)return 2;
    int f=fcntl(STDIN_FILENO,F_GETFL);
    if(f<0||fcntl(STDIN_FILENO,F_SETFL,f|O_NONBLOCK)<0){free(line);return 2;}
    BreadAppOptions options={.width=(size_t)cells,.flags=BREAD_APP_WIDGETS};app=bread_app_open(&options);
    if(!app){free(line);return 2;}
    signal(SIGTERM,stop);signal(SIGINT,stop);signal(SIGPIPE,SIG_IGN);
    size_t n=0;int ok=1,exit_code=0;
    if(bread_app_can_back(app,ROOT,1)<0){ok=0;exit_code=3;}
    while(ok&&!stopped){
        BrtInput input;
        if(bread_app_poll(app,50,&input)<0){exit_code=3;break;}
        BreadEvent e;int wizard_value_answered=0;
        while(bread_app_event(app,&e)==1){
            deliver(e);
            if(e.kind==BREAD_EVENT_ANSWERED&&e.value==1&&e.screen>=NAME&&e.screen<=PORT)wizard_value_answered=1;
        }
        /* A same-ID retry can already be in stdin, but the SDK keeps the
           answered value container until the next poll. */
        if(wizard_value_answered)continue;
        if(finish_events()<0){exit_code=3;break;}
        for(unsigned budget=0;budget<32&&ok;budget++){
            char b[4096];ssize_t got=read(STDIN_FILENO,b,sizeof b);
            if(got<0){if(errno!=EAGAIN&&errno!=EWOULDBLOCK&&errno!=EINTR){ok=0;exit_code=3;}break;}
            if(!got){ok=0;break;}
            for(ssize_t i=0;i<got;i++){
                if(b[i]=='\n'){
                    line[n]=0;
                    if(command(line)<0){ok=0;exit_code=3;event("fault",0,0);break;}
                    wipe(line,n);n=0;
                }else if(n<IPC_LIMIT)line[n++]=b[i];else{ok=0;exit_code=3;break;}
            }
            wipe(b,sizeof b);
        }
    }
    wipe(line,n);free(line);
    for(unsigned i=0;i<=20;i++){
        int rc=bread_app_close(app);if(!rc)return exit_code;if(rc<0||i==20)break;
        BrtInput ignored;bread_app_poll(app,20,&ignored);
    }
    return 4;
}
#endif

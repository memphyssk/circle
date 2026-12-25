#define _POSIX_C_SOURCE 200809L
#include <errno.h>
#include <pthread.h>
#include <signal.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

#define CHECK(expr) do { if (!(expr)) { fprintf(stderr,"failed at line %d: %s\n",__LINE__,#expr); _exit(1); } } while (0)

/* Observe real POSIX reads. No bytes, errors or timing are synthesized. */
static _Atomic unsigned eintr_count;
static ssize_t observed_read(int fd, void *b, size_t n) {
    ssize_t got=read(fd,b,n);
    if (got<0 && errno==EINTR) {
        atomic_fetch_add(&eintr_count,1);
        errno=EINTR;
    }
    return got;
}
#define read observed_read
#include "../Mac/Standalone/frame.h"
#undef read

enum { BIG=1024*1024+57 };
static const char small[]="{\"ok\":true}";
static const char emoji[]="{\"x\":\"\xf0\x9f\x8c\x8d\"}";
static const char pair[]="{\"first\":1}\n{\"second\":2}\n\n";
struct fixture {
    int channel[2],ack[2];
    pthread_t reader;
    char *large;
    unsigned row;
    size_t off,callbacks,fragments;
};
static void on_signal(int sig){ (void)sig; }
static void handshake(struct fixture *f,const char *s,size_t n) {
    CHECK(writeCirclePacket(f->channel[1],s,n));
    char b=0;
    CHECK(read(f->ack[0],&b,1)==1 && b=='y');
}
static void *writer(void *arg) {
    struct fixture *f=arg;
    /* Do not send a single byte until the real blocked read returned EINTR. */
    while (!atomic_load(&eintr_count)) {
        struct timespec delay={0,5000000L};
        nanosleep(&delay,NULL);
        CHECK(pthread_kill(f->reader,SIGUSR1)==0);
    }
    handshake(f,"{\"ok\":true}\n",sizeof(small));
    /* One syscall per byte, including each byte of a 4-byte character.
       Acknowledgements force the receiving side to consume each fragment. */
    for(size_t i=0;i<sizeof(emoji)-1;i++) handshake(f,&emoji[i],1);
    handshake(f,"\n",1);
    CHECK(writeCirclePacket(f->channel[1],pair,sizeof(pair)-1));
    CHECK(writeCirclePacket(f->channel[1],f->large,BIG));
    CHECK(writeCirclePacket(f->channel[1],"\nstop\nignore\n",13));
    return NULL; /* Keep descriptor open. The sink must end the read loop. */
}
static int accept_frame(void *arg,const void *data,size_t n,int end) {
    struct fixture *f=arg;
    const char *expected[]={small,emoji,"{\"first\":1}","{\"second\":2}","",f->large,"stop"};
    unsigned row=f->row;
    CHECK(row<sizeof(expected)/sizeof(*expected));
    const size_t want=row==5 ? BIG : strlen(expected[row]);
    CHECK(f->off<=want && n<=want-f->off);
    CHECK(memcmp(expected[row]+f->off,data,n)==0);
    f->off+=n;
    if (row==5 && n) f->fragments++;
    if (row==1) f->callbacks++;
    if (end) {
        CHECK(f->off==want);
        f->row++;
        f->off=0;
    }
    if ((row==0 && end) || row==1) CHECK(writeCirclePacket(f->ack[1],"y",1));
    return f->row<7;
}
static int partial(void *arg,const void *data,size_t n,int end) {
    size_t *off=arg;
    CHECK(!end && n<=3-*off && !memcmp(data,&"abc"[*off],n));
    *off+=n;
    return 1;
}
static void pipes(void) {
    struct fixture f={0};
    struct sigaction sa={0};
    sa.sa_handler=on_signal;
    CHECK(sigemptyset(&sa.sa_mask)==0 && sigaction(SIGUSR1,&sa,NULL)==0);
    CHECK(pipe(f.channel)==0 && pipe(f.ack)==0);
    f.large=malloc(BIG);CHECK(f.large);
    for(size_t i=0;i<BIG;i++) f.large[i]=(char)('a'+(i%26));
    f.reader=pthread_self();
    pthread_t child;
    CHECK(pthread_create(&child,NULL,writer,&f)==0);
    readCircleLines(f.channel[0],&f,accept_frame);
    CHECK(pthread_join(child,NULL)==0);
    CHECK(f.row==7 && f.callbacks==sizeof(emoji) && f.fragments>1 && atomic_load(&eintr_count)>0);
    free(f.large);
    for(size_t i=0;i<2;i++){ close(f.ack[i]); close(f.channel[i]); }
    int fd[2];
    CHECK(pipe(fd)==0 && writeCirclePacket(fd[1],"abc",3));
    close(fd[1]);
    size_t bytes=0;
    readCircleLines(fd[0],&bytes,partial);
    CHECK(bytes==3);
    close(fd[0]);
    CHECK(pipe(fd)==0);
    close(fd[0]);
    CHECK(!writeCirclePacket(fd[1],"x",1) && errno==EPIPE);
    close(fd[1]);
    printf("PASS framed pipes: EINTR %u, short line with writer open, split UTF-8, grouped and blank lines, %d bytes in %zu reads, stop, truncated EOF and broken pipe\n",atomic_load(&eintr_count),BIG,f.fragments);
}

/* Connect to the real helper using inherited descriptors. The Python harness
   validates every response and all startup events without dumping the state. */
struct session {
    int out;
    int seen;
    size_t used;
    char line[2*1024*1024];
};
static void request(struct session *s) {
    char packet[96];
    int n=snprintf(packet,sizeof(packet),"{\"id\":\"probe-%d\",\"method\":\"state\",\"params\":{}}\n",s->seen+1);
    CHECK(n>0 && (size_t)n<sizeof(packet) && writeCirclePacket(s->out,packet,(size_t)n));
}
static int accept_response(void *arg,const void *data,size_t n,int end) {
    struct session *s=arg;
    CHECK(n<sizeof(s->line)-s->used);
    memcpy(s->line+s->used,data,n);
    s->used+=n;
    if (!end) return 1;
    s->line[s->used]=0;
    CHECK(fwrite(s->line,1,s->used,stdout)==s->used && putchar('\n')!=EOF);
    char id[64];
    snprintf(id,sizeof(id),"\"id\":\"probe-%d\"",s->seen+1);
    int matched=strstr(s->line,id)!=NULL;
    s->used=0;
    if (matched) {
        if(++s->seen==2) return 0;
        request(s);
    }
    return 1;
}
int main(int argc,char **argv) {
    CHECK(signal(SIGPIPE,SIG_IGN)!=SIG_ERR);
    alarm(12);
    if (argc==1) {pipes();return 0;}
    CHECK(argc==3);
    struct session *s=calloc(1,sizeof(*s)); CHECK(s);
    s->out=atoi(argv[1]);
    request(s);
    readCircleLines(atoi(argv[2]),s,accept_response);
    CHECK(s->seen==2);
    free(s);
    return 0;
}

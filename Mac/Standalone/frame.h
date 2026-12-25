#pragma once
#include <unistd.h>
#include <errno.h>
#include <stddef.h>
#include <string.h>

// The producer stays open between messages. A single kernel read must make
// progress as soon as any bytes arrive, even for one short JSON line.
typedef int (*CircleLineSink)(void *ctx, const void *bytes, size_t count, int end);
static inline void readCircleLines(int fd, void *ctx, CircleLineSink accept) {
    char chunk[16*1024];
    for (;;) {
        ssize_t got = read(fd,chunk,sizeof chunk);
        if (got < 0 && errno == EINTR) continue;
        if (got <= 0) return;
        const char *start = chunk;
        const char *limit = chunk + got;
        while (start < limit) {
            const char *delimiter = memchr(start,'\n',(size_t)(limit-start));
            const char *end = delimiter ? delimiter : limit;
            if (!accept(ctx,start,(size_t)(end-start),delimiter!=NULL)) return;
            start = end+(delimiter!=NULL);
        }
    }
}
static inline int writeCirclePacket(int fd,const void *bytes,size_t n) {
    const char *ptr = bytes;
    while (n) {
        ssize_t written = write(fd, ptr, n);
        if (written<0 && errno==EINTR) continue;
        if (written<=0) return 0;
        ptr+=written;
        n-=(size_t)written;
    }
    return 1;
}

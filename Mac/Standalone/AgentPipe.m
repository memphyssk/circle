#import "AgentPipe.h"

#include <fcntl.h>
#include "frame.h"
#import <dispatch/dispatch.h>

typedef void (^AgentReply)(id, NSString *);
static const NSUInteger responseLimit = 64UL << 20;
static const NSUInteger requestLimit = 2UL << 20;
static const unsigned char newline = 10;

typedef int (^FramePiece)(const void *,size_t,int);
static int processChunk(void *ctx,const void *bytes,size_t count,int end) {
    @autoreleasepool {
        FramePiece block=(__bridge FramePiece)ctx;
        return block(bytes,count,end);
    }
}

@implementation AgentPipe {
    NSTask *_child;
    NSFileHandle *_input;
    NSMutableDictionary *_pending;
    dispatch_queue_t _writer;
    unsigned long long _generation;
    unsigned long long _sequence;
}

- (instancetype)init {
    if ((self = [super init])) {
        _pending = [[NSMutableDictionary alloc] init];
        _writer = dispatch_queue_create("com.circle.desktop.pipe.write", 0);
    }
    return self;
}
- (AgentReply)takeReply:(NSString *)token generation:(unsigned long long)generation {
    if (generation != _generation) return nil;
    AgentReply block = _pending[token];
    [_pending removeObjectForKey:token];
    return block;
}

- (void)failed:(unsigned long long)generation {
    if (generation != _generation) return;
    [self stop];
    if (self.onFailure) self.onFailure(@"The local agent stopped. Reopen Circle and check Activity before repeating a decision.");
}

- (void)receive:(NSData *)message generation:(unsigned long long)generation {
    if (generation != _generation) return;
    id obj = [NSJSONSerialization JSONObjectWithData:message options:0 error:0];
    if (![obj isKindOfClass:[NSDictionary class]]) {
        [self failed:generation];
        return;
    }
    NSDictionary *frame = obj;
    NSString *event = frame[@"event"];
    if ([event isKindOfClass:[NSString class]]) {
        if (self.onEvent) self.onEvent(event, frame[@"data"] ?: [NSNull null]);
        return;
    }
    NSString *token = frame[@"id"];
    if (![token isKindOfClass:[NSString class]]) return;
    AgentReply reply = [self takeReply:token generation:generation];
    if (!reply) return;
    id error = frame[@"error"];
    if (!error || error == [NSNull null] || ([error isKindOfClass:[NSString class]] && ![(NSString *)error length])) {
        reply(frame[@"result"] ?: [NSNull null], nil);
        return;
    }
    id text = [error isKindOfClass:[NSDictionary class]] ? ((NSDictionary *)error)[@"message"] : error;
    reply(nil, [text isKindOfClass:[NSString class]] ? text : @"The agent could not complete this request.");
}

- (BOOL)start {
    if (_child) return [_child isRunning];
    NSURL *helpers = [[[NSBundle mainBundle] bundleURL] URLByAppendingPathComponent:@"Contents/Helpers"];
    NSTask *task = [[NSTask alloc] init];
    NSPipe *requests = [NSPipe pipe], *responses = [NSPipe pipe];
    [task setExecutableURL:[helpers URLByAppendingPathComponent:@"circle"]];
    NSMutableDictionary *env = [[[NSProcessInfo processInfo] environment] mutableCopy];
    [env removeObjectForKey:@"CIRCLE_HOME"];
    env[@"CIRCLE_RELAY_PATH"] = [[helpers URLByAppendingPathComponent:@"relay"] path];
    [task setEnvironment:env];
    [task setStandardInput:requests];
    [task setStandardOutput:responses];
    [task setStandardError:[NSFileHandle fileHandleWithNullDevice]];
    NSFileHandle *input = [requests fileHandleForWriting];
    NSFileHandle *source = [responses fileHandleForReading];
    // Darwin F_SETNOSIGPIPE. The helper can quit while a write is queued.
    (void)fcntl([input fileDescriptor], F_SETNOSIGPIPE, 1);
    if (![task launchAndReturnError:0]) return NO;
    _child = task;
    _input = input;
    unsigned long long generation = ++_generation;
    __weak AgentPipe *owner = self;
    dispatch_async(dispatch_get_global_queue(0, 0), ^{
        @autoreleasepool {
            __block NSMutableData *buffer = [NSMutableData new];
            FramePiece accept __attribute__((objc_precise_lifetime)) = ^int(const void *bytes,size_t count,int end){
                if (count > responseLimit - buffer.length) return 0;
                if (count) [buffer appendBytes:bytes length:count];
                if (end && buffer.length) {
                    NSData *message = buffer;
                    buffer = [NSMutableData new];
                    dispatch_async(dispatch_get_main_queue(), ^{
                        [owner receive:message generation:generation];
                    });
                }
                return 1;
            };
            NSFileHandle *readHandle __attribute__((objc_precise_lifetime)) = source;
            readCircleLines(readHandle.fileDescriptor,(__bridge void *)accept,processChunk);
            dispatch_async(dispatch_get_main_queue(), ^{ [owner failed:generation]; });
        }
    });
    return YES;
}

- (void)call:(NSString *)method params:(NSDictionary *)params reply:(AgentReply)reply {
    NSFileHandle *input = _input;
    if (!input || ![_child isRunning]) {
        reply(nil, @"The local agent is offline.");
        return;
    }
    if (![method length] || [method lengthOfBytesUsingEncoding:4] > 100 || !params || [_pending count] >= 64) {
        reply(nil, @"The local agent cannot accept this request right now.");
        return;
    }
    NSString *token = [NSString stringWithFormat:@"%llu", ++_sequence];
    unsigned long long generation = _generation;
    NSDictionary *request = @{@"id":token, @"method":method, @"params":params};
    NSData *encoded = [NSJSONSerialization isValidJSONObject:request] ?
        [NSJSONSerialization dataWithJSONObject:request options:0 error:0] : nil;
    if (!encoded || [encoded length] >= requestLimit) {
        reply(nil, @"The request is too large or could not be encoded.");
        return;
    }
    NSMutableData *packet = [encoded mutableCopy];
    [packet appendBytes:&newline length:1];
    _pending[token] = [reply copy];
    __weak AgentPipe *owner = self;
    dispatch_async(_writer, ^{
        @autoreleasepool {
            if (!writeCirclePacket(input.fileDescriptor,packet.bytes,packet.length)) {
                dispatch_async(dispatch_get_main_queue(), ^{ [owner failed:generation]; });
            }
        }
    });
    // The local agent may already have acted. Never replay a timeout.
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 600LL * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
        AgentReply block = [owner takeReply:token generation:generation];
        if (block) block(nil, @"No response yet. Check Activity before trying again.");
    });
}

- (void)stop {
    ++_generation;
    NSFileHandle *input = _input;
    _input = nil;
    if (input) dispatch_async(_writer, ^{ [input closeAndReturnError:0]; });
    if ([_child isRunning]) [_child terminate];
    _child = nil;
    NSArray *callbacks = [_pending allValues];
    [_pending removeAllObjects];
    for (NSUInteger i = 0; i < [callbacks count]; ++i) {
        AgentReply reply = callbacks[i];
        reply(nil, @"Connection closed. Check Activity before trying again.");
    }
}
@end

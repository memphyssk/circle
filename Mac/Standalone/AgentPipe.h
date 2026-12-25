#pragma once
#import "Mac.h"

@interface AgentPipe : NSObject
@property(copy) void (^onEvent)(NSString *, id);
@property(copy) void (^onFailure)(NSString *);
- (BOOL)start;
- (void)stop;
- (void)call:(NSString *)method params:(NSDictionary *)params reply:(void (^)(id, NSString *))reply;
@end

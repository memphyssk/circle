#pragma once
#import <AppKit/AppKit.h>

NS_ASSUME_NONNULL_BEGIN

// Main-thread only. One microphone session belongs to one visible Circle window.
@interface CircleSpeech : NSObject
- (NSDictionary *)command:(NSDictionary *)body inWindow:(NSWindow * _Nullable)window
    NS_SWIFT_NAME(command(_:in:));
- (void)cancel;
@end

NS_ASSUME_NONNULL_END

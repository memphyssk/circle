#import "CircleSpeech.h"
#import <AVFoundation/AVFoundation.h>
#import <Speech/Speech.h>

// No files, helper RPCs or audio uploads by Circle. Speech runs locally when
// supported and otherwise uses Apple's service with macOS speech permission.
@implementation CircleSpeech {
    __weak NSWindow *_window;
    NSString *_ticket, *_phase, *_text, *_error;
    SFSpeechRecognizer *_recognizer;
    SFSpeechAudioBufferRecognitionRequest *_request;
    SFSpeechRecognitionTask *_task;
    AVAudioEngine *_engine;
    AVAudioInputNode *_tap;
    BOOL _local;
    NSUInteger _generation;
}
- (instancetype)init {
    if ((self=[super init])) {
        NSNotificationCenter *nc=NSNotificationCenter.defaultCenter;
        [nc addObserver:self selector:@selector(windowGone:) name:NSWindowWillCloseNotification object:nil];
        [nc addObserver:self selector:@selector(windowGone:) name:NSWindowDidMiniaturizeNotification object:nil];
        [nc addObserver:self selector:@selector(windowGone:) name:NSApplicationDidHideNotification object:nil];
    }
    return self;
}
- (void)windowGone:(NSNotification *)note {
    if (note.object==_window || note.object==NSApplication.sharedApplication) [self cancel];
}
- (BOOL)visible {
    return _window.visible && !_window.miniaturized && !NSApplication.sharedApplication.hidden;
}
- (void)endInput {
    [_engine stop];
    [_tap removeTapOnBus:0];
    _tap=nil;
    _engine=nil;
    [_request endAudio];
    _request=nil;
}
- (void)cancel {
    ++_generation;
    [self endInput];
    [_task cancel];
    _task=nil;
    _recognizer=nil;
    _window=nil;
    _phase=_ticket=_text=_error=nil;
    _local=NO;
}
- (void)finish:(NSString *)message {
    if (!_ticket || [_phase isEqualToString:@"done"]) return;
    _phase=@"done";
    [self endInput];
    [_task cancel];
    _task=nil;
    _recognizer=nil;
    _error=message ?: (_text.length ? nil : @"No speech detected. Check the input in System Settings → Sound.");
    // Clear even if the web process stopped asking for results.
    NSUInteger gen=_generation;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,15LL*NSEC_PER_SEC),dispatch_get_main_queue(),^{
        if (self->_generation==gen) [self cancel];
    });
}
- (void)stop {
    if (![_phase isEqualToString:@"recording"]) return;
    _phase=@"finishing";
    [self endInput];
    NSUInteger gen=_generation;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,6LL*NSEC_PER_SEC),dispatch_get_main_queue(),^{
        if (self->_generation==gen) [self finish:@"Speech recognition timed out."];
    });
}
- (void)listen:(NSString *)language {
    if (![self visible]) { [self cancel]; return; }
    _recognizer=[[SFSpeechRecognizer alloc] initWithLocale:[NSLocale localeWithLocaleIdentifier:language]];
    if (!_recognizer.available) {
        [self finish:@"Apple Speech is unavailable for this language. Check your connection or try Mac Dictation."];
        return;
    }
    _request=[SFSpeechAudioBufferRecognitionRequest new];
    _request.shouldReportPartialResults=YES;
    _request.addsPunctuation=YES;
    _local=_recognizer.supportsOnDeviceRecognition;
    _request.requiresOnDeviceRecognition=_local;
    // A microphone may be disconnected between reading its format and
    // installing the tap. AVAudioEngine can throw instead of returning NO.
    @try {
        _engine=[AVAudioEngine new];
        AVAudioInputNode *input=_engine.inputNode;
        AVAudioFormat *hardware=[input inputFormatForBus:0], *format=[input outputFormatForBus:0];
        if (!hardware.channelCount || hardware.sampleRate<=0 || !format.channelCount || format.sampleRate<=0) {
            [self finish:@"Choose an available microphone in System Settings → Sound."];
            return;
        }
        SFSpeechAudioBufferRecognitionRequest *request=_request;
        [input installTapOnBus:0 bufferSize:1024 format:format block:^(AVAudioPCMBuffer *buffer, AVAudioTime *time) {
            [request appendAudioPCMBuffer:buffer];
        }];
        _tap=input;
        [_engine prepare];
        if (![_engine startAndReturnError:nil]) {
            [self finish:@"Could not start the microphone. Check the input in System Settings → Sound."];
            return;
        }
    } @catch (NSException *exception) {
        [self finish:@"The audio input changed. Check your microphone and try again."];
        return;
    }
    _phase=@"recording";
    NSUInteger gen=_generation;
    __weak CircleSpeech *owner=self;
    _task=[_recognizer recognitionTaskWithRequest:_request resultHandler:^(SFSpeechRecognitionResult *result, NSError *error) {
        dispatch_async(dispatch_get_main_queue(), ^{
            CircleSpeech *session=owner;
            if (!session || session->_generation!=gen || [session->_phase isEqualToString:@"done"]) return;
            NSString *text=result.bestTranscription.formattedString;
            if (text.length) session->_text=text;
            if (result.final) [session finish:nil];
            else if (error) [session finish:@"Speech recognition stopped. Try again or use Mac Dictation."];
        });
    }];
    // A native duration bound also releases the microphone if the page hangs.
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,55LL*NSEC_PER_SEC),dispatch_get_main_queue(),^{
        if (self->_generation==gen) [self stop];
    });
}
- (void)authorize:(NSString *)language {
    NSUInteger gen=_generation;
    [SFSpeechRecognizer requestAuthorization:^(SFSpeechRecognizerAuthorizationStatus status) {
        dispatch_async(dispatch_get_main_queue(), ^{
            if (self->_generation!=gen) return;
            if (![self visible]) { [self cancel]; return; }
            if (status!=SFSpeechRecognizerAuthorizationStatusAuthorized) {
                [self finish:@"Allow Circle under System Settings → Privacy & Security → Speech Recognition."];
                return;
            }
            [AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL granted) {
                dispatch_async(dispatch_get_main_queue(), ^{
                    if (self->_generation!=gen) return;
                    if (!granted) [self finish:@"Allow Circle under System Settings → Privacy & Security → Microphone."];
                    else [self listen:language];
                });
            }];
        });
    }];
}
- (NSDictionary *)command:(NSDictionary *)body inWindow:(NSWindow *)window {
    NSString *ticket=body[@"ticket"], *action=body[@"action"];
    NSDictionary *gone=@{@"phase":@"closed"};
    if (![ticket isKindOfClass:NSString.class] || !ticket.length || ticket.length>64 ||
        ![action isKindOfClass:NSString.class]) return gone;
    if ([action isEqualToString:@"start"]) {
        [self cancel];
        _window=window;
        if (![self visible]) return gone;
        _ticket=ticket;
        _phase=@"permission";
        // Answers default to English. A user can opt for their Mac's language.
        NSString *lang=[@"system" isEqual:body[@"language"]] ? NSLocale.currentLocale.localeIdentifier : @"en_US";
        [self authorize:lang];
    }
    if (![_ticket isEqualToString:ticket]) return gone;
    if ([action isEqualToString:@"cancel"] || ![self visible]) {
        [self cancel];
        return gone;
    }
    if ([action isEqualToString:@"stop"]) [self stop];
    NSDictionary *state=@{@"phase":_phase,@"text":_text ?: @"",@"error":_error ?: @"",@"local":@(_local)};
    if ([_phase isEqualToString:@"done"]) [self cancel];
    return state;
}
@end

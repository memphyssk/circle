#import "Mac.h"
#import "AgentPipe.h"
#import "CircleSpeech.h"
#import <UserNotifications/UserNotifications.h>
#include <sys/stat.h>
#include <fcntl.h>
#include <unistd.h>

// Only serialized values cross the WK promise boundary. No workspace data is
// interpolated into script source or written to startup diagnostics.
static NSString *jsonText(id value) {
    NSError *issue=nil;
    NSData *encoded=[NSJSONSerialization dataWithJSONObject:value ?: NSNull.null
                                                   options:NSJSONWritingFragmentsAllowed error:&issue];
    return encoded ? [[NSString alloc] initWithData:encoded encoding:NSUTF8StringEncoding] : nil;
}
static NSString *const startURL = @"circle-local://bundle/index.html";
static BOOL str(id o) {return [o isKindOfClass:[NSString class]];}
static BOOL same(NSString *a, NSString *b) {return [a isEqualToString:b];}
static BOOL local(NSURL *u) {
    return same(u.scheme, @"circle-local") && same(u.host, @"bundle") && !u.user && !u.password && !u.port;
}
static BOOL home(NSURL *u) {return local(u) && same(u.path, @"/index.html");}
static NSURL *resource(NSString *name) {
    return [NSBundle.mainBundle.resourceURL URLByAppendingPathComponent:name];
}
static BOOL confirm(NSString *title, NSString *text, NSString *verb) {
    NSAlert *alert = [NSAlert new];
    alert.messageText = title;
    alert.informativeText = text ?: @"";
    [alert addButtonWithTitle:verb ?: @"OK"];
    if (verb) [alert addButtonWithTitle:@"Cancel"];
    return [alert runModal] == 1000;
}
static BOOL external(NSURL *u) {
    if (!same(u.scheme.lowercaseString, @"https") || !u.host.length || u.user || u.password) return NO;
    NSString *host = u.port ? [NSString stringWithFormat:@"%@:%@", u.host,u.port] : u.host;
    NSString *path = u.path ?: @"";
    NSString *summary = [NSString stringWithFormat:@"Circle will open this page outside the app.\n\nhttps://%@%@", host, path.length>240 ? [path substringToIndex:240] : path];
    return confirm([NSString stringWithFormat:@"Open %@ in your browser?", host], summary, @"Open in Browser")
        && [NSWorkspace.sharedWorkspace openURL:u];
}

// The shell only serves signed, flat files from Resources/web. No local HTTP server.
@interface Pages : NSObject <WKURLSchemeHandler> @end
@implementation Pages
- (void)webView:(WKWebView *)web startURLSchemeTask:(id<WKURLSchemeTask>)task {
    NSURLRequest *req = task.request;
    NSURL *url = req.URL;
    NSString *name = url.lastPathComponent;
    NSString *mime = name ? (@{@"html":@"text/html", @"css":@"text/css", @"js":@"text/javascript",
        @"json":@"application/json", @"woff":@"font/woff", @"woff2":@"font/woff2",
        @"svg":@"image/svg+xml", @"png":@"image/png", @"webp":@"image/webp",
        @"jpg":@"image/jpeg", @"jpeg":@"image/jpeg", @"gif":@"image/gif"})[url.pathExtension.lowercaseString] : nil;
    BOOL valid = local(url) && name.length && same(req.HTTPMethod,@"GET") && mime &&
        same(url.path, [@"/" stringByAppendingString:name]) && ![name containsString:@"/"] &&
        (!same(mime, @"text/html") || home(url));
    NSURL *root = resource(@"web").URLByResolvingSymlinksInPath;
    NSURL *file = valid ? [root URLByAppendingPathComponent:name].URLByStandardizingPath.URLByResolvingSymlinksInPath : nil;
    NSData *data = nil;
    if (file && [file.path hasPrefix:[root.path stringByAppendingString:@"/"]]) {
        if (same(mime,@"text/html")) {
            NSString *html = [NSString stringWithContentsOfURL:file encoding:NSUTF8StringEncoding error:0];
            NSString *head = @"<head><meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; base-uri 'none'; form-action 'none'; object-src 'none'; frame-src 'none'; worker-src 'none'; script-src 'self' circle-local://bundle; style-src 'self' circle-local://bundle 'unsafe-inline'; font-src 'self' circle-local://bundle data:; media-src blob: data:; connect-src 'self' circle-local://bundle; img-src 'self' circle-local://bundle data: blob:\">";
            if ([html containsString:@"<head>"]) {
                data = [[html stringByReplacingOccurrencesOfString:@"<head>" withString:head] dataUsingEncoding:NSUTF8StringEncoding];
            }
        } else data = [NSData dataWithContentsOfURL:file];
    }
    if (!data) {
        [task didFailWithError:[NSError errorWithDomain:@"NSURLErrorDomain" code:-1100 userInfo:nil]];
        return;
    }
    [task didReceiveResponse:[[NSURLResponse alloc] initWithURL:url MIMEType:mime expectedContentLength:(NSInteger)data.length textEncodingName:[mime hasPrefix:@"text/"]?@"utf-8":nil]];
    [task didReceiveData:data];
    [task didFinish];
}
- (void)webView:(WKWebView *)web stopURLSchemeTask:(id<WKURLSchemeTask>)task {}
@end

// Stage a private extension copy. Chrome's own metadata must never change the signed app.
static BOOL privateDir(NSURL *url) {
    struct stat s;
    return url.path.length && !lstat(url.path.fileSystemRepresentation,&s) && S_ISDIR(s.st_mode)
        && s.st_uid == geteuid() && (s.st_mode & 07777) == 0700;
}
static NSURL *extensionCopy(void) {
    NSFileManager *fm = NSFileManager.defaultManager;
    NSArray *paths = [fm URLsForDirectory:NSApplicationSupportDirectory inDomains:NSUserDomainMask];
    if (!paths.count) return nil;
    NSURL *base = [(NSURL *)paths[0] URLByAppendingPathComponent:@"Circle"];
    if (!privateDir(base)) return nil;
    NSURL *source = resource(@"Extension");
    NSData *manifest = [NSData dataWithContentsOfURL:[source URLByAppendingPathComponent:@"manifest.json"]];
    id metadata = manifest ? [NSJSONSerialization JSONObjectWithData:manifest options:0 error:NULL] : nil;
    if (![metadata isKindOfClass:NSDictionary.class]) return nil;
    NSString *version = metadata[@"version"];
    NSString *appVersion = NSBundle.mainBundle.infoDictionary[@"CFBundleShortVersionString"];
    if (!str(version) || !str(appVersion) || !same(version,appVersion) ||
        !version.length || [version rangeOfCharacterFromSet:[NSCharacterSet characterSetWithCharactersInString:@"0123456789."].invertedSet].location != NSNotFound) return nil;
    NSURL *dest = [base URLByAppendingPathComponent:[@"Extension-" stringByAppendingString:version]];
    NSArray *files = @[@"cdp-dom.js", @"cdp-events.js", @"cdp-view.js", @"cdp-worker.js", @"cdp.css", @"cdp.html", @"cdp.js", @"circle-128.png", @"circle-16.png", @"circle-32.png", @"circle-64.png", @"feed.js", @"linkedin.js", @"manifest.json", @"navigator-worker.js", @"navigator.js", @"outreach.js", @"popup.css", @"popup.html", @"popup.js", @"protocol.js", @"reddit-worker.js", @"reddit.js", @"thread.js", @"worker.js", @"x.js"];
    NSArray *existing = [fm contentsOfDirectoryAtPath:base.path error:0];
    if (!existing) return nil;
    if (![existing containsObject:dest.lastPathComponent]) {
        NSURL *temp = [base URLByAppendingPathComponent:[@".extension-" stringByAppendingString:NSUUID.UUID.UUIDString]];
        if (mkdir(temp.path.fileSystemRepresentation,0700)) return nil;
        BOOL ok = privateDir(temp);
        for (NSUInteger i=0;ok && i<files.count;i++) {
            NSString *file=files[i];
            NSData *d=[NSData dataWithContentsOfURL:[source URLByAppendingPathComponent:file]];
            ok = d.length && [d writeToURL:[temp URLByAppendingPathComponent:file] options:2 error:0];
        }
        if (!ok || ![fm moveItemAtURL:temp toURL:dest error:0]) {
            [fm removeItemAtURL:temp error:0]; return nil;
        }
    }
    if (!privateDir(dest)) return nil;
    NSArray *all = [fm contentsOfDirectoryAtPath:dest.path error:0];
    if (all.count < files.count) return nil;
    for (NSUInteger i=0;i<all.count;i++) {
        NSString *file = all[i];
        NSURL *writable = [dest URLByAppendingPathComponent:file];
        struct stat s;
        if (lstat(writable.path.fileSystemRepresentation,&s) || s.st_uid!=geteuid()) return nil;
        if (same(file,@"_metadata") && S_ISDIR(s.st_mode)) continue;
        if (!S_ISREG(s.st_mode)) return nil;
        if (same(file,@".DS_Store")) continue;
        if (![files containsObject:file]) return nil;
        NSData *original = [NSData dataWithContentsOfURL:[source URLByAppendingPathComponent:file]];
        if (!original.length || s.st_size!=(off_t)original.length || ![original isEqual:[NSData dataWithContentsOfURL:writable]]) return nil;
    }
    for (NSUInteger i=0;i<files.count;i++) if (![all containsObject:files[i]]) return nil;
    return dest;
}

static BOOL loginEnabled(void) {return SMAppService.mainAppService.status==1;}
static NSString *setLogin(BOOL on) {
    SMAppService *s=SMAppService.mainAppService;
    NSError *err=nil;
    if (on) {
        if (s.status==0 && ![s registerAndReturnError:&err]) return err.localizedDescription ?: @"Could not add login item.";
        if (s.status==2) [SMAppService openSystemSettingsLoginItems];
        if (s.status==3) return @"Move Circle to Applications and reopen it to add it to Login Items.";
    } else if (s.status!=0 && ![s unregisterAndReturnError:&err]) return err.localizedDescription ?: @"Could not remove login item.";
    return nil;
}

static NSMenu *submenu(NSMenu *main, NSString *title) {
    NSMenu *menu=[[NSMenu alloc] initWithTitle:title];
    NSMenuItem *item=[NSMenuItem new];
    [main addItem:item];
    item.submenu=menu;
    return menu;
}
static NSMenuItem *add(NSMenu *menu, NSString *title, SEL action, NSString *key, id target) {
    NSMenuItem *i=[menu addItemWithTitle:title action:action keyEquivalent:key];
    if(target) i.target=target;
    return i;
}

@interface Circle : NSObject <NSApplicationDelegate,NSMenuDelegate,WKNavigationDelegate,WKUIDelegate,WKScriptMessageHandlerWithReply,UNUserNotificationCenterDelegate>
@end
@implementation Circle {
    NSWindow *_window;
    CircleSpeech *_speech;
    NSStatusItem *_status;
    NSMenuItem *_summary, *_pause, *_background, *_login;
    AgentPipe *_pipe;
    WKWebView *_web;
    NSString *_queuedPage;
    NSDictionary *_queuedFeedAlert;
    UNUserNotificationCenter *_notifications;
    BOOL _ready, _failed, _paused, _closing;
    NSInteger _pending;
    NSUInteger _generation;
    BOOL _pageLoaded, _delivering, _helperResponded, _refreshPending;
    NSString *_snapshot, *_bootCode;
    
}
- (void)present {
    if (_window.miniaturized) [_window deminiaturize:nil];
    [_window makeKeyAndOrderFront:nil];
    [NSApplication.sharedApplication activate];
}
- (void)event:(NSString *)name data:(id)payload {
    if (!_ready || _failed) {
        if (same(name,@"navigate") && str(payload)) _queuedPage=payload;
        if (same(name,@"feedAlert")) _queuedFeedAlert=payload;
        return;
    }
    [_web callAsyncJavaScript:@"window.dispatchEvent(new CustomEvent('circle-event',{detail:{event:name,data:payload}}))"
        arguments:@{@"name":name,@"payload":payload?:NSNull.null} inFrame:nil inContentWorld:WKContentWorld.pageWorld completionHandler:nil];
}
// Register before a notification can relaunch Circle. Opening the application
// alone must never prompt for permission or generate a test notification.
- (void)applicationWillFinishLaunching:(NSNotification *)note {
    if (!NSBundle.mainBundle.bundleIdentifier.length) return;
    _notifications=UNUserNotificationCenter.currentNotificationCenter;
    _notifications.delegate=self;
}
- (void)feedAttention {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!self->_closing && !NSApplication.sharedApplication.active)
            [NSApplication.sharedApplication requestUserAttention:NSInformationalRequest];
    });
}
- (void)notifyFeed:(NSDictionary *)alert {
    UNUserNotificationCenter *center=_notifications;
    if (!center) { [self feedAttention]; return; }
    UNMutableNotificationContent *content=[UNMutableNotificationContent new];
    content.title=alert[@"title"];
    content.body=alert[@"body"];
    NSString *identifier=[@"feed." stringByAppendingString:alert[@"id"]];
    UNNotificationRequest *request=[UNNotificationRequest requestWithIdentifier:identifier content:content trigger:nil];
    void (^deliver)(BOOL,NSError *)=^(BOOL granted,NSError *error) {
        if (!granted || error) { [self feedAttention]; return; }
        [center addNotificationRequest:request withCompletionHandler:^(NSError *issue) {
            if (issue) [self feedAttention];
        }];
    };
    [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
        if (settings.authorizationStatus==UNAuthorizationStatusNotDetermined)
            [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert completionHandler:deliver];
        else deliver(settings.authorizationStatus==UNAuthorizationStatusAuthorized ||
                     settings.authorizationStatus==UNAuthorizationStatusProvisional,nil);
    }];
}
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))done {
    done(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList);
}
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
didReceiveNotificationResponse:(UNNotificationResponse *)response
         withCompletionHandler:(void (^)(void))done {
    if (!same(response.actionIdentifier,UNNotificationDefaultActionIdentifier) ||
        ![response.notification.request.identifier hasPrefix:@"feed."]) { done(); return; }
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!self->_closing) {
            [self present];
            [self event:@"navigate" data:@"feed"];
        }
        done();
    });
}
- (void)openToday:(id)sender { [self present]; [self event:@"navigate" data:@"today"]; }
- (void)settings:(id)sender { [self present]; [self event:@"navigate" data:@"settings"]; }
- (void)togglePause:(id)sender { [self event:@"togglePause" data:nil]; }
- (BOOL)keepOpen {return [NSUserDefaults.standardUserDefaults boolForKey:@"KeepRunning"];}
- (void)toggleBackground:(id)sender {
    [NSUserDefaults.standardUserDefaults setBool:![self keepOpen] forKey:@"KeepRunning"];
    [self updateMenu];
}
- (void)toggleLogin:(id)sender {
    NSString *issue=setLogin(!loginEnabled());
    if (issue) confirm(@"Login item unavailable",issue,nil);
    [self updateMenu];
}
- (void)updateMenu {
    _background.state=[self keepOpen]?1:0;
    _login.state=loginEnabled()?1:0;
    _pause.enabled=!_failed && _ready;
    _pause.title=_paused?@"Resume":@"Pause";
    NSString *count=[NSString stringWithFormat:@"%ld waiting for review",_pending];
    _summary.title=_failed ? @"Local agent needs attention" : _paused ? [@"Paused · " stringByAppendingString:count] : count;
    _status.button.title=_paused?@" Ⅱ": _pending>0?[NSString stringWithFormat:@" %ld",_pending]:@"";
    _status.button.toolTip=_summary.title;
}
- (void)menuWillOpen:(NSMenu *)m { [self updateMenu]; }
- (void)buildMenus {
    NSApplication *app=NSApplication.sharedApplication;
    NSMenu *bar=[NSMenu new];
    NSMenu *main=submenu(bar,@"Circle");
    add(main,@"About Circle",@selector(orderFrontStandardAboutPanel:),@"",app);
    [main addItem:NSMenuItem.separatorItem];
    add(main,@"Settings…",@selector(settings:),@",",self);
    [main addItem:NSMenuItem.separatorItem];
    add(main,@"Hide Circle",@selector(hide:),@"h",app);
    add(main,@"Quit Circle",@selector(terminate:),@"q",app);
    NSMenu *file=submenu(bar,@"File");
    add(file,@"Today",@selector(openToday:),@"1",self);
    add(file,@"Close Window",@selector(performClose:),@"w",nil);
    NSMenu *edit=submenu(bar,@"Edit");
    add(edit,@"Undo",@selector(undo:),@"z",nil);
    add(edit,@"Redo",@selector(redo:),@"Z",nil);
    [edit addItem:NSMenuItem.separatorItem];
    add(edit,@"Cut",@selector(cut:),@"x",nil);
    add(edit,@"Copy",@selector(copy:),@"c",nil);
    add(edit,@"Paste",@selector(paste:),@"v",nil);
    add(edit,@"Select All",@selector(selectAll:),@"a",nil);
    NSMenu *windows=submenu(bar,@"Window");
    add(windows,@"Minimize",@selector(performMiniaturize:),@"m",nil);
    add(windows,@"Zoom",@selector(performZoom:),@"",nil);
    app.mainMenu=bar;
    app.windowsMenu=windows;
    _status=[NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
    _status.button.image=[NSImage imageWithSystemSymbolName:@"circle.hexagongrid" accessibilityDescription:@"Circle"]?:
                         [NSImage imageWithSystemSymbolName:@"circle" accessibilityDescription:@"Circle"];
    _status.button.imagePosition=NSImageLeading;
    NSMenu *m=[[NSMenu alloc] initWithTitle:@"Circle"];
    m.delegate=self;
    m.autoenablesItems=NO;
    _summary=add(m,@"Circle",@selector(openToday:),@"",self);
    add(m,@"Settings…",@selector(settings:),@"",self);
    [m addItem:NSMenuItem.separatorItem];
    _pause=add(m,@"Pause",@selector(togglePause:),@"",self);
    _background=add(m,@"Keep Running When Closed",@selector(toggleBackground:),@"",self);
    _login=add(m,@"Open at Login",@selector(toggleLogin:),@"",self);
    [m addItem:NSMenuItem.separatorItem];
    add(m,@"Quit Circle",@selector(terminate:),@"",app);
    _status.menu=m;
    [self updateMenu];
}
- (void)halt:(NSString *)why {
    if (_failed || _closing) return;
    [_speech cancel];
    _failed=YES;
    _ready=NO;
    _generation++;
    _snapshot=nil;
    [_pipe stop];
    [self updateMenu];
    [self present];
    NSAlert *alert=[NSAlert new];
    alert.messageText=@"Circle needs attention";
    alert.informativeText=why;
    [alert addButtonWithTitle:@"Try Again"];
    [alert addButtonWithTitle:@"Quit"];
    if ([alert runModal]==1000) [self start];
    else [NSApplication.sharedApplication terminate:nil];
}
- (void)receive:(NSString *)name data:(id)data {
    _helperResponded=YES;
    if (same(name,@"fatal")) {
        [self halt:@"Circle could not open its workspace. Close any other running copy and check access to your login Keychain. Keep the existing database and key together."];
        return;
    }
    // Only the private helper pipe may schedule a banner. Forward the same
    // event to WebKit regardless of the user's notification settings.
    if (same(name,@"feedAlert")) {
        if (![data isKindOfClass:NSDictionary.class]) return;
        NSDictionary *alert=data;
        for (NSString *key in @[@"id",@"title",@"body"]) {
            if (!str(alert[key]) || ![alert[key] length]) return;
        }
        [self notifyFeed:alert];
    }
    if (same(name,@"status") && [data isKindOfClass:NSDictionary.class]) {
        NSDictionary *s=data;
        if ([s[@"pending"] isKindOfClass:NSNumber.class]) _pending=[s[@"pending"] integerValue];
        if ([s[@"paused"] isKindOfClass:NSNumber.class]) _paused=[s[@"paused"] boolValue];
        [self updateMenu];
    }
    if (!_ready && same(name,@"changed")) {
        // The helper emits an initial status/change before the state response.
        // Changes after that response should instead refresh the painted UI.
        if (_snapshot) _refreshPending=YES;
        return;
    }
    [self event:name data:data];
}
- (void)detach {
    [_speech cancel];
    ++_generation;
    _snapshot=nil;
    [_web.configuration.userContentController removeScriptMessageHandlerForName:@"circle" contentWorld:WKContentWorld.pageWorld];
    _web.UIDelegate=nil;
    _web.navigationDelegate=nil;
    [_pipe stop];
    _pipe=nil;
    _web=nil;
}
- (void)opened {
    if (_ready || _failed || _closing || !_pageLoaded || !_snapshot) return;
    _ready=YES;
    _snapshot=nil;
    [self updateMenu];
    if (_queuedPage) {
        NSString *p=_queuedPage;_queuedPage=nil;
        [self event:@"navigate" data:p];
    }
    if (_queuedFeedAlert) {
        [self event:@"feedAlert" data:_queuedFeedAlert];
        _queuedFeedAlert=nil;
    }
    if (_refreshPending) [self event:@"changed" data:nil];
}
- (void)deliverInitialState {
    if (!_pageLoaded || !home(_web.URL) || !_snapshot || _delivering || _ready || _failed || _closing) return;
    _delivering=YES;
    NSUInteger generation=_generation;
    // The local agent and the page load independently. Push the first state
    // only once *both* have completed, bypassing early WK script messaging.
    [_web callAsyncJavaScript:@"return typeof window.circleStart === 'function' ? window.circleStart(snapshot) : 'scripts'"
        arguments:@{@"snapshot":_snapshot} inFrame:nil inContentWorld:WKContentWorld.pageWorld
        completionHandler:^(id result, NSError *error){
            if (generation!=self->_generation || self->_ready || self->_failed || self->_closing) return;
            if (str(result) && same(result,@"ready")) { [self opened]; return; }
            self->_bootCode = error ? @"window" : str(result) && same(result,@"scripts") ? @"scripts" : @"draw";
            // The page can still pull this same immutable snapshot if the
            // native injection was interrupted. Do not retry a command here.
        }];
}
- (void)checkStartup:(NSUInteger)generation {
    if (generation!=_generation || _ready || _closing || _failed) return;
    NSString *issue;
    if (!_pageLoaded)
        issue=@"The bundled interface did not finish loading. Quit Circle and reopen it from Applications. (Window W1)";
    else if (!_snapshot && !_helperResponded)
        issue=@"The local agent has not answered. Check for a Keychain prompt behind this window and close any other copy of Circle. (Agent A1)";
    else if (!_snapshot)
        issue=@"The agent started but did not finish reading the workspace. Your data has not been reset. (Workspace A2)";
    else if (same(_bootCode,@"scripts"))
        issue=@"The window opened but the interface scripts did not load. Reopen the copy installed in Applications. (Interface W2)";
    else if (same(_bootCode,@"draw"))
        issue=@"Circle received your data but could not display the workspace. (Interface W3)";
    else issue=@"The workspace opened but the window did not confirm it could display it. (Window W4)";
    [self halt:issue];
}
- (void)start {
    [self detach];
    _failed=NO;
    _ready=NO;
    _pageLoaded=_delivering=_helperResponded=_refreshPending=NO;
    _bootCode=nil;
    NSUInteger generation=_generation;
    NSString *source=[NSString stringWithContentsOfURL:resource(@"Bridge.js") encoding:NSUTF8StringEncoding error:0];
    if(!source.length) {
        [self halt:@"The native bridge is missing. Install a fresh copy of the app in Applications."];
        return;
    }
    WKWebViewConfiguration *config=[WKWebViewConfiguration new];
    config.websiteDataStore=WKWebsiteDataStore.nonPersistentDataStore;
    [config setURLSchemeHandler:[Pages new] forURLScheme:@"circle-local"];
    WKUserContentController *scripts=config.userContentController;
    [scripts addScriptMessageHandlerWithReply:self contentWorld:WKContentWorld.pageWorld name:@"circle"];
    source=[@"window.__circleNativeStart = true; " stringByAppendingString:source];
    [scripts addUserScript:[[WKUserScript alloc] initWithSource:source injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES]];
    _web=[[WKWebView alloc] initWithFrame:(NSRect){{0,0},{940,610}} configuration:config];
    _web.navigationDelegate=self;
    _web.UIDelegate=self;
    _window.contentView=_web;
    _pipe=[AgentPipe new];
    __weak Circle *owner=self;
    _pipe.onEvent=^(NSString *e,id data){[owner receive:e data:data];};
    _pipe.onFailure=^(NSString *note){[owner halt:note];};
    if (![_pipe start]) {
        [self halt:@"Circle could not start the local agent. Check that the entire app is installed in Applications."];
        return;
    }
    [_web loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:startURL]]];
    // This is a read, never a delivery or approval. No Chrome tab is needed.
    [_pipe call:@"state" params:@{} reply:^(id value,NSString *failure){
        Circle *session=owner;
        if(!session || session->_generation!=generation || session->_closing || session->_failed) return;
        session->_helperResponded=YES;
        if(!failure && [value isKindOfClass:NSDictionary.class]) session->_snapshot=jsonText(value);
        if (!session->_snapshot) {
            [session halt:@"The agent could not return a readable workspace. Close any other copy of Circle and try again. (Workspace A3)"];
            return;
        }
        [session deliverInitialState];
    }];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,25LL*NSEC_PER_SEC),dispatch_get_main_queue(),^{
        [owner checkStartup:generation];
    });
}
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    [self buildMenus];
    NSSize display=NSScreen.mainScreen.visibleFrame.size;
    double width=display.width>1376?1320:display.width-56;
    double height=display.height>930?860:display.height-70;
    NSRect frame={{0,0},{width<940?940:width,height<610?610:height}};
    _window=[[NSWindow alloc] initWithContentRect:frame styleMask:(NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable) backing:NSBackingStoreBuffered defer:NO];
    _window.title=@"Circle";
    _window.releasedWhenClosed=NO;
    _window.contentMinSize=(NSSize){940,610};
    [_window center];
    [_window setFrameAutosaveName:@"Circle Main"];
    [self start];
    [self present];
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app {return ![self keepOpen];}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)visible {
    [self present];return YES;
}
- (void)applicationWillTerminate:(NSNotification *)note {
    _closing=YES;
    _ready=NO;
    [self detach];
}
- (void)webView:(WKWebView *)web didFinishNavigation:(WKNavigation *)nav {
    if (web!=_web || _failed) return;
    if (!home(web.URL)) return;
    _pageLoaded=YES;
    [self deliverInitialState];
}
- (void)webView:(WKWebView *)web didFailNavigation:(WKNavigation *)nav withError:(NSError *)error {
    if(web==_web && error.code!=-999) [self halt:@"Circle could not load its bundled interface. The local agent stopped."];
}
- (void)webView:(WKWebView *)web didFailProvisionalNavigation:(WKNavigation *)nav withError:(NSError *)error {
    [self webView:web didFailNavigation:nav withError:error];
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)web {
    if(web==_web) [self halt:@"The window stopped responding. The local agent stopped too. Check Activity before repeating a decision."];
}
- (void)webView:(WKWebView *)web decidePolicyForNavigationAction:(WKNavigationAction *)action decisionHandler:(void (^)(WKNavigationActionPolicy))answer {
    NSURL *url=action.request.URL;
    if(web==_web && action.targetFrame.mainFrame && home(url)) {answer(WKNavigationActionPolicyAllow);return;}
    BOOL link=web==_web && action.navigationType==WKNavigationTypeLinkActivated && action.sourceFrame.mainFrame && home(web.URL);
    answer(WKNavigationActionPolicyCancel);
    if(link) external(url);
}
- (void)userContentController:(WKUserContentController *)ctl didReceiveScriptMessage:(WKScriptMessage *)message replyHandler:(void (^)(id,NSString *))reply {
    if (_closing || _failed || message.webView!=_web || !message.frameInfo.mainFrame ||
        (message.frameInfo.request.URL && !home(message.frameInfo.request.URL)) || !home(_web.URL) || ![message.body isKindOfClass:NSDictionary.class]) {
        reply(nil,@"Request blocked outside the bundled Circle window.");
        return;
    }
    NSDictionary *body=message.body;
    NSString *op=body[@"op"];
    if(!str(op)) {reply(nil,@"Expected an operation.");return;}
    if (same(op,@"initial")) {
        reply(_pageLoaded && _snapshot ? _snapshot : NSNull.null,nil);
    } else if (same(op,@"opened")) {
        [self opened];
        reply(@(_ready),nil);
    } else if(same(op,@"callJSON") || same(op,@"call")) {
        if(!str(body[@"method"]) || ![body[@"params"] isKindOfClass:NSDictionary.class]) {
            reply(nil,@"Expected a method and parameters.");return;
        }
        if (same(op,@"callJSON")) {
            [_pipe call:body[@"method"] params:body[@"params"] reply:^(id value, NSString *error){
                if (error) {reply(nil,error);return;}
                NSString *encoded=jsonText(value);
                if (encoded) reply(encoded,nil);
                else reply(nil,@"The agent returned an unreadable response. Check Activity before trying again.");
            }];
        } else [_pipe call:body[@"method"] params:body[@"params"] reply:reply];
    } else if(same(op,@"voice")) {
        if (!_speech) _speech=[CircleSpeech new];
        reply([_speech command:body inWindow:_window],nil);
    } else if(same(op,@"dictate")) {
        reply(@([NSApplication.sharedApplication sendAction:@selector(startDictation:) to:nil from:nil]),nil);
    } else if(same(op,@"openExternal")) {
        NSURL *url=str(body[@"url"])?[NSURL URLWithString:body[@"url"]]:nil;
        if(!same(url.scheme.lowercaseString,@"https")) {reply(nil,@"Only HTTPS links can open in a browser.");return;}
        reply(@(external(url)),nil);
    } else if(same(op,@"openChrome")) {
        // Launch Chrome without a URL. Only the authenticated extension may
        // open service tabs, and it creates its own window for them.
        NSString *site = str(body[@"site"]) ? body[@"site"] : nil;
        if(!same(site,@"linkedin") && !same(site,@"x")) { reply(nil,@"Choose LinkedIn or X."); return; }
        NSWorkspace *workspace = NSWorkspace.sharedWorkspace;
        NSURL *chrome = [workspace URLForApplicationWithBundleIdentifier:@"com.google.Chrome"];
        if(!chrome) { reply(nil,@"Install Google Chrome to connect LinkedIn and X."); return; }
        NSWorkspaceOpenConfiguration *config = [NSWorkspaceOpenConfiguration configuration];
        config.activates = NO;
        [workspace openApplicationAtURL:chrome configuration:config
          completionHandler:^(NSRunningApplication *app, NSError *error) {
            dispatch_async(dispatch_get_main_queue(), ^{
                if(error || !app) reply(nil,@"Could not open Google Chrome. Start it and try again.");
                else reply(@YES,nil);
            });
        }];
    } else if(same(op,@"extensionFolder")) {
        NSURL *dir=extensionCopy();
        if (!dir) {reply(nil,@"Check ~/Library/Application Support/Circle. If the versioned Extension folder was changed, move it aside and choose Show extension again.");return;}
        [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[dir]];
        reply(dir.path,nil);
    } else if(same(op,@"loginStatus")) {
        reply(@(loginEnabled()),nil);
    } else if(same(op,@"loginToggle")) {
        if(![body[@"enabled"] isKindOfClass:NSNumber.class]) {reply(nil,@"Choose whether to open Circle at login.");return;}
        NSString *error=setLogin([body[@"enabled"] boolValue]);
        [self updateMenu];
        if(error)reply(nil,error);else reply(@(loginEnabled()),nil);
    } else if(same(op,@"pickFile")) {
        NSOpenPanel *panel=NSOpenPanel.openPanel;
        panel.canChooseDirectories=NO;
        panel.canChooseFiles=YES;
        panel.allowsMultipleSelection=NO;
        if([panel runModal]==1 && panel.URL) reply(panel.URL.path,nil);
        else reply(NSNull.null,nil);
    } else if(same(op,@"saveMedia")||same(op,@"saveFile")) {
        NSString *name=body[@"name"];
        if(!str(name) || !name.length) {reply(nil,@"Choose a file name.");return;}
        NSData *bytes=nil;
        if(same(op,@"saveMedia")) {
            NSString *raw=body[@"base64"];
            NSArray *ext=@[@"mp4",@"webm",@"mov",@"png",@"jpg",@"jpeg",@"zip",@"pdf",@"gif"];
            if(str(raw) && raw.length<=45000000 && [ext containsObject:name.pathExtension.lowercaseString])
                bytes=[[NSData alloc] initWithBase64EncodedString:raw options:0];
            if(!bytes.length || bytes.length>(32UL<<20)) {reply(nil,@"Choose a supported export of at most 32 MB.");return;}
        } else {
            NSString *text=body[@"text"];
            if(!str(text)) {reply(nil,@"Expected text to save.");return;}
            bytes=[text dataUsingEncoding:NSUTF8StringEncoding];
        }
        NSSavePanel *panel=NSSavePanel.savePanel;
        panel.nameFieldStringValue=name.lastPathComponent;
        if ([panel runModal]!=1 || !panel.URL) {reply(@NO,nil);return;}
        if (same(name,@"Circle-Recovery.json")) {
            int fd=open(panel.URL.path.fileSystemRepresentation,O_WRONLY|O_CREAT|O_EXCL|O_NOFOLLOW,0600);
            if (fd < 0) { reply(nil,@"Save the recovery file under a new name in a private folder."); return; }
            BOOL ok=write(fd,bytes.bytes,bytes.length)==(ssize_t)bytes.length && fsync(fd)==0;
            if(close(fd)!=0 || !ok) reply(nil,@"Could not save your recovery file. Choose a new location.");
            else reply(@YES,nil);
            return;
        }
        if(![bytes writeToURL:panel.URL options:1 error:0]) reply(nil,@"Could not save this export.");
        else reply(@YES,nil);
    } else reply(nil,@"Unsupported native request.");
}
- (void)webView:(WKWebView *)web runOpenPanelWithParameters:(WKOpenPanelParameters *)opts initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(NSArray<NSURL *> *))answer {
    if(web!=_web || !frame.mainFrame || !home(web.URL)) {answer(nil);return;}
    NSOpenPanel *panel=NSOpenPanel.openPanel;
    panel.canChooseDirectories=NO;
    panel.canChooseFiles=YES;
    panel.allowsMultipleSelection=opts.allowsMultipleSelection;
    answer([panel runModal]==1 ? panel.URLs:nil);
}
- (void)webView:(WKWebView *)web runJavaScriptConfirmPanelWithMessage:(NSString *)text initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(BOOL))answer {
    answer(web==_web && frame.mainFrame && home(web.URL) && confirm(@"Circle",text,@"Continue"));
}
- (void)webView:(WKWebView *)web runJavaScriptAlertPanelWithMessage:(NSString *)text initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(void))answer {
    if(web==_web && frame.mainFrame && home(web.URL)) confirm(@"Circle",text,nil);
    answer();
}
@end

int main(void) {
    @autoreleasepool {
        NSApplication *app=NSApplication.sharedApplication;
        Circle *delegate __attribute__((objc_precise_lifetime))=[Circle new];
        app.delegate=delegate;
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        [app run];
    }
    return 0;
}

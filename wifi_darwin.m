//go:build darwin && !ios && cgo

#import <Cocoa/Cocoa.h>
#import <CoreLocation/CoreLocation.h>
#import <CoreWLAN/CoreWLAN.h>
#include <string.h>

extern void bowelWiFiChanged(void);

@interface BowelNetworkObserver : NSObject <CWEventDelegate, CLLocationManagerDelegate>
@end
static BowelNetworkObserver *observer;
static CLLocationManager *location;
static BOOL watching;

static BOOL watchNetwork(void) {
    CWWiFiClient *client = [CWWiFiClient sharedWiFiClient];
    client.delegate = observer;
    watching = [client startMonitoringEventWithType:CWEventTypeSSIDDidChange error:NULL];
    [client startMonitoringEventWithType:CWEventTypeLinkDidChange error:NULL];
    return watching;
}

@implementation BowelNetworkObserver
- (void)ssidDidChangeForWiFiInterfaceWithName:(NSString *)name { bowelWiFiChanged(); }
- (void)linkDidChangeForWiFiInterfaceWithName:(NSString *)name { bowelWiFiChanged(); }
- (void)wake:(NSNotification *)note { bowelWiFiChanged(); }
- (void)locationManagerDidChangeAuthorization:(CLLocationManager *)manager {
    if (!watching) watchNetwork();
    bowelWiFiChanged();
}
- (void)clientConnectionInterrupted { bowelWiFiChanged(); }
- (void)clientConnectionInvalidated {
    dispatch_async(dispatch_get_main_queue(), ^{
        watching = NO;
        watchNetwork();
        bowelWiFiChanged();
    });
}
@end

// The application owns this observer for the life of the process.
// Initialize the location manager only for opt-in users. Never request GPS fixes.
void bowelWiFiStart(void) {
    if (observer) return;
    observer = [[BowelNetworkObserver alloc] init];
    location = [[CLLocationManager alloc] init];
    location.delegate = observer;
    [[[NSWorkspace sharedWorkspace] notificationCenter] addObserver:observer
        selector:@selector(wake:) name:NSWorkspaceDidWakeNotification object:nil];
    watchNetwork();
}

void bowelWiFiAuthorize(void) {
    if (@available(macOS 11.0, *)) {
        if (location.authorizationStatus == kCLAuthorizationStatusNotDetermined)
            [location requestWhenInUseAuthorization];
    }
}

static NSString *currentName(void) {
    NSData *data = [[[CWWiFiClient sharedWiFiClient] interface] ssidData];
    if (!watching || !data.length || memchr(data.bytes, 0, data.length)) return @"";
    return [[[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding] autorelease] ?: @"";
}

char *bowelWiFiName(void) {
    @autoreleasepool {
        return strdup(currentName().UTF8String);
    }
}

// nil cancels, an empty string restores manual control.
char *bowelWiFiEdit(const char *saved) {
    @autoreleasepool {
        bowelWiFiStart();
        if (!watching) watchNetwork();
        NSString *old = [NSString stringWithUTF8String:saved];
        NSString *name = currentName();
        NSAlert *alert = [[[NSAlert alloc] init] autorelease];
        alert.messageText = @"按 Wi-Fi 选择出口";
        NSString *info = @"连接这个 Wi-Fi 时直连，离开或读不到名称时使用已选节点。请只用于可信网络，同名 Wi-Fi 也会匹配。";
        if (!watching)
            info = @"无法监听 Wi-Fi 变化，暂时使用已选节点。请检查系统权限后重试。";
        else if (!name.length)
            info = [info stringByAppendingString:@"\n目前读不到 Wi-Fi 名称，请检查网络和系统设置中的定位服务权限。"];
        alert.informativeText = info;
        NSTextField *field = [[[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 310, 24)] autorelease];
        field.placeholderString = @"Wi-Fi 名称（SSID）";
        field.stringValue = old.length ? old : name;
        alert.accessoryView = field;
        [alert addButtonWithTitle:@"保存"];
        [alert addButtonWithTitle:@"取消"];
        if (old.length) [alert addButtonWithTitle:@"关闭自动切换"];
        [alert.window setInitialFirstResponder:field];
        for (;;) {
            NSModalResponse answer = [alert runModal];
            if (answer == NSAlertThirdButtonReturn) return strdup("");
            if (answer != NSAlertFirstButtonReturn) return NULL;
            NSUInteger n = [field.stringValue lengthOfBytesUsingEncoding:NSUTF8StringEncoding];
            if (n && n <= 32 && strlen(field.stringValue.UTF8String) == n) {
                bowelWiFiAuthorize();
                return strdup(field.stringValue.UTF8String);
            }
            alert.informativeText = @"请输入 1 到 32 字节的 Wi-Fi 名称。";
        }
    }
}

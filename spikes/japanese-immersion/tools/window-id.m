// Print the on-screen normal-layer window ID belonging to the native QA process.
#import <Foundation/Foundation.h>
#import <CoreGraphics/CoreGraphics.h>

int main(int argc, char **argv) {
    @autoreleasepool {
        if (argc != 2) return 2;
        NSInteger pid = [@(argv[1]) integerValue];
        NSArray *windows = CFBridgingRelease(CGWindowListCopyWindowInfo(
            kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID));
        for (NSDictionary *window in windows) {
            if ([window[(NSString *)kCGWindowOwnerPID] integerValue] == pid &&
                [window[(NSString *)kCGWindowLayer] integerValue] == 0) {
                printf("%u\n", [window[(NSString *)kCGWindowNumber] unsignedIntValue]);
                return 0;
            }
        }
        return 1;
    }
}

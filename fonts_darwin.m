//go:build darwin && cgo

#import <AppKit/AppKit.h>
#include <string.h>

static void addFile(NSMutableData *out, NSString *weight, NSFont *font) {
    NSURL *url = [font.fontDescriptor objectForKey:(NSString *)kCTFontURLAttribute];
    if (!url.path) return;
    for (NSString *field in @[weight, url.path, font.fontName]) {
        const char *s = field.UTF8String;
        [out appendBytes:s length:strlen(s) + 1]; // with its NUL
    }
}

// Return the weight ("r" or "b"), file, and PostScript name of each font in
// names (one per line), each NUL-terminated, so Go can select a face in a TTC.
char *rexFontFiles(const char *names, size_t *len) {
    @autoreleasepool {
        NSMutableData *out = [NSMutableData data];
        for (NSString *name in [@(names) componentsSeparatedByString:@"\n"]) {
            NSFont *font = [NSFont fontWithName:name size:14];
            if (!font) continue;
            addFile(out, @"r", font);
            addFile(out, @"b", [[NSFontManager sharedFontManager]
                convertFont:font toHaveTrait:NSBoldFontMask] ?: font);
        }
        *len = out.length;
        return out.length ? memcpy(malloc(out.length), out.bytes, out.length) : NULL;
    }
}

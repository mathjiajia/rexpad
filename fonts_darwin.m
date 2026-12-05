//go:build darwin && cgo

#import <AppKit/AppKit.h>
#include <string.h>

// Return file paths and PostScript names so Go can select a face in a TTC.
char *rexFontFiles(int bold) {
    @autoreleasepool {
        NSDictionary *prefs = [[NSUserDefaults standardUserDefaults]
            persistentDomainForName:@"com.superlogical.rex"];
        NSMutableArray *names = [NSMutableArray array];
        NSString *primary = prefs[@"Workspace.terminalFontName"];
        if (primary.length) [names addObject:primary];
        [names addObjectsFromArray:prefs[@"Workspace.terminalFallbackFontNames"] ?: @[]];

        NSMutableArray *files = [NSMutableArray array];
        for (NSString *name in names) {
            NSFont *font = [NSFont fontWithName:name size:14];
            if (!font) continue;
            if (bold) font = [[NSFontManager sharedFontManager]
                convertFont:font toHaveTrait:NSBoldFontMask] ?: font;
            NSURL *url = [font.fontDescriptor objectForKey:(NSString *)kCTFontURLAttribute];
            if (url.path) [files addObject:@{@"path":url.path, @"name":font.fontName}];
        }
        NSData *json = [NSJSONSerialization dataWithJSONObject:files options:0 error:NULL];
        return json ? strndup(json.bytes, json.length) : NULL;
    }
}

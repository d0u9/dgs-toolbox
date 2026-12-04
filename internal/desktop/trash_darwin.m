#import <Foundation/Foundation.h>
#include <string.h>

char *dgs_trash(const char *path, char **failure) {
    @autoreleasepool {
        NSURL *source = [NSURL fileURLWithFileSystemRepresentation:path
                                                      isDirectory:NO
                                                    relativeToURL:nil];
        NSURL *destination = nil;
        NSError *error = nil;
        if (![[NSFileManager defaultManager] trashItemAtURL:source
                                           resultingItemURL:&destination
                                                      error:&error]) {
            const char *description = error.localizedDescription.UTF8String;
            *failure = strdup(description ? description : "Could not move the item to Trash");
            return NULL;
        }
        const char *result = destination.fileSystemRepresentation;
        return strdup(result ? result : "");
    }
}

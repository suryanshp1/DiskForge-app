package apfs

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation

#import <Foundation/Foundation.h>
#include <stdlib.h>

static int df_trash_item(const char *path, char **err_out) {
    @autoreleasepool {
        NSString *nsPath = [NSString stringWithUTF8String:path];
        NSURL *url = [NSURL fileURLWithPath:nsPath];
        NSURL *resultingURL = nil;
        NSError *err = nil;
        BOOL ok = [[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:&resultingURL error:&err];
        if (!ok) {
            if (err && err_out) {
                *err_out = strdup([[err localizedDescription] UTF8String]);
            }
            return -1;
        }
        return 0;
    }
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// TrashItem moves a file or directory to macOS Trash via NSFileManager,
// preserving Finder "Put Back" restoration metadata.
func TrashItem(path string) error {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	var cErr *C.char
	rc := C.df_trash_item(cPath, &cErr)
	if rc != 0 {
		msg := "failed to move item to Trash"
		if cErr != nil {
			msg = C.GoString(cErr)
			C.free(unsafe.Pointer(cErr))
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

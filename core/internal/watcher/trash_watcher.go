package watcher

/*
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation
#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>

extern void goFSEventCallback(char *path);

static void df_fsevent_cb(
    ConstFSEventStreamRef streamRef,
    void *clientCallBackInfo,
    size_t numEvents,
    void *eventPaths,
    const FSEventStreamEventFlags eventFlags[],
    const FSEventStreamEventId eventIds[]
) {
    char **paths = (char **)eventPaths;
    for (size_t i = 0; i < numEvents; i++) {
        if (paths[i]) {
            goFSEventCallback(paths[i]);
        }
    }
}

typedef struct {
    FSEventStreamRef stream;
    dispatch_queue_t queue;
} df_fsevent_handle_t;

static df_fsevent_handle_t df_start_fsevent_stream(const char *watchPath) {
    df_fsevent_handle_t h = {NULL, NULL};
    CFStringRef cfPath = CFStringCreateWithCString(kCFAllocatorDefault, watchPath, kCFStringEncodingUTF8);
    CFArrayRef pathsToWatch = CFArrayCreate(kCFAllocatorDefault, (const void **)&cfPath, 1, &kCFTypeArrayCallBacks);
    FSEventStreamContext ctx = {0, NULL, NULL, NULL, NULL};

    FSEventStreamRef stream = FSEventStreamCreate(
        kCFAllocatorDefault,
        &df_fsevent_cb,
        &ctx,
        pathsToWatch,
        kFSEventStreamEventIdSinceNow,
        1.0,
        kFSEventStreamCreateFlagFileEvents
    );
    CFRelease(pathsToWatch);
    CFRelease(cfPath);
    if (!stream) return h;

    dispatch_queue_t q = dispatch_queue_create("com.diskforge.fsevents", DISPATCH_QUEUE_SERIAL);
    FSEventStreamSetDispatchQueue(stream, q);
    FSEventStreamStart(stream);
    h.stream = stream;
    h.queue = q;
    return h;
}

static void df_stop_fsevent_stream(df_fsevent_handle_t h) {
    if (h.stream) {
        FSEventStreamStop(h.stream);
        FSEventStreamInvalidate(h.stream);
        FSEventStreamRelease(h.stream);
    }
}
*/
import "C"

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"diskforge-core/internal/devtools"
	"diskforge-core/internal/types"
)

var (
	callbackMu sync.Mutex
	onTrashApp func(types.TrashEvent)
	seenApps   = map[string]int64{}
)

//export goFSEventCallback
func goFSEventCallback(cpath *C.char) {
	if cpath == nil {
		return
	}
	p := C.GoString(cpath)
	if !strings.HasSuffix(strings.ToLower(p), ".app") {
		return
	}
	base := filepath.Base(p)
	appName := strings.TrimSuffix(base, ".app")
	if appName == "" {
		return
	}
	now := time.Now().Unix()
	callbackMu.Lock()
	last := seenApps[base]
	if now-last < 15 {
		callbackMu.Unlock()
		return
	}
	seenApps[base] = now
	cb := onTrashApp
	callbackMu.Unlock()

	if cb != nil {
		go func() {
			if _, err := os.Stat(filepath.Join("/Applications", base)); err == nil {
				return
			}
			leftovers := devtools.InspectAppLeftovers()
			var total uint64
			var cnt int
			lowerName := strings.ToLower(appName)
			for _, grp := range leftovers {
				if strings.EqualFold(grp.AppName, lowerName) {
					total += grp.TotalBytes
					cnt += len(grp.Items)
				}
			}
			cb(types.TrashEvent{
				AppName:       appName,
				AppPath:       p,
				TimestampUnix: now,
				LeftoverBytes: total,
				LeftoverCount: cnt,
			})
		}()
	}
}

// StartTrashSentinel starts a macOS CoreServices FSEvents listener on ~/.Trash.
func StartTrashSentinel(stopCh <-chan struct{}, handler func(types.TrashEvent)) {
	callbackMu.Lock()
	onTrashApp = handler
	callbackMu.Unlock()

	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	trashDir := filepath.Join(home, ".Trash")
	if _, err := os.Stat(trashDir); err != nil {
		return
	}

	go func() {
		cPath := C.CString(trashDir)
		handle := C.df_start_fsevent_stream(cPath)
		C.free(unsafe.Pointer(cPath))
		if handle.stream == nil {
			return
		}
		<-stopCh
		C.df_stop_fsevent_stream(handle)
	}()
}

package apfs

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation

#include <sys/xattr.h>
#include <stdlib.h>
#include <string.h>
#import <Foundation/Foundation.h>

static int df_get_xattr_raw(const char *path, const char *name, void *buf, size_t buf_len, ssize_t *out_len) {
	ssize_t n = getxattr(path, name, buf, buf_len, 0, XATTR_NOFOLLOW);
	if (n < 0) {
		*out_len = 0;
		return -1;
	}
	*out_len = n;
	return 0;
}

static int df_set_xattr_raw(const char *path, const char *name, const void *buf, size_t buf_len) {
	return setxattr(path, name, buf, buf_len, 0, XATTR_NOFOLLOW);
}

// Decodes com.apple.metadata:kMDItemWhereFroms binary plist and writes the first http(s) URL into out_buf.
static int df_decode_where_froms_plist(const void *plist_bytes, size_t len, char *out_buf, size_t out_cap) {
	if (!plist_bytes || len == 0 || !out_buf || out_cap == 0) return -1;
	out_buf[0] = '\0';
	@autoreleasepool {
		NSData *data = [NSData dataWithBytes:plist_bytes length:len];
		NSError *err = nil;
		id obj = [NSPropertyListSerialization propertyListWithData:data
														   options:NSPropertyListImmutable
															format:NULL
															 error:&err];
		if (!obj || ![obj isKindOfClass:[NSArray class]]) {
			return -1;
		}
		NSArray *arr = (NSArray *)obj;
		for (id item in arr) {
			if (![item isKindOfClass:[NSString class]]) continue;
			NSString *s = (NSString *)item;
			if ([s hasPrefix:@"http://"] || [s hasPrefix:@"https://"]) {
				const char *utf8 = [s UTF8String];
				if (utf8 && utf8[0] != '\0') {
					strlcpy(out_buf, utf8, out_cap);
					return 0;
				}
			}
		}
		if ([arr count] > 0 && [arr[0] isKindOfClass:[NSString class]]) {
			const char *utf8 = [(NSString *)arr[0] UTF8String];
			if (utf8 && utf8[0] != '\0') {
				strlcpy(out_buf, utf8, out_cap);
				return 0;
			}
		}
	}
	return -1;
}
*/
import "C"

import (
	"net/url"
	"os"
	"strings"
	"unsafe"

	"diskforge-core/internal/types"
)

// GetXattrRaw reads up to maxLen bytes of an extended attribute without following symlinks.
func GetXattrRaw(path, name string, maxLen int) ([]byte, bool) {
	if maxLen <= 0 {
		maxLen = 4096
	}
	cPath := C.CString(path)
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cPath))
	defer C.free(unsafe.Pointer(cName))

	buf := make([]byte, maxLen)
	var outLen C.ssize_t
	rc := C.df_get_xattr_raw(cPath, cName, unsafe.Pointer(&buf[0]), C.size_t(len(buf)), &outLen)
	if rc != 0 || outLen <= 0 {
		return nil, false
	}
	n := int(outLen)
	if n > len(buf) {
		n = len(buf)
	}
	return buf[:n], true
}

// SetXattrRaw writes raw extended attribute bytes on macOS without following symlinks.
func SetXattrRaw(path, name string, val []byte) error {
	cPath := C.CString(path)
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cPath))
	defer C.free(unsafe.Pointer(cName))

	var ptr unsafe.Pointer
	if len(val) > 0 {
		ptr = unsafe.Pointer(&val[0])
	}
	if rc := C.df_set_xattr_raw(cPath, cName, ptr, C.size_t(len(val))); rc != 0 {
		return os.ErrInvalid
	}
	return nil
}

// ParseQuarantineAgent extracts the downloading app name from macOS com.apple.quarantine.
func ParseQuarantineAgent(raw string) string {
	trimmed := strings.TrimRight(raw, "\x00\r\n ")
	parts := strings.Split(trimmed, ";")
	if len(parts) < 3 {
		return ""
	}
	return strings.TrimSpace(parts[2])
}

// FriendlySourceLabel maps well-known hosts and quarantine agents to concise labels.
func FriendlySourceLabel(host, agent string) string {
	h := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(host), "www."))
	switch {
	case h == "github.com" || strings.HasSuffix(h, ".github.com") || strings.HasSuffix(h, ".githubusercontent.com"):
		return "GitHub"
	case h == "mail.google.com":
		return "Gmail"
	case h == "drive.google.com" || h == "docs.google.com":
		return "Google Drive"
	case h == "chatgpt.com" || h == "chat.openai.com" || strings.HasSuffix(h, ".oaiusercontent.com"):
		return "ChatGPT"
	case h == "claude.ai":
		return "Claude"
	case h == "huggingface.co" || strings.HasSuffix(h, ".huggingface.co"):
		return "Hugging Face"
	case strings.Contains(h, "slack"):
		return "Slack"
	case strings.Contains(h, "whatsapp"):
		return "WhatsApp"
	case h == "canva.com" || strings.HasSuffix(h, ".canva.com"):
		return "Canva"
	case h == "x.com" || h == "twitter.com" || strings.HasSuffix(h, ".twimg.com"):
		return "X"
	case h == "figma.com" || strings.HasSuffix(h, ".figma.com"):
		return "Figma"
	case h == "notion.so" || strings.HasSuffix(h, ".notion.so"):
		return "Notion"
	case h == "discord.com" || strings.HasSuffix(h, ".discordapp.com") || strings.HasSuffix(h, ".discordapp.net"):
		return "Discord"
	case h != "":
		return h
	case agent != "":
		return agent
	default:
		return ""
	}
}

// ReadDownloadProvenance reads macOS quarantine and kMDItemWhereFroms metadata without
// invoking Spotlight processes or materializing dataless files.
func ReadDownloadProvenance(path string) types.DownloadProvenance {
	var prov types.DownloadProvenance

	if raw, ok := GetXattrRaw(path, "com.apple.quarantine", 512); ok {
		prov.Agent = ParseQuarantineAgent(string(raw))
	}

	if wfRaw, ok := GetXattrRaw(path, "com.apple.metadata:kMDItemWhereFroms", 8192); ok {
		outBuf := make([]byte, 2048)
		if C.df_decode_where_froms_plist(
			unsafe.Pointer(&wfRaw[0]),
			C.size_t(len(wfRaw)),
			(*C.char)(unsafe.Pointer(&outBuf[0])),
			C.size_t(len(outBuf)),
		) == 0 {
			uStr := C.GoString((*C.char)(unsafe.Pointer(&outBuf[0])))
			prov.OriginURL = uStr
			if u, err := url.Parse(uStr); err == nil && u.Host != "" {
				prov.OriginHost = strings.ToLower(u.Hostname())
			}
		}
	}

	prov.SourceLabel = FriendlySourceLabel(prov.OriginHost, prov.Agent)
	return prov
}

// ListMountedVolumeNames returns lowercased volume names under /Volumes to guard active DMGs.
func ListMountedVolumeNames() []string {
	entries, err := os.ReadDir("/Volumes")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, strings.ToLower(e.Name()))
	}
	return names
}

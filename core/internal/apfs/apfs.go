package apfs

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework CoreFoundation

#include <sys/attr.h>
#include <sys/clonefile.h>
#include <sys/mount.h>
#include <sys/resource.h>
#include <sys/stat.h>
#include <sys/types.h>
#include <sys/unistd.h>
#include <sys/vnode.h>
#include <fcntl.h>
#include <unistd.h>
#include <stdlib.h>
#include <string.h>
#include <errno.h>
#import <Foundation/Foundation.h>

#ifndef IOPOL_MATERIALIZE_DATALESS_FILES_OFF
#define IOPOL_MATERIALIZE_DATALESS_FILES_OFF 1
#endif

static int df_disable_dataless_materialization(void) {
    return setiopolicy_np(
        IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES,
        IOPOL_SCOPE_PROCESS,
        IOPOL_MATERIALIZE_DATALESS_FILES_OFF
    );
}

typedef struct {
    char *name;
    uint32_t obj_type;
    uint32_t dev_id;
    uint32_t flags;
    uint32_t mnt_status;
    uint64_t file_id;
    int64_t mtime_sec;
    uint32_t link_count;
    uint64_t alloc_size;
    uint64_t data_length;
    uint64_t private_size;
    uint64_t clone_id;
    uint32_t clone_refcnt;
    uint32_t err;
} df_bulk_entry_t;

typedef struct {
    df_bulk_entry_t *entries;
    int count;
    int cap;
    int err_no;
} df_bulk_batch_t;

static void df_free_batch(df_bulk_batch_t *batch) {
    if (!batch) return;
    for (int i = 0; i < batch->count; i++) {
        if (batch->entries[i].name) {
            free(batch->entries[i].name);
        }
    }
    free(batch->entries);
    batch->entries = NULL;
    batch->count = 0;
    batch->cap = 0;
}

static df_bulk_batch_t df_read_dir_bulk(const char *path) {
    df_bulk_batch_t out = {NULL, 0, 0, 0};
    int fd = open(path, O_RDONLY | O_DIRECTORY | O_NOFOLLOW);
    if (fd < 0) {
        out.err_no = errno;
        return out;
    }

    struct attrlist alist;
    memset(&alist, 0, sizeof(alist));
    alist.bitmapcount = ATTR_BIT_MAP_COUNT;
    alist.commonattr = ATTR_CMN_RETURNED_ATTRS |
                       ATTR_CMN_NAME |
                       ATTR_CMN_DEVID |
                       ATTR_CMN_OBJTYPE |
                       ATTR_CMN_MODTIME |
                       ATTR_CMN_FLAGS |
                       ATTR_CMN_FILEID |
                       ATTR_CMN_ERROR;
    alist.dirattr = ATTR_DIR_MOUNTSTATUS;
    alist.fileattr = ATTR_FILE_LINKCOUNT |
                     ATTR_FILE_ALLOCSIZE |
                     ATTR_FILE_DATALENGTH;
    alist.forkattr = ATTR_CMNEXT_PRIVATESIZE |
                     ATTR_CMNEXT_CLONEID |
                     ATTR_CMNEXT_CLONE_REFCNT;

    const size_t bufSize = 128 * 1024;
    char *buf = (char *)malloc(bufSize);
    if (!buf) {
        close(fd);
        out.err_no = ENOMEM;
        return out;
    }

    uint64_t options = FSOPT_ATTR_CMN_EXTENDED | FSOPT_NOFOLLOW;

    for (;;) {
        int ret = getattrlistbulk(fd, &alist, buf, bufSize, options);
        if (ret < 0) {
            if (errno != EAGAIN) {
                out.err_no = errno;
            }
            break;
        }
        if (ret == 0) {
            break;
        }

        char *ptr = buf;
        for (int i = 0; i < ret; i++) {
            uint32_t entryLen = *(uint32_t *)ptr;
            char *field = ptr + sizeof(uint32_t);

            attribute_set_t returned;
            memcpy(&returned, field, sizeof(attribute_set_t));
            field += sizeof(attribute_set_t);

            df_bulk_entry_t item;
            memset(&item, 0, sizeof(item));
            item.link_count = 1;
            item.clone_refcnt = 1;

            if (returned.commonattr & ATTR_CMN_NAME) {
                attrreference_t *nameRef = (attrreference_t *)field;
                const char *namePtr = field + nameRef->attr_dataoffset;
                size_t nlen = nameRef->attr_length;
                if (nlen > 0 && nlen < 4096) {
                    item.name = strndup(namePtr, nlen);
                }
                field += sizeof(attrreference_t);
            }
            if (returned.commonattr & ATTR_CMN_DEVID) {
                dev_t d = *(dev_t *)field;
                item.dev_id = (uint32_t)d;
                field += sizeof(dev_t);
            }
            if (returned.commonattr & ATTR_CMN_OBJTYPE) {
                item.obj_type = *(fsobj_type_t *)field;
                field += sizeof(fsobj_type_t);
            }
            if (returned.commonattr & ATTR_CMN_MODTIME) {
                struct timespec ts;
                memcpy(&ts, field, sizeof(struct timespec));
                item.mtime_sec = (int64_t)ts.tv_sec;
                field += sizeof(struct timespec);
            }
            if (returned.commonattr & ATTR_CMN_FLAGS) {
                item.flags = *(uint32_t *)field;
                field += sizeof(uint32_t);
            }
            if (returned.commonattr & ATTR_CMN_FILEID) {
                item.file_id = *(uint64_t *)field;
                field += sizeof(uint64_t);
            }
            if (returned.commonattr & ATTR_CMN_ERROR) {
                item.err = *(uint32_t *)field;
                field += sizeof(uint32_t);
            }

            if (returned.dirattr & ATTR_DIR_MOUNTSTATUS) {
                item.mnt_status = *(uint32_t *)field;
                field += sizeof(uint32_t);
            }

            if (returned.fileattr & ATTR_FILE_LINKCOUNT) {
                item.link_count = *(uint32_t *)field;
                field += sizeof(uint32_t);
            }
            if (returned.fileattr & ATTR_FILE_ALLOCSIZE) {
                off_t sz = *(off_t *)field;
                item.alloc_size = sz > 0 ? (uint64_t)sz : 0;
                field += sizeof(off_t);
            }
            if (returned.fileattr & ATTR_FILE_DATALENGTH) {
                off_t dl = *(off_t *)field;
                item.data_length = dl > 0 ? (uint64_t)dl : 0;
                field += sizeof(off_t);
            }

            if (returned.forkattr & ATTR_CMNEXT_PRIVATESIZE) {
                off_t ps = *(off_t *)field;
                item.private_size = ps > 0 ? (uint64_t)ps : 0;
                field += sizeof(off_t);
            } else {
                item.private_size = item.alloc_size;
            }
            if (returned.forkattr & ATTR_CMNEXT_CLONEID) {
                item.clone_id = *(uint64_t *)field;
                field += sizeof(uint64_t);
            }
            if (returned.forkattr & ATTR_CMNEXT_CLONE_REFCNT) {
                item.clone_refcnt = *(uint32_t *)field;
                field += sizeof(uint32_t);
            }

            if (item.name && strcmp(item.name, ".") != 0 && strcmp(item.name, "..") != 0) {
                if (out.count >= out.cap) {
                    int newCap = out.cap == 0 ? 64 : out.cap * 2;
                    df_bulk_entry_t *tmp = (df_bulk_entry_t *)realloc(out.entries, (size_t)newCap * sizeof(df_bulk_entry_t));
                    if (!tmp) {
                        free(item.name);
                        out.err_no = ENOMEM;
                        break;
                    }
                    out.entries = tmp;
                    out.cap = newCap;
                }
                out.entries[out.count++] = item;
            } else if (item.name) {
                free(item.name);
            }

            ptr += entryLen;
        }
    }

    free(buf);
    close(fd);
    return out;
}

typedef struct {
    uint64_t total_bytes;
    uint64_t physically_free_bytes;
    uint64_t available_bytes;
    char *volume_name;
    char *fs_type;
    int err_no;
} df_vol_metrics_t;

static df_vol_metrics_t df_get_volume_metrics(const char *path) {
    df_vol_metrics_t m;
    memset(&m, 0, sizeof(m));

    @autoreleasepool {
        NSString *nsPath = [NSString stringWithUTF8String:path];
        NSURL *url = [NSURL fileURLWithPath:nsPath];
        NSError *err = nil;

        NSDictionary<NSURLResourceKey, id> *vals = [url resourceValuesForKeys:@[
            NSURLVolumeTotalCapacityKey,
            NSURLVolumeAvailableCapacityKey,
            NSURLVolumeAvailableCapacityForImportantUsageKey,
            NSURLVolumeNameKey,
            NSURLVolumeLocalizedFormatDescriptionKey
        ] error:&err];

        if (vals) {
            NSNumber *tot = vals[NSURLVolumeTotalCapacityKey];
            NSNumber *phys = vals[NSURLVolumeAvailableCapacityKey];
            NSNumber *avail = vals[NSURLVolumeAvailableCapacityForImportantUsageKey];
            NSString *vname = vals[NSURLVolumeNameKey];
            NSString *fst = vals[NSURLVolumeLocalizedFormatDescriptionKey];

            if (tot) m.total_bytes = [tot unsignedLongLongValue];
            if (phys) m.physically_free_bytes = [phys unsignedLongLongValue];
            if (avail) m.available_bytes = [avail unsignedLongLongValue];
            if (vname) m.volume_name = strdup([vname UTF8String]);
            if (fst) m.fs_type = strdup([fst UTF8String]);
        } else {
            m.err_no = err ? (int)err.code : -1;
        }
    }

    if (m.total_bytes == 0) {
        struct statfs sfs;
        if (statfs(path, &sfs) == 0) {
            m.total_bytes = (uint64_t)sfs.f_blocks * (uint64_t)sfs.f_bsize;
            m.physically_free_bytes = (uint64_t)sfs.f_bfree * (uint64_t)sfs.f_bsize;
            m.available_bytes = (uint64_t)sfs.f_bavail * (uint64_t)sfs.f_bsize;
            if (!m.fs_type) m.fs_type = strdup(sfs.f_fstypename);
        }
    }
    return m;
}

static void df_free_vol_metrics(df_vol_metrics_t *m) {
    if (m->volume_name) free(m->volume_name);
    if (m->fs_type) free(m->fs_type);
}

static int df_replace_with_clone(const char *canonical_path, const char *target_path) {
    char tmp_path[PATH_MAX];
    snprintf(tmp_path, sizeof(tmp_path), "%s.dfclone.%d", target_path, getpid());

    if (clonefile(canonical_path, tmp_path, 0) != 0) {
        return errno;
    }

    struct stat st;
    if (stat(target_path, &st) == 0) {
        chmod(tmp_path, st.st_mode & 07777);
    }

    if (rename(tmp_path, target_path) != 0) {
        int e = errno;
        unlink(tmp_path);
        return e;
    }
    return 0;
}
*/
import "C"

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"diskforge-core/internal/types"
)

const (
	SfFirmlink uint32 = 0x00800000
	SfDataless uint32 = 0x40000000

	VReg uint32 = 1
	VDir uint32 = 2
	VLnk uint32 = 5

	DirMntStatusMntPoint uint32 = 0x00000001
)

type BulkEntry struct {
	Name        string
	IsDir       bool
	IsSymlink   bool
	IsMount     bool
	IsFirmlink  bool
	IsDataless  bool
	DevID       uint32
	Flags       uint32
	FileID      uint64
	MtimeUnix   int64
	LinkCount   uint32
	AllocSize   uint64
	DataLength  uint64
	PrivateSize uint64
	CloneID     uint64
	CloneRefCnt uint32
	ErrCode     uint32
}

// DisableDatalessMaterialization prevents macOS from automatically downloading
// evicted iCloud / FileProvider placeholders when stat/read operations touch them.
func DisableDatalessMaterialization() error {
	rc := C.df_disable_dataless_materialization()
	if rc != 0 {
		return fmt.Errorf("setiopolicy_np failed: %d", rc)
	}
	return nil
}

// ReadDirBulk invokes Darwin getattrlistbulk(2) for batched APFS metadata retrieval.
func ReadDirBulk(dirPath string) ([]BulkEntry, error) {
	cPath := C.CString(dirPath)
	defer C.free(unsafe.Pointer(cPath))

	batch := C.df_read_dir_bulk(cPath)
	defer C.df_free_batch(&batch)

	if batch.count == 0 && batch.err_no != 0 {
		return nil, syscall.Errno(batch.err_no)
	}

	entries := make([]BulkEntry, 0, int(batch.count))
	if batch.count > 0 {
		slice := unsafe.Slice(batch.entries, int(batch.count))
		for _, e := range slice {
			name := ""
			if e.name != nil {
				name = C.GoString(e.name)
			}
			entries = append(entries, BulkEntry{
				Name:        name,
				IsDir:       uint32(e.obj_type) == VDir,
				IsSymlink:   uint32(e.obj_type) == VLnk,
				IsMount:     (uint32(e.mnt_status) & DirMntStatusMntPoint) != 0,
				IsFirmlink:  (uint32(e.flags) & SfFirmlink) != 0,
				IsDataless:  (uint32(e.flags) & SfDataless) != 0,
				DevID:       uint32(e.dev_id),
				Flags:       uint32(e.flags),
				FileID:      uint64(e.file_id),
				MtimeUnix:   int64(e.mtime_sec),
				LinkCount:   uint32(e.link_count),
				AllocSize:   uint64(e.alloc_size),
				DataLength:  uint64(e.data_length),
				PrivateSize: uint64(e.private_size),
				CloneID:     uint64(e.clone_id),
				CloneRefCnt: uint32(e.clone_refcnt),
				ErrCode:     uint32(e.err),
			})
		}
	}
	return entries, nil
}

// GetVolumeMetrics returns APFS-honest Physically Free, Purgeable, Available, and Used bytes.
func GetVolumeMetrics(volumePath string) types.VolumeMetrics {
	if volumePath == "" {
		volumePath = "/"
	}
	cPath := C.CString(volumePath)
	defer C.free(unsafe.Pointer(cPath))

	cm := C.df_get_volume_metrics(cPath)
	defer C.df_free_vol_metrics(&cm)

	total := uint64(cm.total_bytes)
	physFree := uint64(cm.physically_free_bytes)
	avail := uint64(cm.available_bytes)
	if avail < physFree {
		avail = physFree
	}
	purgeable := uint64(0)
	if avail > physFree {
		purgeable = avail - physFree
	}
	used := uint64(0)
	if total > physFree {
		used = total - physFree
	}

	volName := "Macintosh HD"
	if cm.volume_name != nil {
		volName = C.GoString(cm.volume_name)
	}
	fsType := "APFS"
	if cm.fs_type != nil {
		fsType = C.GoString(cm.fs_type)
	}

	freePct := 0.0
	if total > 0 {
		freePct = (float64(physFree) / float64(total)) * 100.0
	}

	const gb = uint64(1000 * 1000 * 1000)
	return types.VolumeMetrics{
		VolumePath:               volumePath,
		VolumeName:               volName,
		Filesystem:               fsType,
		TotalBytes:               total,
		PhysicallyFreeBytes:      physFree,
		AvailableBytes:           avail,
		PurgeableBytes:           purgeable,
		UsedBytes:                used,
		FreePercent:              freePct,
		WearWarning:              total > 0 && freePct < 15.0,
		CriticalSpaceAlert:       total > 0 && physFree < 10*gb,
		PurgeableDivergenceAlert: purgeable > 30*gb && physFree < 25*gb,
	}
}

// ReplaceWithClone performs a non-destructive APFS clonefile(2) replacement of targetPath
// using canonicalPath on the same APFS volume.
func ReplaceWithClone(canonicalPath, targetPath string) error {
	cCanon := C.CString(canonicalPath)
	defer C.free(unsafe.Pointer(cCanon))
	cTarget := C.CString(targetPath)
	defer C.free(unsafe.Pointer(cTarget))

	rc := C.df_replace_with_clone(cCanon, cTarget)
	if rc != 0 {
		return fmt.Errorf("clonefile replace failed: %s", syscall.Errno(rc).Error())
	}
	return nil
}

// LoadFirmlinkPaths parses /usr/share/firmlinks and /etc/synthetic.conf to return
// absolute mount/firmlink targets so scanning `/` and `/System/Volumes/Data` never double-counts.
func LoadFirmlinkPaths() map[string]bool {
	out := map[string]bool{
		"/System/Volumes/Data": true,
		"/dev":                 true,
		"/net":                 true,
		"/home":                true,
	}

	if f, err := os.Open("/usr/share/firmlinks"); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 1 {
				p := "/" + strings.TrimPrefix(fields[0], "/")
				out[filepath.Clean(p)] = true
			}
			if len(fields) >= 2 {
				dataPath := "/System/Volumes/Data/" + strings.TrimPrefix(fields[1], "/")
				out[filepath.Clean(dataPath)] = true
			}
		}
	}

	if f, err := os.Open("/etc/synthetic.conf"); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 1 {
				out[filepath.Clean("/"+fields[0])] = true
			}
		}
	}

	return out
}

package devtools

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"diskforge-core/internal/apfs"
	"diskforge-core/internal/rules"
	"diskforge-core/internal/types"
)

// InspectEverydayClutter scans ~/Downloads, ~/Desktop, and ~/Pictures/Screenshots
// for stale installers (.dmg/.pkg/.iso), old screenshots, and forgotten large downloads.
func InspectEverydayClutter(minInstallerAgeDays int) []types.CleanCandidate {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return []types.CleanCandidate{}
	}
	roots := []string{
		filepath.Join(home, "Downloads"),
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "Pictures", "Screenshots"),
	}
	return InspectEverydayClutterInRoots(roots, minInstallerAgeDays, apfs.ListMountedVolumeNames())
}

// InspectEverydayClutterInRoots is the testable clutter scanner accepting explicit roots and mounted volume names.
func InspectEverydayClutterInRoots(roots []string, minInstallerAgeDays int, mountedVolumes []string) []types.CleanCandidate {
	if minInstallerAgeDays <= 0 {
		minInstallerAgeDays = 7
	}
	now := time.Now()
	installerCutoff := now.Add(-time.Duration(minInstallerAgeDays) * 24 * time.Hour).Unix()
	screenshotCutoff := now.Add(-30 * 24 * time.Hour).Unix()
	largeDownloadCutoff := now.Add(-30 * 24 * time.Hour).Unix()

	mountedSet := make(map[string]bool, len(mountedVolumes))
	for _, v := range mountedVolumes {
		lv := strings.ToLower(strings.TrimSpace(v))
		if lv != "" {
			mountedSet[lv] = true
		}
	}

	installerExts := map[string]bool{".dmg": true, ".pkg": true, ".mpkg": true, ".iso": true}
	archiveMediaExts := map[string]bool{
		".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".xz": true,
		".7z": true, ".rar": true, ".bz2": true,
		".mov": true, ".mp4": true, ".mkv": true, ".avi": true,
	}

	out := make([]types.CleanCandidate, 0)
	seen := make(map[string]bool)

	for _, root := range roots {
		entries, err := apfs.ReadDirBulk(root)
		if err != nil {
			continue
		}
		isDownloads := strings.EqualFold(filepath.Base(root), "Downloads")

		for _, e := range entries {
			if e.IsDir || e.IsSymlink || e.IsFirmlink || e.IsDataless {
				continue
			}
			full := filepath.Join(root, e.Name)
			if seen[full] || rules.IsHardProtected(full) {
				continue
			}
			seen[full] = true

			phys := e.AllocSize
			if phys == 0 && e.DataLength > 0 {
				phys = e.DataLength
			}
			ext := strings.ToLower(filepath.Ext(e.Name))
			lowerName := strings.ToLower(e.Name)
			ageDays := int(now.Sub(time.Unix(e.MtimeUnix, 0)).Hours() / 24)

			var (
				matched  bool
				tier     types.RiskTier
				category string
				note     string
			)

			switch {
			case installerExts[ext] && phys >= 5*1024*1024 && e.MtimeUnix <= installerCutoff:
				if ext == ".dmg" && isMountedDMG(e.Name, mountedSet) {
					continue
				}
				matched = true
				tier = types.RiskSafe
				category = "installer"
				note = "Old installer (" + ext + ", " + strconv.Itoa(ageDays) + "d old). Safe to trash once the app is in /Applications."

			case isScreenshotName(lowerName) && phys >= 100*1024 && e.MtimeUnix <= screenshotCutoff:
				matched = true
				tier = types.RiskReview
				category = "screenshot"
				note = "Screenshot older than 30 days (" + strconv.Itoa(ageDays) + "d). Review before moving to Trash."

			case isDownloads && archiveMediaExts[ext] && phys >= 100*1024*1024 && e.MtimeUnix <= largeDownloadCutoff:
				matched = true
				tier = types.RiskReview
				category = "large-download"
				note = "Large forgotten download untouched for " + strconv.Itoa(ageDays) + "d. Moves safely to Trash."
			}

			if !matched {
				continue
			}

			prov := apfs.ReadDownloadProvenance(full)
			meta := map[string]string{
				"clutterType": category,
				"ext":         ext,
			}
			if prov.Agent != "" {
				meta["sourceAgent"] = prov.Agent
			}
			if prov.OriginHost != "" {
				meta["sourceHost"] = prov.OriginHost
			}
			if prov.OriginURL != "" {
				meta["sourceUrl"] = prov.OriginURL
			}
			if prov.SourceLabel != "" {
				meta["sourceLabel"] = prov.SourceLabel
				note = "From " + prov.SourceLabel + " · " + note
			}

			out = append(out, types.CleanCandidate{
				ID:                   candID("clutter", full),
				Module:               "clutter",
				Title:                e.Name,
				Path:                 full,
				LogicalBytes:         e.DataLength,
				TrueReclaimableBytes: phys,
				RiskTier:             tier,
				RebuildNote:          note,
				ActionType:           "trash",
				LastUsedUnix:         e.MtimeUnix,
				StaleDays:            ageDays,
				Metadata:             meta,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].TrueReclaimableBytes > out[j].TrueReclaimableBytes
	})
	return out
}

func isScreenshotName(lower string) bool {
	if !strings.HasSuffix(lower, ".png") && !strings.HasSuffix(lower, ".jpg") && !strings.HasSuffix(lower, ".jpeg") {
		return false
	}
	return strings.HasPrefix(lower, "screenshot ") ||
		strings.HasPrefix(lower, "screen shot ") ||
		strings.HasPrefix(lower, "cleanshot ")
}

func isMountedDMG(filename string, mountedSet map[string]bool) bool {
	if len(mountedSet) == 0 {
		return false
	}
	stem := strings.ToLower(strings.TrimSuffix(filename, filepath.Ext(filename)))
	if mountedSet[stem] {
		return true
	}
	for vol := range mountedSet {
		if len(vol) >= 4 && strings.Contains(stem, vol) {
			return true
		}
	}
	return false
}

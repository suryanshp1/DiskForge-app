package devtools

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"diskforge-core/internal/apfs"
	"diskforge-core/internal/types"
)

// InspectAIModels enumerates Ollama, Hugging Face, LM Studio weights and safe agent caches.
func InspectAIModels() []types.AIModelEntry {
	home, _ := os.UserHomeDir()
	out := make([]types.AIModelEntry, 0)

	// 1. Ollama (~/.ollama/models/manifests)
	ollamaManifests := filepath.Join(home, ".ollama", "models", "manifests")
	ollamaBlobs := filepath.Join(home, ".ollama", "models", "blobs")
	if _, err := os.Stat(ollamaManifests); err == nil {
		// Map blob digests to count shared layers across models
		blobRefCount := map[string]int{}
		type ollamaRec struct {
			name    string
			path    string
			size    uint64
			mtime   int64
			digests []string
		}
		var recs []ollamaRec

		_ = filepath.Walk(ollamaManifests, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(ollamaManifests, p)
			parts := strings.Split(rel, string(os.PathSeparator))
			if len(parts) < 3 {
				return nil
			}
			// registry.ollama.ai/library/llama3/latest -> llama3:latest
			modelName := parts[len(parts)-2] + ":" + parts[len(parts)-1]
			if len(parts) >= 4 && parts[len(parts)-3] != "library" {
				modelName = parts[len(parts)-3] + "/" + modelName
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			var mf struct {
				Config struct {
					Digest string `json:"digest"`
					Size   uint64 `json:"size"`
				} `json:"config"`
				Layers []struct {
					Digest string `json:"digest"`
					Size   uint64 `json:"size"`
				} `json:"layers"`
			}
			if json.Unmarshal(data, &mf) != nil {
				return nil
			}
			var totalSz uint64 = mf.Config.Size
			var digests []string
			for _, l := range mf.Layers {
				totalSz += l.Size
				digests = append(digests, l.Digest)
				blobRefCount[l.Digest]++
			}
			recs = append(recs, ollamaRec{
				name:    modelName,
				path:    p,
				size:    totalSz,
				mtime:   info.ModTime().Unix(),
				digests: digests,
			})
			return nil
		})

		for _, r := range recs {
			shared := false
			for _, d := range r.digests {
				if blobRefCount[d] > 1 {
					shared = true
					break
				}
			}
			_ = ollamaBlobs
			out = append(out, types.AIModelEntry{
				ID:            candID("ollama", r.name),
				Provider:      "ollama",
				Name:          r.name,
				Path:          r.path,
				PhysicalBytes: r.size,
				LastUsedUnix:  r.mtime,
				SharedBlobs:   shared,
				RiskTier:      types.RiskReview,
				RemoveCommand: "ollama rm " + r.name,
				RebuildNote:   "Removes Ollama manifest & unshared GGUF blobs via 'ollama rm'. Re-pull anytime with 'ollama pull'.",
			})
		}
	}

	// 2. Hugging Face Hub (~/.cache/huggingface/hub/models--*)
	hfHub := filepath.Join(home, ".cache", "huggingface", "hub")
	if entries, err := apfs.ReadDirBulk(hfHub); err == nil {
		for _, e := range entries {
			if !e.IsDir || !strings.HasPrefix(e.Name, "models--") {
				continue
			}
			full := filepath.Join(hfHub, e.Name)
			_, phys, _, mt := MeasureDirAPFS(full)
			if phys < 1024*1024 {
				continue
			}
			repoName := strings.ReplaceAll(strings.TrimPrefix(e.Name, "models--"), "--", "/")
			out = append(out, types.AIModelEntry{
				ID:            candID("hf", full),
				Provider:      "huggingface",
				Name:          repoName,
				Path:          full,
				PhysicalBytes: phys,
				LastUsedUnix:  mt,
				RiskTier:      types.RiskReview,
				RebuildNote:   "Hugging Face cached model weights; re-downloads from HF Hub on next load.",
			})
		}
	}

	// 3. LM Studio (~/.lmstudio/models or ~/.cache/lm-studio/models)
	for _, lmRoot := range []string{
		filepath.Join(home, ".lmstudio", "models"),
		filepath.Join(home, ".cache", "lm-studio", "models"),
	} {
		if publishers, err := apfs.ReadDirBulk(lmRoot); err == nil {
			for _, pub := range publishers {
				if !pub.IsDir {
					continue
				}
				pubDir := filepath.Join(lmRoot, pub.Name)
				if models, err := apfs.ReadDirBulk(pubDir); err == nil {
					for _, mod := range models {
						if !mod.IsDir {
							continue
						}
						full := filepath.Join(pubDir, mod.Name)
						_, phys, _, mt := MeasureDirAPFS(full)
						if phys < 1024*1024 {
							continue
						}
						out = append(out, types.AIModelEntry{
							ID:            candID("lmstudio", full),
							Provider:      "lmstudio",
							Name:          pub.Name + "/" + mod.Name,
							Path:          full,
							PhysicalBytes: phys,
							LastUsedUnix:  mt,
							RiskTier:      types.RiskReview,
							RebuildNote:   "LM Studio GGUF/MLX weights; moves to Trash (or remove in LM Studio UI).",
						})
					}
				}
			}
		}
	}

	// 4. Safe Regenerable Coding-Agent / AI IDE Caches (never transcripts or configs!)
	agentCachePaths := []struct {
		name string
		path string
		note string
	}{
		{"Cursor GPU & Cache", filepath.Join(home, "Library", "Application Support", "Cursor", "Cache"), "Regenerable Chromium/Electron cache for Cursor; User settings & chats are hard-protected."},
		{"Cursor CachedData", filepath.Join(home, "Library", "Application Support", "Cursor", "CachedData"), "Regenerable V8 bytecode cache for Cursor."},
		{"Claude Desktop Cache", filepath.Join(home, "Library", "Caches", "com.anthropic.claudefordesktop"), "Regenerable macOS cache for Claude Desktop; conversations remain in cloud/protected store."},
		{"Antigravity / Codeium Caches", filepath.Join(home, "Library", "Caches", "com.google.antigravity"), "Regenerable runtime cache; conversations and brain artifacts are untouched."},
	}
	for _, ac := range agentCachePaths {
		if _, err := os.Stat(ac.path); err == nil {
			_, phys, _, mt := MeasureDirAPFS(ac.path)
			if phys < 1024*1024 {
				continue
			}
			out = append(out, types.AIModelEntry{
				ID:            candID("agent-cache", ac.path),
				Provider:      "agent-cache",
				Name:          ac.name,
				Path:          ac.path,
				PhysicalBytes: phys,
				LastUsedUnix:  mt,
				RiskTier:      types.RiskSafe,
				RebuildNote:   ac.note,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].PhysicalBytes > out[j].PhysicalBytes
	})
	return out
}

// InspectSystemData decomposes Apple's opaque "System Data" bucket into concrete inspectable categories.
func InspectSystemData() []types.SystemDataCategory {
	home, _ := os.UserHomeDir()
	categories := make([]types.SystemDataCategory, 0)

	// 1. Application Support Heavyweights
	appSupportDir := filepath.Join(home, "Library", "Application Support")
	appSupportItems := make([]types.CleanCandidate, 0)
	var appSupTotal uint64
	if entries, err := apfs.ReadDirBulk(appSupportDir); err == nil {
		for _, e := range entries {
			if !e.IsDir || e.Name == "DiskForge" || e.Name == "MobileSync" {
				continue
			}
			full := filepath.Join(appSupportDir, e.Name)
			l, p, tr, mt := MeasureDirAPFS(full)
			if p < 50*1024*1024 {
				continue
			}
			appSupTotal += p
			tier := types.RiskReview
			if strings.Contains(strings.ToLower(e.Name), "claude") || strings.Contains(strings.ToLower(e.Name), "keychain") {
				tier = types.RiskProtected
			}
			appSupportItems = append(appSupportItems, types.CleanCandidate{
				ID:                   candID("appsup", full),
				Module:               "system-data",
				Title:                e.Name,
				Path:                 full,
				LogicalBytes:         l,
				TrueReclaimableBytes: tr,
				RiskTier:             tier,
				RebuildNote:          "Application Support folder (frequently bloated by Electron/Notion/Adobe caches). Inspect inside before trashing.",
				ActionType:           "trash",
				LastUsedUnix:         mt,
			})
		}
	}
	sort.Slice(appSupportItems, func(i, j int) bool {
		return appSupportItems[i].TrueReclaimableBytes > appSupportItems[j].TrueReclaimableBytes
	})
	if len(appSupportItems) > 25 {
		appSupportItems = appSupportItems[:25]
	}
	categories = append(categories, types.SystemDataCategory{
		ID:            "app-support",
		Title:         "Application Support Heavyweights",
		Description:   "Large data & offline caches inside ~/Library/Application Support (e.g. Notion, Adobe, Slack).",
		PhysicalBytes: appSupTotal,
		LogicalBytes:  appSupTotal,
		ItemCount:     len(appSupportItems),
		RiskTier:      types.RiskReview,
		Items:         appSupportItems,
	})

	// 2. Group Containers
	groupDir := filepath.Join(home, "Library", "Group Containers")
	groupItems := make([]types.CleanCandidate, 0)
	var groupTotal uint64
	if entries, err := apfs.ReadDirBulk(groupDir); err == nil {
		for _, e := range entries {
			if !e.IsDir {
				continue
			}
			full := filepath.Join(groupDir, e.Name)
			l, p, tr, mt := MeasureDirAPFS(full)
			if p < 50*1024*1024 {
				continue
			}
			groupTotal += p
			groupItems = append(groupItems, types.CleanCandidate{
				ID:                   candID("grp", full),
				Module:               "system-data",
				Title:                e.Name,
				Path:                 full,
				LogicalBytes:         l,
				TrueReclaimableBytes: tr,
				RiskTier:             types.RiskReview,
				RebuildNote:          "Shared App Group Container (e.g., Office, Docker, WhatsApp). Review before removing.",
				ActionType:           "trash",
				LastUsedUnix:         mt,
			})
		}
	}
	sort.Slice(groupItems, func(i, j int) bool { return groupItems[i].TrueReclaimableBytes > groupItems[j].TrueReclaimableBytes })
	if len(groupItems) > 20 {
		groupItems = groupItems[:20]
	}
	categories = append(categories, types.SystemDataCategory{
		ID:            "group-containers",
		Title:         "Library Group Containers",
		Description:   "Sandboxed shared containers used by suite apps, messengers, and Docker.",
		PhysicalBytes: groupTotal,
		LogicalBytes:  groupTotal,
		ItemCount:     len(groupItems),
		RiskTier:      types.RiskReview,
		Items:         groupItems,
	})

	// 3. iOS Device Backups, Messages & Mail Attachments, VMs, OS Installers
	specialDefs := []struct {
		id   string
		name string
		desc string
		path string
		tier types.RiskTier
		note string
	}{
		{
			"ios-backups", "iOS / iPadOS Device Backups",
			"Local Finder device backups in MobileSync/Backup.",
			filepath.Join(home, "Library", "Application Support", "MobileSync", "Backup"),
			types.RiskDanger,
			"Full local iPhone/iPad backups. Verify iCloud backup or archive externally before trashing.",
		},
		{
			"messages-att", "Messages & Mail Attachments",
			"Local attachment caches downloaded by Apple Messages & Mail.",
			filepath.Join(home, "Library", "Messages", "Attachments"),
			types.RiskDanger,
			"Media attachments received via Messages. Trashing removes local files.",
		},
		{
			"user-caches", "User Library Caches",
			"Regenerable caches inside ~/Library/Caches.",
			filepath.Join(home, "Library", "Caches"),
			types.RiskSafe,
			"Safe regenerable caches across macOS applications.",
		},
		{
			"user-logs", "User Diagnostic Logs",
			"Crash reports and log files inside ~/Library/Logs.",
			filepath.Join(home, "Library", "Logs"),
			types.RiskSafe,
			"Diagnostic logs; safe to move to Trash.",
		},
	}

	for _, sd := range specialDefs {
		if _, err := os.Stat(sd.path); err != nil {
			continue
		}
		l, p, tr, mt := MeasureDirAPFS(sd.path)
		if p < 1024*1024 {
			continue
		}
		categories = append(categories, types.SystemDataCategory{
			ID:            sd.id,
			Title:         sd.name,
			Description:   sd.desc,
			PhysicalBytes: p,
			LogicalBytes:  l,
			ItemCount:     1,
			RiskTier:      sd.tier,
			Items: []types.CleanCandidate{{
				ID:                   candID(sd.id, sd.path),
				Module:               "system-data",
				Title:                sd.name,
				Path:                 sd.path,
				LogicalBytes:         l,
				TrueReclaimableBytes: tr,
				RiskTier:             sd.tier,
				RebuildNote:          sd.note,
				ActionType:           "trash",
				LastUsedUnix:         mt,
			}},
		})
	}

	// Orphaned macOS Installers in /Applications
	if appEntries, err := apfs.ReadDirBulk("/Applications"); err == nil {
		instItems := make([]types.CleanCandidate, 0)
		var instTotal uint64
		for _, e := range appEntries {
			if e.IsDir && strings.HasPrefix(e.Name, "Install macOS") && strings.HasSuffix(e.Name, ".app") {
				full := filepath.Join("/Applications", e.Name)
				l, p, tr, mt := MeasureDirAPFS(full)
				instTotal += p
				instItems = append(instItems, types.CleanCandidate{
					ID:                   candID("installer", full),
					Module:               "system-data",
					Title:                e.Name,
					Path:                 full,
					LogicalBytes:         l,
					TrueReclaimableBytes: tr,
					RiskTier:             types.RiskSafe,
					RebuildNote:          "Orphaned macOS upgrade installer; safe to trash after OS upgrade completes.",
					ActionType:           "trash",
					LastUsedUnix:         mt,
				})
			}
		}
		if len(instItems) > 0 {
			categories = append(categories, types.SystemDataCategory{
				ID:            "os-installers",
				Title:         "Orphaned macOS Installers",
				Description:   "Leftover 'Install macOS *.app' bundles in /Applications.",
				PhysicalBytes: instTotal,
				LogicalBytes:  instTotal,
				ItemCount:     len(instItems),
				RiskTier:      types.RiskSafe,
				Items:         instItems,
			})
		}
	}

	return categories
}

// InspectSnapshots lists APFS local snapshots via tmutil without modifying anything.
func InspectSnapshots() []types.SnapshotInfo {
	snaps := make([]types.SnapshotInfo, 0)
	out, err := exec.Command("tmutil", "listlocalsnapshots", "/").Output()
	if err != nil {
		return snaps
	}
	reDate := regexp.MustCompile(`(\d{4}-\d{2}-\d{2}-\d{6})`)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Snapshots for disk") {
			continue
		}
		provider := "Third-Party APFS Snapshot"
		thinCmd := "diskutil apfs deleteSnapshot / -name " + line
		if strings.Contains(line, "com.apple.TimeMachine.") {
			provider = "Apple Time Machine"
			if m := reDate.FindStringSubmatch(line); len(m) > 1 {
				thinCmd = "tmutil deletelocalsnapshots " + m[1]
			}
		}
		ts := ""
		if m := reDate.FindStringSubmatch(line); len(m) > 1 {
			ts = m[1]
		}
		snaps = append(snaps, types.SnapshotInfo{
			Name:        line,
			Timestamp:   ts,
			Provider:    provider,
			ThinCommand: thinCmd,
			NeedsPriv:   true,
		})
	}
	return snaps
}

// InspectAppLeftovers scans ~/Library for orphaned remnants of uninstalled apps using
// strict bundle-ID and exact app-name matching (avoiding substring false positives).
func InspectAppLeftovers() []types.AppLeftoverGroup {
	home, _ := os.UserHomeDir()
	installedBundles := map[string]bool{}
	installedNames := map[string]bool{}

	for _, appDir := range []string{"/Applications", filepath.Join(home, "Applications"), "/System/Applications"} {
		entries, err := apfs.ReadDirBulk(appDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir && strings.HasSuffix(e.Name, ".app") {
				base := strings.TrimSuffix(e.Name, ".app")
				installedNames[strings.ToLower(base)] = true
				plist := filepath.Join(appDir, e.Name, "Contents", "Info.plist")
				if bidOut, err := exec.Command("defaults", "read", plist, "CFBundleIdentifier").Output(); err == nil {
					bid := strings.ToLower(strings.TrimSpace(string(bidOut)))
					if bid != "" {
						installedBundles[bid] = true
					}
				}
			}
		}
	}

	// Curated known bundle-IDs and Library targets with strict matching
	searchRoots := []string{
		filepath.Join(home, "Library", "Application Support"),
		filepath.Join(home, "Library", "Caches"),
		filepath.Join(home, "Library", "Containers"),
		filepath.Join(home, "Library", "Saved Application State"),
	}

	bundleIDPattern := regexp.MustCompile(`^(com|org|io|net|app|dev)\.[a-z0-9_-]+\.[a-z0-9._-]+$`)
	groupsByKey := map[string]*types.AppLeftoverGroup{}

	for _, root := range searchRoots {
		entries, err := apfs.ReadDirBulk(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir {
				continue
			}
			lower := strings.ToLower(e.Name)
			// Skip Apple system & DiskForge own dirs
			if strings.HasPrefix(lower, "com.apple.") || strings.HasPrefix(lower, "apple") ||
				strings.Contains(lower, "diskforge") || lower == "crashreporter" || lower == "caches" {
				continue
			}

			cleanName := strings.TrimSuffix(lower, ".savedstate")
			if bundleIDPattern.MatchString(cleanName) {
				if installedBundles[cleanName] {
					continue
				}
				// Also check last segment against installed app names (exact match only)
				segs := strings.Split(cleanName, ".")
				lastSeg := segs[len(segs)-1]
				if installedNames[lastSeg] {
					continue
				}
				full := filepath.Join(root, e.Name)
				l, p, tr, mt := MeasureDirAPFS(full)
				if p < 2*1024*1024 {
					continue
				}
				grp, exists := groupsByKey[cleanName]
				if !exists {
					grp = &types.AppLeftoverGroup{
						ID:          candID("orphan", cleanName),
						AppName:     segs[len(segs)-1],
						BundleID:    cleanName,
						Installed:   false,
						MatchReason: "Bundle ID '" + cleanName + "' has no matching .app in /Applications or ~/Applications.",
						Items:       make([]types.CleanCandidate, 0),
					}
					groupsByKey[cleanName] = grp
				}
				grp.TotalBytes += tr
				grp.Items = append(grp.Items, types.CleanCandidate{
					ID:                   candID("leftover", full),
					Module:               "app-uninstaller",
					Title:                filepath.Base(root) + "/" + e.Name,
					Path:                 full,
					LogicalBytes:         l,
					TrueReclaimableBytes: tr,
					RiskTier:             types.RiskReview,
					RebuildNote:          "Orphaned bundle container/cache from uninstalled app.",
					ActionType:           "trash",
					LastUsedUnix:         mt,
				})
			}
		}
	}

	out := make([]types.AppLeftoverGroup, 0, len(groupsByKey))
	for _, g := range groupsByKey {
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].TotalBytes > out[j].TotalBytes
	})
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

// FindDuplicates runs a multi-stage APFS clone-aware duplicate scan on user directories,
// strictly skipping SF_DATALESS cloud placeholders.
func FindDuplicates(roots []string, minSizeBytes uint64) []types.DuplicateGroup {
	if minSizeBytes == 0 {
		minSizeBytes = 1024 * 1024 // 1 MB default
	}
	if len(roots) == 0 {
		home, _ := os.UserHomeDir()
		roots = []string{
			filepath.Join(home, "Downloads"),
			filepath.Join(home, "Documents"),
			filepath.Join(home, "Desktop"),
		}
	}

	type fileMeta struct {
		path    string
		size    uint64
		devID   uint32
		fileID  uint64
		cloneID uint64
		mtime   int64
	}

	bySize := map[uint64][]fileMeta{}
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := apfs.ReadDirBulk(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsSymlink || e.IsFirmlink || e.IsMount || e.Name == ".git" || e.Name == "node_modules" {
				continue
			}
			full := filepath.Join(dir, e.Name)
			if e.IsDir {
				walk(full)
				continue
			}
			// Never touch dataless cloud placeholders!
			if e.IsDataless {
				continue
			}
			sz := e.DataLength
			if sz == 0 {
				sz = e.AllocSize
			}
			if sz < minSizeBytes {
				continue
			}
			bySize[sz] = append(bySize[sz], fileMeta{
				path:    full,
				size:    sz,
				devID:   e.DevID,
				fileID:  e.FileID,
				cloneID: e.CloneID,
				mtime:   e.MtimeUnix,
			})
		}
	}

	for _, r := range roots {
		if _, err := os.Stat(r); err == nil {
			walk(r)
		}
	}

	// Stage 2: partial 4KB head+tail fingerprint, Stage 3: full SHA-256
	partialHash := func(p string, sz uint64) string {
		f, err := os.Open(p)
		if err != nil {
			return ""
		}
		defer f.Close()
		h := sha256.New()
		buf := make([]byte, 4096)
		n, _ := f.Read(buf)
		h.Write(buf[:n])
		if sz > 8192 {
			_, _ = f.Seek(int64(sz-4096), io.SeekStart)
			n2, _ := f.Read(buf)
			h.Write(buf[:n2])
		}
		return hex.EncodeToString(h.Sum(nil))
	}

	fullHash := func(p string) string {
		f, err := os.Open(p)
		if err != nil {
			return ""
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return ""
		}
		return hex.EncodeToString(h.Sum(nil))
	}

	groups := make([]types.DuplicateGroup, 0)
	for sz, list := range bySize {
		if len(list) < 2 {
			continue
		}
		byPartial := map[string][]fileMeta{}
		for _, fm := range list {
			ph := partialHash(fm.path, sz)
			if ph != "" {
				byPartial[ph] = append(byPartial[ph], fm)
			}
		}
		for _, plist := range byPartial {
			if len(plist) < 2 {
				continue
			}
			byFull := map[string][]fileMeta{}
			for _, fm := range plist {
				fh := fullHash(fm.path)
				if fh != "" {
					byFull[fh] = append(byFull[fh], fm)
				}
			}
			for fh, flist := range byFull {
				if len(flist) < 2 {
					continue
				}
				// Check if all copies share same CloneID or FileID on same volume
				sameVol := true
				allCloned := true
				firstDev := flist[0].devID
				firstClone := flist[0].cloneID
				firstIno := flist[0].fileID
				var files []types.DuplicateFile
				for _, fm := range flist {
					if fm.devID != firstDev {
						sameVol = false
					}
					if (firstClone == 0 || fm.cloneID != firstClone) && fm.fileID != firstIno {
						allCloned = false
					}
					files = append(files, types.DuplicateFile{
						Path:      fm.path,
						FileID:    fm.fileID,
						CloneID:   fm.cloneID,
						MtimeUnix: fm.mtime,
					})
				}

				reclaimable := uint64(0)
				if !allCloned {
					reclaimable = sz * uint64(len(flist)-1)
				}
				groups = append(groups, types.DuplicateGroup{
					ID:                   "dup-" + fh[:12],
					Hash:                 fh,
					FileSize:             sz,
					TrueReclaimableBytes: reclaimable,
					AlreadyCloned:        allCloned,
					SameVolume:           sameVol,
					Files:                files,
				})
			}
		}
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].TrueReclaimableBytes > groups[j].TrueReclaimableBytes
	})
	if len(groups) > 100 {
		groups = groups[:100]
	}
	return groups
}

// InspectSmartHealth queries macOS diskutil & ioreg NVMe telemetry.
func InspectSmartHealth(history []types.DailyGrowthPoint) types.SmartHealthInfo {
	info := types.SmartHealthInfo{
		DeviceIdentifier: "disk0",
		ModelName:        "Apple Fabric NVMe SSD",
		Protocol:         "Apple Fabric / NVMe",
		SmartStatus:      "Verified",
		TrimEnabled:      true,
		DaysUntilFull:    -1,
	}

	if out, err := exec.Command("diskutil", "info", "/").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			l := strings.TrimSpace(line)
			if strings.HasPrefix(l, "Device / Media Name:") {
				info.ModelName = strings.TrimSpace(strings.TrimPrefix(l, "Device / Media Name:"))
			} else if strings.HasPrefix(l, "Device Identifier:") {
				info.DeviceIdentifier = strings.TrimSpace(strings.TrimPrefix(l, "Device Identifier:"))
			} else if strings.HasPrefix(l, "Protocol:") {
				info.Protocol = strings.TrimSpace(strings.TrimPrefix(l, "Protocol:"))
			} else if strings.HasPrefix(l, "SMART Status:") {
				info.SmartStatus = strings.TrimSpace(strings.TrimPrefix(l, "SMART Status:"))
			}
		}
	}

	// Read Apple NVMe SMART attributes from ioreg if exposed
	if out, err := exec.Command("ioreg", "-r", "-c", "IONVMeController", "-d", "2").Output(); err == nil {
		s := string(out)
		if m := regexp.MustCompile(`"Temperature"\s*=\s*(\d+)`).FindStringSubmatch(s); len(m) > 1 {
			if v, err := strconv.Atoi(m[1]); err == nil {
				if v > 200 {
					v = v - 273 // Kelvin -> Celsius if reported in Kelvin
				}
				info.TemperatureC = v
			}
		}
		if m := regexp.MustCompile(`"Percentage Used"\s*=\s*(\d+)`).FindStringSubmatch(s); len(m) > 1 {
			if v, err := strconv.Atoi(m[1]); err == nil {
				info.WearUsedPercent = v
			}
		}
	}

	if len(history) >= 2 {
		first := history[0]
		last := history[len(history)-1]
		delta := int64(last.UsedBytes) - int64(first.UsedBytes)
		days := len(history) - 1
		if days > 0 {
			dailyRate := float64(delta) / float64(days)
			info.WeeklyGrowthBytes = int64(dailyRate * 7)
			if dailyRate > 0 && last.FreeBytes > 0 {
				info.DaysUntilFull = int(float64(last.FreeBytes) / dailyRate)
			}
		}
	}

	return info
}

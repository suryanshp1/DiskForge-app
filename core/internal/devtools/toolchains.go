package devtools

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"diskforge-core/internal/apfs"
	"diskforge-core/internal/rules"
	"diskforge-core/internal/types"
)

func candID(prefix, p string) string {
	h := sha1.Sum([]byte(prefix + ":" + p))
	return prefix + "-" + hex.EncodeToString(h[:6])
}

// MeasureDirAPFS sums logical, physical (private), and hardlink-deduplicated reclaimable bytes
// concurrently using Darwin getattrlistbulk without materializing dataless cloud files.
func MeasureDirAPFS(root string) (logical uint64, physical uint64, trueReclaimable uint64, latestMtime int64) {
	type devIno struct {
		dev uint32
		ino uint64
	}
	const shards = 16
	var shardMu [shards]sync.Mutex
	var shardSeen [shards]map[devIno]struct{}
	for i := 0; i < shards; i++ {
		shardSeen[i] = make(map[devIno]struct{}, 64)
	}

	var aLogical, aPhysical, aReclaim atomic.Uint64
	var aMtime atomic.Int64
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup

	var walk func(p string)
	walk = func(p string) {
		defer wg.Done()
		sem <- struct{}{}
		entries, err := apfs.ReadDirBulk(p)
		<-sem
		if err != nil {
			return
		}
		var lSum, pSum, rSum uint64
		var localMax int64
		for _, e := range entries {
			if e.MtimeUnix > localMax {
				localMax = e.MtimeUnix
			}
			if e.IsSymlink || e.IsFirmlink || e.IsMount {
				continue
			}
			full := filepath.Join(p, e.Name)
			if e.IsDir {
				if strings.HasSuffix(e.Name, ".photoslibrary") {
					continue
				}
				wg.Add(1)
				if len(sem) < 14 {
					go walk(full)
				} else {
					walk(full)
				}
				continue
			}
			if e.IsDataless {
				continue
			}
			l := e.DataLength
			if l == 0 {
				l = e.AllocSize
			}
			lSum += l

			phys := e.PrivateSize
			if phys == 0 {
				phys = e.AllocSize
			}
			if e.LinkCount > 1 && e.FileID != 0 {
				idx := (uint64(e.DevID)*1315423911 ^ e.FileID) & (shards - 1)
				k := devIno{e.DevID, e.FileID}
				shardMu[idx].Lock()
				_, ok := shardSeen[idx][k]
				if !ok {
					shardSeen[idx][k] = struct{}{}
				}
				shardMu[idx].Unlock()
				if ok {
					continue
				}
			}
			pSum += phys
			if e.LinkCount <= 1 {
				rSum += phys
			}
		}
		if lSum > 0 {
			aLogical.Add(lSum)
		}
		if pSum > 0 {
			aPhysical.Add(pSum)
		}
		if rSum > 0 {
			aReclaim.Add(rSum)
		}
		for {
			cur := aMtime.Load()
			if localMax <= cur || aMtime.CompareAndSwap(cur, localMax) {
				break
			}
		}
	}

	wg.Add(1)
	go walk(root)
	wg.Wait()
	return aLogical.Load(), aPhysical.Load(), aReclaim.Load(), aMtime.Load()
}

func detectProjectActivityMtime(projectDir string) int64 {
	var newest int64
	entries, err := apfs.ReadDirBulk(projectDir)
	if err != nil {
		return time.Now().Unix()
	}
	for _, e := range entries {
		if e.Name == "node_modules" || e.Name == "target" || e.Name == "dist" || e.Name == "build" || e.Name == ".next" {
			continue
		}
		if e.MtimeUnix > newest {
			newest = e.MtimeUnix
		}
	}
	// Check .git/index or .git/HEAD if present
	for _, gf := range []string{filepath.Join(projectDir, ".git", "index"), filepath.Join(projectDir, ".git", "HEAD")} {
		if st, err := os.Stat(gf); err == nil {
			if st.ModTime().Unix() > newest {
				newest = st.ModTime().Unix()
			}
		}
	}
	return newest
}

func detectLockfile(projectDir string) string {
	for _, lf := range []string{"pnpm-lock.yaml", "bun.lock", "bun.lockb", "yarn.lock", "package-lock.json"} {
		if _, err := os.Stat(filepath.Join(projectDir, lf)); err == nil {
			return lf
		}
	}
	return "none"
}

// InspectDevToolchains discovers Node/JS projects, JS caches, Xcode, Rust, Go, Python, Gradle, Android, and Homebrew.
func InspectDevToolchains(pg *rules.ProcessGuard) []types.CleanCandidate {
	home, _ := os.UserHomeDir()
	var outMu sync.Mutex
	out := make([]types.CleanCandidate, 0)
	var topWG sync.WaitGroup
	candSem := make(chan struct{}, 8)

	addDirCandidate := func(module, title, path string, tier types.RiskTier, actionType string, cmds []string, rebuild string) {
		if _, err := os.Stat(path); err != nil {
			return
		}
		topWG.Add(1)
		go func() {
			defer topWG.Done()
			candSem <- struct{}{}
			l, p, tr, mtime := MeasureDirAPFS(path)
			<-candSem
			if p < 1024*1024 && l < 1024*1024 {
				return
			}
			if tr == 0 && p > 0 && actionType == "cli" {
				tr = p
			}
			days := int(time.Since(time.Unix(mtime, 0)).Hours() / 24)
			outMu.Lock()
			out = append(out, types.CleanCandidate{
				ID:                   candID(module, path),
				Module:               module,
				Title:                title,
				Path:                 path,
				LogicalBytes:         l,
				TrueReclaimableBytes: tr,
				RiskTier:             tier,
				RebuildNote:          rebuild,
				ActionType:           actionType,
				Commands:             cmds,
				RunningProcess:       pg.CheckProcessBlock(module, path),
				LastUsedUnix:         mtime,
				StaleDays:            days,
			})
			outMu.Unlock()
		}()
	}

	// 1. JS Package Caches
	npmAction, npmCmds, npmNote := resolveCLIOrTrash("npm", []string{"npm cache clean --force"}, "Re-fetches npm tarballs on next install.")
	addDirCandidate("js-cache", "npm Cache (_cacache)", filepath.Join(home, ".npm", "_cacache"), types.RiskSafe, npmAction, npmCmds, npmNote)
	addDirCandidate("js-cache", "npx Ephemeral Cache (_npx)", filepath.Join(home, ".npm", "_npx"), types.RiskSafe, "trash", nil, "Untouched by 'npm cache clean'; safe to trash.")
	addDirCandidate("js-cache", "pnpm Content-Addressable Store", filepath.Join(home, "Library", "pnpm", "store"), types.RiskReview, "cli", []string{"pnpm store prune"}, "Prunes unreferenced packages from shared pnpm store while keeping linked projects intact.")
	addDirCandidate("js-cache", "pnpm Store (~/.pnpm-store)", filepath.Join(home, ".pnpm-store"), types.RiskReview, "cli", []string{"pnpm store prune"}, "Prunes unreferenced packages from shared store.")
	yarnAction, yarnCmds, yarnNote := resolveCLIOrTrash("yarn", []string{"yarn cache clean"}, "Regenerates cleanly on next yarn install.")
	addDirCandidate("js-cache", "Yarn Cache", filepath.Join(home, "Library", "Caches", "Yarn"), types.RiskSafe, yarnAction, yarnCmds, yarnNote)
	addDirCandidate("js-cache", "Bun Install Cache", filepath.Join(home, ".bun", "install", "cache"), types.RiskSafe, "trash", nil, "Bun global cache; safe to clear when Bun is idle.")

	// 2. Xcode & Apple SDKs
	xcodeRoot := filepath.Join(home, "Library", "Developer", "Xcode")
	addDirCandidate("xcode", "Xcode DerivedData", filepath.Join(xcodeRoot, "DerivedData"), types.RiskSafe, "trash", nil, "Pure build intermediates; Xcode rebuilds cleanly on next Cmd+B.")
	addDirCandidate("xcode", "Xcode Archives (dSYMs)", filepath.Join(xcodeRoot, "Archives"), types.RiskDanger, "trash", nil, "Contains release .xcarchive bundles & dSYM crash symbolication files. Keep App Store submissions!")
	addDirCandidate("xcode", "SwiftPM Cache", filepath.Join(home, "Library", "Caches", "org.swift.swiftpm"), types.RiskSafe, "trash", nil, "Swift Package Manager download cache.")
	addDirCandidate("xcode", "CocoaPods Cache", filepath.Join(home, "Library", "Caches", "CocoaPods"), types.RiskSafe, "trash", nil, "CocoaPods spec/tarball cache.")

	// DeviceSupport (retain newest OS version folder per platform)
	for _, dsDir := range []string{"iOS DeviceSupport", "watchOS DeviceSupport", "tvOS DeviceSupport", "visionOS DeviceSupport"} {
		fullDS := filepath.Join(xcodeRoot, dsDir)
		entries, err := apfs.ReadDirBulk(fullDS)
		if err != nil {
			continue
		}
		var dirs []apfs.BulkEntry
		for _, e := range entries {
			if e.IsDir {
				dirs = append(dirs, e)
			}
		}
		sort.Slice(dirs, func(i, j int) bool { return dirs[i].MtimeUnix > dirs[j].MtimeUnix })
		for idx, d := range dirs {
			tier := types.RiskReview
			note := "Obsolete OS debug symbols; Xcode re-extracts when device connects."
			if idx == 0 {
				note = "Newest connected OS DeviceSupport (retained by default)."
			}
			p := filepath.Join(fullDS, d.Name)
			l, _, tr, mt := MeasureDirAPFS(p)
			if tr < 1024*1024 {
				continue
			}
			outMu.Lock()
			out = append(out, types.CleanCandidate{
				ID:                   candID("xcode-ds", p),
				Module:               "xcode",
				Title:                dsDir + " · " + d.Name,
				Path:                 p,
				LogicalBytes:         l,
				TrueReclaimableBytes: tr,
				RiskTier:             tier,
				RebuildNote:          note,
				ActionType:           "trash",
				RunningProcess:       pg.CheckProcessBlock("xcode", p),
				LastUsedUnix:         mt,
				StaleDays:            int(time.Since(time.Unix(mt, 0)).Hours() / 24),
				Metadata:             map[string]string{"newest": boolStr(idx == 0)},
			})
			outMu.Unlock()
		}
	}

	// CoreSimulator unavailable devices check
	addDirCandidate("xcode", "CoreSimulator Devices", filepath.Join(home, "Library", "Developer", "CoreSimulator", "Devices"), types.RiskReview, "cli", []string{"xcrun simctl delete unavailable"}, "Removes unavailable simulator devices while preserving active simulators.")
	addDirCandidate("xcode", "CoreSimulator Caches", filepath.Join(home, "Library", "Developer", "CoreSimulator", "Caches"), types.RiskSafe, "trash", nil, "Simulator dyld shared caches; regenerated on simulator boot.")

	// 3. Polyglot Toolchains (Go, Rust, Python, Gradle, Android, Homebrew)
	goBuildPath := filepath.Join(home, "Library", "Caches", "go-build")
	goModPath := filepath.Join(home, "go", "pkg", "mod")
	if _, hasGo := LookPath("go"); hasGo {
		if envBuild, err := CommandInDevEnv("go", "env", "GOCACHE").Output(); err == nil {
			if trimmed := strings.TrimSpace(string(envBuild)); trimmed != "" {
				goBuildPath = trimmed
			}
		}
		if envMod, err := CommandInDevEnv("go", "env", "GOMODCACHE").Output(); err == nil {
			if trimmed := strings.TrimSpace(string(envMod)); trimmed != "" {
				goModPath = trimmed
			}
		}
	}
	goBuildAction, goBuildCmds, goBuildNote := resolveCLIOrTrash("go", []string{"go clean -cache"}, "Rebuilds incrementally on next 'go build'.")
	addDirCandidate("go", "Go Build Cache", goBuildPath, types.RiskSafe, goBuildAction, goBuildCmds, goBuildNote)
	goModAction, goModCmds, goModNote := resolveCLIOrTrash("go", []string{"go clean -modcache"}, "Uses 'go clean -modcache' to safely clear read-only module files.")
	addDirCandidate("go", "Go Module Cache (GOMODCACHE)", goModPath, types.RiskReview, goModAction, goModCmds, goModNote)

	cargoHome := os.Getenv("CARGO_HOME")
	if cargoHome == "" {
		cargoHome = filepath.Join(home, ".cargo")
	}
	addDirCandidate("rust", "Cargo Registry Cache", filepath.Join(cargoHome, "registry", "cache"), types.RiskSafe, "trash", nil, "Downloaded .crate archives; re-fetched by Cargo on demand.")

	uvCachePath := filepath.Join(home, ".cache", "uv")
	if _, hasUV := LookPath("uv"); hasUV {
		if uvOut, err := CommandInDevEnv("uv", "cache", "dir").Output(); err == nil {
			if trimmed := strings.TrimSpace(string(uvOut)); trimmed != "" {
				uvCachePath = trimmed
			}
		}
	}
	uvAction, uvCmds, uvNote := resolveCLIOrTrash("uv", []string{"uv cache prune"}, "Prunes unreachable wheel/source caches via uv.")
	addDirCandidate("python", "uv Package Cache", uvCachePath, types.RiskSafe, uvAction, uvCmds, uvNote)

	pipAction, pipCmds, pipNote := resolvePipCleanup()
	addDirCandidate("python", "pip Cache", filepath.Join(home, "Library", "Caches", "pip"), types.RiskSafe, pipAction, pipCmds, pipNote)
	addDirCandidate("python", "Poetry Cache", filepath.Join(home, "Library", "Caches", "pypoetry"), types.RiskSafe, "trash", nil, "Poetry download/artifact cache (virtualenvs in Library/Caches/pypoetry/virtualenvs are checked).")

	gradleCmds := []string{"rm -rf ~/.gradle/caches/build-cache-*"}
	if _, hasGradle := LookPath("gradle"); hasGradle {
		gradleCmds = []string{"gradle --stop", "rm -rf ~/.gradle/caches/build-cache-*"}
	}
	addDirCandidate("gradle", "Gradle Build Caches", filepath.Join(home, ".gradle", "caches"), types.RiskSafe, "cli", gradleCmds, "Clears Gradle build caches; stops daemon if Gradle CLI is present while preserving ~/.gradle config.")
	addDirCandidate("android", "Android AVD Virtual Devices", filepath.Join(home, ".android", "avd"), types.RiskDanger, "trash", nil, "Android Emulator disk images; contains emulator state & installed APKs.")

	brewCachePath := filepath.Join(home, "Library", "Caches", "Homebrew")
	if _, hasBrew := LookPath("brew"); hasBrew {
		if brewOut, err := CommandInDevEnv("brew", "--cache").Output(); err == nil {
			if trimmed := strings.TrimSpace(string(brewOut)); trimmed != "" {
				brewCachePath = trimmed
			}
		}
	}
	brewAction, brewCmds, brewNote := resolveCLIOrTrash("brew", []string{"brew cleanup -s"}, "Removes cached .bottle downloads & old formula versions.")
	addDirCandidate("homebrew", "Homebrew Download Cache", brewCachePath, types.RiskSafe, brewAction, brewCmds, brewNote)

	// 4. Scan user project workspaces for node_modules, .next, .nuxt, dist, Rust target/
	workspaceRoots := []string{
		filepath.Join(home, "Documents"),
		filepath.Join(home, "Developer"),
		filepath.Join(home, "Projects"),
		filepath.Join(home, "Code"),
		filepath.Join(home, "Workspace"),
		filepath.Join(home, "src"),
		filepath.Join(home, "repos"),
		filepath.Join(home, "Desktop"),
	}

	var seenMu sync.Mutex
	seenProjectArtifacts := make(map[string]bool)
	var scanProjectTree func(dir string, depth int)
	scanProjectTree = func(dir string, depth int) {
		if depth > 4 {
			return
		}
		entries, err := apfs.ReadDirBulk(dir)
		if err != nil {
			return
		}
		hasPkgJSON := false
		hasCargoToml := false
		for _, e := range entries {
			if !e.IsDir {
				if e.Name == "package.json" {
					hasPkgJSON = true
				} else if e.Name == "Cargo.toml" {
					hasCargoToml = true
				}
			}
		}

		for _, e := range entries {
			if !e.IsDir || e.IsSymlink || e.IsFirmlink || e.IsMount {
				continue
			}
			if e.Name == ".git" || e.Name == "Library" || e.Name == ".Trash" || e.Name == ".venv" || e.Name == "venv" ||
				strings.HasSuffix(e.Name, ".app") || strings.HasSuffix(e.Name, ".photoslibrary") || strings.HasSuffix(e.Name, ".xcodeproj") {
				continue
			}
			full := filepath.Join(dir, e.Name)
			seenMu.Lock()
			already := seenProjectArtifacts[full]
			if !already && ( (hasPkgJSON && (e.Name == "node_modules" || e.Name == ".next" || e.Name == ".nuxt" || e.Name == ".parcel-cache")) || (hasCargoToml && e.Name == "target") ) {
				seenProjectArtifacts[full] = true
			}
			seenMu.Unlock()
			if already {
				continue
			}

			isNodeArtifact := hasPkgJSON && (e.Name == "node_modules" || e.Name == ".next" || e.Name == ".nuxt" || e.Name == ".parcel-cache")
			isRustTarget := hasCargoToml && e.Name == "target"

			if isNodeArtifact || isRustTarget {
				l, p, tr, _ := MeasureDirAPFS(full)
				if p < 5*1024*1024 && l < 5*1024*1024 {
					continue
				}
				projMtime := detectProjectActivityMtime(dir)
				staleDays := int(time.Since(time.Unix(projMtime, 0)).Hours() / 24)
				projName := filepath.Base(dir)

				if isNodeArtifact {
					lf := detectLockfile(dir)
					note := "Rebuild with package manager install. "
					if lf == "pnpm-lock.yaml" && tr < p/2 {
						note += "pnpm hard-linked! Removing node_modules alone frees " + formatApprox(tr) + " (prune pnpm store to free linked blocks)."
					} else if lf == "bun.lock" || lf == "bun.lockb" {
						note += "Bun lockfile detected (APFS clonefile-backed)."
					} else {
						note += "Last source/Git activity " + itoaStr2(staleDays) + "d ago."
					}
					outMu.Lock()
					out = append(out, types.CleanCandidate{
						ID:                   candID("node", full),
						Module:               "node",
						Title:                projName + "/" + e.Name,
						Path:                 full,
						LogicalBytes:         l,
						TrueReclaimableBytes: tr,
						RiskTier:             types.RiskReview,
						RebuildNote:          note,
						ActionType:           "trash",
						RunningProcess:       pg.CheckProcessBlock("node", full),
						LastUsedUnix:         projMtime,
						StaleDays:            staleDays,
						Metadata: map[string]string{
							"lockfile":    lf,
							"projectRoot": dir,
							"hibernate":   "true",
						},
					})
					outMu.Unlock()
				} else if isRustTarget {
					outMu.Lock()
					out = append(out, types.CleanCandidate{
						ID:                   candID("rust-target", full),
						Module:               "rust",
						Title:                projName + "/target",
						Path:                 full,
						LogicalBytes:         l,
						TrueReclaimableBytes: tr,
						RiskTier:             types.RiskReview,
						RebuildNote:          "Cargo build artifacts (last project edit " + itoaStr2(staleDays) + "d ago); rebuilds via 'cargo build'.",
						ActionType:           "trash",
						RunningProcess:       pg.CheckProcessBlock("rust", full),
						LastUsedUnix:         projMtime,
						StaleDays:            staleDays,
						Metadata: map[string]string{
							"projectRoot": dir,
						},
					})
					outMu.Unlock()
				}
				continue
			}

			scanProjectTree(full, depth+1)
		}
	}

	for _, wr := range workspaceRoots {
		if _, err := os.Stat(wr); err == nil {
			wrCopy := wr
			topWG.Add(1)
			go func() {
				defer topWG.Done()
				scanProjectTree(wrCopy, 0)
			}()
		}
	}
	topWG.Wait()

	sort.Slice(out, func(i, j int) bool {
		return out[i].TrueReclaimableBytes > out[j].TrueReclaimableBytes
	})
	return out
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func itoaStr2(n int) string {
	if n <= 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func formatApprox(b uint64) string {
	const mb = 1000 * 1000
	const gb = 1000 * mb
	if b >= gb {
		return itoaStr2(int(b/gb)) + " GB"
	}
	return itoaStr2(int(b/mb)) + " MB"
}

func resolveCLIOrTrash(bin string, cmds []string, cliNote string) (string, []string, string) {
	if _, ok := LookPath(bin); ok {
		return "cli", cmds, cliNote
	}
	return "trash", nil, cliNote + " (" + bin + " CLI not found in PATH; moves cache folder to Trash with Put Back preserved.)"
}

func resolvePipCleanup() (string, []string, string) {
	const note = "Pure wheel download cache."
	if _, ok := LookPath("pip"); ok {
		return "cli", []string{"pip cache purge"}, note
	}
	if _, ok := LookPath("pip3"); ok {
		return "cli", []string{"pip3 cache purge"}, note
	}
	if _, ok := LookPath("python3"); ok {
		if err := CommandInDevEnv("python3", "-m", "pip", "--version").Run(); err == nil {
			return "cli", []string{"python3 -m pip cache purge"}, note
		}
	}
	return "trash", nil, note + " (pip CLI not found in PATH; moves cache folder to Trash with Put Back preserved.)"
}

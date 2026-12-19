package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"diskforge-core/internal/types"
)

type RuleClassification struct {
	Tier        types.RiskTier
	Category    string
	RebuildNote string
}

var protectedPrefixes = []string{
	"/System",
	"/bin",
	"/sbin",
	"/usr",
	"/Library/Apple",
	"/private/var/db",
	"/private/var/vm",
}

var protectedHomeRel = []string{
	".ssh",
	".aws",
	".gnupg",
	".kube",
	".claude",
	".codex",
	"Library/Keychains",
	"Library/Application Support/Cursor/User/globalStorage",
	"Library/Application Support/Cursor/User/workspaceStorage",
	"Library/Application Support/Claude",
}

// IsHardProtected returns true if path belongs to SIP system paths, credentials,
// git metadata, or AI coding-agent transcripts/configs that must never be cleaned.
func IsHardProtected(path string) bool {
	clean := filepath.Clean(path)
	if clean == "/" || clean == "/Users" || clean == "/Applications" || clean == "/Library" {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cleanHome := filepath.Clean(home)
		userRoots := []string{
			cleanHome,
			filepath.Join(cleanHome, "Documents"),
			filepath.Join(cleanHome, "Desktop"),
			filepath.Join(cleanHome, "Downloads"),
			filepath.Join(cleanHome, "Library"),
			filepath.Join(cleanHome, "Library", "Application Support"),
			filepath.Join(cleanHome, "Library", "Group Containers"),
		}
		for _, ur := range userRoots {
			if clean == ur {
				return true
			}
		}
	}
	for _, p := range protectedPrefixes {
		if clean == p || strings.HasPrefix(clean, p+"/") {
			return true
		}
	}
	base := filepath.Base(clean)
	if base == ".git" || base == ".env" || base == ".env.local" || base == "id_rsa" || base == "id_ed25519" {
		return true
	}
	if strings.Contains(clean, "/.git/") || strings.HasSuffix(clean, "/.git") {
		return true
	}
	for _, rel := range protectedHomeRel {
		if strings.Contains(clean, "/"+rel) {
			return true
		}
	}
	return false
}

// ClassifyPath assigns a 4-tier RiskTier, Category, and plain-English RebuildNote to any path.
func ClassifyPath(path string, isDir bool, mtimeUnix int64) RuleClassification {
	if IsHardProtected(path) {
		return RuleClassification{
			Tier:        types.RiskProtected,
			Category:    "Protected System / Credentials",
			RebuildNote: "Hard-blocked by DiskForge Deny-List (SIP, credentials, .git, or AI transcripts).",
		}
	}

	lower := strings.ToLower(path)
	base := filepath.Base(lower)

	// Safe (Green) regenerable caches
	if strings.Contains(lower, "/library/developer/xcode/deriveddata") {
		return RuleClassification{
			Tier:        types.RiskSafe,
			Category:    "Xcode DerivedData",
			RebuildNote: "Regenerates automatically on next Xcode build; safe to clear when Xcode is closed.",
		}
	}
	if strings.Contains(lower, "/library/caches/go-build") || strings.Contains(lower, "/.cache/uv") ||
		strings.Contains(lower, "/.cache/pip") || strings.Contains(lower, "/.npm/_cacache") ||
		strings.Contains(lower, "/library/caches/homebrew") || strings.Contains(lower, "/.cargo/registry/cache") ||
		strings.Contains(lower, "/.gradle/caches") || strings.Contains(lower, "/library/caches/pip") {
		return RuleClassification{
			Tier:        types.RiskSafe,
			Category:    "Toolchain Package Cache",
			RebuildNote: "Pure download/build cache; package managers re-fetch on demand.",
		}
	}
	if strings.Contains(lower, "/.npm/_npx") {
		return RuleClassification{
			Tier:        types.RiskSafe,
			Category:    "NPX Ephemeral Cache",
			RebuildNote: "Untouched by 'npm cache clean'; safe to trash and re-downloads when npx runs.",
		}
	}
	if strings.Contains(lower, "/library/caches/") || strings.Contains(lower, "/library/logs/") {
		return RuleClassification{
			Tier:        types.RiskSafe,
			Category:    "App & System Caches",
			RebuildNote: "Regenerable app cache or diagnostic log; apps recreate needed files on launch.",
		}
	}

	// Review (Amber)
	if base == "node_modules" || base == ".next" || base == ".nuxt" || base == ".parcel-cache" {
		ageDays := int(time.Since(time.Unix(mtimeUnix, 0)).Hours() / 24)
		return RuleClassification{
			Tier:        types.RiskReview,
			Category:    "JS/TS Project Artifacts",
			RebuildNote: "Rebuilt via 'npm/pnpm/bun install' (last modified ~" + itoa(ageDays) + "d ago). Check lockfile for hardlinks.",
		}
	}
	if base == "target" && strings.Contains(lower, "/projects") || (base == "target" && isDir) {
		return RuleClassification{
			Tier:        types.RiskReview,
			Category:    "Build Artifacts (target/)",
			RebuildNote: "Rust/JVM build artifacts; next 'cargo build' recompiles dependencies from source.",
		}
	}
	if strings.Contains(lower, "/.ollama/models") || strings.Contains(lower, "/.cache/huggingface") || strings.Contains(lower, "/.lmstudio/models") {
		return RuleClassification{
			Tier:        types.RiskReview,
			Category:    "Local AI Weights",
			RebuildNote: "Large local LLM weights; deleting requires re-downloading multi-GB model files.",
		}
	}
	if strings.Contains(lower, "/library/developer/xcode/ios devicesupport") ||
		strings.Contains(lower, "/library/developer/coresimulator") {
		return RuleClassification{
			Tier:        types.RiskReview,
			Category:    "Xcode Simulators & Symbols",
			RebuildNote: "Old OS debug symbols or simulator runtimes; re-downloadable in Xcode Settings.",
		}
	}
	if strings.Contains(lower, "/library/application support/") && !strings.Contains(lower, "diskforge") {
		if strings.Contains(lower, "notion") || strings.Contains(lower, "slack") || strings.Contains(lower, "discord") ||
			strings.Contains(lower, "adobe") || strings.Contains(lower, "spotify") || strings.Contains(lower, "zoom") {
			return RuleClassification{
				Tier:        types.RiskReview,
				Category:    "App Support Cache",
				RebuildNote: "Heavy Electron/Creative support cache; app may re-sync offline cache on launch.",
			}
		}
	}

	// Danger (Red)
	if strings.Contains(lower, "/library/application support/mobilesync/backup") {
		return RuleClassification{
			Tier:        types.RiskDanger,
			Category:    "iOS Device Backups",
			RebuildNote: "Contains local iPhone/iPad backups! Verify iCloud or encrypted backup before removing.",
		}
	}
	if strings.Contains(lower, "/library/developer/xcode/archives") {
		return RuleClassification{
			Tier:        types.RiskDanger,
			Category:    "Xcode Archives (dSYMs)",
			RebuildNote: "Contains signed App Store builds & dSYM crash symbolication tables.",
		}
	}
	if strings.HasSuffix(lower, "docker.raw") || strings.HasSuffix(lower, "orbstack.img") || strings.HasSuffix(lower, ".qcow2") {
		return RuleClassification{
			Tier:        types.RiskDanger,
			Category:    "Container Virtual Disk",
			RebuildNote: "Holds all container images AND persistent database volumes. Prune/compact via runtime CLI instead of deleting raw file.",
		}
	}
	if strings.Contains(lower, "/library/messages/attachments") {
		return RuleClassification{
			Tier:        types.RiskDanger,
			Category:    "Messages Attachments",
			RebuildNote: "Personal iMessage photos/videos; deleting removes local attachments permanently unless synced to iCloud.",
		}
	}

	if strings.Contains(lower, "/downloads/") || strings.Contains(lower, "/documents/") || strings.Contains(lower, "/desktop/") {
		return RuleClassification{
			Tier:        types.RiskReview,
			Category:    "User Files",
			RebuildNote: "User-created or downloaded file; inspect manually before moving to Trash.",
		}
	}

	return RuleClassification{
		Tier:        types.RiskReview,
		Category:    "General Storage",
		RebuildNote: "Inspect contents before cleaning; moves to Trash for 30-day Put-Back recovery.",
	}
}

func itoa(n int) string {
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

// ProcessSnapshot caches active macOS processes briefly to avoid repeated ps calls during checks.
type ProcessGuard struct {
	mu        sync.Mutex
	fetchedAt time.Time
	procs     []string
}

func NewProcessGuard() *ProcessGuard {
	return &ProcessGuard{}
}

func (pg *ProcessGuard) ActiveProcesses() []string {
	pg.mu.Lock()
	defer pg.mu.Unlock()
	if time.Since(pg.fetchedAt) < 2*time.Second && pg.procs != nil {
		return pg.procs
	}
	out, err := exec.Command("ps", "-axo", "comm=").Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(string(out), "\n")
	procs := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			procs = append(procs, l)
		}
	}
	pg.procs = procs
	pg.fetchedAt = time.Now()
	return procs
}

// CheckProcessBlock returns the active process name if an item is guarded by a running IDE/runtime.
func (pg *ProcessGuard) CheckProcessBlock(module string, path string) string {
	procs := pg.ActiveProcesses()
	lowerPath := strings.ToLower(path)

	matchProc := func(needles ...string) string {
		for _, p := range procs {
			lp := strings.ToLower(filepath.Base(p))
			for _, n := range needles {
				if lp == n || strings.Contains(lp, n) {
					return filepath.Base(p)
				}
			}
		}
		return ""
	}

	switch {
	case strings.Contains(module, "xcode") || strings.Contains(lowerPath, "/library/developer/xcode"):
		return matchProc("xcode")
	case strings.Contains(module, "docker") || strings.Contains(lowerPath, "docker.raw"):
		// Only block raw file deletion if Docker Desktop is running; CLI prune requires Docker running
		if strings.HasSuffix(lowerPath, "docker.raw") {
			return matchProc("docker desktop", "com.docker.backend")
		}
	case strings.Contains(module, "node") || strings.Contains(module, "js"):
		return matchProc("npm", "pnpm", "yarn", "bun")
	case strings.Contains(module, "rust") || strings.Contains(lowerPath, ".cargo"):
		return matchProc("cargo", "rustc", "rust-analyzer")
	case strings.Contains(module, "gradle"):
		return matchProc("gradle", "java")
	case strings.Contains(module, "ollama"):
		if strings.Contains(lowerPath, "models/blobs") {
			return matchProc("ollama")
		}
	}
	return ""
}

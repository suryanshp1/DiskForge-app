package devtools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	devPathOnce   sync.Once
	cachedDevPATH string
)

// DevPATH returns a deduplicated PATH suitable for macOS GUI-launched sidecars
// (where launchd provides only /usr/bin:/bin:/usr/sbin:/sbin and /bin/zsh -lc skips ~/.zshrc).
func DevPATH() string {
	devPathOnce.Do(func() {
		cachedDevPATH = buildDevPATH(true)
	})
	return cachedDevPATH
}

func buildDevPATH(probeInteractiveShell bool) string {
	home, _ := os.UserHomeDir()
	var ordered []string
	seen := make(map[string]struct{})

	addDir := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		dir = filepath.Clean(dir)
		if _, ok := seen[dir]; ok {
			return
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return
		}
		seen[dir] = struct{}{}
		ordered = append(ordered, dir)
	}

	systemDirs := map[string]bool{
		"/usr/bin":  true,
		"/bin":      true,
		"/usr/sbin": true,
		"/sbin":     true,
	}

	addPathList := func(pathList string, skipSystem bool) {
		for _, p := range strings.Split(pathList, string(os.PathListSeparator)) {
			clean := filepath.Clean(strings.TrimSpace(p))
			if skipSystem && systemDirs[clean] {
				continue
			}
			addDir(p)
		}
	}

	// 1. Preserve non-system entries from current process PATH first (e.g., terminal / dev launches)
	addPathList(os.Getenv("PATH"), true)

	// 2. Deterministic macOS developer toolchain locations
	if home != "" {
		gopath := os.Getenv("GOPATH")
		if gopath == "" {
			gopath = filepath.Join(home, "go")
		}
		wellKnownHome := []string{
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(gopath, "bin"),
			filepath.Join(home, ".local", "opt", "go", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".volta", "bin"),
			filepath.Join(home, ".local", "share", "pnpm"),
			filepath.Join(home, "Library", "pnpm"),
			filepath.Join(home, ".local", "share", "mise", "shims"),
			filepath.Join(home, ".mise", "shims"),
			filepath.Join(home, ".asdf", "shims"),
			filepath.Join(home, ".pyenv", "shims"),
			filepath.Join(home, ".pyenv", "bin"),
			filepath.Join(home, "anaconda3", "bin"),
			filepath.Join(home, "miniconda3", "bin"),
			filepath.Join(home, "miniforge3", "bin"),
			filepath.Join(home, "mambaforge", "bin"),
		}
		for _, d := range wellKnownHome {
			addDir(d)
		}

		// Version managers (nvm / fnm): pick newest versions first
		for _, pattern := range []string{
			filepath.Join(home, ".nvm", "versions", "node", "*", "bin"),
			filepath.Join(home, "Library", "Application Support", "fnm", "node-versions", "*", "installation", "bin"),
			filepath.Join(home, ".local", "share", "fnm", "node-versions", "*", "installation", "bin"),
		} {
			if matches, err := filepath.Glob(pattern); err == nil && len(matches) > 0 {
				sort.Sort(sort.Reverse(sort.StringSlice(matches)))
				for _, m := range matches {
					addDir(m)
				}
			}
		}
	}

	wellKnownSystem := []string{
		"/opt/homebrew/bin",
		"/opt/homebrew/sbin",
		"/opt/homebrew/opt/go/bin",
		"/opt/homebrew/opt/python/libexec/bin",
		"/opt/homebrew/anaconda3/bin",
		"/opt/homebrew/miniconda3/bin",
		"/opt/homebrew/Caskroom/miniconda/base/bin",
		"/opt/homebrew/Caskroom/anaconda/base/bin",
		"/usr/local/bin",
		"/usr/local/sbin",
		"/usr/local/go/bin",
		"/opt/anaconda3/bin",
		"/opt/miniconda3/bin",
		"/Library/Frameworks/Python.framework/Versions/Current/bin",
		"/Applications/Docker.app/Contents/Resources/bin",
		"/Applications/OrbStack.app/Contents/MacOS/bin",
	}
	for _, d := range wellKnownSystem {
		addDir(d)
	}

	// 3. Bounded one-time login+interactive zsh PATH probe to catch custom ~/.zshrc additions
	if probeInteractiveShell {
		if shellPath := probeZshPATH(); shellPath != "" {
			addPathList(shellPath, true)
		}
	}

	// 4. Ensure standard Apple system directories are always present after user/Homebrew bins
	addPathList(os.Getenv("PATH"), false)
	for _, sysDir := range []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"} {
		addDir(sysDir)
	}

	return strings.Join(ordered, string(os.PathListSeparator))
}

func probeZshPATH() string {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()

	const startMark = "__DF_PATH_START__"
	const endMark = "__DF_PATH_END__"
	cmd := exec.CommandContext(ctx, "/bin/zsh", "-lic", `print -r -- "`+startMark+`${PATH}`+endMark+`"`)
	cmd.Stdin = nil
	cmd.Env = replaceOrAppendEnv(os.Environ(), "TERM", "dumb")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	s := string(out)
	i := strings.Index(s, startMark)
	if i < 0 {
		return ""
	}
	rest := s[i+len(startMark):]
	j := strings.Index(rest, endMark)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func replaceOrAppendEnv(env []string, key, val string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			if !replaced {
				out = append(out, prefix+val)
				replaced = true
			}
			continue
		}
		out = append(out, kv)
	}
	if !replaced {
		out = append(out, prefix+val)
	}
	return out
}

// DevEnviron returns os.Environ() with PATH enriched for macOS developer toolchains.
func DevEnviron() []string {
	return replaceOrAppendEnv(os.Environ(), "PATH", DevPATH())
}

// LookPath resolves an executable name against DevPATH().
func LookPath(bin string) (string, bool) {
	if bin == "" {
		return "", false
	}
	if strings.ContainsRune(bin, filepath.Separator) {
		if isExecutableFile(bin) {
			return bin, true
		}
		return "", false
	}
	for _, dir := range strings.Split(DevPATH(), string(os.PathListSeparator)) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, bin)
		if isExecutableFile(cand) {
			return cand, true
		}
	}
	return "", false
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0111 != 0
}

// CommandInDevEnv creates an exec.Cmd resolved via DevPATH() and running with DevEnviron().
func CommandInDevEnv(name string, args ...string) *exec.Cmd {
	resolved := name
	if p, ok := LookPath(name); ok {
		resolved = p
	}
	cmd := exec.Command(resolved, args...)
	cmd.Env = DevEnviron()
	return cmd
}

// ShellCommandInDevEnv runs a zsh command without -l (avoiding /etc/zprofile path_helper reordering)
// using DevEnviron() so developer CLIs in Homebrew, ~/.local/bin, conda, nvm, etc. resolve reliably.
func ShellCommandInDevEnv(cmdStr string) *exec.Cmd {
	cmd := exec.Command("/bin/zsh", "-c", cmdStr)
	cmd.Env = DevEnviron()
	return cmd
}

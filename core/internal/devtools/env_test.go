package devtools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildDevPATHPrioritizesUserDevDirsOverSystem(t *testing.T) {
	tmpHome := t.TempDir()
	localBin := filepath.Join(tmpHome, ".local", "bin")
	if err := os.MkdirAll(localBin, 0755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", tmpHome)
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")

	got := buildDevPATH(false)
	parts := strings.Split(got, string(os.PathListSeparator))

	localIdx := -1
	usrBinIdx := -1
	for i, p := range parts {
		if p == localBin {
			localIdx = i
		}
		if p == "/usr/bin" {
			usrBinIdx = i
		}
	}
	if localIdx < 0 {
		t.Fatalf("expected %s in DevPATH, got %q", localBin, got)
	}
	if usrBinIdx < 0 {
		t.Fatalf("expected /usr/bin in DevPATH, got %q", got)
	}
	if localIdx > usrBinIdx {
		t.Fatalf("expected %s (idx %d) before /usr/bin (idx %d) in %q", localBin, localIdx, usrBinIdx, got)
	}
}

func TestShellCommandInDevEnvFindsToolWithMinimalLaunchdPATH(t *testing.T) {
	tmpBin := t.TempDir()
	fakeTool := filepath.Join(tmpBin, "df-fake-uv")
	if err := os.WriteFile(fakeTool, []byte("#!/bin/sh\necho fake-ok\n"), 0755); err != nil {
		t.Fatal(err)
	}

	// Mark devPathOnce as done without spawning an interactive shell in unit tests
	devPathOnce.Do(func() {})
	t.Setenv("PATH", tmpBin+":/usr/bin:/bin:/usr/sbin:/sbin")
	origCached := cachedDevPATH
	cachedDevPATH = buildDevPATH(false)
	t.Cleanup(func() { cachedDevPATH = origCached })

	// Now strip process PATH down to launchd minimal PATH while keeping cachedDevPATH
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")

	out, err := ShellCommandInDevEnv("df-fake-uv").CombinedOutput()
	if err != nil {
		t.Fatalf("expected fake tool to run under DevEnviron, got err=%v output=%q", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "fake-ok" {
		t.Fatalf("unexpected output: %q", string(out))
	}
}

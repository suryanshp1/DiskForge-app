package devtools

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"diskforge-core/internal/types"
)

func TestInspectEverydayClutterInRoots(t *testing.T) {
	tmp := t.TempDir()
	downloads := filepath.Join(tmp, "Downloads")
	desktop := filepath.Join(tmp, "Desktop")
	if err := os.MkdirAll(downloads, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(desktop, 0755); err != nil {
		t.Fatal(err)
	}

	makeSizedFile := func(path string, bytes int, ageDays int) {
		t.Helper()
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(int64(bytes)); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		mt := time.Now().Add(-time.Duration(ageDays) * 24 * time.Hour)
		if err := os.Chtimes(path, mt, mt); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Old DMG (14 days old, 6 MB) -> Safe
	oldDmg := filepath.Join(downloads, "OldInstaller.dmg")
	makeSizedFile(oldDmg, 6*1024*1024, 14)
	_ = exec.Command("xattr", "-w", "com.apple.quarantine", "0083;66000000;Google Chrome;1111", oldDmg).Run()

	// 2. Fresh DMG (1 day old, 6 MB) -> should be skipped
	freshDmg := filepath.Join(downloads, "FreshInstaller.dmg")
	makeSizedFile(freshDmg, 6*1024*1024, 1)

	// 3. Mounted DMG (matches mounted volume stem) -> should be skipped
	mountedDmg := filepath.Join(downloads, "MountedApp.dmg")
	makeSizedFile(mountedDmg, 6*1024*1024, 20)

	// 4. Old Screenshot (45 days old, 250 KB) -> Review
	oldShot := filepath.Join(desktop, "Screenshot 2026-10-01 at 10.00.00.png")
	makeSizedFile(oldShot, 250*1024, 45)

	// 5. Recent Screenshot (3 days old, 250 KB) -> skipped
	newShot := filepath.Join(desktop, "Screenshot 2026-12-15 at 10.00.00.png")
	makeSizedFile(newShot, 250*1024, 3)

	// 6. Large Forgotten Archive (60 days old, 120 MB) -> Review
	bigZip := filepath.Join(downloads, "dataset-backup.zip")
	makeSizedFile(bigZip, 120*1024*1024, 60)

	cands := InspectEverydayClutterInRoots([]string{downloads, desktop}, 7, []string{"MountedApp"})
	byTitle := map[string]types.CleanCandidate{}
	for _, c := range cands {
		byTitle[c.Title] = c
	}

	if c, ok := byTitle["OldInstaller.dmg"]; !ok {
		t.Fatalf("expected OldInstaller.dmg to be flagged; got %+v", cands)
	} else {
		if c.RiskTier != types.RiskSafe {
			t.Fatalf("expected Safe tier for OldInstaller.dmg, got %s", c.RiskTier)
		}
		if c.Metadata["sourceAgent"] != "Google Chrome" {
			t.Fatalf("expected sourceAgent=Google Chrome, got %+v", c.Metadata)
		}
	}

	if _, ok := byTitle["FreshInstaller.dmg"]; ok {
		t.Fatalf("fresh dmg should not be flagged")
	}
	if _, ok := byTitle["MountedApp.dmg"]; ok {
		t.Fatalf("mounted dmg should not be flagged")
	}
	if c, ok := byTitle["Screenshot 2026-10-01 at 10.00.00.png"]; !ok || c.RiskTier != types.RiskReview {
		t.Fatalf("expected old screenshot as Review, got %+v", byTitle["Screenshot 2026-10-01 at 10.00.00.png"])
	}
	if _, ok := byTitle["Screenshot 2026-12-15 at 10.00.00.png"]; ok {
		t.Fatalf("recent screenshot should not be flagged")
	}
	if c, ok := byTitle["dataset-backup.zip"]; !ok || c.RiskTier != types.RiskReview {
		t.Fatalf("expected big old archive as Review, got %+v", byTitle["dataset-backup.zip"])
	}
}

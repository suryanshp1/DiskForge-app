package apfs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDisableDatalessMaterialization(t *testing.T) {
	if err := DisableDatalessMaterialization(); err != nil {
		t.Fatalf("DisableDatalessMaterialization failed: %v", err)
	}
}

func TestGetVolumeMetrics(t *testing.T) {
	m := GetVolumeMetrics("/")
	if m.TotalBytes == 0 {
		t.Fatalf("expected non-zero TotalBytes, got %+v", m)
	}
	if m.AvailableBytes < m.PhysicallyFreeBytes {
		t.Fatalf("expected AvailableBytes >= PhysicallyFreeBytes, got %+v", m)
	}
	t.Logf("Volume %s (%s): total=%d physFree=%d avail=%d purgeable=%d freePct=%.2f%%",
		m.VolumeName, m.Filesystem, m.TotalBytes, m.PhysicallyFreeBytes, m.AvailableBytes, m.PurgeableBytes, m.FreePercent)
}

func TestReadDirBulkAndClone(t *testing.T) {
	tmp := t.TempDir()
	a := filepath.Join(tmp, "alpha.bin")
	b := filepath.Join(tmp, "beta.bin")
	h := filepath.Join(tmp, "hardlink.bin")
	sub := filepath.Join(tmp, "sub")

	payload := make([]byte, 64*1024)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	if err := os.WriteFile(a, payload, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, payload, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, h); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}

	if err := ReplaceWithClone(a, b); err != nil {
		t.Fatalf("ReplaceWithClone failed: %v", err)
	}

	entries, err := ReadDirBulk(tmp)
	if err != nil {
		t.Fatalf("ReadDirBulk failed: %v", err)
	}
	if len(entries) != 4 {
		t.Fatalf("expected 4 entries, got %d", len(entries))
	}
	byName := map[string]BulkEntry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	if byName["alpha.bin"].LinkCount != 2 || byName["hardlink.bin"].LinkCount != 2 {
		t.Fatalf("expected LinkCount=2 on hardlinked files, got alpha=%d hardlink=%d",
			byName["alpha.bin"].LinkCount, byName["hardlink.bin"].LinkCount)
	}
	if !byName["sub"].IsDir {
		t.Fatalf("expected sub to be dir")
	}
}

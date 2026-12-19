package scanner

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"diskforge-core/internal/rules"
	"diskforge-core/internal/store"
	"diskforge-core/internal/types"
)

func TestScannerHardlinkDeduplication(t *testing.T) {
	tmp := t.TempDir()
	a := filepath.Join(tmp, "a.dat")
	b := filepath.Join(tmp, "b.dat")
	payload := make([]byte, 32*1024)
	if err := os.WriteFile(a, payload, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}

	sc := NewScanner()
	tree, prog, err := sc.Scan(context.Background(), "test", tmp, nil)
	if err != nil {
		t.Fatalf("scan err: %v", err)
	}
	if prog.ScannedFiles != 2 {
		t.Fatalf("expected 2 files scanned, got %d", prog.ScannedFiles)
	}
	if tree.LogicalBytes < 64*1024 {
		t.Fatalf("expected logical >= 65536, got %d", tree.LogicalBytes)
	}
	// PhysicalBytes should count the shared inode only once (~32KB, not ~64KB)
	if tree.PhysicalBytes >= 64*1024 {
		t.Fatalf("expected hardlinked physical bytes < 64KB, got %d", tree.PhysicalBytes)
	}
}

func TestRulesDenyList(t *testing.T) {
	blocked := []string{
		"/System/Library/CoreServices",
		"/Users/alice/.ssh/id_ed25519",
		"/Users/alice/.aws/credentials",
		"/Users/alice/projects/app/.git",
		"/Users/alice/Library/Application Support/Claude/config.json",
		"/Users/alice/.codex/sessions",
	}
	for _, p := range blocked {
		if !rules.IsHardProtected(p) {
			t.Fatalf("expected %s to be hard-protected", p)
		}
	}
	if rules.IsHardProtected("/Users/alice/Library/Developer/Xcode/DerivedData") {
		t.Fatalf("DerivedData should not be hard-protected")
	}
}

func TestSQLiteStore(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if err := st.RecordHistory(types.HistoryEntry{
		Module:         "xcode",
		Title:          "DerivedData",
		Path:           "/tmp/DerivedData",
		ActionType:     "trash",
		ReclaimedBytes: 1234567,
		PreFreeBytes:   100,
		PostFreeBytes:  200,
		RiskTier:       "safe",
		Restorable:     true,
	}); err != nil {
		t.Fatal(err)
	}

	list, err := st.ListHistory(10)
	if err != nil || len(list) != 1 || list[0].Title != "DerivedData" || !list[0].Restorable {
		t.Fatalf("unexpected history list: %+v err=%v", list, err)
	}
}

func TestMaterializeTreeTailIsAggregate(t *testing.T) {
	tmp := t.TempDir()
	for i := 0; i < 20; i++ {
		p := filepath.Join(tmp, string(rune('a'+i))+".bin")
		if err := os.WriteFile(p, make([]byte, 4096), 0644); err != nil {
			t.Fatal(err)
		}
	}

	sc := NewScanner()
	if _, _, err := sc.Scan(context.Background(), "tail-test", tmp, nil); err != nil {
		t.Fatalf("scan err: %v", err)
	}
	node := sc.QueryTreeNode(tmp, 1, 10)
	if node == nil || len(node.Children) != 11 {
		t.Fatalf("expected 10 children + 1 tail node, got %+v", node)
	}
	tail := node.Children[len(node.Children)-1]
	if !tail.IsAggregate || tail.Category != "Aggregated Small Items" {
		t.Fatalf("expected aggregated tail node with IsAggregate=true, got %+v", tail)
	}
}

func TestRulesDenyListProtectsUserRoots(t *testing.T) {
	fakeHome := filepath.Join(t.TempDir(), "alice")
	t.Setenv("HOME", fakeHome)

	protected := []string{
		fakeHome,
		filepath.Join(fakeHome, "Documents"),
		filepath.Join(fakeHome, "Desktop"),
		filepath.Join(fakeHome, "Downloads"),
		filepath.Join(fakeHome, "Library"),
		filepath.Join(fakeHome, "Library", "Application Support"),
		filepath.Join(fakeHome, "Library", "Group Containers"),
	}
	for _, p := range protected {
		if !rules.IsHardProtected(p) {
			t.Fatalf("expected user root %s to be hard-protected", p)
		}
	}
	if rules.IsHardProtected(filepath.Join(fakeHome, "Library", "Caches")) {
		t.Fatalf("~/Library/Caches should remain cleanable")
	}
	if rules.IsHardProtected(filepath.Join(fakeHome, "Documents", "demo", "node_modules")) {
		t.Fatalf("nested project node_modules should remain cleanable")
	}
}

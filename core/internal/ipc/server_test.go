package ipc

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"diskforge-core/internal/store"
	"diskforge-core/internal/types"
)

func TestIPCAuthPermissionsAndManifest(t *testing.T) {
	tmp := t.TempDir()
	sock := filepath.Join("/tmp", "df-ipc-test.sock")
	t.Cleanup(func() { _ = os.Remove(sock) })
	dbPath := filepath.Join(tmp, "history.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	token := "test-256-bit-token-abcdef"
	srv := NewServer(sock, token, st)

	go func() {
		_ = srv.Start()
	}()
	defer srv.Stop()

	// Wait for socket
	var conn net.Conn
	for i := 0; i < 40; i++ {
		conn, err = net.Dial("unix", sock)
		if err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("failed to connect to UDS: %v", err)
	}
	defer conn.Close()

	info, err := os.Stat(sock)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600 socket perms, got %o", info.Mode().Perm())
	}

	sc := bufio.NewScanner(conn)
	send := func(req Request) Response {
		b, _ := json.Marshal(req)
		b = append(b, '\n')
		if _, err := conn.Write(b); err != nil {
			t.Fatal(err)
		}
		if !sc.Scan() {
			t.Fatalf("no response")
		}
		var r Response
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}

	// 1. Unauthorized token must be rejected
	r1 := send(Request{ID: "1", Token: "wrong", Method: "ping"})
	if r1.Error != "unauthorized" {
		t.Fatalf("expected unauthorized error, got %+v", r1)
	}

	// 2. Authorized ping
	r2 := send(Request{ID: "2", Token: token, Method: "ping"})
	if r2.Error != "" {
		t.Fatalf("ping failed: %s", r2.Error)
	}

	// 3. Preview cleanup strips protected paths
	safeDir := filepath.Join(tmp, "DerivedData")
	if err := os.MkdirAll(safeDir, 0755); err != nil {
		t.Fatal(err)
	}
	items, _ := json.Marshal(map[string]any{
		"items": []types.CleanCandidate{
			{
				ID:                   "safe-1",
				Module:               "xcode",
				Title:                "DerivedData",
				Path:                 safeDir,
				TrueReclaimableBytes: 1024,
				RiskTier:             types.RiskSafe,
				ActionType:           "trash",
			},
			{
				ID:                   "prot-1",
				Module:               "ssh",
				Title:                "SSH Key",
				Path:                 "/Users/alice/.ssh/id_ed25519",
				TrueReclaimableBytes: 4096,
				RiskTier:             types.RiskProtected,
				ActionType:           "trash",
			},
		},
	})
	r3 := send(Request{ID: "3", Token: token, Method: "preview_cleanup", Params: items})
	if r3.Error != "" {
		t.Fatalf("preview_cleanup failed: %s", r3.Error)
	}
	raw, _ := json.Marshal(r3.Result)
	var mf types.CleanupManifest
	_ = json.Unmarshal(raw, &mf)
	if len(mf.Items) != 1 || mf.Items[0].ID != "safe-1" {
		t.Fatalf("expected protected item stripped, got %+v", mf.Items)
	}
}

func TestPreviewAndExecuteMissingTrashTargetAndAllowlist(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "history.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := NewServer(filepath.Join(tmp, "s.sock"), "tok", st)

	missingPath := filepath.Join(tmp, "cargo", "registry", "cache")
	existingDir := filepath.Join(tmp, "existing-cache")
	if err := os.MkdirAll(existingDir, 0755); err != nil {
		t.Fatal(err)
	}

	// preview_cleanup filters out already-missing trash paths
	mf := srv.buildManifest([]types.CleanCandidate{
		{
			ID:                   "missing-1",
			Module:               "rust",
			Title:                "Cargo Registry Cache",
			Path:                 missingPath,
			TrueReclaimableBytes: 1024,
			RiskTier:             types.RiskSafe,
			ActionType:           "trash",
		},
		{
			ID:                   "real-1",
			Module:               "rust",
			Title:                "Existing Cache",
			Path:                 existingDir,
			TrueReclaimableBytes: 2048,
			RiskTier:             types.RiskSafe,
			ActionType:           "trash",
		},
	})
	if len(mf.Items) != 1 || mf.Items[0].ID != "real-1" {
		t.Fatalf("expected missing trash item omitted from manifest, got %+v", mf.Items)
	}

	// execute_cleanup handles a trash item that vanished after manifest build
	res, err := srv.executeManifest(types.CleanupManifest{
		Items: []types.CleanupManifestItem{
			{
				ID:                   "vanished-1",
				Title:                "Cargo Registry Cache",
				Path:                 missingPath,
				ActionType:           "trash",
				TrueReclaimableBytes: 1024,
				RiskTier:             types.RiskSafe,
			},
		},
	}, false)
	if err != nil {
		t.Fatalf("executeManifest returned unexpected error: %v", err)
	}
	if res.Succeeded != 1 || res.Failed != 0 || len(res.ExecutedLogIDs) != 1 || res.ExecutedLogIDs[0] != "vanished-1" {
		t.Fatalf("expected vanished trash target to resolve cleanly, got %+v", res)
	}

	// Allowlist checks
	allowed := []string{
		"uv cache prune",
		"pip cache purge",
		"pip3 cache purge",
		"python3 -m pip cache purge",
		"brew cleanup -s",
		"go clean -cache",
		"rm -rf ~/.gradle/caches/build-cache-*",
	}
	for _, cmd := range allowed {
		if !isAllowedCLICommand(cmd) {
			t.Fatalf("expected %q to be allowlisted", cmd)
		}
	}
	rejected := []string{
		"rm -rf /tmp/something",
		"rm -rf ~/.gradle/caches/build-cache-* && echo pwn",
		"uv cache prune; id",
		"brew cleanup -s | cat",
	}
	for _, cmd := range rejected {
		if isAllowedCLICommand(cmd) {
			t.Fatalf("expected %q to be rejected", cmd)
		}
	}
}

func TestEmptyRPCResponsesSerializeAsJSONArrays(t *testing.T) {
	fakeHome := filepath.Join(t.TempDir(), "clean-home")
	if err := os.MkdirAll(fakeHome, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", fakeHome)

	st, err := store.Open(filepath.Join(fakeHome, "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := NewServer(filepath.Join(fakeHome, "s.sock"), "tok", st)

	arrayMethods := []struct {
		method string
		params string
	}{
		{"get_dev_candidates", `{}`},
		{"get_containers", `{}`},
		{"get_system_data", `{}`},
		{"get_snapshots", `{}`},
		{"get_ai_models", `{}`},
		{"get_app_leftovers", `{}`},
		{"get_clutter_candidates", `{}`},
		{"find_duplicates", `{"roots":["` + fakeHome + `"],"minSizeBytes":1048576}`},
		{"get_history", `{}`},
	}

	for _, tc := range arrayMethods {
		res, err := srv.dispatch(tc.method, json.RawMessage(tc.params))
		if err != nil {
			t.Fatalf("%s failed: %v", tc.method, err)
		}
		b, err := json.Marshal(res)
		if err != nil {
			t.Fatalf("marshal %s: %v", tc.method, err)
		}
		trimmed := strings.TrimSpace(string(b))
		if !strings.HasPrefix(trimmed, "[") {
			t.Fatalf("expected %s to serialize as JSON array, got: %s", tc.method, trimmed)
		}
		if tc.method == "get_system_data" {
			var cats []map[string]any
			if err := json.Unmarshal(b, &cats); err != nil {
				t.Fatalf("unmarshal system_data: %v", err)
			}
			for _, cat := range cats {
				if cat["items"] == nil {
					t.Fatalf("expected non-nil items array in system_data category %v, got null", cat["id"])
				}
			}
		}
	}

	// Empty preview_cleanup manifest must have non-nil items array
	mfRes, err := srv.dispatch("preview_cleanup", json.RawMessage(`{"items":[]}`))
	if err != nil {
		t.Fatalf("preview_cleanup failed: %v", err)
	}
	mfBytes, _ := json.Marshal(mfRes)
	if strings.Contains(string(mfBytes), `"items":null`) {
		t.Fatalf("expected preview_cleanup items to be [], got %s", string(mfBytes))
	}

	// Empty daily snapshots in get_growth_and_health must have non-nil growth array
	ghRes, err := srv.dispatch("get_growth_and_health", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("get_growth_and_health failed: %v", err)
	}
	ghBytes, _ := json.Marshal(ghRes)
	if strings.Contains(string(ghBytes), `"growth":null`) {
		t.Fatalf("expected get_growth_and_health growth to be [], got %s", string(ghBytes))
	}
}

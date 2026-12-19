package ipc

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"diskforge-core/internal/apfs"
	"diskforge-core/internal/devtools"
	"diskforge-core/internal/rules"
	"diskforge-core/internal/scanner"
	"diskforge-core/internal/store"
	"diskforge-core/internal/types"
	"diskforge-core/internal/watcher"
)

type Request struct {
	ID     string          `json:"id"`
	Token  string          `json:"token"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	ID     string `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type EventPush struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

type Server struct {
	sockPath string
	token    string
	scanner  *scanner.Scanner
	store    *store.Store
	pg       *rules.ProcessGuard

	scanMu     sync.Mutex
	scanCancel context.CancelFunc

	subsMu sync.Mutex
	subs   map[net.Conn]*sync.Mutex

	stopCh chan struct{}
}

func GenerateToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func NewServer(sockPath, token string, st *store.Store) *Server {
	if token == "" {
		token = GenerateToken()
	}
	return &Server{
		sockPath: sockPath,
		token:    token,
		scanner:  scanner.NewScanner(),
		store:    st,
		pg:       rules.NewProcessGuard(),
		subs:     make(map[net.Conn]*sync.Mutex),
		stopCh:   make(chan struct{}),
	}
}

func (s *Server) Broadcast(event string, data any) {
	payload, err := json.Marshal(EventPush{Event: event, Data: data})
	if err != nil {
		return
	}
	payload = append(payload, '\n')

	s.subsMu.Lock()
	conns := make([]net.Conn, 0, len(s.subs))
	mus := make([]*sync.Mutex, 0, len(s.subs))
	for c, m := range s.subs {
		conns = append(conns, c)
		mus = append(mus, m)
	}
	s.subsMu.Unlock()

	for i, c := range conns {
		mus[i].Lock()
		_, err := c.Write(payload)
		mus[i].Unlock()
		if err != nil {
			s.subsMu.Lock()
			delete(s.subs, c)
			s.subsMu.Unlock()
			_ = c.Close()
		}
	}
}

func (s *Server) Start() error {
	_ = apfs.DisableDatalessMaterialization()
	_ = os.MkdirAll(filepath.Dir(s.sockPath), 0700)
	_ = os.Remove(s.sockPath)

	ln, err := net.Listen("unix", s.sockPath)
	if err != nil {
		return err
	}
	if err := os.Chmod(s.sockPath, 0600); err != nil {
		_ = ln.Close()
		return err
	}

	// Record daily volume snapshot on startup
	if s.store != nil {
		m := apfs.GetVolumeMetrics("/")
		_ = s.store.UpsertDailySnapshot(m)
	}

	// Start macOS CoreServices FSEvents Trash Sentinel
	watcher.StartTrashSentinel(s.stopCh, func(ev types.TrashEvent) {
		s.Broadcast("trash_event", ev)
	})

	go func() {
		<-s.stopCh
		_ = ln.Close()
		_ = os.Remove(s.sockPath)
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-s.stopCh:
				return nil
			default:
				continue
			}
		}
		go s.handleConn(conn)
	}
}

func (s *Server) Stop() {
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	if s.store != nil {
		s.store.Close()
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	writeMu := &sync.Mutex{}

	writeResp := func(resp Response) {
		b, _ := json.Marshal(resp)
		b = append(b, '\n')
		writeMu.Lock()
		_, _ = conn.Write(b)
		writeMu.Unlock()
	}

	for sc.Scan() {
		var req Request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			writeResp(Response{ID: req.ID, Error: "invalid json"})
			continue
		}
		if req.Token != s.token {
			writeResp(Response{ID: req.ID, Error: "unauthorized"})
			continue
		}

		if req.Method == "subscribe_events" {
			s.subsMu.Lock()
			s.subs[conn] = writeMu
			s.subsMu.Unlock()
			writeResp(Response{ID: req.ID, Result: map[string]bool{"subscribed": true}})
			// Keep connection open until EOF
			for sc.Scan() {
			}
			s.subsMu.Lock()
			delete(s.subs, conn)
			s.subsMu.Unlock()
			return
		}

		res, err := s.dispatch(req.Method, req.Params)
		if err != nil {
			writeResp(Response{ID: req.ID, Error: err.Error()})
		} else {
			writeResp(Response{ID: req.ID, Result: res})
		}
	}
}

func (s *Server) dispatch(method string, params json.RawMessage) (any, error) {
	switch method {
	case "ping":
		return map[string]any{"ok": true, "pid": os.Getpid()}, nil

	case "get_volume_metrics":
		var p struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal(params, &p)
		if p.Path == "" {
			p.Path = "/"
		}
		m := apfs.GetVolumeMetrics(p.Path)
		if s.store != nil {
			_ = s.store.UpsertDailySnapshot(m)
		}
		return m, nil

	case "start_scan":
		var p struct {
			ScanID   string `json:"scanId"`
			RootPath string `json:"rootPath"`
		}
		_ = json.Unmarshal(params, &p)
		if p.RootPath == "" {
			home, _ := os.UserHomeDir()
			p.RootPath = home
		}
		if p.ScanID == "" {
			p.ScanID = fmt.Sprintf("scan-%d", time.Now().UnixMilli())
		}

		s.scanMu.Lock()
		if s.scanCancel != nil {
			s.scanCancel()
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.scanCancel = cancel
		s.scanMu.Unlock()

		go func() {
			tree, prog, err := s.scanner.Scan(ctx, p.ScanID, p.RootPath, func(pr types.ScanProgress) {
				s.Broadcast("scan_progress", pr)
			})
			if err != nil && prog.Error == "" {
				prog.Error = err.Error()
			}
			s.Broadcast("scan_complete", map[string]any{
				"progress": prog,
				"tree":     tree,
			})
		}()

		return map[string]string{"scanId": p.ScanID, "rootPath": p.RootPath}, nil

	case "cancel_scan":
		s.scanMu.Lock()
		if s.scanCancel != nil {
			s.scanCancel()
			s.scanCancel = nil
		}
		s.scanMu.Unlock()
		return map[string]bool{"cancelled": true}, nil

	case "query_tree_node":
		var p struct {
			Path        string `json:"path"`
			Depth       int    `json:"depth"`
			MaxChildren int    `json:"maxChildren"`
		}
		_ = json.Unmarshal(params, &p)
		node := s.scanner.QueryTreeNode(p.Path, p.Depth, p.MaxChildren)
		if node == nil {
			return nil, fmt.Errorf("no scan data available for path %s", p.Path)
		}
		return node, nil

	case "get_dev_candidates":
		return devtools.InspectDevToolchains(s.pg), nil

	case "get_containers":
		return devtools.InspectContainers(), nil

	case "get_system_data":
		return devtools.InspectSystemData(), nil

	case "get_snapshots":
		return devtools.InspectSnapshots(), nil

	case "get_ai_models":
		return devtools.InspectAIModels(), nil

	case "get_app_leftovers":
		return devtools.InspectAppLeftovers(), nil

	case "get_clutter_candidates":
		var p struct {
			MinAgeDays int `json:"minAgeDays"`
		}
		_ = json.Unmarshal(params, &p)
		return devtools.InspectEverydayClutter(p.MinAgeDays), nil

	case "get_node_metadata":
		var p struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(params, &p); err != nil || p.Path == "" {
			return types.NodeMetadata{Path: p.Path}, nil
		}
		return types.NodeMetadata{
			Path:       p.Path,
			Provenance: apfs.ReadDownloadProvenance(p.Path),
		}, nil

	case "find_duplicates":
		var p struct {
			Roots        []string `json:"roots"`
			MinSizeBytes uint64   `json:"minSizeBytes"`
		}
		_ = json.Unmarshal(params, &p)
		return devtools.FindDuplicates(p.Roots, p.MinSizeBytes), nil

	case "replace_with_clone":
		var p struct {
			CanonicalPath string `json:"canonicalPath"`
			TargetPath    string `json:"targetPath"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		if rules.IsHardProtected(p.TargetPath) || rules.IsHardProtected(p.CanonicalPath) {
			return nil, fmt.Errorf("target path is protected by DiskForge deny-list")
		}
		pre := apfs.GetVolumeMetrics("/")
		if err := apfs.ReplaceWithClone(p.CanonicalPath, p.TargetPath); err != nil {
			return nil, err
		}
		post := apfs.GetVolumeMetrics("/")
		var reclaimed uint64
		if post.PhysicallyFreeBytes > pre.PhysicallyFreeBytes {
			reclaimed = post.PhysicallyFreeBytes - pre.PhysicallyFreeBytes
		}
		if s.store != nil {
			_ = s.store.RecordHistory(types.HistoryEntry{
				Module:         "duplicates",
				Title:          "APFS Clone Deduplication",
				Path:           p.TargetPath,
				ActionType:     "clone_dedup",
				ReclaimedBytes: reclaimed,
				PreFreeBytes:   pre.PhysicallyFreeBytes,
				PostFreeBytes:  post.PhysicallyFreeBytes,
				RiskTier:       string(types.RiskSafe),
				Restorable:     false,
			})
		}
		return map[string]any{"ok": true, "reclaimedBytes": reclaimed}, nil

	case "preview_cleanup":
		var p struct {
			Items []types.CleanCandidate `json:"items"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.buildManifest(p.Items), nil

	case "execute_cleanup":
		var p struct {
			Manifest      types.CleanupManifest `json:"manifest"`
			ConfirmDanger bool                  `json:"confirmDanger"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err
		}
		return s.executeManifest(p.Manifest, p.ConfirmDanger)

	case "get_history":
		if s.store == nil {
			return []types.HistoryEntry{}, nil
		}
		return s.store.ListHistory(200)

	case "get_growth_and_health":
		var history []types.DailyGrowthPoint
		if s.store != nil {
			history, _ = s.store.ListDailySnapshots(30)
		}
		smart := devtools.InspectSmartHealth(history)
		return map[string]any{
			"growth": history,
			"smart":  smart,
		}, nil

	default:
		return nil, fmt.Errorf("unknown method: %s", method)
	}
}

func (s *Server) buildManifest(items []types.CleanCandidate) types.CleanupManifest {
	manifest := types.CleanupManifest{
		Items: make([]types.CleanupManifestItem, 0),
	}
	for _, it := range items {
		if it.Path != "" && rules.IsHardProtected(it.Path) {
			continue
		}
		if (it.ActionType == "trash" || it.ActionType == "") && it.Path != "" {
			if _, err := os.Lstat(it.Path); os.IsNotExist(err) {
				continue
			}
		}
		proc := s.pg.CheckProcessBlock(it.Module, it.Path)
		mi := types.CleanupManifestItem{
			ID:                   it.ID,
			Title:                it.Title,
			Path:                 it.Path,
			ActionType:           it.ActionType,
			Commands:             it.Commands,
			TrueReclaimableBytes: it.TrueReclaimableBytes,
			RiskTier:             it.RiskTier,
			RebuildNote:          it.RebuildNote,
			BlockedByProcess:     proc,
		}
		if mi.ActionType == "trash" && len(mi.Commands) == 0 && mi.Path != "" {
			mi.Commands = []string{"Trash (Finder Put Back preserved): " + mi.Path}
		}
		if mi.RiskTier == types.RiskDanger {
			manifest.HasDangerItems = true
			manifest.RequiresConfirm = true
		}
		if proc != "" {
			manifest.HasBlockedItems = true
		}
		manifest.TotalReclaimable += mi.TrueReclaimableBytes
		manifest.Items = append(manifest.Items, mi)
	}
	return manifest
}

func (s *Server) executeManifest(manifest types.CleanupManifest, confirmDanger bool) (types.CleanupExecutionResult, error) {
	pre := apfs.GetVolumeMetrics("/")
	res := types.CleanupExecutionResult{
		PreFreeBytes: pre.PhysicallyFreeBytes,
	}

	if manifest.HasDangerItems && !confirmDanger {
		return res, fmt.Errorf("manifest includes Danger-tier items requiring explicit confirmation")
	}

	for _, it := range manifest.Items {
		if it.Path != "" && rules.IsHardProtected(it.Path) {
			res.Failed++
			res.Errors = append(res.Errors, "Blocked protected path: "+it.Path)
			continue
		}
		if it.BlockedByProcess != "" {
			res.Failed++
			res.Errors = append(res.Errors, "Blocked while "+it.BlockedByProcess+" is running: "+it.Title)
			continue
		}

		var execErr error
		restorable := false
		alreadyMissing := false

		switch it.ActionType {
		case "cli":
			for _, cmdStr := range it.Commands {
				if !isAllowedCLICommand(cmdStr) {
					execErr = fmt.Errorf("command not in audited allowlist: %s", cmdStr)
					break
				}
				cmd := devtools.ShellCommandInDevEnv(cmdStr)
				if out, err := cmd.CombinedOutput(); err != nil {
					execErr = fmt.Errorf("%s: %s", err.Error(), strings.TrimSpace(string(out)))
					break
				}
			}
		case "trash", "":
			if it.Path == "" {
				execErr = fmt.Errorf("missing target path")
			} else if _, statErr := os.Lstat(it.Path); os.IsNotExist(statErr) {
				alreadyMissing = true
			} else {
				execErr = apfs.TrashItem(it.Path)
				restorable = execErr == nil
			}
		default:
			execErr = fmt.Errorf("unsupported action type: %s", it.ActionType)
		}

		if execErr != nil {
			res.Failed++
			res.Errors = append(res.Errors, it.Title+": "+execErr.Error())
		} else {
			res.Succeeded++
			res.ExecutedLogIDs = append(res.ExecutedLogIDs, it.ID)
			if s.store != nil && !alreadyMissing {
				_ = s.store.RecordHistory(types.HistoryEntry{
					Module:         "cleanup",
					Title:          it.Title,
					Path:           it.Path,
					ActionType:     it.ActionType,
					ReclaimedBytes: it.TrueReclaimableBytes,
					PreFreeBytes:   pre.PhysicallyFreeBytes,
					PostFreeBytes:  apfs.GetVolumeMetrics("/").PhysicallyFreeBytes,
					RiskTier:       string(it.RiskTier),
					Restorable:     restorable,
				})
			}
		}
	}

	post := apfs.GetVolumeMetrics("/")
	res.PostFreeBytes = post.PhysicallyFreeBytes
	res.ReclaimedBytes = int64(post.PhysicallyFreeBytes) - int64(pre.PhysicallyFreeBytes)
	return res, nil
}

// isAllowedCLICommand strictly restricts tool-delegated CLI execution to audited developer reclamation commands.
func isAllowedCLICommand(cmd string) bool {
	trimmed := strings.TrimSpace(cmd)
	if trimmed == "rm -rf ~/.gradle/caches/build-cache-*" {
		return true
	}
	allowedPrefixes := []string{
		"npm cache clean",
		"pnpm store prune",
		"yarn cache clean",
		"xcrun simctl delete",
		"xcrun simctl runtime delete",
		"go clean -cache",
		"go clean -modcache",
		"uv cache prune",
		"pip cache purge",
		"pip3 cache purge",
		"python3 -m pip cache purge",
		"gradle --stop",
		"brew cleanup",
		"docker container prune",
		"docker image prune",
		"docker builder prune",
		"docker --context ",
		"docker run --rm --privileged --pid=host alpine nsenter",
		"orbctl compact",
		"colima ssh -- sudo fstrim",
		"podman image prune",
		"podman builder prune",
		"podman machine ssh",
		"limactl shell ",
		"ollama rm ",
	}
	for _, p := range allowedPrefixes {
		if strings.HasPrefix(trimmed, p) {
			// Reject shell chaining characters
			if strings.ContainsAny(trimmed, ";|&`$") {
				return false
			}
			return true
		}
	}
	return false
}

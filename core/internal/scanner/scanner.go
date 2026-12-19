package scanner

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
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

const (
	maxWorkers = 64
	numShards  = 64
)

type inodeKey struct {
	dev uint32
	ino uint64
}

type shardedSet struct {
	shards [numShards]struct {
		mu sync.Mutex
		m  map[inodeKey]struct{}
	}
}

func newShardedSet() *shardedSet {
	s := &shardedSet{}
	for i := range s.shards {
		s.shards[i].m = make(map[inodeKey]struct{}, 256)
	}
	return s
}

// addIfNew returns true if this (dev, id) was not yet seen.
func (s *shardedSet) addIfNew(dev uint32, id uint64) bool {
	idx := (uint64(dev)*1315423911 ^ id) & (numShards - 1)
	sh := &s.shards[idx]
	sh.mu.Lock()
	k := inodeKey{dev: dev, ino: id}
	if _, exists := sh.m[k]; exists {
		sh.mu.Unlock()
		return false
	}
	sh.m[k] = struct{}{}
	sh.mu.Unlock()
	return true
}

type nodeEntry struct {
	mu               sync.Mutex
	node             *types.ScanNode
	children         []*nodeEntry
	logicalBytes     uint64
	physicalBytes    uint64
	reclaimableBytes uint64
	childCount       int
}

type Scanner struct {
	mu        sync.RWMutex
	rootPath  string
	rootEntry *nodeEntry
	byPath    map[string]*nodeEntry
	firmlinks map[string]bool
}

func NewScanner() *Scanner {
	return &Scanner{
		byPath:    make(map[string]*nodeEntry),
		firmlinks: apfs.LoadFirmlinkPaths(),
	}
}

func pathID(p string) string {
	h := sha1.Sum([]byte(p))
	return hex.EncodeToString(h[:8])
}

func (s *Scanner) Scan(ctx context.Context, scanID, rootPath string, onProgress func(types.ScanProgress)) (*types.ScanNode, types.ScanProgress, error) {
	start := time.Now()
	cleanRoot := filepath.Clean(rootPath)
	_ = apfs.DisableDatalessMaterialization()

	seenInodes := newShardedSet()
	seenClones := newShardedSet()

	var scannedFiles atomic.Uint64
	var scannedDirs atomic.Uint64
	var totalLogical atomic.Uint64
	var totalPhysical atomic.Uint64
	var skippedDataless atomic.Uint64
	var skippedFirmlinks atomic.Uint64

	rootClass := rules.ClassifyPath(cleanRoot, true, time.Now().Unix())
	rootNode := &nodeEntry{
		node: &types.ScanNode{
			ID:          pathID(cleanRoot),
			Name:        filepath.Base(cleanRoot),
			Path:        cleanRoot,
			ParentPath:  filepath.Dir(cleanRoot),
			IsDir:       true,
			RiskTier:    rootClass.Tier,
			Category:    rootClass.Category,
			RebuildNote: rootClass.RebuildNote,
		},
	}
	if cleanRoot == "/" {
		rootNode.node.Name = "Macintosh HD"
	}

	localIndex := make(map[string]*nodeEntry, 4096)
	var indexMu sync.Mutex
	localIndex[cleanRoot] = rootNode

	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup

	// 20 Hz progress ticker
	stopTick := make(chan struct{})
	if onProgress != nil {
		go func() {
			ticker := time.NewTicker(50 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stopTick:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					deltas := s.snapshotTopChildren(rootNode, 8)
					onProgress(types.ScanProgress{
						ScanID:           scanID,
						RootPath:         cleanRoot,
						ScannedFiles:     scannedFiles.Load(),
						ScannedDirs:      scannedDirs.Load(),
						LogicalBytes:     totalLogical.Load(),
						PhysicalBytes:    totalPhysical.Load(),
						SkippedDataless:  skippedDataless.Load(),
						SkippedFirmlinks: skippedFirmlinks.Load(),
						ElapsedMs:        time.Since(start).Milliseconds(),
						Done:             false,
						TopDeltas:        deltas,
					})
				}
			}
		}()
	}

	var walkDir func(entry *nodeEntry, depth int)
	walkDir = func(entry *nodeEntry, depth int) {
		defer wg.Done()
		if ctx.Err() != nil {
			return
		}

		sem <- struct{}{}
		bulk, err := apfs.ReadDirBulk(entry.node.Path)
		<-sem

		scannedDirs.Add(1)
		if err != nil {
			return
		}

		var dirLogical uint64
		var dirPhysical uint64
		var dirReclaimable uint64
		var subEntries []*nodeEntry

		for _, item := range bulk {
			if ctx.Err() != nil {
				break
			}
			childPath := filepath.Join(entry.node.Path, item.Name)
			if entry.node.Path == "/" {
				childPath = "/" + item.Name
			}

			// Firmlink / Mount boundary protection when scanning '/'
			if item.IsFirmlink || item.IsMount || (cleanRoot == "/" && s.firmlinks[childPath] && childPath != "/Users" && childPath != "/Applications" && childPath != "/Library") {
				if cleanRoot == "/" && childPath == "/System/Volumes/Data" {
					skippedFirmlinks.Add(1)
					continue
				}
				if item.IsMount && childPath != cleanRoot {
					skippedFirmlinks.Add(1)
					continue
				}
			}
			// Never recurse into /System/Volumes/Data when scanning / (firmlinks already point there)
			if cleanRoot == "/" && (childPath == "/System/Volumes/Data" || childPath == "/dev" || childPath == "/Volumes") {
				skippedFirmlinks.Add(1)
				continue
			}

			if item.IsSymlink {
				continue
			}

			if item.IsDir {
				cls := rules.ClassifyPath(childPath, true, item.MtimeUnix)
				child := &nodeEntry{
					node: &types.ScanNode{
						ID:          pathID(childPath),
						Name:        item.Name,
						Path:        childPath,
						ParentPath:  entry.node.Path,
						IsDir:       true,
						MtimeUnix:   item.MtimeUnix,
						IsFirmlink:  item.IsFirmlink,
						IsDataless:  item.IsDataless,
						RiskTier:    cls.Tier,
						Category:    cls.Category,
						RebuildNote: cls.RebuildNote,
					},
				}
				subEntries = append(subEntries, child)
				if depth < 3 {
					indexMu.Lock()
					localIndex[childPath] = child
					indexMu.Unlock()
				}
				wg.Add(1)
				if len(sem) < maxWorkers-4 {
					go walkDir(child, depth+1)
				} else {
					walkDir(child, depth+1)
				}
			} else {
				scannedFiles.Add(1)
				if item.IsDataless {
					skippedDataless.Add(1)
				}

				logical := item.DataLength
				if logical == 0 {
					logical = item.AllocSize
				}

				// Physical accounting with hardlink & APFS clone deduplication
				physical := item.PrivateSize
				if physical == 0 && !item.IsDataless {
					physical = item.AllocSize
				}
				if item.IsDataless {
					// Dataless cloud placeholders consume negligible metadata only
					physical = 0
				}

				firstHardlink := true
				if item.LinkCount > 1 && item.FileID != 0 {
					firstHardlink = seenInodes.addIfNew(item.DevID, item.FileID)
				}

				trueReclaimable := physical
				if !firstHardlink {
					physical = 0
					trueReclaimable = 0
				} else if item.CloneRefCnt > 1 && item.CloneID != 0 {
					// If cloned and other clones exist, removing one file only frees private delta
					// (or full alloc only if this is the sole remaining clone tracked)
					if !seenClones.addIfNew(item.DevID, item.CloneID) {
						trueReclaimable = item.PrivateSize
					}
				}

				totalLogical.Add(logical)
				totalPhysical.Add(physical)

				// Keep direct file children for leaf inspection (bounded to meaningful sizes or shallow depth).
				// Only accumulate directly into dir* when not materialized as a child node so rollUp never double-counts.
				if depth <= 5 || physical >= 1024*1024 {
					cls := rules.ClassifyPath(childPath, false, item.MtimeUnix)
					subEntries = append(subEntries, &nodeEntry{
						logicalBytes:     logical,
						physicalBytes:    physical,
						reclaimableBytes: trueReclaimable,
						node: &types.ScanNode{
							ID:                   pathID(childPath),
							Name:                 item.Name,
							Path:                 childPath,
							ParentPath:           entry.node.Path,
							IsDir:                false,
							LogicalBytes:         logical,
							PhysicalBytes:        physical,
							TrueReclaimableBytes: trueReclaimable,
							CloneCount:           item.CloneRefCnt,
							HardlinkCount:        item.LinkCount,
							MtimeUnix:            item.MtimeUnix,
							IsDataless:           item.IsDataless,
							RiskTier:             cls.Tier,
							Category:             cls.Category,
							RebuildNote:          cls.RebuildNote,
						},
					})
				} else {
					dirLogical += logical
					dirPhysical += physical
					dirReclaimable += trueReclaimable
				}
			}
		}

		entry.mu.Lock()
		entry.children = subEntries
		entry.logicalBytes = dirLogical
		entry.physicalBytes = dirPhysical
		entry.reclaimableBytes = dirReclaimable
		entry.childCount = len(bulk)
		entry.mu.Unlock()
	}

	wg.Add(1)
	go walkDir(rootNode, 0)
	wg.Wait()
	close(stopTick)

	// Bottom-up aggregation
	var rollUp func(e *nodeEntry) (uint64, uint64, uint64)
	rollUp = func(e *nodeEntry) (uint64, uint64, uint64) {
		if !e.node.IsDir {
			return e.node.LogicalBytes, e.node.PhysicalBytes, e.node.TrueReclaimableBytes
		}
		lSum := e.logicalBytes
		pSum := e.physicalBytes
		rSum := e.reclaimableBytes
		for _, ch := range e.children {
			cl, cp, cr := rollUp(ch)
			lSum += cl
			pSum += cp
			rSum += cr
		}
		e.node.LogicalBytes = lSum
		e.node.PhysicalBytes = pSum
		e.node.TrueReclaimableBytes = rSum
		e.node.ChildCount = e.childCount
		// Sort children descending by PhysicalBytes
		sort.Slice(e.children, func(i, j int) bool {
			return e.children[i].node.PhysicalBytes > e.children[j].node.PhysicalBytes
		})
		return lSum, pSum, rSum
	}
	rollUp(rootNode)

	// Store full index for tree querying
	fullIndex := make(map[string]*nodeEntry, len(localIndex)+1024)
	var indexAll func(e *nodeEntry)
	indexAll = func(e *nodeEntry) {
		fullIndex[e.node.Path] = e
		for _, ch := range e.children {
			if ch.node.IsDir || ch.node.PhysicalBytes >= 512*1024 {
				indexAll(ch)
			}
		}
	}
	indexAll(rootNode)

	s.mu.Lock()
	s.rootPath = cleanRoot
	s.rootEntry = rootNode
	s.byPath = fullIndex
	s.mu.Unlock()

	finalProgress := types.ScanProgress{
		ScanID:           scanID,
		RootPath:         cleanRoot,
		ScannedFiles:     scannedFiles.Load(),
		ScannedDirs:      scannedDirs.Load(),
		LogicalBytes:     rootNode.node.LogicalBytes,
		PhysicalBytes:    rootNode.node.PhysicalBytes,
		SkippedDataless:  skippedDataless.Load(),
		SkippedFirmlinks: skippedFirmlinks.Load(),
		ElapsedMs:        time.Since(start).Milliseconds(),
		Done:             true,
		TopDeltas:        s.snapshotTopChildren(rootNode, 10),
	}
	if onProgress != nil {
		onProgress(finalProgress)
	}

	return s.materializeTree(rootNode, 2, 48), finalProgress, ctx.Err()
}

func (s *Scanner) snapshotTopChildren(root *nodeEntry, limit int) []types.ScanDelta {
	root.mu.Lock()
	children := append([]*nodeEntry(nil), root.children...)
	root.mu.Unlock()

	var deltas []types.ScanDelta
	for _, ch := range children {
		if ch.node == nil {
			continue
		}
		deltas = append(deltas, types.ScanDelta{
			Path:          ch.node.Path,
			Name:          ch.node.Name,
			PhysicalBytes: ch.physicalBytes,
			LogicalBytes:  ch.logicalBytes,
			ChildCount:    ch.childCount,
		})
	}
	sort.Slice(deltas, func(i, j int) bool {
		return deltas[i].PhysicalBytes > deltas[j].PhysicalBytes
	})
	if len(deltas) > limit {
		deltas = deltas[:limit]
	}
	return deltas
}

func (s *Scanner) QueryTreeNode(targetPath string, depth int, maxChildren int) *types.ScanNode {
	s.mu.RLock()
	defer s.mu.RUnlock()

	clean := filepath.Clean(targetPath)
	entry, ok := s.byPath[clean]
	if !ok {
		entry = s.rootEntry
	}
	if entry == nil {
		return nil
	}
	if depth <= 0 {
		depth = 2
	}
	if maxChildren <= 0 {
		maxChildren = 48
	}
	return s.materializeTree(entry, depth, maxChildren)
}

func (s *Scanner) materializeTree(entry *nodeEntry, depth int, maxChildren int) *types.ScanNode {
	copyNode := *entry.node
	if depth <= 0 || len(entry.children) == 0 {
		copyNode.Children = nil
		return &copyNode
	}

	limit := maxChildren
	if len(entry.children) < limit {
		limit = len(entry.children)
	}
	children := make([]*types.ScanNode, 0, limit+1)
	for i := 0; i < limit; i++ {
		children = append(children, s.materializeTree(entry.children[i], depth-1, maxChildren))
	}

	// Aggregate remaining tail into a single clean node so Sunburst/Treemap covers 100% of area
	if len(entry.children) > limit {
		var remLogical, remPhys, remReclaim uint64
		remCount := len(entry.children) - limit
		for i := limit; i < len(entry.children); i++ {
			c := entry.children[i].node
			remLogical += c.LogicalBytes
			remPhys += c.PhysicalBytes
			remReclaim += c.TrueReclaimableBytes
		}
		if remPhys > 0 {
			children = append(children, &types.ScanNode{
				ID:                   pathID(entry.node.Path + "/__tail__"),
				Name:                 "Other (" + strings.TrimSpace(itoaStr(remCount)) + " items)",
				Path:                 entry.node.Path,
				ParentPath:           entry.node.Path,
				IsDir:                false,
				IsAggregate:          true,
				LogicalBytes:         remLogical,
				PhysicalBytes:        remPhys,
				TrueReclaimableBytes: remReclaim,
				RiskTier:             types.RiskReview,
				Category:             "Aggregated Small Items",
				RebuildNote:          "Drill into parent folder or open in Finder to inspect individual small files.",
			})
		}
	}

	copyNode.Children = children
	return &copyNode
}

func itoaStr(n int) string {
	if n == 0 {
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

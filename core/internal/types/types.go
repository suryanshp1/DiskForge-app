package types

type RiskTier string

const (
	RiskSafe      RiskTier = "safe"
	RiskReview    RiskTier = "review"
	RiskDanger    RiskTier = "danger"
	RiskProtected RiskTier = "protected"
)

type VolumeMetrics struct {
	VolumePath               string  `json:"volumePath"`
	VolumeName               string  `json:"volumeName"`
	Filesystem               string  `json:"filesystem"`
	TotalBytes               uint64  `json:"totalBytes"`
	PhysicallyFreeBytes      uint64  `json:"physicallyFreeBytes"`
	AvailableBytes           uint64  `json:"availableBytes"`
	PurgeableBytes           uint64  `json:"purgeableBytes"`
	UsedBytes                uint64  `json:"usedBytes"`
	HiddenBytes              uint64  `json:"hiddenBytes"`
	ReclaimableSafeBytes     uint64  `json:"reclaimableSafeBytes"`
	ReclaimableReviewBytes   uint64  `json:"reclaimableReviewBytes"`
	FreePercent              float64 `json:"freePercent"`
	WearWarning              bool    `json:"wearWarning"`
	CriticalSpaceAlert       bool    `json:"criticalSpaceAlert"`
	PurgeableDivergenceAlert bool    `json:"purgeableDivergenceAlert"`
}

type ScanNode struct {
	ID                   string      `json:"id"`
	Name                 string      `json:"name"`
	Path                 string      `json:"path"`
	ParentPath           string      `json:"parentPath"`
	IsDir                bool        `json:"isDir"`
	LogicalBytes         uint64      `json:"logicalBytes"`
	PhysicalBytes        uint64      `json:"physicalBytes"`
	TrueReclaimableBytes uint64      `json:"trueReclaimableBytes"`
	CloneCount           uint32      `json:"cloneCount"`
	HardlinkCount        uint32      `json:"hardlinkCount"`
	MtimeUnix            int64       `json:"mtimeUnix"`
	IsDataless           bool        `json:"isDataless"`
	IsFirmlink           bool        `json:"isFirmlink"`
	IsAggregate          bool        `json:"isAggregate,omitempty"`
	RiskTier             RiskTier    `json:"riskTier"`
	Category             string      `json:"category"`
	RebuildNote          string      `json:"rebuildNote"`
	ChildCount           int         `json:"childCount"`
	Children             []*ScanNode `json:"children,omitempty"`
}

type ScanDelta struct {
	Path          string `json:"path"`
	Name          string `json:"name"`
	PhysicalBytes uint64 `json:"physicalBytes"`
	LogicalBytes  uint64 `json:"logicalBytes"`
	ChildCount    int    `json:"childCount"`
}

type ScanProgress struct {
	ScanID           string      `json:"scanId"`
	RootPath         string      `json:"rootPath"`
	ScannedFiles     uint64      `json:"scannedFiles"`
	ScannedDirs      uint64      `json:"scannedDirs"`
	LogicalBytes     uint64      `json:"logicalBytes"`
	PhysicalBytes    uint64      `json:"physicalBytes"`
	SkippedDataless  uint64      `json:"skippedDataless"`
	SkippedFirmlinks uint64      `json:"skippedFirmlinks"`
	ElapsedMs        int64       `json:"elapsedMs"`
	Done             bool        `json:"done"`
	Error            string      `json:"error,omitempty"`
	TopDeltas        []ScanDelta `json:"topDeltas,omitempty"`
}

type CleanCandidate struct {
	ID                   string            `json:"id"`
	Module               string            `json:"module"`
	Title                string            `json:"title"`
	Path                 string            `json:"path"`
	LogicalBytes         uint64            `json:"logicalBytes"`
	TrueReclaimableBytes uint64            `json:"trueReclaimableBytes"`
	RiskTier             RiskTier          `json:"riskTier"`
	RebuildNote          string            `json:"rebuildNote"`
	ActionType           string            `json:"actionType"` // "trash" | "cli" | "clone_dedup" | "snapshot_thin" | "hibernate"
	Commands             []string          `json:"commands,omitempty"`
	RunningProcess       string            `json:"runningProcess,omitempty"`
	LastUsedUnix         int64             `json:"lastUsedUnix"`
	StaleDays            int               `json:"staleDays"`
	Metadata             map[string]string `json:"metadata,omitempty"`
}

type ContainerRuntimeStatus struct {
	Runtime               string   `json:"runtime"`
	DisplayName           string   `json:"displayName"`
	Installed             bool     `json:"installed"`
	Running               bool     `json:"running"`
	SocketPath            string   `json:"socketPath"`
	DiskImagePath         string   `json:"diskImagePath"`
	ApparentCapBytes      uint64   `json:"apparentCapBytes"`
	PhysicalHostBytes     uint64   `json:"physicalHostBytes"`
	InternalEngineBytes   uint64   `json:"internalEngineBytes"`
	SlackBytes            uint64   `json:"slackBytes"`
	ImagesCount           int      `json:"imagesCount"`
	StoppedContainers     int      `json:"stoppedContainers"`
	VolumesBytes          uint64   `json:"volumesBytes"`
	BuildCacheBytes       uint64   `json:"buildCacheBytes"`
	DefaultReservedSpace  string   `json:"defaultReservedSpace,omitempty"`
	CompactSupported      bool     `json:"compactSupported"`
	CompactCommands       []string `json:"compactCommands,omitempty"`
	PruneSafeCommands     []string `json:"pruneSafeCommands,omitempty"`
	Notes                 string   `json:"notes"`
}

type SystemDataCategory struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	PhysicalBytes uint64         `json:"physicalBytes"`
	LogicalBytes  uint64         `json:"logicalBytes"`
	ItemCount     int            `json:"itemCount"`
	RiskTier      RiskTier       `json:"riskTier"`
	Items         []CleanCandidate `json:"items"`
}

type SnapshotInfo struct {
	Name          string `json:"name"`
	Timestamp     string `json:"timestamp"`
	Provider      string `json:"provider"` // "Apple Time Machine" | "Third-Party APFS Snapshot"
	EstimatedSize uint64 `json:"estimatedSize"`
	ThinCommand   string `json:"thinCommand"`
	NeedsPriv     bool   `json:"needsPriv"`
}

type AIModelEntry struct {
	ID             string   `json:"id"`
	Provider       string   `json:"provider"` // "ollama" | "huggingface" | "lmstudio" | "agent-cache"
	Name           string   `json:"name"`
	Path           string   `json:"path"`
	PhysicalBytes  uint64   `json:"physicalBytes"`
	LastUsedUnix   int64    `json:"lastUsedUnix"`
	SharedBlobs    bool     `json:"sharedBlobs"`
	RiskTier       RiskTier `json:"riskTier"`
	RemoveCommand  string   `json:"removeCommand,omitempty"`
	RebuildNote    string   `json:"rebuildNote"`
}

type DuplicateFile struct {
	Path          string `json:"path"`
	FileID        uint64 `json:"fileId"`
	CloneID       uint64 `json:"cloneId"`
	MtimeUnix     int64  `json:"mtimeUnix"`
	IsDataless    bool   `json:"isDataless"`
}

type DuplicateGroup struct {
	ID                   string          `json:"id"`
	Hash                 string          `json:"hash"`
	FileSize             uint64          `json:"fileSize"`
	TrueReclaimableBytes uint64          `json:"trueReclaimableBytes"`
	AlreadyCloned        bool            `json:"alreadyCloned"`
	SameVolume           bool            `json:"sameVolume"`
	Files                []DuplicateFile `json:"files"`
}

type AppLeftoverGroup struct {
	ID            string           `json:"id"`
	AppName       string           `json:"appName"`
	BundleID      string           `json:"bundleId"`
	Installed     bool             `json:"installed"`
	TotalBytes    uint64           `json:"totalBytes"`
	MatchReason   string           `json:"matchReason"`
	Items         []CleanCandidate `json:"items"`
}

type CleanupManifestItem struct {
	ID                   string   `json:"id"`
	Title                string   `json:"title"`
	Path                 string   `json:"path"`
	ActionType           string   `json:"actionType"`
	Commands             []string `json:"commands,omitempty"`
	TrueReclaimableBytes uint64   `json:"trueReclaimableBytes"`
	RiskTier             RiskTier `json:"riskTier"`
	RebuildNote          string   `json:"rebuildNote"`
	BlockedByProcess     string   `json:"blockedByProcess,omitempty"`
}

type CleanupManifest struct {
	Items             []CleanupManifestItem `json:"items"`
	TotalReclaimable  uint64                `json:"totalReclaimable"`
	HasDangerItems    bool                  `json:"hasDangerItems"`
	HasBlockedItems   bool                  `json:"hasBlockedItems"`
	RequiresConfirm   bool                  `json:"requiresConfirm"`
}

type CleanupExecutionResult struct {
	Succeeded       int      `json:"succeeded"`
	Failed          int      `json:"failed"`
	PreFreeBytes    uint64   `json:"preFreeBytes"`
	PostFreeBytes   uint64   `json:"postFreeBytes"`
	ReclaimedBytes  int64    `json:"reclaimedBytes"`
	Errors          []string `json:"errors,omitempty"`
	ExecutedLogIDs  []string `json:"executedLogIds,omitempty"`
}

type HistoryEntry struct {
	ID              int64  `json:"id"`
	TimestampUnix   int64  `json:"timestampUnix"`
	Module          string `json:"module"`
	Title           string `json:"title"`
	Path            string `json:"path"`
	ActionType      string `json:"actionType"`
	ReclaimedBytes  uint64 `json:"reclaimedBytes"`
	PreFreeBytes    uint64 `json:"preFreeBytes"`
	PostFreeBytes   uint64 `json:"postFreeBytes"`
	RiskTier        string `json:"riskTier"`
	Restorable      bool   `json:"restorable"`
}

type DailyGrowthPoint struct {
	DateStr        string `json:"dateStr"`
	UsedBytes      uint64 `json:"usedBytes"`
	FreeBytes      uint64 `json:"freeBytes"`
	PurgeableBytes uint64 `json:"purgeableBytes"`
	DeltaBytes     int64  `json:"deltaBytes"`
}

type SmartHealthInfo struct {
	DeviceIdentifier string  `json:"deviceIdentifier"`
	ModelName        string  `json:"modelName"`
	Protocol         string  `json:"protocol"`
	SmartStatus      string  `json:"smartStatus"`
	WearUsedPercent  int     `json:"wearUsedPercent"`
	TemperatureC     int     `json:"temperatureC"`
	PowerOnHours     int     `json:"powerOnHours"`
	DataUnitsWritten string  `json:"dataUnitsWritten"`
	TrimEnabled      bool    `json:"trimEnabled"`
	DaysUntilFull    int     `json:"daysUntilFull"`
	WeeklyGrowthBytes int64  `json:"weeklyGrowthBytes"`
}

type TrashEvent struct {
	AppName       string `json:"appName"`
	AppPath       string `json:"appPath"`
	TimestampUnix int64  `json:"timestampUnix"`
	LeftoverBytes uint64 `json:"leftoverBytes"`
	LeftoverCount int    `json:"leftoverCount"`
}

type DownloadProvenance struct {
	Agent       string `json:"agent,omitempty"`
	OriginURL   string `json:"originUrl,omitempty"`
	OriginHost  string `json:"originHost,omitempty"`
	SourceLabel string `json:"sourceLabel,omitempty"`
}

type NodeMetadata struct {
	Path       string             `json:"path"`
	Provenance DownloadProvenance `json:"provenance"`
}

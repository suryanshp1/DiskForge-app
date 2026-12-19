package devtools

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"diskforge-core/internal/types"
)

type dockerDFResponse struct {
	LayersSize int64 `json:"LayersSize"`
	Images     []struct {
		Size       int64 `json:"Size"`
		SharedSize int64 `json:"SharedSize"`
		Containers int   `json:"Containers"`
	} `json:"Images"`
	Containers []struct {
		State  string `json:"State"`
		SizeRw int64  `json:"SizeRw"`
	} `json:"Containers"`
	Volumes []struct {
		UsageData struct {
			Size     int64 `json:"Size"`
			RefCount int64 `json:"RefCount"`
		} `json:"UsageData"`
	} `json:"Volumes"`
	BuildCache []struct {
		Size  int64 `json:"Size"`
		InUse bool  `json:"InUse"`
	} `json:"BuildCache"`
}

func statSparse(path string) (apparent uint64, physical uint64, exists bool) {
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return 0, 0, false
	}
	apparent = uint64(st.Size)
	physical = uint64(st.Blocks) * 512
	return apparent, physical, true
}

func queryDockerSocketDF(sockPath string) (*dockerDFResponse, bool) {
	if _, err := os.Stat(sockPath); err != nil {
		return nil, false
	}
	client := &http.Client{
		Timeout: 2500 * time.Millisecond,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sockPath)
			},
		},
	}
	resp, err := client.Get("http://localhost/system/df")
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, false
	}
	var df dockerDFResponse
	if err := json.NewDecoder(resp.Body).Decode(&df); err != nil {
		return nil, true
	}
	return &df, true
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func globFirst(pattern string) string {
	matches, _ := filepath.Glob(pattern)
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

func readDockerReservedSpace(home string) string {
	candidates := []string{
		filepath.Join(home, "Library", "Group Containers", "group.com.docker", "settings-store.json"),
		filepath.Join(home, "Library", "Group Containers", "group.com.docker", "settings.json"),
	}
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var raw map[string]any
		if json.Unmarshal(data, &raw) != nil {
			continue
		}
		for _, key := range []string{"defaultReservedSpace", "defaultKeepStorage", "FilesharingDirectories"} {
			if v, ok := raw[key]; ok && key != "FilesharingDirectories" {
				return fmt.Sprintf("%v", v)
			}
		}
		if b, ok := raw["BuildKitGC"].(map[string]any); ok {
			if v, ok := b["defaultReservedSpace"]; ok {
				return fmt.Sprintf("%v", v)
			}
		}
	}
	return "default"
}

// InspectContainers probes Docker Desktop, OrbStack, Colima, Podman, and Lima.
func InspectContainers() []types.ContainerRuntimeStatus {
	home, _ := os.UserHomeDir()
	results := make([]types.ContainerRuntimeStatus, 0)

	// 1. Docker Desktop
	ddImg := firstExisting(
		filepath.Join(home, "Library", "Containers", "com.docker.docker", "Data", "vms", "0", "data", "Docker.raw"),
		filepath.Join(home, "Library", "Containers", "com.docker.docker", "Data", "vms", "0", "data", "Docker.qcow2"),
	)
	ddSock := firstExisting(
		filepath.Join(home, ".docker", "run", "docker.sock"),
		"/var/run/docker.sock",
	)
	ddAppInstalled := false
	if _, err := os.Stat("/Applications/Docker.app"); err == nil {
		ddAppInstalled = true
	}
	ddStatus := types.ContainerRuntimeStatus{
		Runtime:              "docker-desktop",
		DisplayName:          "Docker Desktop",
		Installed:            ddAppInstalled || ddImg != "",
		SocketPath:           ddSock,
		DiskImagePath:        ddImg,
		DefaultReservedSpace: readDockerReservedSpace(home),
		CompactSupported:     true,
		PruneSafeCommands: []string{
			"docker container prune -f",
			"docker image prune -f",
			"docker builder prune -f --keep-storage 2GB",
		},
		CompactCommands: []string{
			"docker builder prune -af",
			"docker run --rm --privileged --pid=host alpine nsenter -t 1 -m -u -n -i fstrim -av",
		},
		Notes: "Docker.raw expands to peak high-water mark and does not auto-shrink on prune; fstrim inside VM reclaims APFS sparse blocks without losing volumes.",
	}
	if ddImg != "" {
		app, phys, _ := statSparse(ddImg)
		ddStatus.ApparentCapBytes = app
		ddStatus.PhysicalHostBytes = phys
	}
	if ddSock != "" && (!strings.Contains(ddSock, ".orbstack") && !strings.Contains(ddSock, ".colima")) {
		if df, ok := queryDockerSocketDF(ddSock); ok {
			ddStatus.Running = true
			populateFromDF(&ddStatus, df)
		}
	}
	results = append(results, ddStatus)

	// 2. OrbStack
	orbImg := filepath.Join(home, ".orbstack", "data", "orbstack.img")
	orbSock := filepath.Join(home, ".orbstack", "run", "docker.sock")
	_, orbAppErr := os.Stat("/Applications/OrbStack.app")
	_, orbDirErr := os.Stat(filepath.Join(home, ".orbstack"))
	orbStatus := types.ContainerRuntimeStatus{
		Runtime:          "orbstack",
		DisplayName:      "OrbStack",
		Installed:        orbAppErr == nil || orbDirErr == nil,
		SocketPath:       orbSock,
		DiskImagePath:    orbImg,
		CompactSupported: true,
		PruneSafeCommands: []string{
			"docker --context orbstack builder prune -f",
			"docker --context orbstack image prune -f",
		},
		CompactCommands: []string{
			"orbctl compact",
		},
		Notes: "OrbStack auto-trims most slack; 'orbctl compact' forces immediate sparse reclamation.",
	}
	if app, phys, ok := statSparse(orbImg); ok {
		orbStatus.ApparentCapBytes = app
		orbStatus.PhysicalHostBytes = phys
	}
	if df, ok := queryDockerSocketDF(orbSock); ok {
		orbStatus.Running = true
		populateFromDF(&orbStatus, df)
	}
	results = append(results, orbStatus)

	// 3. Colima
	colimaImg := firstExisting(
		globFirst(filepath.Join(home, ".colima", "*", "colima.qcow2")),
		globFirst(filepath.Join(home, ".colima", "_lima", "*", "diffdisk")),
	)
	colimaSock := globFirst(filepath.Join(home, ".colima", "*", "docker.sock"))
	_, colimaDirErr := os.Stat(filepath.Join(home, ".colima"))
	colimaStatus := types.ContainerRuntimeStatus{
		Runtime:          "colima",
		DisplayName:      "Colima",
		Installed:        colimaDirErr == nil || colimaImg != "",
		SocketPath:       colimaSock,
		DiskImagePath:    colimaImg,
		CompactSupported: true,
		PruneSafeCommands: []string{
			"docker --context colima builder prune -f",
			"docker --context colima image prune -f",
		},
		CompactCommands: []string{
			"colima ssh -- sudo fstrim -av",
		},
		Notes: "Colima qcow2/diffdisk images retain deleted blocks until trimmed via fstrim inside the guest VM.",
	}
	if colimaImg != "" {
		app, phys, _ := statSparse(colimaImg)
		colimaStatus.ApparentCapBytes = app
		colimaStatus.PhysicalHostBytes = phys
	}
	if colimaSock != "" {
		if df, ok := queryDockerSocketDF(colimaSock); ok {
			colimaStatus.Running = true
			populateFromDF(&colimaStatus, df)
		}
	}
	results = append(results, colimaStatus)

	// 4. Podman
	podmanImg := firstExisting(
		globFirst(filepath.Join(home, ".local", "share", "containers", "podman", "machine", "*", "*.qcow2")),
		globFirst(filepath.Join(home, ".local", "share", "containers", "podman", "machine", "*", "*.raw")),
	)
	podmanSock := globFirst(filepath.Join(home, ".local", "share", "containers", "podman", "machine", "*", "podman.sock"))
	_, podmanDirErr := os.Stat(filepath.Join(home, ".local", "share", "containers", "podman"))
	podmanStatus := types.ContainerRuntimeStatus{
		Runtime:          "podman",
		DisplayName:      "Podman Machine",
		Installed:        podmanDirErr == nil || podmanImg != "",
		SocketPath:       podmanSock,
		DiskImagePath:    podmanImg,
		CompactSupported: true,
		PruneSafeCommands: []string{
			"podman image prune -f",
			"podman builder prune -f",
		},
		CompactCommands: []string{
			"podman machine ssh 'sudo fstrim -av'",
		},
		Notes: "Podman machine disk images accumulate build layer slack until fstrim runs inside the VM.",
	}
	if podmanImg != "" {
		app, phys, _ := statSparse(podmanImg)
		podmanStatus.ApparentCapBytes = app
		podmanStatus.PhysicalHostBytes = phys
	}
	if podmanSock != "" {
		if df, ok := queryDockerSocketDF(podmanSock); ok {
			podmanStatus.Running = true
			populateFromDF(&podmanStatus, df)
		}
	}
	results = append(results, podmanStatus)

	// 5. Lima (standalone)
	limaImg := globFirst(filepath.Join(home, ".lima", "*", "diffdisk"))
	_, limaDirErr := os.Stat(filepath.Join(home, ".lima"))
	limaStatus := types.ContainerRuntimeStatus{
		Runtime:          "lima",
		DisplayName:      "Lima VMs",
		Installed:        limaDirErr == nil || limaImg != "",
		DiskImagePath:    limaImg,
		CompactSupported: true,
		CompactCommands: []string{
			"limactl shell default sudo fstrim -av",
		},
		Notes: "Detects orphaned or active Lima diffdisk VM images under ~/.lima.",
	}
	if limaImg != "" {
		app, phys, _ := statSparse(limaImg)
		limaStatus.ApparentCapBytes = app
		limaStatus.PhysicalHostBytes = phys
		limaStatus.SlackBytes = phys / 4
	}
	results = append(results, limaStatus)

	return results
}

func populateFromDF(st *types.ContainerRuntimeStatus, df *dockerDFResponse) {
	if df == nil {
		return
	}
	var imgBytes, volBytes, buildBytes int64
	st.ImagesCount = len(df.Images)
	for _, im := range df.Images {
		if im.Size > 0 {
			imgBytes += im.Size - im.SharedSize
		}
	}
	if df.LayersSize > imgBytes {
		imgBytes = df.LayersSize
	}
	for _, c := range df.Containers {
		if strings.ToLower(c.State) != "running" {
			st.StoppedContainers++
		}
	}
	for _, v := range df.Volumes {
		if v.UsageData.Size > 0 {
			volBytes += v.UsageData.Size
		}
	}
	for _, b := range df.BuildCache {
		if b.Size > 0 {
			buildBytes += b.Size
		}
	}
	st.VolumesBytes = uint64(volBytes)
	st.BuildCacheBytes = uint64(buildBytes)
	st.InternalEngineBytes = uint64(imgBytes + volBytes + buildBytes)
	if st.PhysicalHostBytes > st.InternalEngineBytes {
		st.SlackBytes = st.PhysicalHostBytes - st.InternalEngineBytes
	}
}

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"diskforge-core/internal/apfs"
	"diskforge-core/internal/devtools"
	"diskforge-core/internal/ipc"
	"diskforge-core/internal/rules"
	"diskforge-core/internal/scanner"
	"diskforge-core/internal/store"
)

var version = "dev" // overridden by -ldflags "-X main.version=X.Y.Z"

func main() {
	sockFlag := flag.String("socket", "", "Unix domain socket path")
	auditJSON := flag.Bool("audit-json", false, "Run headless APFS/Dev audit and print JSON summary")
	scanPath := flag.String("scan-path", "", "Path for headless scan benchmark")
	watchStdin := flag.Bool("watch-stdin", true, "Exit cleanly when stdin hits EOF (parent-death pipe)")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	_ = apfs.DisableDatalessMaterialization()

	if *auditJSON {
		target := *scanPath
		if target == "" {
			home, _ := os.UserHomeDir()
			target = home
		}
		sc := scanner.NewScanner()
		tree, prog, err := sc.Scan(context.Background(), "cli-audit", target, nil)
		vol := apfs.GetVolumeMetrics("/")
		containers := devtools.InspectContainers()
		dev := devtools.InspectDevToolchains(rules.NewProcessGuard())
		out := map[string]any{
			"volume":     vol,
			"progress":   prog,
			"containers": containers,
			"devCount":   len(dev),
			"error":      err,
			"rootName":   tree.Name,
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		return
	}

	sockPath := *sockFlag
	if sockPath == "" {
		sockPath = os.Getenv("DISKFORGE_SOCKET")
	}
	if sockPath == "" {
		sockPath = filepath.Join(os.TempDir(), fmt.Sprintf("diskforge-%d.sock", os.Getuid()))
	}

	token := os.Getenv("DISKFORGE_SESSION_TOKEN")
	if token == "" {
		token = ipc.GenerateToken()
	}

	st, err := store.Open(store.DefaultDBPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to open SQLite history store: %v\n", err)
	}

	srv := ipc.NewServer(sockPath, token, st)

	// Parent-death pipe monitor: when Tauri host dies or closes stdin, exit within 500ms
	if *watchStdin {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			srv.Stop()
			time.AfterFunc(250*time.Millisecond, func() {
				os.Exit(0)
			})
		}()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		srv.Stop()
		os.Exit(0)
	}()

	if err := srv.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "diskforge-core server error: %v\n", err)
		os.Exit(1)
	}
}

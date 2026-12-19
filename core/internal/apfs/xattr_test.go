package apfs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseQuarantineAgentAndFriendlySource(t *testing.T) {
	if got := ParseQuarantineAgent("0083;65f2a1b0;Google Chrome;ABCD-1234"); got != "Google Chrome" {
		t.Fatalf("expected Google Chrome, got %q", got)
	}
	if got := ParseQuarantineAgent("invalid"); got != "" {
		t.Fatalf("expected empty agent for malformed quarantine, got %q", got)
	}

	cases := []struct {
		host  string
		agent string
		want  string
	}{
		{"objects.githubusercontent.com", "Arc", "GitHub"},
		{"github.com", "Google Chrome", "GitHub"},
		{"mail.google.com", "Safari", "Gmail"},
		{"drive.google.com", "Google Chrome", "Google Drive"},
		{"files.slack.com", "Slack", "Slack"},
		{"chatgpt.com", "Arc", "ChatGPT"},
		{"cdn-lfs.huggingface.co", "Arc", "Hugging Face"},
		{"unknown.example.org", "Firefox", "unknown.example.org"},
		{"", "Telegram", "Telegram"},
	}
	for _, tc := range cases {
		if got := FriendlySourceLabel(tc.host, tc.agent); got != tc.want {
			t.Fatalf("FriendlySourceLabel(%q, %q) = %q, want %q", tc.host, tc.agent, got, tc.want)
		}
	}
}

func TestReadDownloadProvenanceXattrs(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "installer.dmg")
	if err := os.WriteFile(f, []byte("dmg-bytes"), 0644); err != nil {
		t.Fatal(err)
	}

	// Write realistic macOS quarantine xattr
	qVal := "0083;66a1b2c3;Arc;11111111-2222-3333-4444-555555555555"
	if err := exec.Command("xattr", "-w", "com.apple.quarantine", qVal, f).Run(); err != nil {
		t.Fatalf("xattr write quarantine failed: %v", err)
	}

	// Write realistic binary plist kMDItemWhereFroms using plutil
	xmlPlist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<array>
	<string>https://github.com/docker/desktop/releases/download/v1.0/Docker.dmg</string>
	<string>https://github.com/docker/desktop</string>
</array>
</plist>`
	plistFile := filepath.Join(dir, "where.plist")
	if err := os.WriteFile(plistFile, []byte(xmlPlist), 0644); err != nil {
		t.Fatal(err)
	}
	binOut, err := exec.Command("plutil", "-convert", "binary1", "-o", "-", plistFile).Output()
	if err != nil {
		t.Fatalf("plutil binary1 failed: %v", err)
	}
	if err := SetXattrRaw(f, "com.apple.metadata:kMDItemWhereFroms", binOut); err != nil {
		t.Fatalf("SetXattrRaw failed: %v", err)
	}

	prov := ReadDownloadProvenance(f)
	if prov.Agent != "Arc" {
		t.Fatalf("expected Agent=Arc, got %q", prov.Agent)
	}
	if prov.OriginHost != "github.com" {
		t.Fatalf("expected OriginHost=github.com, got %q", prov.OriginHost)
	}
	if prov.SourceLabel != "GitHub" {
		t.Fatalf("expected SourceLabel=GitHub, got %q", prov.SourceLabel)
	}
	if prov.OriginURL == "" {
		t.Fatalf("expected non-empty OriginURL")
	}
}

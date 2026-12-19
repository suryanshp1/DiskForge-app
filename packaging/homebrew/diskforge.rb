cask "diskforge" do
  version "1.0.0"
  sha256 "0000000000000000000000000000000000000000000000000000000000000000"

  url "https://github.com/suryanshp1/DiskForge-app/releases/download/v#{version}/DiskForge_#{version}_aarch64.dmg"
  name "DiskForge"
  desc "APFS-aware storage analyser and developer cache reclaimer"
  homepage "https://diskforge-web.pages.dev/"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on arch: :arm64
  depends_on macos: :sonoma

  app "DiskForge.app"

  uninstall quit: "com.diskforge.mac"

  zap trash: [
    "~/Library/Application Support/com.diskforge.mac",
    "~/Library/Application Support/DiskForge",
    "~/Library/Caches/com.diskforge.mac",
    "~/Library/Preferences/com.diskforge.mac.plist",
    "~/Library/Saved Application State/com.diskforge.mac.savedState",
    "~/Library/WebKit/com.diskforge.mac",
  ]

  caveats <<~EOS
    DiskForge is ad-hoc signed (not notarized with an Apple Developer ID).
    If macOS Gatekeeper blocks #{token} on first launch, run:
      xattr -cr #{appdir}/DiskForge.app

    DiskForge works best with Full Disk Access:
      System Settings -> Privacy & Security -> Full Disk Access -> DiskForge
    Ad-hoc signed builds lose that permission on every upgrade; turn it on again after each `brew upgrade`.
  EOS
end

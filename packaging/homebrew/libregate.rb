cask "libregate" do
  version "0.6.0"
  sha256 :no_check

  url "https://github.com/zrebar/LibreGate/releases/download/v#{version}/LibreGate-v#{version}-macos-universal.dmg"
  name "LibreGate"
  desc "Free & open-source desktop VPN client for VPN Gate"
  homepage "https://github.com/zrebar/LibreGate"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on formula: "openvpn"
  depends_on macos: ">= :monterey"

  app "LibreGate.app"

  zap trash: [
    "~/Library/Application Support/libregate",
    "~/Library/Caches/libregate",
    "~/Library/Preferences/io.github.zrebar.libregate.plist",
  ]
end

# Homebrew Cask for the DB Quick-Browser desktop app (tap-ready).
#
# Filled values: 1.1.4 and b191e17b03579a1f8f9b13cad7b59ecbfbca0b72bcab86b7d360dd8a167e9e09 are filled by
# scripts/update-packaging.sh from the GitHub release assets. Do not
# publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists, see
# docs/PACKAGING.md):
#   brew tap hidecard/tap
#   brew install --cask db-quick-browser
#
# Note: builds are currently unsigned / not notarized, so first launch
# still needs right-click -> Open (see docs/PACKAGING.md for the
# Developer ID + notarization steps only the owner can do).
cask "db-quick-browser" do
  version "1.1.4"
  sha256 "b191e17b03579a1f8f9b13cad7b59ecbfbca0b72bcab86b7d360dd8a167e9e09"

  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/database-engineering-studio_#{version}_macos_app.zip"
  name "DB Quick-Browser"
  desc "Fast, safe-by-default local database quick-browser (SQLite, MySQL, PostgreSQL, SQL Server, Redis, MongoDB)"
  homepage "https://github.com/hidecard/db-quick-browser"

  # Universal binary (Apple Silicon + Intel); WebKit is provided by macOS.
  depends_on macos: ">= :big_sur"

  app "database-engineering-studio.app"

  zap trash: [
    "~/Library/Application Support/db-quick-browser",
    "~/Library/Preferences/com.wails.db-quick-browser.plist",
  ]

  caveats <<~EOS
    DB Quick-Browser builds are not yet code-signed or notarized.
    On first launch, right-click the app and choose Open.
    The dbes command-line companion is available separately
    (formula name unchanged, installs dbes + dbqb alias):
      brew install hidecard/tap/dbqb
  EOS
end

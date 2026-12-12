# Homebrew formula for the dbqb CLI companion (tap-ready).
#
# PLACEHOLDERS: __VERSION__ and __SHA256_DBQB_MACOS_UNIVERSAL__ are
# filled by scripts/update-packaging.sh from the GitHub release assets.
# Do not publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists):
#   brew tap hidecard/tap
#   brew install dbqb
class Dbqb < Formula
  desc "Command-line companion for DB Quick-Browser (shares profiles, keyring secrets and safety guards)"
  homepage "https://github.com/hidecard/db-quick-browser"
  version "__VERSION__"
  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/dbqb_#{version}_macos_universal"
  sha256 "__SHA256_DBQB_MACOS_UNIVERSAL__"
  license "MIT"

  def install
    bin.install "dbqb_#{version}_macos_universal" => "dbqb"
  end

  test do
    assert_match "dbqb", shell_output("#{bin}/dbqb version")
  end
end

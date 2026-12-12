# Homebrew formula for the dbqb CLI companion (tap-ready).
#
# PLACEHOLDERS: 0.9.0 and 361720812d8bd52d8dab776b90938c45e9b524b18f89be656d242ebbcb4fb4cb are
# filled by scripts/update-packaging.sh from the GitHub release assets.
# Do not publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists):
#   brew tap hidecard/tap
#   brew install dbqb
class Dbqb < Formula
  desc "Command-line companion for DB Quick-Browser (shares profiles, keyring secrets and safety guards)"
  homepage "https://github.com/hidecard/db-quick-browser"
  version "0.9.0"
  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/dbqb_#{version}_macos_universal"
  sha256 "361720812d8bd52d8dab776b90938c45e9b524b18f89be656d242ebbcb4fb4cb"
  license "MIT"

  def install
    bin.install "dbqb_#{version}_macos_universal" => "dbqb"
  end

  test do
    assert_match "dbqb", shell_output("#{bin}/dbqb version")
  end
end

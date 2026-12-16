# Homebrew formula for the dbqb CLI companion (tap-ready).
#
# PLACEHOLDERS: 0.11.0 and 30d7845726b4282f8660e5d340291505338663115baea9075ece40c79fc916a3 are
# filled by scripts/update-packaging.sh from the GitHub release assets.
# Do not publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists):
#   brew tap hidecard/tap
#   brew install dbqb
class Dbqb < Formula
  desc "Command-line companion for DB Quick-Browser (shares profiles, keyring secrets and safety guards)"
  homepage "https://github.com/hidecard/db-quick-browser"
  version "0.11.0"
  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/dbqb_#{version}_macos_universal"
  sha256 "30d7845726b4282f8660e5d340291505338663115baea9075ece40c79fc916a3"
  license "MIT"

  def install
    bin.install "dbqb_#{version}_macos_universal" => "dbqb"
  end

  test do
    assert_match "dbqb", shell_output("#{bin}/dbqb version")
  end
end

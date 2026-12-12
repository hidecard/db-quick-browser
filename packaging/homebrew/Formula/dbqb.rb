# Homebrew formula for the dbqb CLI companion (tap-ready).
#
# PLACEHOLDERS: 0.8.0 and 2757a0e06a6387e79f051792ae1173948b73ed4cde7d1dff18717ed5decab81c are
# filled by scripts/update-packaging.sh from the GitHub release assets.
# Do not publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists):
#   brew tap hidecard/tap
#   brew install dbqb
class Dbqb < Formula
  desc "Command-line companion for DB Quick-Browser (shares profiles, keyring secrets and safety guards)"
  homepage "https://github.com/hidecard/db-quick-browser"
  version "0.8.0"
  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/dbqb_#{version}_macos_universal"
  sha256 "2757a0e06a6387e79f051792ae1173948b73ed4cde7d1dff18717ed5decab81c"
  license "MIT"

  def install
    bin.install "dbqb_#{version}_macos_universal" => "dbqb"
  end

  test do
    assert_match "dbqb", shell_output("#{bin}/dbqb version")
  end
end

# Homebrew formula for the dbes CLI companion (tap-ready).
# The formula/package name stays `dbqb` (identifier unchanged;
# the permanent-name decision is Arkar Yan's — docs/PACKAGING.md).
# It downloads the dbes_* release asset and installs `dbes`
# plus a `dbqb` alias symlink during the transition.
#
# Filled values: 1.1.5 and 5c81f23b9355eb9f5805460b7bb758e4f3fa6f6d6b8ec2558d30393e7252e5b3 are
# filled by scripts/update-packaging.sh from the GitHub release assets.
# Do not publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists):
#   brew tap hidecard/tap
#   brew install dbqb
class Dbqb < Formula
  desc "dbes command-line companion for Database Engineering Studio, dbqb alias (shares profiles, keyring secrets and safety guards)"
  homepage "https://github.com/hidecard/db-quick-browser"
  version "1.1.5"
  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/dbes_#{version}_macos_universal"
  sha256 "5c81f23b9355eb9f5805460b7bb758e4f3fa6f6d6b8ec2558d30393e7252e5b3"
  license "MIT"

  def install
    bin.install "dbes_#{version}_macos_universal" => "dbes"
    bin.install_symlink "dbes" => "dbqb"
  end

  test do
    assert_match "dbes", shell_output("#{bin}/dbes version")
    # Alias symlink runs the same binary (it reports itself as dbes).
    assert_match "dbes", shell_output("#{bin}/dbqb version")
  end
end

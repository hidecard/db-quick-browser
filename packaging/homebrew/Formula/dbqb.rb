# Homebrew formula for the dbes CLI companion (tap-ready).
# The formula/package name stays `dbqb` (identifier unchanged;
# the permanent-name decision is Arkar Yan's — docs/PACKAGING.md).
# It downloads the dbes_* release asset and installs `dbes`
# plus a `dbqb` alias symlink during the transition.
#
# Filled values: 1.1.6 and d25079b6af10d94d5473e3578d80c6b2c673b80601cbd8513e06abe79239e58d are
# filled by scripts/update-packaging.sh from the GitHub release assets.
# Do not publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists):
#   brew tap hidecard/tap
#   brew install dbqb
class Dbqb < Formula
  desc "dbes command-line companion for Database Engineering Studio, dbqb alias (shares profiles, keyring secrets and safety guards)"
  homepage "https://github.com/hidecard/db-quick-browser"
  version "1.1.6"
  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/dbes_#{version}_macos_universal"
  sha256 "d25079b6af10d94d5473e3578d80c6b2c673b80601cbd8513e06abe79239e58d"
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

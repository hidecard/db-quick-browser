# Homebrew formula for the dbes CLI companion (tap-ready).
# The formula/package name stays `dbqb` (identifier unchanged;
# the permanent-name decision is Smith's — docs/PACKAGING.md).
# It downloads the dbes_* release asset and installs `dbes`
# plus a `dbqb` alias symlink during the transition.
#
# Filled values: 1.0.0 and 00ed9faf772297aa683fae28059faf27127d52c9cc1768f9590607e72dff7db5 are
# filled by scripts/update-packaging.sh from the GitHub release assets.
# Do not publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists):
#   brew tap hidecard/tap
#   brew install dbqb
class Dbqb < Formula
  desc "dbes command-line companion for Database Engineering Studio, dbqb alias (shares profiles, keyring secrets and safety guards)"
  homepage "https://github.com/hidecard/db-quick-browser"
  version "1.0.0"
  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/dbes_#{version}_macos_universal"
  sha256 "00ed9faf772297aa683fae28059faf27127d52c9cc1768f9590607e72dff7db5"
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

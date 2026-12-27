# Homebrew formula for the dbes CLI companion (tap-ready).
# The formula/package name stays `dbqb` (identifier unchanged;
# the permanent-name decision is Smith's — docs/PACKAGING.md).
# It downloads the dbes_* release asset and installs `dbes`
# plus a `dbqb` alias symlink during the transition.
#
# Filled values: 1.1.4 and 8e2f0871e7b548ea018a562c083d85b62a3448d611a23971c74a9f3afa9921aa are
# filled by scripts/update-packaging.sh from the GitHub release assets.
# Do not publish this file with placeholders still in it.
#
# Install (once the hidecard/homebrew-tap repo exists):
#   brew tap hidecard/tap
#   brew install dbqb
class Dbqb < Formula
  desc "dbes command-line companion for Database Engineering Studio, dbqb alias (shares profiles, keyring secrets and safety guards)"
  homepage "https://github.com/hidecard/db-quick-browser"
  version "1.1.4"
  url "https://github.com/hidecard/db-quick-browser/releases/download/v#{version}/dbes_#{version}_macos_universal"
  sha256 "8e2f0871e7b548ea018a562c083d85b62a3448d611a23971c74a9f3afa9921aa"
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

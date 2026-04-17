class Codeclean < Formula
  desc "Interactive CLI for reclaiming disk space from reproducible code build artifacts"
  homepage "https://github.com/<owner>/<repo>"
  url "https://github.com/<owner>/<repo>/releases/download/v0.1.0/buildcleaner_0.1.0_darwin_arm64.tar.gz"
  sha256 "REPLACE_WITH_SHA256"
  license "MIT"

  def install
    bin.install "buildcleaner"
  end

  test do
    assert_match "BuildCleaner", shell_output("#{bin}/buildcleaner doctor")
  end
end

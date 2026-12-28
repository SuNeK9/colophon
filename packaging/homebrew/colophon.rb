class Colophon < Formula
  desc "Terminal ebook reader with a memory"
  homepage "https://github.com/aliefe04/colophon"
  version "0.1.0"
  license "MIT"

  on_macos do
    on_intel do
      url "https://github.com/aliefe04/colophon/releases/download/v0.1.0/colophon_0.1.0_darwin_amd64.tar.gz"
      sha256 "REPLACE_WITH_DARWIN_AMD64_SHA256"
    end

    on_arm do
      url "https://github.com/aliefe04/colophon/releases/download/v0.1.0/colophon_0.1.0_darwin_arm64.tar.gz"
      sha256 "REPLACE_WITH_DARWIN_ARM64_SHA256"
    end
  end

  on_linux do
    on_intel do
      url "https://github.com/aliefe04/colophon/releases/download/v0.1.0/colophon_0.1.0_linux_amd64.tar.gz"
      sha256 "REPLACE_WITH_LINUX_AMD64_SHA256"
    end

    on_arm do
      url "https://github.com/aliefe04/colophon/releases/download/v0.1.0/colophon_0.1.0_linux_arm64.tar.gz"
      sha256 "REPLACE_WITH_LINUX_ARM64_SHA256"
    end
  end

  def install
    bin.install "colophon"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/colophon --version")
  end
end

# Homebrew formula template for git-syspec (MIT License - Copyright (c) 2026 Andrea Cozzolino)
# Automatically updated on release via GoReleaser when HOMEBREW_TAP_GITHUB_TOKEN is configured.
class GitSyspec < Formula
  desc "Git-native, language-agnostic CLI extension for syncing canonical specs with code repos (1:N)"
  homepage "https://github.com/andreac998/Git-SySpec"
  version "1.0.1"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/andreac998/Git-SySpec/releases/download/v#{version}/git-syspec_#{version}_darwin_arm64.tar.gz"
      sha256 "REPLACE_WITH_DARWIN_ARM64_SHA256"
    else
      url "https://github.com/andreac998/Git-SySpec/releases/download/v#{version}/git-syspec_#{version}_darwin_amd64.tar.gz"
      sha256 "REPLACE_WITH_DARWIN_AMD64_SHA256"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/andreac998/Git-SySpec/releases/download/v#{version}/git-syspec_#{version}_linux_arm64.tar.gz"
      sha256 "REPLACE_WITH_LINUX_ARM64_SHA256"
    else
      url "https://github.com/andreac998/Git-SySpec/releases/download/v#{version}/git-syspec_#{version}_linux_amd64.tar.gz"
      sha256 "REPLACE_WITH_LINUX_AMD64_SHA256"
    end
  end

  def install
    bin.install "git-syspec"
  end

  test do
    output = shell_output("#{bin}/git-syspec version --json")
    assert_match "\"name\": \"git-syspec\"", output
    assert_match "\"version\": \"#{version}\"", output
  end
end

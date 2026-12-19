class MillenniumHelpersBin < Formula
  desc "Prebuilt CLI and helpers for managing Millennium Steam mods"
  homepage "https://github.com/bolens/millennium-helpers"
  license "MIT"

  depends_on "bash"
  depends_on "curl"
  depends_on "jq"
  depends_on "python"
  depends_on "unzip"

  on_macos do
    on_arm do
      url "https://github.com/bolens/millennium-helpers/releases/download/v4.1.3/millennium-helpers-v4.1.3-darwin-arm64.tar.gz"
      sha256 "801c93b2b95e7cac81c93796de814ae549e8a0de359b97ceb45e28d93ac8db84"
    end
    on_intel do
      url "https://github.com/bolens/millennium-helpers/releases/download/v4.1.3/millennium-helpers-v4.1.3-darwin-amd64.tar.gz"
      sha256 "95a8b3b5c1051e0eaadc4a01fbcd1f5374732fe5224d18e7894b95318b5da7fb"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/bolens/millennium-helpers/releases/download/v4.1.3/millennium-helpers-v4.1.3-linux-arm64.tar.gz"
      sha256 "ac06b356073166b0f54c08e2d2bc3f52d2847adca6bf86e8ff6cef2c8566792a"
    end
    on_intel do
      url "https://github.com/bolens/millennium-helpers/releases/download/v4.1.3/millennium-helpers-v4.1.3-linux-amd64.tar.gz"
      sha256 "4113137599cf6c2c5420149191bc7c1f7dbdfd17af41b3b6e30ba2bd1413a316"
    end
  end

  conflicts_with "millennium-helpers", because: "both install the millennium helper tools"

  def install
    odie "Release archive missing bin/millennium (Go dispatcher required)" unless (buildpath/"bin/millennium").exist?
    bin.install "bin/millennium"
    bash_completion.install "completions/bash/millennium-helpers" => "millennium-helpers"
    ln_sf "millennium-helpers", bash_completion/"millennium"

    zsh_completion.install "completions/zsh/_millennium-helpers" => "_millennium-helpers"
    ln_sf "_millennium-helpers", zsh_completion/"_millennium"

    fish_completion.install "completions/fish/millennium.fish"
    (share/"nushell/completions").install "completions/nushell/millennium-helpers.nu"
    man1.install Dir["man/*.1"]
    (lib/"millennium-helpers").install "VERSION"

    %w[LICENSE THIRD_PARTY_LICENSES.txt THIRD_PARTY_NOTICES.md].each do |notice|
      (lib/"millennium-helpers").install notice if File.exist?(notice)
    end
    license_md = "third_party/MILLENNIUM-LICENSE.md"
    (lib/"millennium-helpers").install license_md if File.exist?(license_md)
  end

  def caveats
    <<~EOS
      This formula installs the published OS/arch release tarball.
      For a from-source build with `go`, use: millennium-helpers
    EOS
  end

  test do
    system "#{bin}/millennium", "diag", "--help"
    assert_path_exists lib/"millennium-helpers/VERSION"
  end
end

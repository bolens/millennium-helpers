# Shared security patch for Nix source packages and the development shell.
# The locked nixpkgs Go 1.26 compiler predates the Go 1.26.12 net/http fixes.
{ pkgs }:
pkgs.go_1_26.overrideAttrs (_: {
  version = "1.26.12";
  src = pkgs.fetchurl {
    url = "https://go.dev/dl/go1.26.12.src.tar.gz";
    hash = "sha256-e6hJwtfQxIXHm+RGcKNpMQbmwWrbNz2NUPkvW9EAPAE=";
  };
})

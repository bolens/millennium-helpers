# Pinned release metadata for Nix packages.
# Updated by scripts/ci/update-packaging-versions.sh on each release.
{
  version = "4.1.3";
  # SRI hash of millennium-helpers-v*-linux-amd64.tar.gz (release asset / -bin)
  srcAssetHash = "sha256-QRMTdZnPbCxUIBSRkbx8H329/RevQbO24wuivRQToxY=";
  # Legacy alias used by older flakes
  srcHash = "sha256-QRMTdZnPbCxUIBSRkbx8H329/RevQbO24wuivRQToxY=";
  # SRI hash of millennium-helpers-v*-src.tar.gz (from-source packages)
  srcGitHash = "sha256-YNGSnmBeO8IKSDKS5O6FLS8jKQfLB6AnljsMZRwu+XY=";
}

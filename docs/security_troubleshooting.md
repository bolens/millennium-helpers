# Security Design & Troubleshooting

This document outlines the security architecture and troubleshooting steps for the Millennium Helper utility suite.

For general usage instructions, see the main [README.md](../README.md). Full
docs index: [README.md](README.md). For MCP server setup details, see
[mcp.md](mcp.md). Licensing: [licensing.md](licensing.md).

---

## Security Design

To allow background user-level timers to run updates that modify system directories, the updater scripts must run with elevated privileges.

This setup achieves this securely:
1. **Sudoers Autoconfiguration (Linux)**: During `sudo ./install.sh`, the installer detects the original invoking user (`SUDO_USER`) and automatically configures a secure drop-in file at `/etc/sudoers.d/millennium-helpers`.
2. **Write-Protected Scripts**: Helper scripts are copied into `/usr/local/bin/` owned by `root:root` with `755` permissions, meaning normal users cannot edit or tamper with them.
3. **Task Scheduler (Windows)**: Scheduled tasks are registered with elevated credentials using native Windows Task Scheduler security boundaries.
4. **Channel allow-list**: Scheduler enable paths only accept `stable|beta|main`. Poisoned `update_channel` values in config are ignored on load and rejected before embedding into cron/systemd/Task Scheduler command lines.
5. **Scheduler-only hooks**: `pre-update` / `post-update` require `MILLENNIUM_SCHEDULER=1` (set by the unit/cron). Manual invocation is refused.
6. **Release checksums and provenance**: Non-`main` helper/client downloads hard-fail if the `.sha256` sidecar is missing or mismatches. Tip-of-main installs require `--allow-unsigned-main` / `-AllowUnsignedMain`. Same-origin GitHub sidecars are TOFU; published helper releases additionally include a checksummed SPDX SBOM and GitHub build-provenance attestations.
7. **Resource ceilings**: Go HTTP downloads are capped at 512 MiB and API responses at 4 MiB. Go archive extraction rejects more than 100,000 entries, any file larger than 512 MiB, or more than 2 GiB of total extracted data.
8. **Local archives**: `millennium upgrade --file` requires `--sha256` or explicit `--insecure-skip-verify`.
9. **Doctor**: Syncing helper scripts over root-owned install paths requires `millennium diag doctor --yes` after a verified release download.
10. **Archive extract**: Theme and Windows client zips reject path-traversal members (`..` / absolute paths).

Arch packages grant `%wheel` passwordless access to the four privileged commands. On a shared desktop with broad wheel membership, prefer the curl installer's user-specific sudoers rule.

---

## Troubleshooting & FAQ

### Steam WebHelper fails with Permission denied

If the error names `pressure-vessel-unruntime` under a `.millennium-pv-*`
directory, check the runtime helper permissions with `millennium diag`.
The `Runtime Helper Modes` check detects missing executable permissions on
`libmillennium_pvs64`, `libmillennium_luavm_x86`, and
`libmillennium_luavm_x64`.

Preview recovery with `sudo millennium diag doctor --dry-run`, then run
`sudo millennium diag doctor --yes`. Doctor restores mode `0755` when binary
integrity is healthy. `sudo millennium repair --skip-theme --yes` also restores
these modes. Upgrades normalize the helper permissions even if the archive
contains them with mode `0644`. Private modes such as `0700` are also unhealthy
for a shared install. If an unprivileged diagnosis cannot read a helper, it asks
for a sudo check before deciding whether a reinstall is needed.

SteamRT3 integrity checks require all nine client components, including the x64
bootstrap, client library, and Lua helper, in `checksums.txt`. Legacy clients use
the six-component manifest. Rollback rejects incomplete or corrupt backups before
moving the active install and restores helper modes before activation. Older
backups with incomplete manifests require a verified reinstall instead. Rollback
also requires valid version metadata. Install and rollback retain existing backups
on name collisions and never use unchecked metadata as a deletion path.

Elevated repair resolves the sudo caller's home and default XDG directories.
Ownership repair skips symlinks and rejects paths with symlinked parent
directories. Cache cleanup also rejects symlinked roots or parents and removes
children through open directory handles. Hook installation uses the same policy
in repair and upgrade. Failed ownership, hook, or theme repairs return a nonzero
status. `permissions_ok` checks ownership of discovered repair targets, including
the helpers configuration directory. Use the real Steam directory when an explicit `STEAM` override
points through a symlink.

### Steam shows a blank/black screen after upgrading Millennium
This is usually caused by outdated CEF cached files. Run the repair utility to fix local permissions and clear Steam's htmlcache:
```bash
# Linux
sudo millennium repair

# Windows
millennium repair
```

### The background timer is not running updates
1. Check the timer status:
   ```bash
   millennium schedule status
   ```
2. Verify that passwordless sudo (Linux) or Scheduled Tasks (Windows) are configured correctly.
3. If you want the updates to run even when you are logged out of your session on Linux, enable user lingering:
   ```bash
   loginctl enable-linger $USER
   ```

### Steam Deck or Flatpak Steam issues
Hooks, sandbox overrides, Desktop Mode install, and post-SteamOS-update recovery are covered in the [Steam Deck & Flatpak Troubleshooting](steam_deck.md) guide.

Elevated helpers config writes assign caller ownership before atomic replacement.
Repair and doctor capture Steam's session before shutdown, verify the client has
exited, and attempt relaunch even after maintenance fails. A relaunch failure keeps
the saved session for recovery and makes the command fail.

## Steam starts but Millennium is missing on Linux

SteamRT3 runs the 64-bit client inside pressure-vessel. Run `millennium diag`
to check **SteamRT3 Compatibility** and **Bootstrap Hooks**, then preview repairs
with `millennium diag doctor --dry-run`. JSON includes `steamrt3`,
`steamrt3_compatible`, `steamrt3_detail`, and `hooks_ok` for this path.

A healthy legacy install can still lack the x64 bootstrap, client library, and Lua
helper. Upgrade Millennium to v3.6.3 or newer through the owning package manager or
`millennium upgrade --channel stable`, then run `millennium repair`. Doctor retains
your configured update channel. If that channel still supplies an incompatible
client, choose a compatible release explicitly and rerun diagnostics.

The SteamRT3 hook is `steamrt64/libXtst.so.6` and targets
`/run/host/usr/lib/millennium/libmillennium_bootstrap_x64.so` inside the container.
The `hhx64` bootstrap belongs to steamwebhelper and cannot replace the x64 client
bootstrap. Diagnostics validate the host library behind `/run/host` rather than
requiring that container path to exist on the host. Legacy `ubuntu12_32` and
`ubuntu12_64` hooks remain installed. No global preload override is needed.

Fixture checks establish file and hook consistency. Confirm live recovery after a
Steam restart by checking for Millennium startup messages and its menu in Steam.

### Older beta releases

The beta channel installs the newest beta or stable release by version, so a
stable release replaces the betas it finishes. The main channel can still
resolve to a release older than the installed stable client. Upgrade and rollback refuse an archive missing the x64 components when
a targeted Steam installation uses SteamRT3. The active runtime and hooks are
kept intact. Keep the selected channel if you want to wait for a compatible build,
or explicitly run `millennium upgrade --channel stable --yes` to install stable.
Doctor does not silently change your selected channel.

### Recovery without millennium-helpers

Follow the [manual Steam/Millennium recovery guide](steam-millennium-recovery.md)
for the verified upstream runtime, SteamRT3 hook, logging recovery, and checks
for a fresh successful launch. The guide needs no helper installation.

### Logs stop updating after an automatic restart

Update millennium-helpers to **4.1.2 or newer**, then restart Steam. Linux relaunch
removes Steam's internal `-srt-logger-opened` argument so its launcher reconnects the
logger. Explicit `STEAM_RUNTIME_LOGGER` and `STEAM_CLIENT_LOG_FOLDER` preferences
are preserved. Logging intentionally disabled with `STEAM_RUNTIME_LOGGER=0` stays
disabled.

For a manual recovery or custom wrapper, use the guide's
[logging steps](steam-millennium-recovery.md#4-restore-logging-and-start-steam).
Check fresh timestamps in `console-linux.txt` after restarting.

## Diagnostic limits

JSON diagnostics preserve their boolean check fields. Unverified checks return
`false` and are also named in `unverified_checks`, so callers can distinguish an
unknown result from a measured failure. This includes helpers freshness,
completion/package cleanup, mixed installs, and Linux linger status. These values
previously reported success without inspecting their state. The human report names
the same unverified checks. Binary integrity, runtime helper modes, bootstrap hooks,
permissions, skins, and scheduler presence retain their measured results.

## Command and concurrency guarantees

`millennium diag` reports, `diag doctor` repairs, `diag logs` reads logs, and
`diag --share` uploads a redacted report. Choose one mode per invocation.
`--force`, `--dry-run`, and `--yes` require doctor mode. `--follow` requires logs.
`--json` is supported for reports and shared reports, not doctor or logs.

Helpers settings remain under `millennium schedule config`. `get` takes one key,
`set` takes a key and value, and `list` takes no arguments. Use an explicit empty
string to clear a setting, for example `millennium schedule config set github_token ""`.
Mutation output redacts credentials. An explicit `get github_token` still returns
the stored value so scripts retain their existing interface.

Conflicting helper configuration writes and install/rollback transactions fail
with a contention error. Wait for the other helper operation to finish and retry.
Locks release when the owning process exits. Windows retains a lock file so two
processes cannot accidentally lock different file objects. Do not delete it as a
recovery step. These locks coordinate helpers, not Steam or a distribution package
manager. Close Steam before editing client settings or replacing its libraries.

Local archives keep their prerelease version suffix. If a custom filename provides
no version and no release metadata is available, the installed label is `local`
rather than an invented timestamp.

## Related

- **Docs index:** [README.md](README.md)
- **Project:** [README.md](../README.md) · [SECURITY.md](../SECURITY.md) · [CONTRIBUTING.md](../CONTRIBUTING.md)
- **Guides:** [mcp.md](mcp.md) · [steam_deck.md](steam_deck.md) · [uninstall_dryrun.md](uninstall_dryrun.md) · [licensing.md](licensing.md)

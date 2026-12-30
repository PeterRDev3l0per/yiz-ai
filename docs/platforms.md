# Supported Platforms

> [!NOTE]
> These docs track `main`, which may include unreleased changes. The install commands track the latest release. For the latest release docs, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

---

| Platform | Package Manager | Status |
|----------|----------------|--------|
| macOS (Apple Silicon + Intel) | Homebrew | Supported |
| Linux (Ubuntu/Debian) | apt | Supported |
| Linux (Arch) | pacman | Supported |
| Linux (Fedora/RHEL family) | dnf | Supported |
| Linux (Fedora Silverblue) | rpm-ostree | Supported |
| Linux (any distro, via Homebrew on Linux) | Homebrew | Supported (install prerequisites manually) |
| Linux (Alpine) | apk | Supported (install prerequisites manually) |
| Linux (openSUSE, SUSE Linux Enterprise) | zypper | Supported (install prerequisites manually) |
| Linux (NixOS) | nix | Supported (install prerequisites manually) |
| Linux (Gentoo) | emerge | Supported (install prerequisites manually) |
| Windows 10/11 | `go install` (Go toolchain) | Supported (binary distribution held) |

On Linux, support depends on which package manager is on `PATH`, not on the distribution name, so derivatives (Linux Mint, Pop!_OS, Manjaro, Rocky Linux, etc.) work too. Gentle AI checks `brew`, `apt`, `dnf`, `rpm-ostree`, `pacman`, `apk`, `zypper`, `nix`, `emerge` in that order and uses the first one it finds. `rpm-ostree` is considered only on OSTree-booted systems, where it wins over `dnf` (see [Precedence](#fedora-silverblue-rpm-ostree-notes)). "Install prerequisites manually" means that when Git, curl, or Node.js is missing, `gentle-ai install` prints a download link instead of a package-manager command. For a missing npm, it asks you to install Node.js first on every platform.

Release archives are currently produced for macOS and Linux only. Windows source compatibility remains supported, but official Windows executable/archive assets and Scoop publication are temporarily unavailable pending the [Authenticode restoration gate].

## OpenCode Managed Launcher

When OpenCode background subagents are enabled through `gentle-ai install` or `gentle-ai sync`, Gentle AI™ writes only its own launcher files under `~/.gentle-ai/bin/`. POSIX systems use `~/.gentle-ai/bin/opencode`; Windows uses `opencode.cmd` and `opencode.ps1`. The launcher sets `OPENCODE_EXPERIMENTAL_BACKGROUND_SUBAGENTS=true` only when the variable is not already defined, so an explicit `false` always selects foreground execution.

On POSIX systems, including WSL, Gentle AI also persists `~/.gentle-ai/bin/` in the login profile your `SHELL` reads, inside a marked block (`# >>> gentle-ai managed OpenCode launcher >>>` … `<<<`). zsh uses `~/.zprofile`; bash uses the first existing of `~/.bash_profile`, `~/.bash_login`, or `~/.profile`, and creates `~/.profile` when none exists; `sh`, `dash`, and `ksh` use `~/.profile`. Gentle AI never modifies a profile that is a symlink, read-only, or carries an edited or duplicated block, and it does not manage other shells (such as fish) or a zsh `ZDOTDIR` outside your home. In those cases the activation report shows the `export PATH=...` line to add yourself, and `gentle-ai doctor` warns until the directory is persisted.

The activation report and `gentle-ai doctor` state whether activation is effective, not only whether your OpenCode version supports it. Gentle AI replays the `PATH` edits of your startup files (zsh: `~/.zshenv`, `~/.zprofile`, `~/.zshrc`, `~/.zlogin`; bash: the login profile, plus `~/.bashrc` outside macOS; files they source are followed) and checks which `opencode` a new login shell runs:

| Status | Meaning |
|--------|---------|
| `ready` | New login shells run the managed launcher. |
| `pending` | Activation is not applied yet, or no startup file puts `~/.gentle-ai/bin/` on `PATH`. |
| `shadowed` | A startup file adds another OpenCode directory ahead of the launcher. The OpenCode installer does this when it appends `export PATH=~/.opencode/bin:$PATH` to `~/.zshrc` or `~/.bashrc`, which run after the login profile. The report names the file; remove that line or add the `export PATH=...` line after it. The OpenCode launcher activation never edits rc files. |
| `unknown` | Gentle AI cannot verify which `opencode` new shells run. This is informational: either the OpenCode runtime could not be probed (execution stays in the foreground), the shell's startup cannot be modeled (fish, unset `SHELL`), or a startup file read after the managed block contains something that may change `PATH` but cannot be replayed statically — `eval` (for example `brew shellenv` or `mise activate`), command substitution in a `PATH` value, `PATH` changes inside a function, `case`, loop, or `else` body (pnpm, nvm), or a sourced file that cannot be resolved or read. The reason names the file; run `command -v opencode` in a new login shell to check it prints the managed launcher. |
| `unsupported` | The OpenCode version is too old, or (on Windows) its path cannot be used safely; execution stays in the foreground. |
| `off` | Background subagents are turned off. |

On Windows, `ready` means the `PATH` that new terminals inherit (machine entries, then user entries) resolves `opencode` to the managed launcher. Gentle AI refuses activation when the resolved OpenCode path contains `%`, `!`, `"`, or control characters, because `cmd.exe` would expand or split them inside `opencode.cmd`.

Deactivation and uninstall remove managed launcher files and only the unedited managed profile block; every other profile line is preserved.

Restart OpenCode after enabling managed activation. Start a new login shell so the persisted launcher directory enters PATH. OpenCode `serve`, `attach`, Desktop, or any session started outside the managed launcher uses foreground fallback rather than receiving an unsafe partial activation.

---

## Fedora Silverblue (rpm-ostree) Notes

- **Package Layering and Live Application:** On Fedora Silverblue hosts, system dependencies are layered with `rpm-ostree install -y --apply-live <package>`. The `--apply-live` flag creates a transient overlayfs over `/usr` so newly installed binaries are immediately available in the active session without requiring a reboot.
- **Precedence:** When Homebrew on Linux (`brew`) is present on an `rpm-ostree` host, Homebrew takes precedence because it installs packages entirely into user space (`/home/linuxbrew/.linuxbrew`) and does not modify the immutable sysroot. On mutable Fedora, `dnf` takes precedence when both managers are on `PATH`. On OSTree-booted Fedora Silverblue, `rpm-ostree` takes precedence over `dnf`.
- **Degraded Path (Pending Deployments):** If an OS upgrade or prior package operation has already staged a pending deployment, `rpm-ostree` will refuse `--apply-live`. In this state, stage the installation without live-apply and reboot to apply the layered deployment:

  ```bash
  rpm-ostree install <package>
  systemctl reboot
  ```

  Alternatively, reboot the machine first to finalize the pending deployment before retrying the installation with `--apply-live`.
- **Validation Evidence:** Manually tested and verified on Fedora Linux 44.20260827.0 (Silverblue) with `rpm-ostree` 2026.2 (Git: 2a87ed0ffc35fd62bf2c0040cf372f33b139afa4).

---

## Gentle Shell installer

`gentle-ai shell install` has its own platform contract, separate from the table above:

| Platform | Guide |
| --- | --- |
| Linux amd64 | [Gentle Shell on Linux](gentle-shell-linux-install.md) |
| macOS 14+ on Apple silicon | [Gentle Shell on macOS](gentle-shell-macos-install.md) |
| Windows 11 x64 | [Gentle Shell on Windows](gentle-shell-windows-install.md) |

## Windows Notes

- **npm global installs** do not require `sudo` on Windows (user-writable by default).
- **curl** is pre-installed on Windows 10+ and does not require separate installation.
- **PowerShell** is the default shell when `$SHELL` is not set.
- **GGA on Windows** works from both Git Bash and PowerShell. gentle-ai installs a `gga.ps1` shim that automatically delegates to Git Bash, so no manual shell switching is required.
- **PowerShell source-installer output** is forced to UTF-8 and installs through Go's configured `GOBIN`/`GOPATH`.
- **Fresh install detection** falls back to known Engram™/GGA install locations when the running process has a stale `PATH`.

---

## Windows Config Paths

| Agent | Windows Config Path |
|-------|-------------------|
| Claude Code | `%USERPROFILE%\.claude\` |
| OpenCode | `%USERPROFILE%\.config\opencode\` |
| Gemini CLI | `%USERPROFILE%\.gemini\` |
| Codex | `%USERPROFILE%\.codex\` |

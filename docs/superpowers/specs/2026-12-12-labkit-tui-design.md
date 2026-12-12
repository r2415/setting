# Design: labkit — interactive provisioning TUI for wipe-on-reboot lab laptops

## 1. Intent & why
- Laptops wipe C: on every reboot. Today `setup.ps1` (Scoop-based, one fixed tool list) restores the environment.
- Different classes/days need different stacks (AI, C++ algorithms, web). Installing one fixed list is slow and cluttered. The user wants to pick a workload, fine-tune checkboxes, and get everything installed in parallel. Downloads should be reusable from an external cache, secrets should be handled safely, and the machine should be cleaned before shutdown.
- `labkit` FULLY REPLACES `setup.ps1` (user decided). Everything `setup.ps1` does today must be covered: Git, `gh`, `uv`, Node LTS, VS Code + Python (reuse from the disk image if present), Antigravity CLI (`agy`) + `superpowers` plugin (`agy plugin install`, falling back to `git clone` into `~/.gemini/config/plugins/superpowers`), Git identity (`r2415` / `pjs9785@korea.ac.kr`, `init.defaultBranch=main`, `core.autocrlf=true`), VS Code settings merge (`autoSave` `afterDelay` `1000`, `formatOnSave`, `tabSize` `2`, default terminal `PowerShell`; preserve existing keys; tolerate JSONC; back up invalid file), the 6 current extensions (`ms-ceintl.vscode-language-pack-ko`, `ms-python.python`, `esbenp.prettier-vscode`, `dbaeumer.vscode-eslint`, `eamodio.gitlens`, `PKief.material-icon-theme`), the summary table, and the GitHub browser login at the end.
- Essential MCP server settings for Antigravity are also included (user decided: GitHub, Context7, Playwright, Microsoft Learn).

## 2. Goals / non-goals / anti-goals
### Goals
- One line on a fresh boot: `irm https://raw.githubusercontent.com/r2415/setting/main/bootstrap.ps1 | iex` -> TUI -> ready terminal.
- Two-tier selection: presets, then pre-checked granular lists (VS Code extensions, Python packages, CLI tools & runtimes, dotfiles, repos to clone, MCP servers).
- Parallel execution with live per-task status; `--cache-dir` reuse of archives/wheels.
- Credential hygiene, encrypted secrets from a private repo, `--clean` teardown, `--dry-run`.
- Windows solid; Linux/WSL supported for CLI tools/Python/dotfiles via `bootstrap.sh` (best-effort).

### Non-goals
- Admin-only installs (Visual Studio, Docker Desktop, drivers). Scoop. A non-interactive/unattended preset flag (possible later). Arbitrary package-manager features (dependency solving, auto-updating versions).

### Anti-goals (failure even if it "works")
- Any UAC prompt or installer wizard.
- Having to open a new terminal before tools work.
- Tokens/keys written to disk in plaintext by `labkit`.
- `--dry-run` changing anything on the machine (no writes, no downloads).
- One failed task aborting the run (continue, report failures in summary, non-zero exit).
- Being slower than today's `setup.ps1` for the same tool set.

## 3. Constraints
- Standard (non-admin) user; installs under `%LOCALAPPDATA%\labkit` (Windows) / `~/.local/share/labkit` (Linux). No `winget`.
- Everything on C:, including this repo, is wiped on reboot. The tool is only useful once a release binary exists on GitHub. Go is NOT installed on these laptops: development needs a portable Go under `%LOCALAPPDATA%` each session, and release builds happen in GitHub Actions.
- A child process cannot change its parent shell's `PATH` (see §6.6).
- Git for Windows 2.56 here supports `git credential-cache` (verified: `git credential-cache exit` -> exit 0). Git for Windows sets a system-level `credential.helper=manager` (GCM), which must be overridden.
- Static binary: `CGO_ENABLED=0`, `windows/amd64` + `linux/amd64`.

## 4. Approaches considered (install mechanism)
- **A. Drive Scoop from Go.** No URL upkeep, proven here. But Scoop installs are serial and not safe to run concurrently, there's ~30 s of Scoop bootstrap every boot, it's Windows-only, and the cache is poor.
- **B. Native portable downloads:** pinned version + per-OS URL + sha256 + archive type + bin dir. Download in parallel, verify, extract to `install_root/tools/<id>`, cache the archives. **CHOSEN (user decided):** it's the only option that delivers both parallelism and the cache, and Linux works the same way. Cost: the user maintains versions/URLs in the manifest; some entries need special types (installer script).
- **C. Hybrid B + Scoop fallback.** Rejected: two install paths to build/test for little gain.
- Also decided: `labkit` replaces `setup.ps1` rather than layering on it (user decided).

## 5. User experience
1. `bootstrap.ps1`:
   - Set TLS 1.2.
   - Download `https://github.com/r2415/setting/releases/latest/download/labkit-windows-amd64.exe` into `install_root\bin` (use `$env:LABKIT_CACHE_DIR` if set and it already holds the binary — my call).
   - Run it with args from `$env:LABKIT_ARGS` (`irm | iex` can't pass args) (my call).
   - After it exits, dot-source `install_root\env.ps1` so the current window sees the new `PATH` and env vars.
   - `bootstrap.sh` does the same for Linux (`curl ... | bash`, `source env.sh` hint printed, since a piped bash can't modify the parent shell — my call).
2. `setup.ps1` becomes a thin forwarder to `bootstrap.ps1`, so the old memorized one-liner keeps working (my call). `README.md` is rewritten for `labkit`.
3. TUI screen 1: preset multi-select (`AI / Deep Learning`, `C++ Algorithm`, `Full-Stack Web`). Screen 2: grouped multi-selects pre-checked from the union of the chosen presets (including an MCP servers group). Always-on items are not shown as choices; they're listed as "always installed".
4. Live status view: one line per task (spinner / ✓ / ✗ + short message), then the summary table (tool -> version or `MISSING`), as `setup.ps1` shows today.
5. Interactive tail: `gh auth login --web -p https` if not logged in, then the secrets step (passphrase prompt), then the `agy` sign-in hint.
6. Flags: `--config <path|url>`, `--cache-dir <path>`, `--dry-run`, `--clean`, `--jobs N` (default `4`, my call), `--version`.

## 6. Behavior details
### 6.1 Manifest (`manifest.yaml`, embedded default; `--config` overrides)
Schema sketch (builder may refine names):
- `version: 1`
- `settings`: `install_root`, `workspace` (`{HOME}/work`), `venv` (`{HOME}/work/.venv`), `git` (`name`, `email`, `default_branch`, `autocrlf`)
- `presets`: `[{id, name, select: {extensions:[ids], python:[names], tools:[ids], dotfiles:[ids], repos:[ids], mcp:[ids]}}]`
- `extensions`: `[{id, always?}]`
- `python`: `[{name (pip spec), index_url?, always?}]`
- `tools`: `[{id, version, detect:[commands to reuse if already on PATH or known image paths], always?, windows/linux: {type: zip|tar.gz|script, url, sha256 (or "skip" only for latest-channel entries; dry-run flags these), bin: relative dir}}]`
- `dotfiles`: `[{id, src, dest, strategy: merge-json|copy|git-include, always?}]`, with `dotfiles.source` = local dir or URL base (default: copies embedded from repo `dotfiles/`)
- `repos`: `[{id, url, dest}]` -> `git clone --depth 1`
- `mcp`: `[{id, always?, server: {command, args?, env?} | {url}}]` (commands may use placeholders)
- `secrets`: `{repo: r2415/secrets, files:[{src, dest, mode?}]}`
- Placeholders: `{HOME}`, `{LOCALAPPDATA}`, `{INSTALL_ROOT}`, `{WORKSPACE}`, `{VSCODE_USER}`, `{LABKIT_EXE}` (absolute path to `install_root/bin/labkit[.exe]`).
- Validation: unknown ids referenced by presets, missing per-OS entry for a selected tool on the current OS, duplicate ids -> clear errors.

### 6.2 Default catalog (my call; easy to edit)
- **always**: `git` (reuse image Git; else MinGit zip), `gh`, `uv`, `node` LTS (nodejs.org zip), `github-mcp-server` (pinned zip from `github/github-mcp-server` releases), VS Code (reuse image; else official `win32-x64` archive, latest, `sha` `skip`), Python via image or `uv python install` if missing (no separate Python archive), `agy` (type `script`: official `install.ps1`) + `superpowers`, Git identity, VS Code `settings.json` dotfile, 6 current extensions, MCP `github` (`{command: "{LABKIT_EXE}", args: ["mcp-run", "github"]}`), MCP `context7` (`{url: "https://mcp.context7.com/mcp"}`).
- **AI**: `ms-toolsai.jupyter`, `ms-python.vscode-pylance`; python: `numpy`, `pandas`, `matplotlib`, `scikit-learn`, `jupyter`, `ipykernel`, `torch` (CPU index `https://download.pytorch.org/whl/cpu`).
- **C++**: `mingw` (winlibs zip; Linux: skip, rely on system `gcc`), `ms-vscode.cpptools`, MCP `microsoft-learn` (`{url: "https://learn.microsoft.com/api/mcp"}`).
- **Web**: `bradlc.vscode-tailwindcss`; `ripgrep`, `fzf`; MCP `playwright` (`npx @playwright/mcp@latest`, since Node is always installed).

### 6.3 Plan/execute split (core design, my call)
Selection + manifest + target OS -> ordered list of Actions. Each Action has `Describe()` returning the exact shell command or file operation, plus `Run()`. `--dry-run` prints `Describe()` for the whole plan; normal mode runs it. The plan builder takes the OS as a parameter, so Windows and Linux plans are unit-testable on any machine. Actions declare dependencies (e.g. python packages need `uv` + venv; extensions need `code`; secrets need `gh` login). The scheduler runs ready actions concurrently up to `--jobs`.

### 6.4 Downloads/cache
With `--cache-dir`, archives live in `<cache>/archives/<id>-<version>-<os>.<ext>`, verified by sha256 before reuse; `UV_CACHE_DIR=<cache>/uv` is set for `uv` and written to `env.ps1`/`env.sh`. Without `--cache-dir`, downloads go to a temp dir that is deleted afterwards.

### 6.5 Python
`uv venv {venv}` (if missing) then one `uv pip install --python {venv} <pkgs>` call. Packages with an `index_url` are grouped per index (my call).

### 6.6 PATH
Write User `PATH` (`HKCU\Environment` + `WM_SETTINGCHANGE` broadcast), de-duplicated, `labkit` dirs prepended ahead of `WindowsApps` stubs (same rules as `setup.ps1`'s `Update-PathString`). Also write `install_root/env.ps1` and `env.sh` containing `PATH` + `UV_CACHE_DIR`; bootstrap sources them. When run directly, `labkit` prints the dot-source line.

### 6.7 VS Code extensions
Avoid concurrent `code` processes writing `extensions.json`; prefer one `code --install-extension a --install-extension b ... --force` invocation, or serialize extension actions (builder's call; must not corrupt state).

### 6.8 Credentials
- `git config --global --replace-all credential.helper ""` then `--add credential.helper "cache --timeout=14400"`, so the system GCM is not used.
- After `gh` login, `gh auth setup-git` so GitHub HTTPS uses `gh`'s token. `gh` keeps it in Windows Credential Manager (secure storage, not plaintext); never pass `--insecure-storage`.

### 6.9 Secrets (user decided: private repo)
- After `gh` login, `gh repo clone r2415/secrets <tmp> -- --depth 1`.
- Files ending `.age` are decrypted in-process with `filippo.io/age` (scrypt passphrase recipient; passphrase prompted once, never stored). Other files are copied as-is.
- Write to manifest destinations: `~/.ssh/id_ed25519` etc. with owner-only ACL on Windows / `0600` on Linux, and `.env` into `{WORKSPACE}`. Delete the tmp clone. Record placed files in `install_root/state.json`.
- AES-256 custom format is dropped in favor of `age` passphrase mode only (my call: avoids a homemade crypto format).
- If the secrets repo is absent or `gh` login is skipped, warn and continue.

### 6.10 `--clean` (also honors `--dry-run`)
- Delete files recorded in `state.json` (`.env`, SSH keys), `install_root/tools` and temp dirs, and `labkit`'s User `PATH` entries.
- Remove the MCP entries recorded in `state.json` from `~/.gemini/config/mcp_config.json`.
- Run `git credential-cache exit` and `gh auth logout --hostname github.com`.
- Never touch `--cache-dir` contents or the workspace beyond the recorded files.

### 6.11 Failure handling
A failed task marks its dependents as skipped and the run continues. The summary lists failures; exit code is non-zero if anything failed.

### 6.12 MCP servers (Antigravity)
- Target `~/.gemini/config/mcp_config.json` (`{"mcpServers": {...}}`).
- Merge: tolerate a missing or 0-byte file (the current one on this laptop is empty) and JSONC. Add or replace only `labkit`'s ids and preserve other entries. Back up an invalid file to `.bak`.
- Record the ids `labkit` added in `state.json`.
- Use absolute paths for commands, because Antigravity may not inherit the updated `PATH`. On Windows, `npx` is a `.cmd`, so use `cmd /c <abs path to npx.cmd> ...` or the absolute `npx.cmd` (builder's call; it must actually launch).
- Not configured: VS Code's MCP list (my call: Antigravity only).
- **GitHub token hygiene (my call):** `labkit mcp-run github` runs `gh auth token`. It puts the token only into the child's environment as `GITHUB_PERSONAL_ACCESS_TOKEN` and execs `<install_root>/tools/github-mcp-server/github-mcp-server stdio`, passing stdio through. If `gh` is not logged in, it exits non-zero with a clear stderr message. No token is written to any file.
- `--dry-run` prints the exact JSON entries that would be merged.

## 7. Repository layout (my call, follows `text.md`)
- `go.mod` (module `github.com/r2415/setting`)
- `cmd/labkit/main.go` (includes the `mcp-run` subcommand)
- `internal/config`: manifest types, load (embedded | path | URL), validate, placeholder expansion
- `internal/tui`: `huh` forms, `lipgloss` styles, `bubbletea` live status view
- `internal/installer`: plan builder, scheduler, downloader+cache, extract, PATH/env writer, secrets, MCP merge (builder may split into `internal/mcp`)
- `internal/cleaner`: `--clean` plan
- `manifest.yaml` + `assets.go` (root package; `go:embed` cannot reach parent dirs, so embed from the module root)
- `dotfiles/`: `vscode/settings.json`, `vscode/keybindings.json`, `gitconfig`
- `bootstrap.ps1`, `bootstrap.sh`, `setup.ps1` (forwarder), `publish.ps1` (kept; gains a `-Tag` option to push a release tag — my call)
- `tests/Verify-Setup.ps1` (kept as post-install check, updated)
- `.github/workflows/release.yml`: `go test ./...` on push/PR; on tag `v*` build `windows/amd64` + `linux/amd64` (`CGO_ENABLED=0`) and attach `labkit-windows-amd64.exe`, `labkit-linux-amd64` to a GitHub Release.

## 8. Testing
- **Unit**: manifest parsing/validation (valid sample, bad preset reference, missing OS entry, duplicates), preset -> pre-checked selection union, dry-run plan generation golden tests for `windows` and `linux` targets (exact command strings), `PATH` string update rules, JSON(C) settings merge, `mcp_config.json` merge (empty file, existing foreign entries preserved, replace own ids), dry-run MCP output, and `mcp-run` token injection (with `gh` stubbed via an injectable command runner).
- **Manual**: run bootstrap on a wiped laptop with and without `--cache-dir`; then `--clean`.

## 9. Left to the builder
Exact manifest field names, the scheduler implementation, TUI styling, the extension install strategy (§6.7), pinned versions/URLs/sha256 for the default catalog, and Linux details beyond §6.

## Review
Builder check (2026-12-12): nothing important left.

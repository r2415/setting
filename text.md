Build an interactive, zero-dependency workstation provisioning CLI/TUI for ephemeral lab laptops that wipe all state on reboot.

### 1. Core Objective & Architecture
- **Target Environment:** Windows-primary (with optional Linux/WSL compatibility), operating under standard non-administrator user permissions (install portable tools to user space such as `%LOCALAPPDATA%` or `~/.local`).
- **Tech Stack:** Build a single-binary TUI in **Go** using `charmbracelet/huh` (for multi-select checkboxes and forms) and `charmbracelet/lipgloss` (for clean terminal UI), paired with a minimal `bootstrap.ps1` (and `bootstrap.sh`) script so a fresh machine can pull and launch the binary in one command.
- **Declarative Configuration (`manifest.yaml`):** Decouple the tool logic from the software catalog. Embed a default `manifest.yaml` into the binary (with a `--config <path|url>` flag to override it at runtime) defining presets, VS Code extensions, Python packages, portable CLI tools, and dotfiles.

### 2. Required Features
1. **Two-Tier Checkbox Selection (Presets + Granular Overrides):**
   - Step 1: Select high-level workload presets (e.g., `AI / Deep Learning`, `C++ Algorithm`, `Full-Stack Web`).
   - Step 2: Populate multi-select checkbox lists pre-checked based on the chosen presets, allowing granular toggling across categories:
     - **VS Code Extensions:** Install via `code --install-extension <id> --force`.
     - **Python Environment:** Bootstrap `uv` if missing, create a virtual environment, and install selected packages via `uv pip install`.
     - **CLI Tools & Runtimes:** Download and extract portable archives (e.g., `git`, `gh`, `ripgrep`, `fzf`, `mingw`) into a user-writable directory and update the session `PATH`.
     - **Dotfiles & Configs:** Fetch and apply `settings.json`, `keybindings.json`, and `.gitconfig` from a specified repo or local template.
2. **Parallel Execution & Local Cache Support:**
   - Execute independent tasks concurrently (VS Code extension installs, Python package installs, and shallow `git clone --depth 1` repo pulls) with live per-task status indicators.
   - Support a `--cache-dir <path>` flag (e.g., for an external drive or persistent partition) that sets `UV_CACHE_DIR` and reuses cached archives/wheels to minimize download times.
3. **Credential Hygiene & Teardown (`--clean`):**
   - Configure Git to use memory-only credential caching (`git config --global credential.helper "cache --timeout=14400"`) so tokens are never written to disk in plaintext.
   - Add an optional encrypted secrets step (supporting `age` or AES-256 passphrase decryption) to unpack `.env` or SSH keys into the active workspace.
   - Implement a `--clean` subcommand/flag that wipes `.env` files, SSH keys, temporary tool directories, and clears Git credential caches before shutdown.
4. **Dry-Run Mode (`--dry-run`):**
   - Run the full interactive TUI selection flow, then print the exact shell commands and file operations that would execute without modifying the system.

### 3. Execution Instructions
1. Inspect the current directory and available toolchains first.
2. Propose a concise directory layout and implementation plan before generating files.
3. Scaffold modular Go packages (`internal/config`, `internal/tui`, `internal/installer`, `internal/cleaner`), unit tests for `manifest.yaml` parsing and dry-run command generation, a sample `manifest.yaml`, and a GitHub Actions workflow to build release binaries (`windows/amd64` and `linux/amd64`).
# labkit Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `labkit`, a single static Go binary with a TUI that provisions wipe-on-reboot lab laptops from a declarative manifest, replacing `setup.ps1`.

**Architecture:** `internal/config` parses and validates `manifest.yaml`. `internal/installer` turns manifest + selection + target OS into a pure list of `Action`s (each with `Desc` lines for dry-run and a `Do` func), and a dependency-aware scheduler runs them in parallel. `internal/tui` handles selection and live progress. `cmd/labkit` wires the flags, the interactive tail (`gh` login, secrets) and the summary.

**Tech Stack:** Go (latest stable), `charmbracelet/huh`, `charmbracelet/lipgloss`, `charmbracelet/bubbletea` + `charmbracelet/bubbles/spinner`, `gopkg.in/yaml.v3`, `filippo.io/age`, `golang.org/x/sys` (Windows registry / `user32`). No other third-party dependencies; JSONC handling is hand-written.

**Spec:** [docs/superpowers/specs/2026-12-12-labkit-tui-design.md](../specs/2026-12-12-labkit-tui-design.md)

## Global Constraints

- Module path `github.com/r2415/setting`. Binary name `labkit`.
- Builds with `CGO_ENABLED=0` for `windows/amd64` and `linux/amd64`.
- Non-admin only: no UAC, no writes outside the user profile.
- Install root `%LOCALAPPDATA%\labkit` / `~/.local/share/labkit`.
- `--dry-run` performs no writes and no downloads (fetching a `--config` URL is allowed).
- Flags: `--config <path|url>`, `--cache-dir <path>`, `--dry-run`, `--clean`, `--jobs N` (default `4`), `--version`; subcommand `mcp-run github --server <path>`.
- One failed task never aborts the run. Exit code `1` if anything failed, `130` if the user cancels the TUI, `0` otherwise.
- Never write tokens/keys in plaintext. The `age` passphrase is never stored.
- Git identity defaults: `r2415` / `pjs9785@korea.ac.kr` / `main` / autocrlf `true`. Credential helper `cache --timeout=14400`.
- Files PowerShell 5.1 must read (`env.ps1`) are written as UTF-8 **with BOM**. The username here contains Korean (`교육생-PC10`).
- Dev machine has no Go and is wiped on reboot. Task 0 installs portable Go into `%LOCALAPPDATA%\Programs\go` (from `https://go.dev/dl/?mode=json`, latest stable `windows-amd64` zip) and prepends `...\go\bin` to the session `PATH`. Every new shell session must re-prepend it.

## Review Focus

1. **Re-running in the same session is idempotent.** A tool dir containing `.labkit-version` equal to the version skips the download; an existing venv skips `uv venv`; an existing repo dest skips `git clone`; re-merging settings produces no duplicate changes. (Tests in Tasks 5 and 7.)
2. **Paths with spaces or Korean characters.** `FormatCommand` quoting, and `env.ps1` written with a BOM so `C:\Users\교육생-PC10\...` round-trips. (Tests in Tasks 4 and 6.)
3. **Interrupted download or sha256 mismatch.** Download to `<file>.part`, then rename. On mismatch, delete the file, fail the task, and leave the cache with no corrupted entry. (Task 5.)
4. **`settings.json` / `mcp_config.json` that is missing, 0-byte, JSONC, or invalid.** Merge works or backs up to `.bak`. (Task 3.)
5. **`--clean` / `--dry-run` with no state file, and the user cancelling the TUI.** No crash; cancel exits `130` with no changes. (Tasks 8 and 12.)

## Schema Refinements

- `dotfiles: {source: "", items: [...]}`.
- `settings.python_version: "3.13"`.
- Artifact `type` adds `system`: detect-only, no download (used for `git`/`vscode`/`mingw`/`agy` on Linux). If not detected, the task fails with `"install <id> with your package manager"`.
- `detect:` entries are command names, or directory paths (containing `/` or `{`) checked for existence.
- MCP: `mcp: [{id, always, server: {command, args, env, url}, windows: {...}, linux: {...}}]`. An OS-specific spec fully replaces `server`. Exactly one of `command` / `url` is required.
- Placeholders: `{HOME}`, `{LOCALAPPDATA}`, `{INSTALL_ROOT}`, `{WORKSPACE}`, `{VENV}`, `{VSCODE_USER}`, `{LABKIT_EXE}`, `{EXE}` (`.exe` on windows, empty on linux), and `{BIN:<toolID>}` (bin dir of the installed or detected tool). Manifest paths use `/`; plan output converts to `\` when target is `windows`.

---

### Task 0: Toolchain & Module Scaffold

**Files:**
- Create: `go.mod`, `go.sum`, `assets.go`, `manifest.yaml`, `dotfiles/.keep`
- Modify: `.gitignore`

**Interfaces:**
- Produces: `setting.DefaultManifest []byte`, `setting.Dotfiles embed.FS` (package `setting` at module root)

- [ ] **Step 1: Install portable Go into `%LOCALAPPDATA%\Programs\go`**

Query `https://go.dev/dl/?mode=json` for the latest stable `windows-amd64` zip, download and extract to `%LOCALAPPDATA%\Programs\go`, prepend `%LOCALAPPDATA%\Programs\go\bin` to `$env:Path`, and verify `go version` prints.

- [ ] **Step 2: Initialize module and fetch dependencies**

Run:
```powershell
go mod init github.com/r2415/setting
go get github.com/charmbracelet/huh github.com/charmbracelet/lipgloss github.com/charmbracelet/bubbletea github.com/charmbracelet/bubbles/spinner gopkg.in/yaml.v3 filippo.io/age golang.org/x/sys/windows
```

- [ ] **Step 3: Create `assets.go`, placeholder `manifest.yaml`, `dotfiles/.keep`, and update `.gitignore`**

In `assets.go` (package `setting`), embed `manifest.yaml` as `var DefaultManifest []byte` and `all:dotfiles` as `var Dotfiles embed.FS`. Put `version: 1` in `manifest.yaml` and create empty `dotfiles/.keep`. Append `/dist/` and `*.exe` to `.gitignore`.

- [ ] **Step 4: Verify build**

Run: `go build ./...` and `go version`
Expected: exit 0, Go version printed.

- [ ] **Step 5: Commit**

```powershell
git add -- go.mod go.sum assets.go manifest.yaml dotfiles/.keep .gitignore
git commit -m "chore: scaffold Go module and embedded assets"
```

---

### Task 1: Config Types, `Parse`, and `Validate`

**Files:**
- Create: `internal/config/manifest.go`, `internal/config/validate.go`, `internal/config/manifest_test.go`, `internal/config/testdata/valid.yaml`

**Interfaces:**
- Consumes: `gopkg.in/yaml.v3`
- Produces:
  - `Manifest{Version int; Settings Settings; Presets []Preset; Extensions []Extension; Python []PythonPkg; Tools []Tool; Dotfiles DotfilesSection; Repos []Repo; MCP []MCPServer; Secrets Secrets}`
  - `Settings{InstallRoot, Workspace, Venv, PythonVersion string; Git GitIdentity}`, `GitIdentity{Name, Email, DefaultBranch string; AutoCRLF bool}`
  - `Preset{ID, Name string; Select Selection}`, `Selection{Extensions, Python, Tools, Dotfiles, Repos, MCP []string}`
  - `Extension{ID string; Always bool}`, `PythonPkg{Name, IndexURL string; Always bool}`
  - `Tool{ID, Version string; Detect []string; Always bool; Windows, Linux *Artifact}`, `Artifact{Type, URL, SHA256, Bin string}`
  - `DotfilesSection{Source string; Items []Dotfile}`, `Dotfile{ID, Src, Dest, Strategy string; Always bool}`, `Repo{ID, URL, Dest string; Always bool}`
  - `MCPServer{ID string; Always bool; Server, Windows, Linux *MCPSpec}`, `MCPSpec{Command string; Args []string; Env map[string]string; URL string}`
  - `Secrets{Repo string; Files []SecretFile}`, `SecretFile{Src, Dest, Mode string}` (all `yaml` tags `snake_case`)
  - `Parse(data []byte) (*Manifest, error)`
  - `(m *Manifest) Validate(goos string) error`
  - `(m *Manifest) ArtifactFor(t Tool, goos string) *Artifact`
  - `(m *Manifest) MCPSpecFor(s MCPServer, goos string) *MCPSpec`

- [ ] **Step 1: Write failing tests in `internal/config/manifest_test.go` and `testdata/valid.yaml`**

Create `testdata/valid.yaml` with 2 presets (`ai`, `web`) and entries across all categories. Write:
- `TestParseValid`: asserts preset/tool/extension/python/dotfile/repo/mcp counts and one representative field each.
- `TestValidateUnknownPresetRef`: error contains `preset "ai" references unknown tool "nope"`.
- `TestValidateMissingOSArtifact`: tool missing `linux` fails `Validate("linux")` and passes `Validate("windows")`.
- `TestValidateDuplicateIDs`: duplicate tool/preset/mcp IDs fail.
- `TestValidateBadSHA`: requires 64 hex chars or `skip`; `skip` rejected unless `version == "latest"`.
- `TestValidateArtifactType`: rejects types outside `zip`, `tar.gz`, `script`, `system`.
- `TestValidateMCPExactlyOne`: requires `command` XOR `url` on resolved `MCPSpec`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/config/ -run "TestParse|TestValidate" -v`
Expected: FAIL (package/symbols undefined).

- [ ] **Step 3: Implement `manifest.go` and `validate.go`**

Define all structs with `snake_case` yaml tags. Implement `Parse`, `ArtifactFor`, `MCPSpecFor`, and `Validate(goos string) error` returning `errors.Join` of every validation error.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/config/ -run "TestParse|TestValidate" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/config/
git commit -m "feat(config): add manifest structs, parser, and validator"
```

---

### Task 2: Config `Load`, `Vars`, and Selection Logic

**Files:**
- Create: `internal/config/load.go`, `internal/config/vars.go`, `internal/config/select.go`, `internal/config/load_test.go`

**Interfaces:**
- Consumes: `Manifest`, `Selection`, `Parse`
- Produces:
  - `Load(src string, embedded []byte, fetch func(url string) ([]byte, error)) (*Manifest, error)`
  - `type Vars map[string]string`
  - `Expand(s string, v Vars) (string, error)`
  - `DefaultVars(goos string, getenv func(string) string, m *Manifest, labkitExe string) Vars`
  - `(m *Manifest) Defaults(presetIDs []string) Selection`
  - `(m *Manifest) Resolve(sel Selection) Selection`

- [ ] **Step 1: Write failing tests in `internal/config/load_test.go`**

- `TestLoadEmbedded`, `TestLoadPath`, `TestLoadURL` (stub `fetch`).
- `TestExpand`: substitutes `{HOME}`, `{BIN:node}` from `Vars`; unknown `{NOPE}` returns an error.
- `TestDefaultsUnion`: `Defaults([]string{"ai", "web"})` returns union excluding `always` items, deduped, in manifest order.
- `TestResolveAddsAlways`: `Resolve(sel)` adds all `always` items, deduped, in manifest order.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/config/ -run "TestLoad|TestExpand|TestDefaults|TestResolve" -v`
Expected: FAIL.

- [ ] **Step 3: Implement `load.go`, `vars.go`, and `select.go`**

`Load`: `""` -> `embedded`, `http://`/`https://` -> `fetch`, else `os.ReadFile`, then `Parse`. `DefaultVars` populates `{HOME}`, `{LOCALAPPDATA}`, `{INSTALL_ROOT}`, `{WORKSPACE}`, `{VENV}`, `{VSCODE_USER}`, `{LABKIT_EXE}`, `{EXE}` using `m.Settings` (expanding nested placeholders).

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/config/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/config/
git commit -m "feat(config): add manifest loader, placeholder expansion, and preset selection"
```

---

### Task 3: JSONC Stripping and Merges

**Files:**
- Create: `internal/jsonc/jsonc.go`, `internal/jsonc/merge.go`, `internal/jsonc/jsonc_test.go`

**Interfaces:**
- Produces:
  - `Strip(b []byte) []byte`
  - `MergeMissing(existing []byte, defaults map[string]any) (out []byte, invalid bool, err error)`
  - `MergeMCP(existing []byte, servers map[string]any) (out []byte, invalid bool, err error)`
  - `RemoveMCP(existing []byte, ids []string) ([]byte, error)`

- [ ] **Step 1: Write failing tests in `internal/jsonc/jsonc_test.go`**

- `TestStripCommentsKeepsURLsInStrings`: `"http://x"` inside string preserved while `//` and `/* */` outside strings are removed.
- `TestStripTrailingComma`: trailing commas before `}` or `]` removed.
- `TestMergeMissingPreservesUserValue`: existing `editor.tabSize: 4` stays `4`; missing defaults added.
- `TestMergeMissingEmptyFile`: empty or whitespace-only input treated as `{}`.
- `TestMergeMissingInvalid`: invalid JSON returns `invalid=true` and `out` containing `defaults` only.
- `TestMergeMCPZeroByte`: 0-byte `mcp_config.json` produces valid `{"mcpServers": {...}}` (Review Focus #4).
- `TestMergeMCPPreservesForeign`: keeps non-labkit server IDs and top-level keys.
- `TestMergeMCPReplacesOwn`: updates existing labkit server IDs.
- `TestRemoveMCP`: removes only listed IDs from `mcpServers`, preserves foreign entries.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/jsonc/ -v`
Expected: FAIL.

- [ ] **Step 3: Implement `jsonc.go` and `merge.go`**

Port the string-aware comment/trailing-comma stripping from `setup.ps1` `ConvertFrom-JsonLenient`. Format JSON with 2-space indent, trailing `\n`, UTF-8 without BOM.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/jsonc/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/jsonc/
git commit -m "feat(jsonc): add JSONC stripper and settings/MCP merge helpers"
```

---

### Task 4: Installer Core (`Action`, `FormatCommand`, Scheduler)

**Files:**
- Create: `internal/installer/action.go`, `internal/installer/format.go`, `internal/installer/scheduler.go`, `internal/installer/scheduler_test.go`

**Interfaces:**
- Produces:
  - `Action{ID string; Needs []string; Desc []string; Do func(ctx context.Context, env *Env) error}`
  - `Env{Runner Runner; Fetcher Fetcher; GOOS string; Log func(id, msg string)}`
  - `Runner interface{ Run(ctx context.Context, name string, args []string, opts RunOpts) (string, error) }`
  - `RunOpts{Dir string; Env []string; Stdin io.Reader; Stdout, Stderr io.Writer}`
  - `ExecRunner`
  - `FormatCommand(goos, name string, args ...string) string`
  - `Status` (`Pending`, `Running`, `Done`, `Failed`, `Skipped`), `Event{ID string; Status Status; Msg string}`, `Result{Failed, Skipped []string}`
  - `CheckGraph(actions []Action) error`
  - `Execute(ctx context.Context, actions []Action, env *Env, jobs int, events chan<- Event) Result`

- [ ] **Step 1: Write failing tests in `internal/installer/scheduler_test.go`**

- `TestFormatCommandWindows`: formats `git config --global --replace-all credential.helper ''` and `git config --global --add credential.helper 'cache --timeout=14400'`; plain backslash paths stay unquoted.
- `TestFormatCommandKoreanSpacePath`: `C:\Users\교육생-PC10\My Work` gets single-quoted (Review Focus #2).
- `TestFormatCommandLinux`: inner `'` becomes `'\''`.
- `TestExecuteRespectsNeeds`: records execution order across dependency edges.
- `TestExecuteParallelLimit`: asserts peak concurrent running count `<= jobs`.
- `TestExecuteFailureSkipsDependents`: failing A marks B (needs A) and C (needs B) as `Skipped` while independent D finishes `Done`.
- `TestCheckGraphCycle`: cycle or unknown `Needs` returns an error.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/installer/ -run "TestFormatCommand|TestExecute|TestCheckGraph" -v`
Expected: FAIL.

- [ ] **Step 3: Implement `action.go`, `format.go`, and `scheduler.go`**

`FormatCommand`: single-quote an arg if empty or containing whitespace or `'"$;&|<>()\`*?[]{}#` (escape `'` as `''` on windows, `'\''` on linux). `Execute` runs ready actions up to `jobs` goroutines, propagates failures to transitive dependents as `Skipped`, emits `Event`s, and closes `events` before returning `Result`.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/installer/ -run "TestFormatCommand|TestExecute|TestCheckGraph" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/installer/action.go internal/installer/format.go internal/installer/scheduler.go internal/installer/scheduler_test.go
git commit -m "feat(installer): add Action model, command formatter, and DAG scheduler"
```

---

### Task 5: Downloads, Cache, and Archive Extraction

**Files:**
- Create: `internal/installer/download.go`, `internal/installer/extract.go`, `internal/installer/download_test.go`

**Interfaces:**
- Consumes: `config.Artifact`, `Env`
- Produces:
  - `Fetcher interface{ Fetch(ctx context.Context, url, dst string) error }`
  - `HTTPFetcher{Version string}`
  - `EnsureArchive(ctx context.Context, f Fetcher, a config.Artifact, toolID, version, goos, cacheDir, tmpDir string) (string, error)`
  - `Extract(archive, kind, dest string) error`
  - `InstallTool(ctx context.Context, env *Env, a config.Artifact, toolID, version, cacheDir, tmpDir, dest string) error`

- [ ] **Step 1: Write failing tests in `internal/installer/download_test.go`**

Use `net/http/httptest` servers:
- `TestEnsureArchiveCacheHit`: second call hits server `0` times when cached sha matches.
- `TestEnsureArchiveSHAMismatchCleansUp`: wrong sha deletes archive/part and returns error (Review Focus #3).
- `TestFetchPartialNotLeft`: server closes connection mid-body -> neither final file nor valid cache entry left (Review Focus #3).
- `TestExtractZipSlipRejected`: zip entry `../../evil` fails with error and writes nothing outside `dest`.
- `TestExtractTarGz`: extracts nested `.tar.gz` cleanly.
- `TestInstallToolIdempotent`: second call with matching `.labkit-version` skips extraction (Review Focus #1).

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/installer/ -run "TestEnsureArchive|TestFetchPartial|TestExtract|TestInstallTool" -v`
Expected: FAIL.

- [ ] **Step 3: Implement `download.go` and `extract.go`**

`HTTPFetcher` sets `User-Agent: labkit/<Version>`, writes to `dst + ".part"`, verifies `Content-Length` if provided, and renames atomically. `EnsureArchive` places cached files at `<cacheDir>/archives/<id>-<version>-<os>.<ext>`. `InstallTool` checks `dest/.labkit-version` first, removes stale `dest`, calls `Extract`, and writes `.labkit-version`.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/installer/ -run "TestEnsureArchive|TestFetchPartial|TestExtract|TestInstallTool" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/installer/download.go internal/installer/extract.go internal/installer/download_test.go
git commit -m "feat(installer): add cached downloader, sha256 check, and safe archive extractor"
```

---

### Task 6: PATH and Environment Files

**Files:**
- Create: `internal/installer/path.go`, `internal/installer/path_windows.go`, `internal/installer/path_other.go`, `internal/installer/envfile.go`, `internal/installer/path_test.go`

**Interfaces:**
- Consumes: `golang.org/x/sys/windows` (in `path_windows.go`)
- Produces:
  - `UpdatePathString(pathStr, target string, prepend bool, sep string) (string, bool)`
  - `RemovePathUnder(pathStr, root, sep string) string`
  - `SetUserPath(dirs []string) error`
  - `RenderEnvPS1(dirs []string, vars map[string]string) []byte`
  - `RenderEnvSh(dirs []string, vars map[string]string) []byte`

- [ ] **Step 1: Write failing tests in `internal/installer/path_test.go`**

- `TestUpdatePathPrependBeforeWindowsApps`: moves or inserts target ahead of `...\Microsoft\WindowsApps`.
- `TestUpdatePathNoChange`: returns `("", false)` when already present in right position.
- `TestUpdatePathDriveRoot`: preserves `C:\` trailing slash.
- `TestRemovePathUnder`: removes only entries rooted under `install_root`.
- `TestRenderEnvPS1HasBOMAndKorean`: starts with UTF-8 BOM (`0xEF, 0xBB, 0xBF`), includes `C:\Users\교육생-PC10\...` and `$env:UV_CACHE_DIR` (Review Focus #2).
- `TestRenderEnvSh`: valid POSIX `export PATH=...` and `export UV_CACHE_DIR=...`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/installer/ -run "TestUpdatePath|TestRemovePath|TestRenderEnv" -v`
Expected: FAIL.

- [ ] **Step 3: Implement `path.go`, `path_windows.go`, `path_other.go`, `envfile.go`**

Port `Update-PathString` from `setup.ps1`. `SetUserPath` writes `HKCU\Environment` `Path` preserving `REG_EXPAND_SZ`, broadcasts `WM_SETTINGCHANGE` (`"Environment"`) via `SendMessageTimeout`, and updates `os.Setenv("PATH", ...)`.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/installer/ -run "TestUpdatePath|TestRemovePath|TestRenderEnv" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/installer/path.go internal/installer/path_windows.go internal/installer/path_other.go internal/installer/envfile.go internal/installer/path_test.go
git commit -m "feat(installer): add PATH management and env.ps1/env.sh writers"
```

---

### Task 7: `Detect` and `BuildPlan` Part A (Tools, PATH, Git, Python, Extensions)

**Files:**
- Create: `internal/installer/detect.go`, `internal/installer/plan.go`, `internal/installer/plan_test.go`, `internal/installer/testdata/manifest.yaml`, `internal/installer/testdata/plan_windows.golden`, `internal/installer/testdata/plan_linux.golden`

**Interfaces:**
- Consumes: `config.Manifest`, `config.Selection`, `config.Vars`, `config.Expand`, `Action`, `FormatCommand`, `InstallTool`, `SetUserPath`, `RenderEnvPS1`, `RenderEnvSh`
- Produces:
  - `Target{GOOS string; Vars config.Vars; CacheDir string; Detected map[string]string}`
  - `Detect(m *config.Manifest, sel config.Selection, goos string, vars config.Vars, lookPath func(string) (string, error), isDir func(string) bool) map[string]string`
  - `BuildPlan(m *config.Manifest, sel config.Selection, t Target) ([]Action, error)`

- [ ] **Step 1: Write failing tests and golden fixtures**

Create `testdata/manifest.yaml` and golden helper flag `-update` (fixed vars: Windows `HOME=C:/Users/u`, `LOCALAPPDATA=C:/Users/u/AppData/Local`, `INSTALL_ROOT={LOCALAPPDATA}/labkit`; Linux `HOME=/home/u`). Write:
- `TestBuildPlanWindowsGolden` & `TestBuildPlanLinuxGolden`
- `TestDetectReusesImageVSCode`: `isDir` true for `{LOCALAPPDATA}/Programs/Microsoft VS Code/bin` -> `tool:vscode` Desc starts with `reuse`.
- `TestPythonGroupsByIndex`: `torch` in separate `python:pkgs:<n>` action with `--index-url https://download.pytorch.org/whl/cpu`.
- `TestVenvSkipIfExists`: `python:venv` `Do` skips `uv venv` when `<VENV>/pyvenv.cfg` already exists (Review Focus #1).

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/installer/ -run "TestBuildPlan|TestDetect|TestPythonGroups|TestVenvSkip" -v`
Expected: FAIL.

- [ ] **Step 3: Implement `detect.go` and `plan.go`**

Populate `Vars["BIN:<id>"]` for every selected tool. Generate actions:
- `tool:<id>` (`reuse` / `download` / `script` / `system`)
- `path` (needs all `tool:*`; updates PATH and writes `env.ps1`/`env.sh`)
- `git:config` (needs `path`; runs the 6 git commands: `user.name`, `user.email`, `init.defaultBranch`, `core.autocrlf`, `--replace-all credential.helper ''`, `--add credential.helper 'cache --timeout=14400'`)
- `python:venv` (needs `path`; `uv venv --python <ver> <VENV>`, skipped if `pyvenv.cfg` exists)
- `python:pkgs:default` / `python:pkgs:<n>` (needs `python:venv`; passes `UV_CACHE_DIR` when `CacheDir != ""`)
- `vscode:extensions` (needs `path`; single `code --install-extension ... --force` invocation)

Generate `.golden` files with `-update` and review their exact text.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/installer/ -run "TestBuildPlan|TestDetect|TestPythonGroups|TestVenvSkip" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/installer/detect.go internal/installer/plan.go internal/installer/plan_test.go internal/installer/testdata/
git commit -m "feat(installer): add tool detection and core BuildPlan actions"
```

---

### Task 8: `BuildPlan` Part B (Dotfiles, Repos, MCP, Superpowers), `state`, and `cleaner`

**Files:**
- Create: `internal/installer/plan_extra.go`, `internal/state/state.go`, `internal/state/state_test.go`, `internal/cleaner/cleaner.go`, `internal/cleaner/cleaner_test.go`
- Modify: `internal/installer/plan.go`, `internal/installer/plan_test.go`

**Interfaces:**
- Consumes: `setting.Dotfiles`, `jsonc.MergeMissing`, `jsonc.MergeMCP`, `jsonc.RemoveMCP`, `installer.Target`, `installer.Action`, `installer.RemovePathUnder`
- Produces:
  - `state.State{PlacedFiles, MCPIDs, PathEntries []string}`, `state.Load(path string) (State, error)`, `(s State) Save(path string) error`, `state.Path(installRoot string) string`
  - `cleaner.BuildCleanPlan(st state.State, t installer.Target) []installer.Action`
  - Extra actions in `BuildPlan`: `dotfile:<id>`, `repo:<id>`, `mcp:config`, `agy:superpowers`

- [ ] **Step 1: Write failing tests**

- In `plan_test.go`: `TestPlanDotfileGitInclude`, `TestPlanMCPDescJSON` (contains `"url": "https://mcp.context7.com/mcp"` and `mcp-run` args), `TestPlanRepoSkipExisting` (Review Focus #1), `TestPlanAgySuperpowersFallback`.
- In `state_test.go`: `TestStateMissingFile` (returns zero `State`, `nil` error), `TestStateSaveLoadRoundTrip`.
- In `cleaner_test.go`: `TestCleanPlanNoState` (still includes `<INSTALL_ROOT>/tools` and `<INSTALL_ROOT>/tmp` removal, `git credential-cache exit`, `gh auth logout --hostname github.com`, and no crash — Review Focus #5), `TestCleanPlanNeverTouchesCache` (never deletes `--cache-dir` or `labkit` binary).

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/installer/ ./internal/state/ ./internal/cleaner/ -run "TestPlanDotfile|TestPlanMCP|TestPlanRepo|TestPlanAgy|TestState|TestCleanPlan" -v`
Expected: FAIL.

- [ ] **Step 3: Implement `plan_extra.go`, `state.go`, and `cleaner.go`**

Wire `dotfile:<id>` (`merge-json`, `copy`, `git-include`), `repo:<id>` (`git clone --depth 1`, skip if dest exists), `mcp:config` (`jsonc.MergeMCP` into `~/.gemini/config/mcp_config.json`, invalid -> `.bak`), and `agy:superpowers` (needs `tool:agy`; `agy plugin install superpowers` with fallback `git clone`). Implement `state` JSON persistence and `cleaner.BuildCleanPlan` (removes placed files, `<INSTALL_ROOT>/tools`, `<INSTALL_ROOT>/tmp`, labkit PATH entries, labkit MCP IDs, and clears git/gh credentials). Update `testdata/plan_*.golden` if needed.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/installer/ ./internal/state/ ./internal/cleaner/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/installer/ internal/state/ internal/cleaner/
git commit -m "feat(installer,state,cleaner): add dotfiles, repos, MCP merge, state, and --clean"
```

---

### Task 9: Encrypted Secrets (`internal/secrets`)

**Files:**
- Create: `internal/secrets/secrets.go`, `internal/secrets/secrets_test.go`

**Interfaces:**
- Consumes: `filippo.io/age`, `config.SecretFile`, `config.Vars`, `config.Expand`, `installer.Runner`
- Produces:
  - `Decrypt(r io.Reader, passphrase string) ([]byte, error)`
  - `Place(srcDir string, files []config.SecretFile, vars config.Vars, goos, passphrase string, r installer.Runner) ([]string, error)`
  - `Restrict(path, goos string, r installer.Runner) error`
  - `Fetch(ctx context.Context, r installer.Runner, repo, tmp string) error`

- [ ] **Step 1: Write failing tests in `internal/secrets/secrets_test.go`**

- `TestDecryptRoundTrip`: encrypt with `age.NewScryptRecipient` in test, then `Decrypt`.
- `TestDecryptWrongPassphrase`: returns error.
- `TestPlaceCopiesPlainAndDecryptsAge`: handles `.age` and plain files into temp destinations; strips `.age` suffix only if dest omits it; returns placed paths.
- `TestRestrictWindowsCommand`: stub `Runner` records `icacls <path> /inheritance:r /grant:r <USERNAME>:F`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/secrets/ -v`
Expected: FAIL.

- [ ] **Step 3: Implement `internal/secrets/secrets.go`**

Implement `Decrypt` (`age.NewScryptIdentity`), `Place`, `Restrict` (`icacls` on windows, `os.Chmod(path, 0600)` on linux), and `Fetch` (`gh repo clone <repo> <tmp> -- --depth 1`).

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/secrets/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/secrets/
git commit -m "feat(secrets): add age passphrase decryption, placement, and ACL restriction"
```

---

### Task 10: `mcp-run` Subcommand Launcher

**Files:**
- Create: `internal/installer/mcprun.go`, `internal/installer/mcprun_test.go`

**Interfaces:**
- Consumes: `Runner`
- Produces:
  - `RunGitHubMCP(ctx context.Context, r Runner, serverPath string, stdin io.Reader, stdout, stderr io.Writer) error`

- [ ] **Step 1: Write failing tests in `internal/installer/mcprun_test.go`**

- `TestMCPRunInjectsToken`: stub `Runner` returns `"ghp_secret123\n"` for `gh auth token`; asserts child receives `GITHUB_PERSONAL_ACCESS_TOKEN=ghp_secret123` in `Env`, arg `stdio` only, and token never appears in `args`.
- `TestMCPRunNotLoggedIn`: empty output or error from `gh auth token` returns error containing `"gh is not logged in; run: gh auth login"`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/installer/ -run "TestMCPRun" -v`
Expected: FAIL.

- [ ] **Step 3: Implement `internal/installer/mcprun.go`**

Run `gh auth token`, trim whitespace, fail clearly if empty/error, then run `serverPath stdio` with `os.Environ()` + `GITHUB_PERSONAL_ACCESS_TOKEN=<token>` and pass `stdin`/`stdout`/`stderr` through.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/installer/ -run "TestMCPRun" -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/installer/mcprun.go internal/installer/mcprun_test.go
git commit -m "feat(installer): add mcp-run GitHub token injector"
```

---

### Task 11: Interactive TUI (`internal/tui`)

**Files:**
- Create: `internal/tui/groups.go`, `internal/tui/forms.go`, `internal/tui/progress.go`, `internal/tui/tui_test.go`

**Interfaces:**
- Consumes: `config.Manifest`, `config.Selection`, `installer.Action`, `installer.Event`, `charmbracelet/huh`, `charmbracelet/lipgloss`, `charmbracelet/bubbletea`, `charmbracelet/bubbles/spinner`
- Produces:
  - `ErrCancelled`
  - `Item{Key, Label string; Selected bool}`, `Group{Title, Category string; Items []Item}`
  - `BuildGroups(m *config.Manifest, defaults config.Selection) []Group`
  - `SelectPresets(m *config.Manifest) ([]string, error)`
  - `SelectItems(m *config.Manifest, groups []Group) (config.Selection, error)`
  - `PromptConfirm(title string) (bool, error)`
  - `PromptPassphrase(title string) (string, error)`
  - `NewProgressModel(actions []installer.Action, events <-chan installer.Event) tea.Model`

- [ ] **Step 1: Write failing tests in `internal/tui/tui_test.go`**

- `TestBuildGroupsExcludesAlways`: `always` items absent; empty groups omitted.
- `TestBuildGroupsPreselects`: items in `defaults` have `Selected == true`.
- `TestProgressViewAfterEvents`: feed `Event` messages into `Update` -> `View()` contains `✓ tool:gh` and `✗ tool:fzf`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/tui/ -v`
Expected: FAIL.

- [ ] **Step 3: Implement `groups.go`, `forms.go`, and `progress.go`**

`SelectPresets` and `SelectItems` use `huh.NewMultiSelect` with a footer note listing always-installed items and map `huh.ErrUserAborted` -> `ErrCancelled`. `NewProgressModel` listens to `events` via `tea.Cmd`, displays spinner/icons (`✓`, `✗ <msg>`, `– skipped`), and quits when `events` closes.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test ./internal/tui/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- internal/tui/
git commit -m "feat(tui): add preset/item forms and live progress view"
```

---

### Task 12: CLI Wiring (`cmd/labkit`), Summary, Real `manifest.yaml`, and Dotfiles

**Files:**
- Create: `cmd/labkit/main.go`, `cmd/labkit/run.go`, `cmd/labkit/run_test.go`, `internal/installer/summary.go`, `dotfiles/vscode/settings.json`, `dotfiles/vscode/keybindings.json`, `dotfiles/gitconfig`
- Modify: `manifest.yaml` (replace placeholder with full catalog)

**Interfaces:**
- Consumes: `setting.DefaultManifest`, `config`, `tui`, `installer`, `cleaner`, `state`, `secrets`
- Produces:
  - `Deps` struct and `run(ctx context.Context, args []string, deps Deps) int`
  - `installer.Check`, `installer.Row`, `installer.Summarize(ctx context.Context, r Runner, checks []Check) []Row`
  - Full embedded `manifest.yaml` + `dotfiles/*`

- [ ] **Step 1: Write failing tests in `cmd/labkit/run_test.go`**

- `TestEmbeddedManifestValidBothOS`: `setting.DefaultManifest` parses and validates for both `windows` and `linux`.
- `TestDryRunWritesNothing`: `--dry-run` with temp `HOME`/`LOCALAPPDATA` and stub TUI returning `["ai"]` exits `0`, leaves temp dirs empty, never calls `Fetcher`, and stdout contains `uv venv --python 3.13`.
- `TestCancelExits130`: `tui.ErrCancelled` exits `130` with no writes (Review Focus #5).
- `TestCleanDryRunNoState`: `--clean --dry-run` with missing `state.json` exits `0` (Review Focus #5).
- `TestBadConfigExits2`: invalid manifest exits `2`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./cmd/labkit/ -v`
Expected: FAIL.

- [ ] **Step 3: Populate real `manifest.yaml`, `dotfiles/*`, `summary.go`, `run.go`, and `main.go`**

- Look up pinned latest-stable versions, official URLs, and SHA-256 checksums for: `git` (MinGit on Windows, `system` on Linux), `gh`, `uv`, `node` LTS (`.tar.gz` on Linux), `github-mcp-server`, `vscode` (`latest`/`skip` on Windows, `system` on Linux), `agy` (`script` `https://antigravity.google/cli/install.ps1` on Windows, `system` on Linux), `ripgrep`, `fzf`, `mingw` (winlibs zip on Windows, `system` on Linux).
- Include presets `ai`, `cpp`, `web`, the 6 always-on VS Code extensions, `settings.json` keys (`files.autoSave: afterDelay`, `files.autoSaveDelay: 1000`, `editor.formatOnSave: true`, `editor.tabSize: 2`, `terminal.integrated.defaultProfile.windows: PowerShell`), and the 4 MCP servers (`github`, `context7`, `microsoft-learn`, `playwright`).
- Implement `run` handling flags (`--config`, `--cache-dir`, `--dry-run`, `--clean`, `--jobs` default `4`, `--version`) and `mcp-run github --server <path>`, saving `state.json`, printing `Summarize` table, and running the interactive tail (`gh` login -> secrets passphrase prompt -> `agy` + dot-source hint unless `LABKIT_BOOTSTRAP=1`).

- [ ] **Step 4: Run all Go tests to verify pass**

Run: `go test ./... -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add -- cmd/labkit/ internal/installer/summary.go manifest.yaml dotfiles/
git commit -m "feat(cli): wire labkit CLI, real manifest catalog, and dotfiles"
```

---

### Task 13: Bootstrap Scripts, Docs, Verify Script, and GitHub Actions

**Files:**
- Create: `bootstrap.ps1`, `bootstrap.sh`, `.github/workflows/release.yml`
- Modify: `setup.ps1`, `publish.ps1`, `README.md`, `tests/Verify-Setup.ps1`

- [ ] **Step 1: Create `bootstrap.ps1`, `bootstrap.sh`, and forwarder `setup.ps1`**

- `bootstrap.ps1`: set TLS 1.2, download `labkit-windows-amd64.exe` from `releases/latest/download` to `%LOCALAPPDATA%\labkit\bin\labkit.exe` (reusing/populating `$env:LABKIT_CACHE_DIR\labkit-windows-amd64.exe`), set `LABKIT_BOOTSTRAP=1`, run with `$env:LABKIT_ARGS` split on spaces, dot-source `%LOCALAPPDATA%\labkit\env.ps1` if present, exit with `$LASTEXITCODE`.
- `bootstrap.sh`: Linux equivalent printing `source ~/.local/share/labkit/env.sh`.
- `setup.ps1`: forward to local `bootstrap.ps1` if adjacent, otherwise `irm https://raw.githubusercontent.com/r2415/setting/main/bootstrap.ps1 | iex`.

- [ ] **Step 2: Update `publish.ps1`, `README.md`, and `tests/Verify-Setup.ps1`**

- `publish.ps1`: add `[string]$Tag`, push tag after `git push`, update printed one-liner to `bootstrap.ps1`.
- `README.md`: rewrite in Korean for `labkit` (one-liner, flags, presets, `--cache-dir`, `--clean`, `r2415/secrets` layout, MCP).
- `tests/Verify-Setup.ps1`: keep PATH/command checks; add checks that `labkit.exe` exists, `env.ps1` exists, and `mcp_config.json` contains `github` and `context7`.

- [ ] **Step 3: Create `.github/workflows/release.yml`**

- On `push`/`pull_request`: `go vet ./...` and `go test ./...` on `ubuntu-latest` and `windows-latest`.
- On tag `v*`: build `windows/amd64` and `linux/amd64` (`CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${{ github.ref_name }}"`), attach `dist/labkit-windows-amd64.exe` and `dist/labkit-linux-amd64` via `softprops/action-gh-release@v2` (`permissions: contents: write`).

- [ ] **Step 4: Verify script syntax and full Go suite**

Run:
```powershell
powershell -NoProfile -Command "[ScriptBlock]::Create((Get-Content -Raw bootstrap.ps1)) | Out-Null; [ScriptBlock]::Create((Get-Content -Raw setup.ps1)) | Out-Null"
go vet ./...
go test ./...
```
Expected: exit 0 for all commands.

- [ ] **Step 5: Commit**

```powershell
git add -- bootstrap.ps1 bootstrap.sh setup.ps1 publish.ps1 README.md tests/Verify-Setup.ps1 .github/workflows/release.yml
git commit -m "chore: add bootstrap scripts, CI release workflow, and updated docs"
```

---

### Task 14: End-to-End Verification on This Laptop

**Files:** none (verification only)

- [ ] **Step 1: Build local binary**

Run: `go build -o dist\labkit.exe .\cmd\labkit`
Expected: `dist\labkit.exe` created.

- [ ] **Step 2: Dry-run check**

Run `.\dist\labkit.exe --dry-run` and select AI preset.
Expected: full plan + interactive-tail printed; `%LOCALAPPDATA%\labkit` does not exist.

- [ ] **Step 3: Live cached run and PATH check**

Run `.\dist\labkit.exe --cache-dir $env:TEMP\labkit-cache`. Then run `. $env:LOCALAPPDATA\labkit\env.ps1` and `uv --version`.
Expected: tasks succeed, summary prints versions, `uv --version` works in the same terminal.

- [ ] **Step 4: Re-run idempotency and verify script**

Re-run `.\dist\labkit.exe --cache-dir $env:TEMP\labkit-cache` and `powershell -NoProfile -ExecutionPolicy Bypass -File .\tests\Verify-Setup.ps1`.
Expected: cached tools skipped/reused faster; all verify checks pass.

- [ ] **Step 5: Clean dry-run and live clean**

Run `.\dist\labkit.exe --clean --dry-run`, then `.\dist\labkit.exe --clean`.
Expected: placed files, `%LOCALAPPDATA%\labkit\tools`, labkit PATH entries, and labkit MCP IDs removed; `$env:TEMP\labkit-cache` preserved.

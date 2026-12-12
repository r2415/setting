# 초기화 노트북용 대화형 코딩 환경 프로비저닝 CLI/TUI (`labkit`)

전원을 끌 때마다 C 드라이브가 초기화되는 윈도우 노트북(및 Linux/WSL 보조 환경)에서, PowerShell **한 줄**로 나만의 코딩 환경을 대화형으로 선택·병렬 설치하고, 종료 전 안전하게 정리하는 단일 정적 Go 바이너리(`labkit`)입니다.

---

## 재부팅 후 한 줄 실행

PowerShell에서 아래 명령어를 실행하면 최신 릴리스 바이너리를 내려받아 TUI를 띄우고, 종료 시 현재 터미널 `PATH`까지 즉시 반영합니다.

```powershell
irm https://raw.githubusercontent.com/r2415/setting/main/bootstrap.ps1 | iex
```

기존 `setup.ps1` 주소도 `bootstrap.ps1`으로 자동 연결됩니다.

Linux / WSL 환경:

```bash
curl -fsSL https://raw.githubusercontent.com/r2415/setting/main/bootstrap.sh | bash
```

---

## 주요 기능

1. **2단계 체크박스 선택 (프리셋 + 세부 조정)**
   - **1단계(프리셋)**: `AI / Deep Learning`, `C++ Algorithm`, `Full-Stack Web` 중 오늘 필요한 작업 스택을 선택합니다.
   - **2단계(세부 항목)**: 선택한 프리셋 기준으로 미리 체크된 목록(VS Code 확장, Python 패키지, CLI 도구, Dotfiles, Git 저장소, Antigravity MCP 서버)을 필요에 맞게 토글합니다.
   - **상시 설치 항목(항상 적용)**: `git`, `gh`, `uv`, `node` LTS, `github-mcp-server`, VS Code(기본 이미지 재활용 우선), Python 3.13(`uv` 관리), Antigravity(`agy`) + `superpowers`, Git 전역 설정(`r2415`), VS Code 기본 `settings.json` 및 6종 확장, `github`/`context7` MCP 서버.
2. **병렬 실행 및 로컬 캐시 (`--cache-dir`)**
   - 의존성 그래프(`Needs`)를 만족하는 작업을 `--jobs`(기본 `4`) 단위로 병렬 실행하며 실시간 스피너/상태를 표시합니다.
   - `--cache-dir <경로>` 지정 시 아카이브(`archives/`)와 Python 휠 캐시(`UV_CACHE_DIR=<경로>/uv`)를 재사용합니다.
3. **Antigravity MCP 서버 자동 구성 & 토큰 위생**
   - `~/.gemini/config/mcp_config.json`에 기존 서버 설정을 보존하며 `github`, `context7`, `microsoft-learn`(C++ 프리셋), `playwright`(Web 프리셋) 항목을 병합합니다.
   - `github` MCP 서버는 평문 토큰을 설정 파일에 적지 않고, `labkit mcp-run github --server ...` 런처가 실행 시점에 `gh auth token`으로 토큰을 읽어 자식 프로세스 환경변수로만 전달합니다.
4. **자격 증명·암호화 비밀 파일 & 종료 전 정리 (`--clean`)**
   - Git 자격 증명은 디스크에 평문 저장하지 않고 메모리 캐시(`cache --timeout=14400`)로 설정합니다.
   - `gh auth login` 후 비공개 저장소 `r2415/secrets`의 `.age` 파일을 패스프레이즈로 복호화해 `.env`, `~/.ssh/id_ed25519` 등으로 배치합니다.
   - `--clean` 실행 시 배치된 비밀 파일, `tools`/`tmp` 디렉터리, `labkit` 사용자 `PATH` 항목, `mcp_config.json` 항목, Git/GitHub 인증 캐시를 안전하게 제거합니다(`--cache-dir` 내용은 보존).

---

## CLI 플래그 및 부트스트랩 환경변수

```powershell
labkit [--config <path|url>] [--cache-dir <path>] [--dry-run] [--clean] [--jobs N] [--version]
```

- `--config <path|url>`: 내장 `manifest.yaml` 대신 외부 설정 파일/URL 사용
- `--cache-dir <path>`: USB/외장 드라이브 등 영속 캐시 경로 지정
- `--dry-run`: TUI 선택 후 실행될 정확한 명령과 파일 작업만 출력 (시스템 변경/다운로드 없음)
- `--clean`: 종료 전 비밀 파일, 임시 도구, `PATH`, MCP 항목 및 Git/gh 세션 정리 (`--dry-run` 동시 지원)
- `--jobs N`: 최대 동시 작업 수 (기본 `4`)

`irm ... | iex` 사용 시 인자를 넘기려면 환경변수를 지정하세요:

```powershell
$env:LABKIT_CACHE_DIR = "D:\labkit-cache"
$env:LABKIT_ARGS = "--cache-dir D:\labkit-cache --jobs 6"
irm https://raw.githubusercontent.com/r2415/setting/main/bootstrap.ps1 | iex
```

---

## 비공개 비밀 저장소 (`r2415/secrets`) 구조

`manifest.yaml`의 `secrets:` 기본 기대 구조:

- `.env.age` -> `{WORKSPACE}/.env` (`age -p` 패스프레이즈 암호화)
- `id_ed25519.age` -> `{HOME}/.ssh/id_ed25519` (`age -p` 패스프레이즈 암호화, 소유자 전용 ACL/0600 적용)

---

## 개발·배포 및 검증

- 전체 테스트 실행:
  ```powershell
  go vet ./...
  go test ./...
  ```
- 설치 후 검증 스크립트:
  ```powershell
  powershell -NoProfile -ExecutionPolicy Bypass -File .\tests\Verify-Setup.ps1
  ```
- GitHub 저장소 업로드 및 릴리스 태그 푸시(GitHub Actions가 `windows/amd64`, `linux/amd64` 정적 바이너리를 자동 빌드·배포):
  ```powershell
  .\publish.ps1 -Tag v0.1.0
  ```

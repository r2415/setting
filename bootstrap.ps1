$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch {
    Write-Warning "Could not enable TLS 1.2 explicitly: $($_.Exception.Message)"
}

$root = Join-Path $env:LOCALAPPDATA 'labkit'
$binDir = Join-Path $root 'bin'
$exePath = Join-Path $binDir 'labkit.exe'
$downloadUrl = 'https://github.com/r2415/setting/releases/latest/download/labkit-windows-amd64.exe'

if (-not (Test-Path -LiteralPath $binDir -PathType Container)) {
    New-Item -ItemType Directory -Path $binDir -Force | Out-Null
}

$usedCache = $false
if ($env:LABKIT_CACHE_DIR) {
    $cachedExe = Join-Path $env:LABKIT_CACHE_DIR 'labkit-windows-amd64.exe'
    if (Test-Path -LiteralPath $cachedExe -PathType Leaf) {
        Copy-Item -LiteralPath $cachedExe -Destination $exePath -Force
        $usedCache = $true
    }
}

if (-not $usedCache) {
    Write-Host "Downloading labkit from $downloadUrl ..." -ForegroundColor Cyan
    $ProgressPreference = 'SilentlyContinue'
    Invoke-WebRequest -Uri $downloadUrl -OutFile $exePath -UseBasicParsing
    if ($env:LABKIT_CACHE_DIR -and (Test-Path -LiteralPath $env:LABKIT_CACHE_DIR -PathType Container)) {
        $cachedExe = Join-Path $env:LABKIT_CACHE_DIR 'labkit-windows-amd64.exe'
        Copy-Item -LiteralPath $exePath -Destination $cachedExe -Force
    }
}

$argList = @()
if ($env:LABKIT_ARGS) {
    $argList += ($env:LABKIT_ARGS.Trim() -split '\s+' | Where-Object { $_ })
}
if ($args -and $args.Count -gt 0) {
    $argList += $args
}

$env:LABKIT_BOOTSTRAP = '1'
& $exePath @argList
$exitCode = $LASTEXITCODE

$envScript = Join-Path $root 'env.ps1'
if (Test-Path -LiteralPath $envScript -PathType Leaf) {
    . $envScript
}

exit $exitCode

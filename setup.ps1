$ErrorActionPreference = 'Stop'

$localBootstrap = if ($PSScriptRoot) { Join-Path $PSScriptRoot 'bootstrap.ps1' } else { '' }
if ($localBootstrap -and (Test-Path -LiteralPath $localBootstrap -PathType Leaf)) {
    & $localBootstrap @args
    exit $LASTEXITCODE
}

Invoke-RestMethod -Uri 'https://raw.githubusercontent.com/r2415/setting/main/bootstrap.ps1' | Invoke-Expression

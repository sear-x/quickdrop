param(
    [string]$OutPath = "",
    [switch]$RegenerateIcon
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($OutPath)) {
    $OutPath = Join-Path $repoRoot "dist\QuickDrop.exe"
}

$goCmd = Get-Command go -ErrorAction SilentlyContinue
if ($null -ne $goCmd) {
    $goExe = $goCmd.Source
} elseif (Test-Path "C:\Program Files\Go\bin\go.exe") {
    $goExe = "C:\Program Files\Go\bin\go.exe"
} else {
    throw "Could not find go.exe on PATH or at C:\Program Files\Go\bin\go.exe."
}

Push-Location $repoRoot
try {
    if ($RegenerateIcon) {
        & $goExe run ./tools/genicon
        if ($LASTEXITCODE -ne 0) {
            throw "Icon generation failed with exit code $LASTEXITCODE."
        }
    }

    $outDir = Split-Path -Parent $OutPath
    if (-not [string]::IsNullOrWhiteSpace($outDir) -and -not (Test-Path $outDir)) {
        New-Item -ItemType Directory -Path $outDir -Force | Out-Null
    }

    & $goExe build -trimpath -ldflags "-H=windowsgui -s -w" -o $OutPath ./cmd/quickdrop
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed with exit code $LASTEXITCODE."
    }

    $resolved = (Resolve-Path $OutPath).Path
    $sizeMB = [Math]::Round(((Get-Item $resolved).Length / 1MB), 2)
    Write-Output "Built $resolved ($sizeMB MB)"
} finally {
    Pop-Location
}

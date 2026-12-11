param(
    [string]$ExePath = "",
    [switch]$Desktop,
    [string]$ShortcutDir = ""
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($ExePath)) {
    $ExePath = Join-Path $repoRoot "dist\QuickDrop.exe"
}
if (-not (Test-Path $ExePath)) {
    throw "Executable not found: $ExePath. Run scripts/build-windows.ps1 first."
}

$target = (Resolve-Path $ExePath).Path
$workingDir = Split-Path -Parent $target
$shell = New-Object -ComObject WScript.Shell

function New-QuickDropShortcut {
    param([string]$Directory)

    if (-not (Test-Path $Directory)) {
        New-Item -ItemType Directory -Path $Directory -Force | Out-Null
    }

    $lnkPath = Join-Path $Directory "QuickDrop.lnk"
    $sc = $shell.CreateShortcut($lnkPath)
    $sc.TargetPath = $target
    $sc.WorkingDirectory = $workingDir
    $sc.IconLocation = "$target,0"
    $sc.Description = "QuickDrop - Local Wi-Fi file, photo, and note receiver"
    $sc.Save()
    Write-Output "Created shortcut: $lnkPath"
}

if (-not [string]::IsNullOrWhiteSpace($ShortcutDir)) {
    New-QuickDropShortcut -Directory $ShortcutDir
    exit 0
}

$startMenuDir = [Environment]::GetFolderPath("Programs")
if ([string]::IsNullOrWhiteSpace($startMenuDir)) {
    $startMenuDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs"
}
New-QuickDropShortcut -Directory $startMenuDir

if ($Desktop) {
    $desktopDir = [Environment]::GetFolderPath("Desktop")
    if (-not [string]::IsNullOrWhiteSpace($desktopDir)) {
        New-QuickDropShortcut -Directory $desktopDir
    }
}

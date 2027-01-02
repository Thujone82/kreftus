<#
.SYNOPSIS
    Builds the Scripted desktop Scriptable widgets app.

.DESCRIPTION
    Windows (Phase 1). Cleans ./bin, tidies modules, and builds x86 and x64
    GUI executables (no console window). Pass -upx to compress with UPX.
#>

[CmdletBinding()]
param(
    [switch]$upx
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

Write-Host "Starting build process for scripted..." -ForegroundColor Cyan

if (Test-Path "./bin") {
    Write-Host "Cleaning old bin directory..." -ForegroundColor DarkGray
    try {
        Remove-Item -Path "./bin" -Recurse -Force -ErrorAction Stop
    } catch {
        Write-Host "  -> Folder handle active in ./bin; overwriting binaries in place." -ForegroundColor DarkGray
    }
}

Write-Host "Tidying Go modules..." -ForegroundColor Cyan
go mod tidy

Write-Host "Preparing output directories..." -ForegroundColor Cyan
New-Item -Path "./bin/win/x86" -ItemType Directory -Force | Out-Null
New-Item -Path "./bin/win/x64" -ItemType Directory -Force | Out-Null

$gitSha = "dev"
try {
    $rawSha = (git -C $PSScriptRoot rev-parse HEAD 2>$null)
    if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrWhiteSpace($rawSha)) {
        $gitSha = $rawSha.Trim()
    }
} catch {}
$buildUtc = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")

$typesPath = Join-Path $PSScriptRoot "types.go"
$typesContent = Get-Content -Path $typesPath -Raw
if ($typesContent -notmatch 'appVersion\s*=\s*"([^"]+)"') {
    throw "Could not find appVersion in $typesPath"
}
$appVer = $Matches[1]

$ldflags = "-s -w -H=windowsgui -X main.buildCommit=$gitSha -X main.buildTime=$buildUtc"
$rcFile = Join-Path $PSScriptRoot "scripted.rc"
$icoFile = Join-Path $PSScriptRoot "scripted.ico"
$hasIcon = (Test-Path $rcFile) -and (Test-Path $icoFile) -and (Get-Command windres -ErrorAction SilentlyContinue)

try {
    $env:GOOS = "windows"

    if ($hasIcon) {
        Write-Host "Building for Windows (x86) with icon..." -ForegroundColor Cyan
        $env:GOARCH = "386"
        windres -F pe-i386 -I $PSScriptRoot -i $rcFile -o scripted.syso
        Write-Host "  -> go build (windows/386)" -ForegroundColor DarkGray
        go build -ldflags "$ldflags" -o "./bin/win/x86/scripted.exe" .

        Write-Host "Building for Windows (x64) with icon..." -ForegroundColor Cyan
        $env:GOARCH = "amd64"
        windres -F pe-x86-64 -I $PSScriptRoot -i $rcFile -o scripted.syso
        Write-Host "  -> go build (windows/amd64)" -ForegroundColor DarkGray
        go build -ldflags "$ldflags" -o "./bin/win/x64/scripted.exe" .
    } else {
        if (-not (Get-Command windres -ErrorAction SilentlyContinue)) {
            Write-Host "windres not found; building without scripted.ico." -ForegroundColor DarkGray
        }
        Write-Host "Building for Windows (x86)..." -ForegroundColor Cyan
        $env:GOARCH = "386"
        Write-Host "  -> go build (windows/386)" -ForegroundColor DarkGray
        go build -ldflags "$ldflags" -o "./bin/win/x86/scripted.exe" .

        Write-Host "Building for Windows (x64)..." -ForegroundColor Cyan
        $env:GOARCH = "amd64"
        Write-Host "  -> go build (windows/amd64)" -ForegroundColor DarkGray
        go build -ldflags "$ldflags" -o "./bin/win/x64/scripted.exe" .
    }
}
finally {
    if (Test-Path "scripted.syso") { Remove-Item "scripted.syso" -Force }
    Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
    Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
}

if ($upx.IsPresent) {
    $upxCmd = Get-Command upx -ErrorAction SilentlyContinue
    if ($upxCmd -and $upxCmd.Path) {
        Write-Host "Compressing binaries with UPX (--best --lzma)..." -ForegroundColor Yellow
        foreach ($bin in @("./bin/win/x86/scripted.exe", "./bin/win/x64/scripted.exe")) {
            if (Test-Path $bin) {
                Write-Host "  -> upx $bin" -ForegroundColor DarkGray
                & $upxCmd.Path --best --lzma $bin
            }
        }
        Write-Host "UPX compression completed." -ForegroundColor Green
    } else {
        Write-Host "-upx specified but UPX not found in PATH. Skipping compression." -ForegroundColor DarkGray
    }
} else {
    Write-Host "UPX compression disabled by default. Pass -upx to enable." -ForegroundColor DarkGray
}

$hashX86 = (Get-FileHash -Algorithm SHA256 "./bin/win/x86/scripted.exe").Hash.ToLowerInvariant()
$hashX64 = (Get-FileHash -Algorithm SHA256 "./bin/win/x64/scripted.exe").Hash.ToLowerInvariant()
$manifestObj = [ordered]@{
    version   = $appVer
    buildTime = $buildUtc
    commit    = $gitSha
    sha256    = [ordered]@{
        amd64 = $hashX64
        "386" = $hashX86
    }
}
$notesPath = Join-Path $PSScriptRoot "release_notes.json"
if (Test-Path $notesPath) {
    try {
        $notes = Get-Content -Path $notesPath -Raw | ConvertFrom-Json
        if ($notes -and $notes.Count -gt 0) {
            $manifestObj["releaseNotes"] = @($notes)
        }
    } catch {
        Write-Host "  -> Skipping invalid release_notes.json: $($_.Exception.Message)" -ForegroundColor DarkGray
    }
}
$manifestJson = ($manifestObj | ConvertTo-Json -Depth 4) -replace "`r?`n", "`r`n"
$manifestPath = Join-Path $PSScriptRoot "version.json"
[System.IO.File]::WriteAllText($manifestPath, $manifestJson + "`r`n", (New-Object System.Text.UTF8Encoding($false)))
Write-Host "Wrote version.json (v$appVer, amd64=$($hashX64.Substring(0,8))..., 386=$($hashX86.Substring(0,8))...)" -ForegroundColor DarkGray

Write-Host "Build process completed successfully!" -ForegroundColor Green

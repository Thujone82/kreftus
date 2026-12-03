<#
.SYNOPSIS
    Generates images.json and/or images.js manifests for gallery.html.

.DESCRIPTION
    Scans a folder for supported image files (jpg, png, gif, webp, avif, svg,
    bmp, ico, tiff) and writes images.json (for HTTP servers without directory
    listing) and/or images.js (for opening gallery.html directly from disk).

.PARAMETER Path
    Folder to scan. Defaults to the directory containing this script.

.PARAMETER Format
    Manifest format to generate: 'js', 'json', or 'both'. Defaults to 'js'.

.PARAMETER Sort
    Sort order for entries: 'Name', 'Date', or 'Size'. Defaults to 'Name'.

.PARAMETER Descending
    Reverse the sort order.

.PARAMETER Pretty
    Format JSON output with indentation instead of compact single-line JSON.

.PARAMETER Exclude
    Wildcard pattern(s) of filenames to exclude (e.g. 'thumb_*', '*_bak.*').

.PARAMETER Open
    Open gallery.html in the default browser after generating the manifest.

.PARAMETER Interactive
    Prompt interactively for options before generating.

.PARAMETER Help
    Display this help message and exit.

.EXAMPLE
    .\gallery.ps1
    Generates images.js in the script's folder sorted by name.

.EXAMPLE
    .\gallery.ps1 -Format both -Sort Date -Descending -Open
    Generates both images.json and images.js sorted newest-first, then opens gallery.html.

.EXAMPLE
    .\gallery.ps1 -Interactive
    Prompts for folder, format, sorting, and formatting options.
#>
[CmdletBinding()]
param(
    [string]$Path = $PSScriptRoot,

    [ValidateSet('json', 'js', 'both')]
    [string]$Format = 'js',

    [ValidateSet('Name', 'Date', 'Size')]
    [string]$Sort = 'Name',

    [switch]$Descending,
    [switch]$Pretty,
    [string[]]$Exclude = @(),
    [switch]$Open,
    [switch]$Interactive,
    [switch]$Help
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if ($Help) {
    Get-Help $PSCommandPath -Detailed
    exit 0
}

if (-not $Path) { $Path = (Get-Location).Path }
$Path = (Resolve-Path -LiteralPath $Path).Path

if ($Interactive) {
    Write-Host "`nGallery Manifest Builder" -ForegroundColor Cyan
    Write-Host "Target folder: $Path`n"

    $inPath = Read-Host "Folder path [$Path]"
    if ($inPath.Trim()) { $Path = (Resolve-Path -LiteralPath $inPath.Trim()).Path }

    $inFmt = Read-Host "Format: (1) images.js [local file://], (2) images.json [HTTP], (3) both [1]"
    $Format = switch ($inFmt.Trim().ToLower()) {
        '2' { 'json' }
        'json' { 'json' }
        '3' { 'both' }
        'both' { 'both' }
        default { 'js' }
    }

    $inSort = Read-Host "Sort by: (1) Name, (2) Date, (3) Size [1]"
    $Sort = switch ($inSort.Trim().ToLower()) {
        '2' { 'Date' }
        'date' { 'Date' }
        '3' { 'Size' }
        'size' { 'Size' }
        default { 'Name' }
    }

    $inDesc = Read-Host "Descending order? (y/N)"
    $Descending = $inDesc.Trim() -match '^(y|yes)$'

    $inPretty = Read-Host "Pretty-print JSON? (y/N)"
    $Pretty = $inPretty.Trim() -match '^(y|yes)$'

    $inExcl = Read-Host "Exclude patterns (comma-separated, e.g. thumb_*,*.ico) [none]"
    if ($inExcl.Trim()) {
        $Exclude = $inExcl.Split(',') | ForEach-Object { $_.Trim() } | Where-Object { $_ }
    }

    $inOpen = Read-Host "Open gallery.html when done? (y/N)"
    $Open = $inOpen.Trim() -match '^(y|yes)$'
}

$imgRegex = '^\.(jpe?g|jfif|pjpeg|pjp|png|apng|gif|webp|avif|bmp|svg|ico|tiff?)$'

$files = Get-ChildItem -LiteralPath $Path -File | Where-Object {
    $_.Extension -match $imgRegex
}

if ($Exclude.Count -gt 0) {
    $files = $files | Where-Object {
        $name = $_.Name
        $matched = $false
        foreach ($pat in $Exclude) {
            if ($name -like $pat) { $matched = $true; break }
        }
        -not $matched
    }
}

$sortProp = switch ($Sort) {
    'Date' { 'LastWriteTimeUtc' }
    'Size' { 'Length' }
    default { 'Name' }
}

$files = @($files | Sort-Object -Property $sortProp -Descending:$Descending)
$names = @($files | Select-Object -ExpandProperty Name)

if ($names.Count -eq 0) {
    Write-Warning "No matching image files found in '$Path'."
}

$json = if ($names.Count -eq 0) {
    '[]'
} elseif ($Pretty) {
    ConvertTo-Json -InputObject $names
} else {
    ConvertTo-Json -InputObject $names -Compress
}

$utf8NoBom = New-Object System.Text.UTF8Encoding($false)

if ($Format -in @('json', 'both')) {
    $jsonPath = Join-Path $Path 'images.json'
    [System.IO.File]::WriteAllText($jsonPath, $json + "`r`n", $utf8NoBom)
    Write-Host "Wrote $($names.Count) image(s) to $jsonPath" -ForegroundColor Green
}

if ($Format -in @('js', 'both')) {
    $jsPath = Join-Path $Path 'images.js'
    $jsContent = "window.GALLERY_IMAGES = $json;`r`n"
    [System.IO.File]::WriteAllText($jsPath, $jsContent, $utf8NoBom)
    Write-Host "Wrote $($names.Count) image(s) to $jsPath" -ForegroundColor Green
}

if ($Open) {
    $galleryPath = Join-Path $Path 'gallery.html'
    if (Test-Path -LiteralPath $galleryPath) {
        Start-Process -FilePath $galleryPath
    } else {
        Write-Warning "gallery.html not found in '$Path'."
    }
}

# Builds SyncPods for Windows into dist\ (no other tools than Go needed).
#
#   .\build.ps1                  amd64 and arm64
#   .\build.ps1 -Version 1.2.3   set the version shown in the app
#   .\build.ps1 -Run             build for this PC and start it in demo mode
param(
    [string]$Version = "",
    [switch]$Run
)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

if (-not $Version) { $Version = $env:VERSION }
if (-not $Version) {
    $Version = "1.0.0"
    if (Get-Command git -ErrorAction SilentlyContinue) {
        $ErrorActionPreference = "Continue"
        $tag = git describe --tags --abbrev=0 2>$null
        $ErrorActionPreference = "Stop"
        if ($LASTEXITCODE -eq 0 -and $tag) { $Version = "$tag".TrimStart("v") }
    }
}

New-Item -ItemType Directory -Force dist | Out-Null
$saved = @{ GOOS = $env:GOOS; GOARCH = $env:GOARCH; CGO_ENABLED = $env:CGO_ENABLED }
try {
    $env:GOOS = "windows"
    $env:CGO_ENABLED = "0"
    $arches = if ($Run) { @($(go env GOHOSTARCH)) } else { @("amd64", "arm64") }
    foreach ($arch in $arches) {
        $env:GOARCH = $arch
        $out = "dist\SyncPods-windows-$arch.exe"
        go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$Version" -o $out .\cmd\syncpods
        if ($LASTEXITCODE -ne 0) { throw "build failed ($arch)" }
        Write-Host $out
    }
} finally {
    $env:GOOS = $saved.GOOS
    $env:GOARCH = $saved.GOARCH
    $env:CGO_ENABLED = $saved.CGO_ENABLED
}

if ($Run) {
    Start-Process -FilePath ".\dist\SyncPods-windows-$($arches[0]).exe" -ArgumentList "--demo"
}

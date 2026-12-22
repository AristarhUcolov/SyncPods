<#
.SYNOPSIS
Removes a test build of the SyncPods AirPods driver and its test certificate.

.DESCRIPTION
Run in an administrator terminal:
  powershell -ExecutionPolicy Bypass -File .\uninstall-test.ps1

Then leave test mode: run "bcdedit /set testsigning off" as administrator,
restart, and turn Secure Boot back on in the UEFI settings.

Part of SyncPods, https://github.com/AristarhUcolov/SyncPods (GNU GPL v3.0).
#>
#Requires -RunAsAdministrator
[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'
# A failure prints one line, which SyncPods shows in its driver setup.
trap { Write-Host "error: $($_.Exception.Message)"; exit 1 }
$subject = 'CN=SyncPods Test Driver'

$packages = Get-WindowsDriver -Online | Where-Object { $_.OriginalFileName -like '*\syncpodsaap.inf' }
foreach ($package in $packages) {
    pnputil /delete-driver $package.Driver /uninstall /force
    if ($LASTEXITCODE -ne 0 -and $LASTEXITCODE -ne 3010) {
        throw "pnputil could not remove $($package.Driver) (exit code $LASTEXITCODE)."
    }
}
if (-not $packages) { Write-Host 'The driver was not installed.' }

foreach ($store in 'Root', 'TrustedPublisher') {
    Get-ChildItem "Cert:\LocalMachine\$store" | Where-Object { $_.Subject -eq $subject } | Remove-Item
}

Write-Host ''
Write-Host 'Done. To leave test mode: run "bcdedit /set testsigning off" as administrator,'
Write-Host 'restart, then turn Secure Boot back on in the UEFI settings.'

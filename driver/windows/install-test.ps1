<#
.SYNOPSIS
Installs a test build of the SyncPods AirPods driver on this PC.

.DESCRIPTION
Test builds are not signed by Microsoft, so Windows loads them only in test
mode. docs/DRIVER.md describes every step (in English and Russian). In short:

  1. If BitLocker is on, save its recovery key first.
  2. Turn Secure Boot off in the UEFI settings.
  3. In an administrator terminal run "bcdedit /set testsigning on" and restart.
  4. Run this script in an administrator terminal:
       powershell -ExecutionPolicy Bypass -File .\install-test.ps1

The script makes a test certificate, signs the driver with it, trusts the
certificate on this PC only and then deletes its private key, so nothing else
can ever be signed with it. Then it replaces earlier builds of the driver with
this one. uninstall-test.ps1 undoes all of this. SyncPods for Windows runs
these scripts itself (Settings -> SyncPods driver).

Part of SyncPods, https://github.com/AristarhUcolov/SyncPods (GNU GPL v3.0).
#>
#Requires -RunAsAdministrator
[CmdletBinding()]
param(
    # The folder with SyncPodsAAP.inf, SyncPodsAAP.sys and SyncPodsAAP.cat.
    # Default: the x64 or arm64 folder next to this script, matching this PC.
    [string]$Path
)

$ErrorActionPreference = 'Stop'
# A failure prints one line, which SyncPods shows in its driver setup.
trap { Write-Host "error: $($_.Exception.Message)"; exit 1 }
$subject = 'CN=SyncPods Test Driver'

if (-not $Path) {
    $arch = 'x64'
    if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { $arch = 'arm64' }
    $Path = Join-Path $PSScriptRoot $arch
}
$inf = Join-Path $Path 'SyncPodsAAP.inf'
$sys = Join-Path $Path 'SyncPodsAAP.sys'
$cat = Join-Path $Path 'SyncPodsAAP.cat'
foreach ($file in $inf, $sys, $cat) {
    if (-not (Test-Path -LiteralPath $file)) { throw "Not found: $file" }
}

# Test mode must be in effect: it shows up in the options Windows started with.
$options = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control').SystemStartOptions
if ($options -notmatch 'TESTSIGNING') {
    throw 'Test mode is off. Turn Secure Boot off, run "bcdedit /set testsigning on" as administrator, restart, then run this script again.'
}

# Earlier test builds were signed with other certificates: stop trusting them.
foreach ($store in 'Root', 'TrustedPublisher') {
    Get-ChildItem "Cert:\LocalMachine\$store" | Where-Object { $_.Subject -eq $subject } | Remove-Item
}

$cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject $subject `
    -CertStoreLocation 'Cert:\LocalMachine\My' -KeyExportPolicy NonExportable `
    -KeyAlgorithm RSA -KeyLength 3072 -HashAlgorithm SHA256 -NotAfter (Get-Date).AddYears(2)
try {
    # Trust the certificate on this PC, as a root and as a driver publisher.
    $public = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2 (, $cert.Export('Cert'))
    foreach ($name in 'Root', 'TrustedPublisher') {
        $store = New-Object System.Security.Cryptography.X509Certificates.X509Store $name, 'LocalMachine'
        $store.Open('ReadWrite')
        $store.Add($public)
        $store.Close()
    }
    foreach ($file in $sys, $cat) {
        $signature = Set-AuthenticodeSignature -FilePath $file -Certificate $cert -HashAlgorithm SHA256
        if ($signature.Status -ne 'Valid') { throw "Signing $file failed: $($signature.StatusMessage)" }
    }
}
finally {
    # Delete the private key: nothing can be signed with this certificate any more.
    Remove-Item "Cert:\LocalMachine\My\$($cert.Thumbprint)" -DeleteKey
}

# Remove the packages of earlier builds first: then the AirPods get this one
# even when it has the same version (SyncPods' "Install again"), and Windows
# keeps no packages signed with certificates it no longer trusts.
$old = Get-WindowsDriver -Online | Where-Object { $_.OriginalFileName -like '*\syncpodsaap.inf' }
foreach ($package in $old) {
    pnputil /delete-driver $package.Driver /uninstall /force
    if ($LASTEXITCODE -ne 0 -and $LASTEXITCODE -ne 3010) {
        throw "pnputil could not remove $($package.Driver) (exit code $LASTEXITCODE)."
    }
}

pnputil /add-driver $inf /install
# 259: the driver is added, but no device took it now (no AirPods paired
# yet, or they have this driver already). Windows uses it when they come.
if ($LASTEXITCODE -ne 0 -and $LASTEXITCODE -ne 3010 -and $LASTEXITCODE -ne 259) {
    throw "pnputil could not install the driver (exit code $LASTEXITCODE)."
}

Write-Host ''
Write-Host 'The driver is installed. Devices it serves:'
Get-PnpDevice | Where-Object { $_.InstanceId -like 'BTHENUM\{74EC2172-0BAD-4D01-8F77-997B2BE0722A}*' } |
    Format-Table -AutoSize Status, FriendlyName
Write-Host 'Connect your AirPods and open SyncPods: Noise control should work now.'

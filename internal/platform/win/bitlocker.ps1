<#
Pauses BitLocker (or Device encryption) on the system drive for the next
restarts, so that turning Secure Boot or test mode on or off doesn't make
Windows ask for the recovery key. Protection comes back by itself after
-Restarts restarts. SyncPods runs this, as administrator, before each such
step of its driver setup.

Part of SyncPods, https://github.com/AristarhUcolov/SyncPods (GNU GPL v3.0).
#>
param([ValidateRange(1, 15)][int]$Restarts = 2)

$ErrorActionPreference = 'Stop'
trap { Write-Host "error: $($_.Exception.Message)"; exit 1 }

$drive = $env:SystemDrive
try {
    $volume = Get-CimInstance -Namespace 'root\CIMV2\Security\MicrosoftVolumeEncryption' `
        -ClassName Win32_EncryptableVolume -Filter "DriveLetter='$drive'"
}
catch [Microsoft.Management.Infrastructure.CimException] {
    # Only a Windows without BitLocker lacks these. Any other error (access
    # denied, a broken WMI) stops the step, so that it changes nothing.
    $code = "$($_.Exception.NativeErrorCode)"
    if ($code -ne 'InvalidNamespace' -and $code -ne 'InvalidClass') { throw }
    Write-Host 'BitLocker is not available on this computer.'
    exit 0
}
if (-not $volume) {
    Write-Host "BitLocker does not know drive $drive."
    exit 0
}

$pause = $false
if ($volume.ProtectionStatus -eq 1) {
    $pause = $true
}
else {
    # Paused already: make sure it stays paused long enough. A count of 0
    # means it doesn't come back by itself, so leave it alone.
    $count = Invoke-CimMethod -InputObject $volume -MethodName GetSuspendCount
    if ($count.ReturnValue -eq 0 -and $count.SuspendCount -gt 0 -and $count.SuspendCount -lt $Restarts) {
        $pause = $true
    }
}
if (-not $pause) {
    Write-Host "BitLocker does not protect drive $drive right now."
    exit 0
}

$result = Invoke-CimMethod -InputObject $volume -MethodName DisableKeyProtectors -Arguments @{ DisableCount = [uint32]$Restarts }
if ($result.ReturnValue -ne 0) {
    throw ('BitLocker could not be paused (0x{0:X8}).' -f $result.ReturnValue)
}
Write-Host "BitLocker on drive $drive is paused for the next $Restarts restarts."

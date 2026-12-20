# Records the button codes (and on the Anbernic the facts again) over SSH into testdata\facts\.
param(
    [string]$GamePiIP, # default: gamepi20.local, else its last known address
    [string]$AnbernicIP, # default: muos.local, likewise
    [ValidateSet('all', 'gamepi', 'anbernic')][string]$Only = 'all',
    [switch]$SkipBuild
)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
. (Join-Path $PSScriptRoot 'find-host.ps1')
if (-not $GamePiIP) { $GamePiIP = Find-DeviceHost 'gamepi20.local' '192.168.68.118' }
if (-not $AnbernicIP) { $AnbernicIP = Find-DeviceHost 'muos.local' '192.168.68.121' }

if (-not $SkipBuild) { & (Join-Path $PSScriptRoot 'build-probe.ps1') }
New-Item -ItemType Directory -Force testdata\facts | Out-Null

function Copy-Scp([string]$From, [string]$To) {
    scp $From $To
    # The dropbear SSH of muOS may lack SFTP; -O uses the old scp protocol.
    if ($LASTEXITCODE -ne 0) {
        Write-Host 'Retrying with the old scp protocol (-O)...' -ForegroundColor Yellow
        scp -O $From $To
    }
    if ($LASTEXITCODE -ne 0) { throw "scp failed: $From -> $To" }
}

$devices = @(
    @{ Key = 'gamepi'; Name = 'GamePi20'; Target = "pi@$GamePiIP"; Binary = 'dist\probe-armv6'; Facts = $false }
    @{ Key = 'anbernic'; Name = 'Anbernic'; Target = "root@$AnbernicIP"; Binary = 'dist\probe-arm64'; Facts = $true }
)

$failed = @()
foreach ($d in $devices | Where-Object { $Only -in 'all', $_.Key }) {
    Write-Host "`n=== $($d.Name) ($($d.Target)) ===" -ForegroundColor Cyan
    Write-Host 'The password is asked three times: upload, run, download.'
    try {
        Copy-Scp $d.Binary "$($d.Target):/tmp/pixelbeam-probe"

        $run = './pixelbeam-probe --map'
        if ($d.Facts) { $run = "./pixelbeam-probe && $run" }
        Write-Host 'Press each button when asked; skip the missing ones (15 s).' -ForegroundColor Yellow
        ssh -t $d.Target "cd /tmp && rm -f facts-*.json keymap-*.json && chmod +x pixelbeam-probe && $run"
        if ($LASTEXITCODE -ne 0) { throw 'running the probe failed' }

        Copy-Scp "$($d.Target):/tmp/*.json" 'testdata\facts\'
    }
    catch {
        Write-Host "ERROR ($($d.Name)): $_" -ForegroundColor Red
        $failed += $d.Key
    }
}

Write-Host "`nContents of testdata\facts\:"
Get-ChildItem testdata\facts | Format-Table Name, Length, LastWriteTime -AutoSize

if ($failed) {
    Write-Host "Failed: $($failed -join ', '). Run only that one again: scripts\collect-keys.ps1 -Only $($failed[0])" -ForegroundColor Red
    exit 1
}
Write-Host 'Done.' -ForegroundColor Green

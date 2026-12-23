# Installs PixelBeam on the handhelds (Ports menu on RetroPie, Applications on muOS), or removes it.
# Settings and downloaded games stay when removing.
param(
    [string]$GamePiIP, # default: gamepi20.local, else its last known address
    [string]$AnbernicIP, # default: muos.local, likewise
    [ValidateSet('all', 'gamepi', 'anbernic')][string]$Only = 'all',
    [switch]$Remove,
    [switch]$SkipBuild
)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
. (Join-Path $PSScriptRoot 'find-host.ps1')
if (-not $GamePiIP) { $GamePiIP = Find-DeviceHost 'gamepi20.local' '192.168.68.118' }
if (-not $AnbernicIP) { $AnbernicIP = Find-DeviceHost 'muos.local' '192.168.68.121' }

$muosDir = '/mnt/mmc/MUOS/application/PixelBeam'
$muosArt = '/mnt/mmc/MUOS/info/catalogue/Application'
$devices = @(
    @{
        Key = 'gamepi'; Name = 'GamePi20'; Target = "pi@$GamePiIP"; Arch = 'arm'; Arm = '6'
        Binary = 'dist/pixelbeam-armv6'
        Files = @{ 'launch.sh' = 'packaging/retropie/PixelBeam.sh'; 'install.sh' = 'packaging/retropie/install.sh'; 'gamelist.py' = 'packaging/retropie/gamelist.py'; 'cover.png' = 'packaging/art/cover.png' }
        Uninstall = 'if [ -x /opt/pixelbeam/pixelbeam ]; then /opt/pixelbeam/pixelbeam --daemon-stop; fi; sed -i "/# pixelbeam\$/d" /opt/retropie/configs/all/autostart.sh; sudo rm -f /opt/pixelbeam/pixelbeam && rm -f "$HOME/RetroPie/roms/ports/PixelBeam.sh" "$HOME/.emulationstation/downloaded_images/ports/PixelBeam.png"'
        After = 'Restart EmulationStation (Start -> Quit -> Restart EmulationStation), then: Ports -> PixelBeam.'
    }
    @{
        Key = 'anbernic'; Name = 'Anbernic'; Target = "root@$AnbernicIP"; Arch = 'arm64'; Arm = ''
        Binary = 'dist/pixelbeam-arm64'
        Files = @{ 'launch.sh' = 'packaging/muos/mux_launch.sh'; 'mux_launch.ini' = 'packaging/muos/mux_launch.ini'; 'install.sh' = 'packaging/muos/install.sh'; 'glyph.png' = 'packaging/art/glyph.png'; 'box.png' = 'packaging/art/box.png'; 'grid.png' = 'packaging/art/grid.png' }
        Uninstall = "$muosDir/pixelbeam --daemon-stop; rm -f /mnt/mmc/MUOS/init/PixelBeam.sh $muosDir/pixelbeam $muosDir/mux_launch.sh $muosDir/mux_launch.ini $muosDir/glyph/pixelbeam.png $muosArt/box/PixelBeam.png $muosArt/grid/PixelBeam.png"
        After = 'Start it from: Applications -> PixelBeam.'
    }
)
$devices = $devices | Where-Object { $Only -in 'all', $_.Key }

if (-not $Remove -and -not $SkipBuild) {
    $go = (Get-Command go -ErrorAction SilentlyContinue).Source
    if (-not $go) { $go = Join-Path $HOME 'sdk\go\bin\go.exe' }
    $old = $env:GOOS, $env:GOARCH, $env:GOARM, $env:CGO_ENABLED
    try {
        $env:GOOS = 'linux'; $env:CGO_ENABLED = '0'
        foreach ($d in $devices) {
            $env:GOARCH = $d.Arch; $env:GOARM = $d.Arm
            & $go build -trimpath -ldflags='-s -w' -o $d.Binary ./cmd/pixelbeam
            if ($LASTEXITCODE -ne 0) { throw "build failed: $($d.Binary)" }
        }
    }
    finally { $env:GOOS, $env:GOARCH, $env:GOARM, $env:CGO_ENABLED = $old }
}

function Copy-Scp([string]$From, [string]$To) {
    scp $From $To
    if ($LASTEXITCODE -ne 0) { scp -O $From $To }
    if ($LASTEXITCODE -ne 0) { throw "upload failed: $From" }
}

$failed = @()
foreach ($d in $devices) {
    Write-Host "`n=== $($d.Name) ===" -ForegroundColor Cyan
    try {
        if ($Remove) {
            ssh -t $d.Target $d.Uninstall
            if ($LASTEXITCODE -ne 0) { throw 'remove failed' }
            continue
        }
        $stage = "dist/pkg-$($d.Key)"
        New-Item -ItemType Directory -Force $stage | Out-Null
        Copy-Item $d.Binary "$stage/pixelbeam" -Force
        foreach ($name in $d.Files.Keys) {
            $from = $d.Files[$name]
            if ($name -like '*.png') { Copy-Item $from "$stage/$name" -Force; continue }
            # A CRLF line ending would break the script on the device.
            $text = (Get-Content -Raw -Encoding UTF8 $from).Replace("`r`n", "`n")
            [IO.File]::WriteAllText((Join-Path (Get-Location) "$stage/$name"), $text, (New-Object Text.UTF8Encoding $false))
        }
        $archive = "dist/pkg-$($d.Key).tar"
        tar -cf $archive -C $stage .
        if ($LASTEXITCODE -ne 0) { throw 'packing failed' }
        Write-Host 'The password is asked twice: upload, install.'
        Copy-Scp $archive "$($d.Target):/tmp/pixelbeam-pkg.tar"
        ssh -t $d.Target 'mkdir -p /tmp/pixelbeam-pkg && tar -xf /tmp/pixelbeam-pkg.tar -C /tmp/pixelbeam-pkg && sh /tmp/pixelbeam-pkg/install.sh'
        if ($LASTEXITCODE -ne 0) { throw 'install failed' }
        Write-Host $d.After -ForegroundColor Green
    }
    catch {
        Write-Host "ERROR ($($d.Name)): $_" -ForegroundColor Red
        $failed += $d.Key
    }
}
if ($failed) { exit 1 }

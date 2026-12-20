# Tries copying games between the two handhelds: upload, start the servers, download from a menu.
# Everything goes under /tmp on the devices; only the downloaded game stays.
param(
    [string]$GamePiIP = '192.168.68.118',
    [string]$AnbernicIP = '192.168.68.121',
    [int]$Port = 47801,
    [switch]$SkipUpload
)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
[Console]::OutputEncoding = [Text.Encoding]::UTF8

$devices = @(
    @{ Name = 'GamePi20'; IP = $GamePiIP; Target = "pi@$GamePiIP"; Arch = 'arm'; Arm = '6'; Binary = 'dist/pixelbeam-armv6' }
    @{ Name = 'Anbernic'; IP = $AnbernicIP; Target = "root@$AnbernicIP"; Arch = 'arm64'; Arm = ''; Binary = 'dist/pixelbeam-arm64' }
)
$remote = '/tmp/pixelbeam-bin'
$dataArg = '--data /tmp/pixelbeam-data'

function Get-Api([string]$IP, [string]$Path) {
    $res = Invoke-WebRequest -UseBasicParsing -TimeoutSec 60 "http://${IP}:$Port$Path"
    # Without a charset PowerShell 5.1 reads Latin-1 and loses the accents.
    [Text.Encoding]::UTF8.GetString($res.RawContentStream.ToArray()) | ConvertFrom-Json
}

function Test-Server($d) {
    try { $null = Get-Api $d.IP '/api/info'; $true } catch { $false }
}

if (-not $SkipUpload) {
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

    foreach ($d in $devices) {
        if (Test-Server $d) { throw "The $($d.Name) server is still running: close its window or use -SkipUpload." }
        Write-Host "`nUploading to $($d.Name) (password needed)" -ForegroundColor Cyan
        scp $d.Binary "$($d.Target):$remote"
        if ($LASTEXITCODE -ne 0) { scp -O $d.Binary "$($d.Target):$remote" }
        if ($LASTEXITCODE -ne 0) { throw "upload failed: $($d.Name)" }
    }
}

foreach ($d in $devices) {
    if (Test-Server $d) { continue }
    Write-Host "Starting the $($d.Name) server in a new window - enter the password there." -ForegroundColor Yellow
    $cmd = "`$host.UI.RawUI.WindowTitle = '$($d.Name) server'; ssh -t $($d.Target) 'chmod +x $remote && $remote --serve $dataArg --port $Port'"
    $encoded = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($cmd))
    Start-Process powershell -ArgumentList '-NoExit', '-EncodedCommand', $encoded
}

foreach ($d in $devices) {
    Write-Host "Waiting for $($d.Name)..." -NoNewline
    $deadline = (Get-Date).AddMinutes(3)
    while (-not (Test-Server $d)) {
        if ((Get-Date) -gt $deadline) { throw "`n$($d.Name) does not answer. Check the server window." }
        Start-Sleep -Seconds 2
    }
    $info = Get-Api $d.IP '/api/info'
    Write-Host " OK ($($info.device.name), $($info.games) games)" -ForegroundColor Green
}

while ($true) {
    Write-Host "`n1) Anbernic -> GamePi20`n2) GamePi20 -> Anbernic`nq) quit"
    $choice = Read-Host 'Direction'
    if ($choice -eq 'q') { break }
    if ($choice -notin '1', '2') { continue }
    $from, $to = if ($choice -eq '1') { $devices[1], $devices[0] } else { $devices[0], $devices[1] }

    $systems = @(Get-Api $from.IP '/api/systems' | ForEach-Object { $_ })
    for ($i = 0; $i -lt $systems.Count; $i++) {
        '{0,3}) {1} - {2} games' -f ($i + 1), $systems[$i].name, $systems[$i].count | Write-Host
    }
    $n = (Read-Host 'System number') -as [int]
    if ($n -lt 1 -or $n -gt $systems.Count) { continue }

    $games = @(Get-Api $from.IP "/api/library?system=$([Uri]::EscapeDataString($systems[$n - 1].system))" | ForEach-Object { $_ })
    $filter = Read-Host 'Filter by title (Enter: all)'
    if ($filter) { $games = @($games | Where-Object { $_.title.IndexOf($filter, [StringComparison]::OrdinalIgnoreCase) -ge 0 }) }
    if (-not $games) { Write-Host 'No matches.'; continue }
    $shown = [Math]::Min($games.Count, 40)
    for ($i = 0; $i -lt $shown; $i++) {
        '{0,3}) {1}  ({2:N1} MB)' -f ($i + 1), $games[$i].title, ($games[$i].totalSize / 1MB) | Write-Host
    }
    if ($games.Count -gt $shown) { Write-Host "... $($games.Count - $shown) more, filter by title." }
    $n = (Read-Host 'Game number') -as [int]
    if ($n -lt 1 -or $n -gt $shown) { continue }

    # Single quotes for the remote shell; " gets a \ because of how PowerShell passes arguments.
    $id = "'" + $games[$n - 1].id.Replace("'", "'\''") + "'"
    $id = $id.Replace('"', '\"')
    Write-Host "Downloading $($from.Name) -> $($to.Name) ($($to.Name) password needed)" -ForegroundColor Cyan
    ssh -t $to.Target "$remote $dataArg --get $($from.IP):$Port $id"
}

Write-Host "`nClose the two server windows to stop the servers."

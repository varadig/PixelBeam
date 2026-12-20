$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

$go = (Get-Command go -ErrorAction SilentlyContinue).Source
if (-not $go) { $go = Join-Path $HOME 'sdk\go\bin\go.exe' }
if (-not (Test-Path $go)) { throw 'Go not found (PATH or ~\sdk\go).' }

$old = $env:GOOS, $env:GOARCH, $env:GOARM, $env:CGO_ENABLED
try {
    $env:GOOS = 'linux'
    $env:CGO_ENABLED = '0'
    foreach ($t in @(@('arm', '6', 'probe-armv6'), @('arm64', '', 'probe-arm64'))) {
        $env:GOARCH, $env:GOARM, $name = $t
        & $go build -trimpath -ldflags='-s -w' -o "dist/$name" ./tools/probe
        if ($LASTEXITCODE -ne 0) { throw "build failed: $name" }
        Write-Host "dist/$name"
    }
}
finally {
    $env:GOOS, $env:GOARCH, $env:GOARM, $env:CGO_ENABLED = $old
}

# Dot-sourced by the other scripts.
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$go = (Get-Command go -ErrorAction SilentlyContinue).Source
if (-not $go) { $go = Join-Path $HOME 'sdk\go\bin\go.exe' }

function Build([string]$Out, [string]$Os, [string]$Arch, [string]$Arm = '', [string]$Package = './cmd/pixelbeam') {
    $old = $env:GOOS, $env:GOARCH, $env:GOARM, $env:CGO_ENABLED
    try {
        $env:GOOS = $Os; $env:GOARCH = $Arch; $env:GOARM = $Arm; $env:CGO_ENABLED = '0'
        & $go build -trimpath -ldflags='-s -w' -o $Out $Package
        if ($LASTEXITCODE -ne 0) { throw "build failed: $Out" }
        Write-Host $Out
    }
    finally { $env:GOOS, $env:GOARCH, $env:GOARM, $env:CGO_ENABLED = $old }
}

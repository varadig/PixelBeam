# Build, upload and install; -Remove uninstalls. Usage: deploy-muos.ps1 [-IP <address>]
param([string]$IP, [switch]$Remove, [switch]$SkipBuild)
& "$PSScriptRoot\..\scripts\deploy.ps1" -Only anbernic -AnbernicIP $IP -Remove:$Remove -SkipBuild:$SkipBuild
exit $LASTEXITCODE

# Build, upload and install; -Remove uninstalls. Usage: deploy-gamepi20.ps1 [-IP <address>]
param([string]$IP, [switch]$Remove, [switch]$SkipBuild)
& "$PSScriptRoot\..\scripts\deploy.ps1" -Only gamepi -GamePiIP $IP -Remove:$Remove -SkipBuild:$SkipBuild
exit $LASTEXITCODE

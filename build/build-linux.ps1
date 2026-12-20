# Linux desktop -> dist/pixelbeam-linux-<arch>
param([ValidateSet('amd64', '386')][string]$Arch = 'amd64')
. "$PSScriptRoot\common.ps1"
Build "dist/pixelbeam-linux-$Arch" linux $Arch

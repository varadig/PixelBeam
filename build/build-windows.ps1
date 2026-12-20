# Windows desktop -> dist/pixelbeam.exe
param([ValidateSet('amd64', '386')][string]$Arch = 'amd64')
. "$PSScriptRoot\common.ps1"
Build 'dist/pixelbeam.exe' windows $Arch

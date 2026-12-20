# Server (NAS, SBC) -> dist/pixelbeam-server-<arch>
param([ValidateSet('armv5', 'arm64', 'amd64', '386')][string]$Arch = 'armv5')
. "$PSScriptRoot\common.ps1"
if ($Arch -eq 'armv5') { Build 'dist/pixelbeam-server-armv5' linux arm 5 ./cmd/pixelbeam-server }
else { Build "dist/pixelbeam-server-$Arch" linux $Arch '' ./cmd/pixelbeam-server }

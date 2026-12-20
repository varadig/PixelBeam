# All targets
$ErrorActionPreference = 'Stop'
foreach ($s in 'windows', 'linux', 'muos', 'gamepi20', 'server') { & "$PSScriptRoot\build-$s.ps1" }

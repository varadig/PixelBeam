<p align="center"><img src="packaging/art/cover.png" alt="PixelBeam" width="640"></p>

# PixelBeam

Share ROMs between retro handhelds and PCs over your local network.

Tested on a GamePi20 (RetroPie 4.8.12) and an Anbernic (muOS 2606.0). The x86/x64 and 64-bit RetroPie packages are not yet tested on real installations.

## Install

### muOS

Download `pixelbeam-<version>-muos-arm64.muxapp` from [Releases](../../releases), copy it to the `ARCHIVE` folder on the SD card, then install it with Applications → Archive Manager.

### RetroPie

Add PixelBeam to RetroPie-Setup once:

```sh
git clone https://github.com/varadig/PixelBeam.git ~/RetroPie-Setup/ext/pixelbeam
```

Then install it from RetroPie Setup → Manage packages → optional packages → pixelbeam, and restart EmulationStation. Updates and removal are in the same menu.

The same menu works on 64-bit Raspberry Pi and on x86/x64 PCs running RetroPie.

### Windows

Unpack `pixelbeam-<version>-windows-amd64.zip` (or `-386` for 32-bit) and run `pixelbeam.exe`. Allow it on private networks when the firewall asks. ROMs are taken from `C:\RetroBat\roms`, else `%USERPROFILE%\PixelBeam\roms`, which is created on first start; to use another folder, set `romRoots` in `%APPDATA%\pixelbeam\config.json`.

### Linux PC

Unpack `pixelbeam-<version>-linux-amd64.tar.gz` (or `-386`) and run `./pixelbeam`, or `sh install.sh` to add it to the application menu. ROMs are taken from `~/PixelBeam/roms` (created on first start) or `/roms`; other folders go in `romRoots` in `~/.config/pixelbeam/config.json`.

### Batocera (x86/x64)

Copy `pixelbeam-<version>-batocera-amd64.tar.gz` to the machine, then over SSH: `tar -xzf` it and run `sh install.sh` in the unpacked folder. Refresh the game list; it appears under Ports.

### Over SSH

| Device | Package | User |
|---|---|---|
| RetroPie | `pixelbeam-<version>-retropie-armv6.tar.gz` | `pi` |
| muOS | `pixelbeam-<version>-muos-arm64.tar.gz` | `root` |

```sh
scp pixelbeam-0.1.0-muos-arm64.tar.gz root@<IP>:/tmp/
ssh root@<IP>
cd /tmp && tar -xzf pixelbeam-0.1.0-muos-arm64.tar.gz && sh pixelbeam-0.1.0-muos-arm64/install.sh
```

For RetroPie, do the same with the `pi` user and the `retropie-armv6` package, then restart EmulationStation.

Start it from: RetroPie → Ports → PixelBeam; muOS → Applications → PixelBeam.

From source, on Windows: `scripts\deploy.ps1 -GamePiIP <IP> -AnbernicIP <IP>` (uninstall: `-Remove`).

## Buttons

A: select · B: back · X: transfer queue · Y: filter · L/R: page · Start: menu · Select+Start: quit

In a window: arrows, Enter/Z = A, Esc/X = B, A = X, S = Y, PageUp/PageDown = L/R, Tab/F1 = Start, Shift = Select, F11 = full screen. Gamepads work too (bottom button = A).

Mouse: click a row or a hint at the bottom, right click = back, wheel = up/down. To see the downloaded games, use menu → Open download folder, or Y on a transfer. They go into the system's folder under the ROM folder, e.g. `%USERPROFILE%\PixelBeam\roms\snes`.

The interface is available in English and Hungarian (menu → Language).

## Troubleshooting

- The devices don't see each other: put both on the same Wi-Fi, turn off client isolation on the router, or add the other device by IP address.
- Ports: 47800/udp (discovery), 47801/tcp (transfer).
- Log file: RetroPie `~/.config/pixelbeam/pixelbeam.log`, muOS `MUOS/application/PixelBeam/data/pixelbeam.log`.

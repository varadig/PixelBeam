<p align="center"><img src="packaging/art/cover.png" alt="PixelBeam" width="640"></p>

# PixelBeam

Share ROMs between retro handhelds and PCs over your local network. Without a network, the handhelds can also [share over Bluetooth](#without-a-network-bluetooth), which is much slower and best for small ROMs.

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

Build and deploy scripts are in `build/`: `.ps1` for Windows, `.sh` for macOS, for example `build\build-windows.ps1` or `sh build/deploy-muos.sh`. There is no native macOS build yet.

From source, on Windows: `scripts\deploy.ps1 -GamePiIP <IP> -AnbernicIP <IP>` (uninstall: `-Remove`).

On a PC the device name, PIN and IP address can be typed on the keyboard: Enter accepts, Esc cancels.

## Without a network (Bluetooth)

**Bluetooth is much slower than Wi-Fi, so use it for small ROMs.** About 75 KB/s was measured between a GamePi20 and an Anbernic: a few MB take about a minute, a 700 MB disc image about 2.5 hours. Releases up to 0.2.2 do not include it.

Linux only (handhelds and Linux PCs, not Windows). Keep the two devices close, start PixelBeam on both, turn on menu → Bluetooth on one and choose "Search with Bluetooth…" on the other. A Linux PC is not listed in the search, so start it from the PC. A device reachable both ways is listed twice, as Wi-Fi and as Bluetooth; pick the one to copy over. No pairing is needed; copying works as over the network.

While Bluetooth is on, anyone nearby running PixelBeam can see your games; turn PIN mode on if that matters. It is off by default.

## Saves and save states

Choose a device, then "Send saves" or "Download saves": A copies one game's saves, hold A to mark several, Select marks all, Y starts. Only the saves of games the receiving device has are listed (a server takes all). A replaced save is kept (the last 10 versions) in `save-history` in the data folder.

Menu → "Saves with games" (off by default) makes a downloaded or sent game bring its saves and save states, without replacing any the receiver already has.

A server can keep them too: set "Save backups" in its web interface. "Back up all saves" then uploads everything, apart for every device, and any device can download from there, older versions included.

The sender uploads the saves itself, so sending works from behind a router too (both sides need 0.6.3 or newer). A server skips the files it already has.

Save states depend on the emulator and often on the processor, so one made on another device may not load; in-game saves usually do. On muOS, a save from another kind of device goes to the emulator core the other games of that system use, else to the usual one.

## Server (NAS, single-board computer, Linux box)

`pixelbeam-server` shares ROM folders from a Linux machine without a screen; the handhelds and PCs list it like any other device. Packages: `pixelbeam-<version>-server-<arch>.tar.gz` for `armv5` (any 32-bit ARM: Banana Pi, Raspberry Pi, old NAS such as the D-Link DNS-323), `arm64`, `amd64` and `386`. It installs as a systemd, OpenRC or SysV service:

```sh
scp pixelbeam-<version>-server-armv5.tar.gz root@<IP>:/tmp/
ssh root@<IP>
cd /tmp && tar -xzf pixelbeam-<version>-server-armv5.tar.gz && sh pixelbeam-<version>-server-armv5/install.sh
```

The installer prints the address of the web interface (port 47802) and the password of `admin`. There you choose:

- Shared folders: a ROM folder with a subfolder per system, or a single system's folder. If its name does not tell the system, pick it from the list. Folders of unknown systems are not shared.
- Programs (`.bat`, `.cmd`, `.exe`, `.sh` and the like) are never listed, not even in DOS folders: pack DOS games as `.zip` or `.dosz`.
- Games sent to this server: the folder that receives what devices send. Off by default.
- Name and PIN mode.

Open ports 47800/udp, 47801/tcp and 47802/tcp if the machine has a firewall. A server on another subnet is not found by itself: add it on the device by IP address. The address is remembered (`savedPeers` in `config.json`; remove the entry there to forget it).

The web interface is plain HTTP: keep it on your home network. Uninstall with `sh install.sh remove`. On Alt-F the service survives a reboot only if Alt-F's settings are stored on a disk.

## Buttons

A: select · B: back · X: transfer queue · Y: sort and filter (name, size, extension, missing only) · L/R: page · Start: menu · Select+Start: quit

In a window: arrows, Enter/Z = A, Esc/X = B, A = X, S = Y, PageUp/PageDown = L/R, Tab/F1 = Start, Shift = Select, F11 = full screen. Gamepads work too (bottom button = A).

To fetch or send several things at once, hold A (or the mouse button) on a row: checkboxes appear. A marks systems, games or whole subfolders, Right opens a subfolder, Select marks everything, Y starts the transfer of what is marked, B cancels. Games the other side already has are left out, and the folder structure is kept.

Everything that takes time can be stopped: A on a running or waiting line of the Transfers screen stops that one or all of them (the half downloaded files are removed), a conflict question offers to stop all downloads, and B gives up waiting for an offer, a Bluetooth search, a connection or a game list.

Mouse: click a row or a hint at the bottom, right click = back, wheel = up/down. To see the downloaded games, use menu → Open download folder, or Y on a transfer. They go into the system's folder under the ROM folder, e.g. `%USERPROFILE%\PixelBeam\roms\snes`.

The interface is available in English and Hungarian (menu → Language).

## Troubleshooting

- Wrong buttons or other problems: menu → Debug. The button test (ends by itself) and "Send the log" show a QR code; scan it with a phone to file a public GitHub issue, already filled in. Check the text before you submit it.
- The devices don't see each other: put both on the same Wi-Fi, turn off client isolation on the router, or add the other device by IP address.
- Ports: 47800/udp (discovery), 47801/tcp (transfer).
- Log file: RetroPie `~/.config/pixelbeam/pixelbeam.log`, muOS `MUOS/application/PixelBeam/data/pixelbeam.log`.

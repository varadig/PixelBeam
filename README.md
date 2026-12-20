<p align="center"><img src="packaging/art/cover.png" alt="PixelBeam" width="640"></p>

# PixelBeam

Share ROMs between retro handhelds over your local network.

Tested on a GamePi20 (RetroPie 4.8.12) and an Anbernic (muOS 2606.0).

## Install

### muOS

Download `pixelbeam-<version>-muos-arm64.muxapp` from [Releases](../../releases), copy it to the `ARCHIVE` folder on the SD card, then install it with Applications → Archive Manager.

### RetroPie

Add PixelBeam to RetroPie-Setup once:

```sh
git clone https://github.com/varadig/PixelBeam.git ~/RetroPie-Setup/ext/pixelbeam
```

Then install it from RetroPie Setup → Manage packages → optional packages → pixelbeam, and restart EmulationStation. Updates and removal are in the same menu.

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

The interface is available in English and Hungarian (menu → Language).

## Troubleshooting

- The devices don't see each other: put both on the same Wi-Fi, turn off client isolation on the router, or add the other device by IP address.
- Ports: 47800/udp (discovery), 47801/tcp (transfer).
- Log file: RetroPie `~/.config/pixelbeam/pixelbeam.log`, muOS `MUOS/application/PixelBeam/data/pixelbeam.log`.

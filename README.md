# PixelBeam

ROM-ok megosztása retró kézikonzolok között helyi hálózaton.

Kipróbálva: GamePi20 (RetroPie 4.8.12) és Anbernic (muOS 2606.0).

## Telepítés

Töltsd le a készülékhez illő csomagot a [Releases](../../releases) oldalról. Kell hozzá SSH a készüléken.

| Készülék | Csomag | Felhasználó |
|---|---|---|
| RetroPie | `pixelbeam-<verzió>-retropie-armv6.tar.gz` | `pi` |
| muOS | `pixelbeam-<verzió>-muos-arm64.tar.gz` | `root` |

```sh
scp pixelbeam-0.1.0-muos-arm64.tar.gz root@<IP>:/tmp/
ssh root@<IP>
cd /tmp && tar -xzf pixelbeam-0.1.0-muos-arm64.tar.gz && sh pixelbeam-0.1.0-muos-arm64/install.sh
```

RetroPie-n ugyanez, `pi` felhasználóval és a `retropie-armv6` csomaggal; utána indítsd újra az EmulationStationt.

Indítás: RetroPie → Ports → PixelBeam; muOS → Applications → PixelBeam.

Forrásból, Windowsról: `scripts\deploy.ps1 -GamePiIP <IP> -AnbernicIP <IP>` (eltávolítás: `-Remove`).

## Gombok

A: kiválaszt · B: vissza · X: átviteli sor · Y: szűrő · L/R: lapozás · Start: menü · Select+Start: kilépés

## Hibaelhárítás

- Nem látják egymást: legyen mindkettő ugyanazon a Wi-Fi-n; a routeren a kliensizoláció legyen kikapcsolva; vagy add meg kézzel a másik gép IP-címét.
- Portok: 47800/udp (felderítés), 47801/tcp (átvitel).
- Naplófájl: RetroPie `~/.config/pixelbeam/pixelbeam.log`, muOS `MUOS/application/PixelBeam/data/pixelbeam.log`.

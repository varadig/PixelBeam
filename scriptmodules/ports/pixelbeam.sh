#!/usr/bin/env bash

rp_module_id="pixelbeam"
rp_module_desc="PixelBeam - share ROMs between handhelds over Wi-Fi"
rp_module_help="Start it from the Ports menu."
rp_module_section="opt"
rp_module_flags="!all arm !aarch64"

function __binary_url_pixelbeam() {
    echo "https://github.com/varadig/PixelBeam/releases/latest/download/pixelbeam-retropie-armv6.tar.gz"
}

function install_bin_pixelbeam() {
    downloadAndExtract "$(__binary_url_pixelbeam)" "$md_inst" --strip-components=1
}

function configure_pixelbeam() {
    addPort "$md_id" "pixelbeam" "PixelBeam" "$md_inst/launch.sh"

    local cover="$home/.emulationstation/downloaded_images/ports/PixelBeam.png"
    if [[ "$md_mode" == "remove" ]]; then
        rm -f "$cover"
        return
    fi

    sudo -u "$__user" install -D -m 644 "$md_inst/cover.png" "$cover"
    sudo -u "$__user" HOME="$home" python3 "$md_inst/gamelist.py" ||
        md_ret_info+=("The cover could not be added to the game list.")
}

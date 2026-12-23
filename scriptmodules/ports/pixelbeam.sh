#!/usr/bin/env bash

rp_module_id="pixelbeam"
rp_module_desc="PixelBeam - share ROMs between handhelds over Wi-Fi"
rp_module_help="Start it from the Ports menu."
rp_module_section="opt"
rp_module_flags=""

function __binary_url_pixelbeam() {
    local arch="armv6"
    case "$(dpkg --print-architecture)" in
        arm64) arch="arm64" ;;
        amd64) arch="amd64" ;;
        i386) arch="386" ;;
    esac
    echo "https://github.com/varadig/PixelBeam/releases/latest/download/pixelbeam-retropie-$arch.tar.gz"
}

function install_bin_pixelbeam() {
    downloadAndExtract "$(__binary_url_pixelbeam)" "$md_inst" --strip-components=1
}

function configure_pixelbeam() {
    addPort "$md_id" "pixelbeam" "PixelBeam" "$md_inst/launch.sh"

    local cover="$home/.emulationstation/downloaded_images/ports/PixelBeam.png"
    if [[ "$md_mode" == "remove" ]]; then
        [[ -x "$md_inst/pixelbeam" ]] && sudo -u "$__user" "$md_inst/pixelbeam" --daemon-stop
        sed -i "/# pixelbeam\$/d" "$configdir/all/autostart.sh"
        rm -f "$cover"
        return
    fi

    sudo -u "$__user" install -D -m 644 "$md_inst/cover.png" "$cover"
    sudo -u "$__user" HOME="$home" python3 "$md_inst/gamelist.py" ||
        md_ret_info+=("The cover could not be added to the game list.")
}

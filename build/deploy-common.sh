# Sourced by the deploy scripts, after common.sh.
STAGE=

stage() { # name
    STAGE="dist/pkg-$1"
    mkdir -p "$STAGE"
}

# A CRLF line ending would break the script on the device.
text() { tr -d '\r' <"$1" >"$STAGE/$2"; }

install_on() { # user@host name
    # COPYFILE_DISABLE keeps the macOS "._" files out.
    COPYFILE_DISABLE=1 tar -cf "dist/pkg-$2.tar" -C "$STAGE" .
    echo "The password is asked twice: upload, install."
    scp "dist/pkg-$2.tar" "$1:/tmp/pixelbeam-pkg.tar" || scp -O "dist/pkg-$2.tar" "$1:/tmp/pixelbeam-pkg.tar"
    ssh -t "$1" 'mkdir -p /tmp/pixelbeam-pkg && tar -xf /tmp/pixelbeam-pkg.tar -C /tmp/pixelbeam-pkg && sh /tmp/pixelbeam-pkg/install.sh'
}

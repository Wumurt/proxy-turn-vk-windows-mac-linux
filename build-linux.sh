#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

if [[ $(go env GOHOSTOS) != linux ]]; then
    echo "Запустите сборку в Linux." >&2
    exit 1
fi

arch=$(go env GOHOSTARCH)
case "$arch" in
    amd64|arm64) ;;
    *) echo "Архитектура $arch не поддерживается." >&2; exit 1 ;;
esac

pkg-config --exists --print-errors gtk+-3.0 webkit2gtk-4.1 ayatana-appindicator3-0.1
version=$(sed -nE 's/^const AppVersion = "([0-9.]+)"[[:space:]]*$/\1/p' app.go)
[[ -n "$version" ]]
name="WinDTT-v${version}-linux-${arch}"
out="$PWD/build/bin"
mkdir -p "$out" assets/server

# Имя входного embed-файла общее с Windows и macOS, формат внутри — ELF.
(cd go_client && GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o ../wdtt-client.exe .)
(cd server_src && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o ../assets/server/wdtt-server .)
GOOS=linux GOARCH="$arch" CGO_ENABLED=1 go build -mod=readonly -trimpath -tags production,webkit2_41 -ldflags="-s -w" -o "$out/windtt" .

tar -czf "$out/$name.tar.gz" -C "$out" windtt -C "$PWD" LICENSE

if command -v dpkg-deb >/dev/null; then
    GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" \
        -o "$out/windtt-system-vpn" ./cmd/windtt-system-vpn
    package=$(mktemp -d)
    trap 'rm -rf -- "$package"' EXIT
    # Совместимость с более ранней Ubuntu зависит от реально нужных символов.
    libc=$(readelf --version-info "$out/windtt" |
        sed -nE 's/.*Name: GLIBC_([0-9.]+).*/\1/p' | sort -V | tail -n 1)
    install -Dm755 "$out/windtt" "$package/usr/bin/windtt"
    install -Dm755 "$out/windtt-system-vpn" "$package/usr/libexec/windtt-system-vpn"
    install -Dm644 build/appicon.png "$package/usr/share/icons/hicolor/256x256/apps/windtt.png"
    install -Dm644 build/linux/windtt.desktop "$package/usr/share/applications/windtt.desktop"
    install -Dm644 build/linux/windtt-vpn.desktop "$package/usr/share/applications/windtt-vpn.desktop"
    install -Dm644 LICENSE "$package/usr/share/doc/windtt/copyright"
    mkdir -p "$package/DEBIAN"
    cat > "$package/DEBIAN/control" <<EOF
Package: windtt
Version: $version
Architecture: $arch
Maintainer: WinDTT Project
Section: net
Priority: optional
Depends: libc6 (>= $libc), libglib2.0-0t64 | libglib2.0-0, libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0, libjavascriptcoregtk-4.1-0, libayatana-appindicator3-1, ca-certificates
Recommends: libglib2.0-bin, gsettings-desktop-schemas, dconf-gsettings-backend, wireguard-tools, iproute2, nftables, pkexec, systemd-resolved
Description: Desktop client for WireGuard over VK TURN
 Provides local SOCKS5 and HTTP proxies and rule-based routing.
EOF
    dpkg-deb --root-owner-group --build "$package" "$out/$name.deb"
fi

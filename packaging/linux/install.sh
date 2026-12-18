#!/bin/sh
# Installs SyncPods for the current user; no root needed.
#
#   ./install.sh                  install or update (the binary next to this
#                                 script, or the one built into dist/)
#   ./install.sh path/to/syncpods install that binary
#   ./install.sh --uninstall      remove SyncPods (settings are kept)
set -eu

here=$(cd "$(dirname "$0")" && pwd)
bin_dir=${XDG_BIN_HOME:-$HOME/.local/bin}
data_dir=${XDG_DATA_HOME:-$HOME/.local/share}
config_dir=${XDG_CONFIG_HOME:-$HOME/.config}
app_dir=$data_dir/applications
icon_dir=$data_dir/icons/hicolor/256x256/apps

refresh() {
    command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q "$app_dir" || true
    command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "$data_dir/icons/hicolor" || true
}

if [ "${1:-}" = "--uninstall" ]; then
    pkill -x syncpods 2>/dev/null || true
    rm -f "$bin_dir/syncpods" "$app_dir/syncpods.desktop" "$icon_dir/syncpods.png" \
        "$config_dir/autostart/syncpods.desktop"
    refresh
    echo "SyncPods was removed. Settings remain in $config_dir/syncpods."
    exit 0
fi

src=${1:-}
if [ -z "$src" ]; then
    case $(uname -m) in
        x86_64 | amd64) arch=amd64 ;;
        aarch64 | arm64) arch=arm64 ;;
        *) arch=$(uname -m) ;;
    esac
    for candidate in "$here/syncpods" "$here/../../dist/syncpods-linux-$arch"; do
        if [ -f "$candidate" ]; then
            src=$candidate
            break
        fi
    done
fi
if [ -z "$src" ] || [ ! -f "$src" ]; then
    echo "SyncPods binary not found. Build it first (./build.sh linux) or pass its path." >&2
    exit 1
fi

# The menu entry and icon sit next to this script (in the repository and in
# release archives alike).
assets=$here

mkdir -p "$bin_dir" "$app_dir" "$icon_dir"
# Replace a running copy safely: write a new file, then rename it.
cp "$src" "$bin_dir/syncpods.new"
chmod 755 "$bin_dir/syncpods.new"
mv -f "$bin_dir/syncpods.new" "$bin_dir/syncpods"
cp "$assets/syncpods.png" "$icon_dir/syncpods.png"
{
    grep -v '^Exec=' "$assets/syncpods.desktop"
    printf 'Exec="%s"\n' "$bin_dir/syncpods"
} > "$app_dir/syncpods.desktop"
refresh

echo "SyncPods is installed: $bin_dir/syncpods"
echo "Start it from the applications menu, or run: syncpods"
case ":$PATH:" in
    *":$bin_dir:"*) ;;
    *) echo "Note: $bin_dir is not in PATH; the menu entry works anyway." ;;
esac

# Checks that save a support request later.
if ! command -v bluetoothctl >/dev/null 2>&1 && ! busctl --system list 2>/dev/null | grep -q org.bluez; then
    echo "Warning: BlueZ (the Linux Bluetooth service) was not found. Install the 'bluez' package."
fi
if ! command -v pactl >/dev/null 2>&1 && ! command -v wpctl >/dev/null 2>&1; then
    echo "Tip: install pactl (pulseaudio-utils) or wpctl (wireplumber) for volume and balance control."
fi

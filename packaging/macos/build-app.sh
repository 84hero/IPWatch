#!/bin/bash
# 把编译好的 ipwatch 二进制打成可双击运行的 IPWatch.app，并压成 zip。
#
#   ./packaging/macos/build-app.sh <二进制路径> <版本号> <输出目录>
#
# 步骤：生成 AppIcon.icns → 组装 .app 骨架（Info.plist / MacOS / Resources）
#      → ad-hoc 签名（arm64 必须有签名才能跑）
#      → ditto 打包（普通 zip 会丢权限和签名，解压出来打不开）
set -euo pipefail

BIN="${1:?用法: build-app.sh <二进制> <版本> <输出目录>}"
VERSION="${2:?缺少版本号}"
OUTDIR="${3:?缺少输出目录}"

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
APP="$OUTDIR/IPWatch.app"

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

cp "$BIN" "$APP/Contents/MacOS/ipwatch"
chmod +x "$APP/Contents/MacOS/ipwatch"

# Info.plist（替换版本号）
sed "s/__VERSION__/$VERSION/g" "$ROOT/packaging/macos/Info.plist" > "$APP/Contents/Info.plist"
printf 'APPL????' > "$APP/Contents/PkgInfo"

# 图标：1024 png → iconset → icns
ICONSET="$OUTDIR/AppIcon.iconset"
rm -rf "$ICONSET"
mkdir -p "$ICONSET"
for size in 16 32 128 256 512; do
  sips -z $size $size "$ROOT/assets/icon-1024.png" --out "$ICONSET/icon_${size}x${size}.png" >/dev/null
  double=$((size * 2))
  sips -z $double $double "$ROOT/assets/icon-1024.png" --out "$ICONSET/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/AppIcon.icns"
rm -rf "$ICONSET"

# ad-hoc 签名：没有开发者证书也能在本机跑（对外分发仍需用户放行一次）
codesign --force --deep --sign - "$APP"
codesign --verify --deep --strict "$APP" || true

ZIP="$OUTDIR/IPWatch-${VERSION}-macos-universal.zip"
rm -f "$ZIP"
# ditto 保留资源叉、权限和签名；zip 命令会破坏 .app
ditto -c -k --sequesterRsrc --keepParent "$APP" "$ZIP"

echo "OK  $ZIP"
du -sh "$APP" "$ZIP"

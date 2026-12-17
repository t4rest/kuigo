#!/bin/bash
# Run from the repository root via make dmg, make pkg, or make installers.
set -euo pipefail

format="${1:?choose dmg or pkg}"
case "$format" in dmg|pkg) ;; *) echo "Expected dmg or pkg" >&2; exit 2 ;; esac

source_app=bin/kuigo.app
info="$source_app/Contents/Info.plist"
version=$(plutil -extract CFBundleShortVersionString raw "$info")
minimum=$(plutil -extract LSMinimumSystemVersion raw "$info")
identifier=$(plutil -extract CFBundleIdentifier raw "$info")
arch=$(lipo -archs "$source_app/Contents/MacOS/kuigo")
case "$arch" in arm64|x86_64) ;; *) echo "Expected a single Mac architecture, found $arch" >&2; exit 1 ;; esac
filename="KuiGo-$version-macOS-$arch.$format"
work=$(mktemp -d "${TMPDIR:-/tmp}/kuigo-installer.XXXXXX")
trap 'rm -rf "$work"' EXIT

# Work on copies so signing for distribution never alters the development build.
mkdir -p "$work/apps"
app="$work/apps/KuiGo.app"
ditto --noextattr --noqtn "$source_app" "$app"
app_id="${DEVELOPER_ID_APPLICATION:-}"
pkg_id="${DEVELOPER_ID_INSTALLER:-}"
if [[ "$format" == pkg && ( -n "$app_id" || -n "$pkg_id" ) ]]; then
    if [[ -z "$app_id" || -z "$pkg_id" ]]; then
        echo "Set both Developer ID identities for a signed PKG." >&2
        exit 1
    fi
fi

if [[ -n "$app_id" ]]; then
    codesign --force --options runtime --timestamp --sign "$app_id" "$app"
fi
codesign --verify --deep --strict "$app"

if [[ "$format" == dmg ]]; then
    "${WAILS:-wails3}" tool package --format dmg --name KuiGo --out "$work/apps" \
        --background build/darwin/dmg-background.png --volume-icon build/darwin/icons.icns \
        --window-width 540 --window-height 380
    image="$work/apps/KuiGo.dmg"
    if [[ -n "$app_id" ]]; then
        codesign --timestamp --identifier "$identifier.dmg" --sign "$app_id" "$image"
        codesign --verify --strict "$image"
    fi
    hdiutil verify "$image"
    mv "$image" "bin/$filename"
else
    mkdir "$work/tools"
    cli="$work/tools/kubectl-kuigo"
    install -m 755 bin/kubectl-kuigo "$cli"
    lipo -verify_arch "$arch" "$cli"
    if [[ -n "$app_id" ]]; then
        codesign --force --options runtime --timestamp --sign "$app_id" --identifier "$identifier.plugin" "$cli"
    else
        codesign --force --sign - --identifier "$identifier.plugin" "$cli"
    fi
    codesign --verify --strict "$cli"

    # Prevent Installer from finding the source checkout or another copy of
    # KuiGo and upgrading it in place instead of installing in /Applications.
    pkgbuild --analyze --root "$work/apps" "$work/components.plist"
    plutil -replace 0.BundleIsRelocatable -bool NO "$work/components.plist"
    pkgbuild --root "$work/apps" --component-plist "$work/components.plist" \
        --install-location /Applications --identifier "$identifier.app" --version "$version" "$work/app.pkg"
    pkgbuild --root "$work/tools" --install-location /usr/local/bin \
        --identifier "$identifier.plugin" --version "$version" "$work/cli.pkg"

    cat > "$work/Distribution" <<XML
<?xml version="1.0" encoding="utf-8"?>
<installer-gui-script minSpecVersion="2">
  <title>KuiGo $version</title>
  <options customize="allow" require-scripts="false" hostArchitectures="$arch"/>
  <domains enable_localSystem="true" enable_currentUserHome="false" enable_anywhere="false"/>
  <volume-check><allowed-os-versions><os-version min="$minimum"/></allowed-os-versions></volume-check>
  <choices-outline>
    <line choice="app"/>
    <line choice="cli"/>
  </choices-outline>
  <choice id="app" title="KuiGo" selected="true" enabled="false"
          description="Install KuiGo in /Applications.">
    <pkg-ref id="$identifier.app"/>
  </choice>
  <choice id="cli" title="kubectl plugin" start_selected="true"
          description="Install /usr/local/bin/kubectl-kuigo to launch KuiGo with kubectl kuigo. Requires kubectl.">
    <pkg-ref id="$identifier.plugin"/>
  </choice>
  <pkg-ref id="$identifier.app" version="$version">app.pkg</pkg-ref>
  <pkg-ref id="$identifier.plugin" version="$version">cli.pkg</pkg-ref>
</installer-gui-script>
XML
    if [[ -n "$pkg_id" ]]; then
        productbuild --distribution "$work/Distribution" --package-path "$work" \
            --sign "$pkg_id" --timestamp "$work/$filename"
        pkgutil --check-signature "$work/$filename"
    else
        productbuild --distribution "$work/Distribution" --package-path "$work" "$work/$filename"
    fi

    # Check the actual archived payload without running Installer or using sudo.
    pkgutil --expand-full "$work/$filename" "$work/check"
    codesign --verify --deep --strict "$work/check/app.pkg/Payload/KuiGo.app"
    cmp "$cli" "$work/check/cli.pkg/Payload/kubectl-kuigo"
    mv "$work/$filename" "bin/$filename"
fi

echo "Created bin/$filename"
if [[ -z "$app_id" ]]; then
    echo "Local build only. No Developer ID signature or Apple notarization."
fi

package assets

import _ "embed"

// IconPNG holds the embedded application icon bytes.
//
//go:embed icon.png
var IconPNG []byte

// TrayIconPNG is a 64 px copy of the icon for the system tray. On Linux the
// tray receives raw pixels, so the full-size icon would be 4 MiB per update.
//
//go:embed icon-64.png
var TrayIconPNG []byte

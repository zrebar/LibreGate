package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/zrebar/LibreGate/internal/config"
	"github.com/zrebar/LibreGate/internal/vpn"
)

// libreTheme provides a refined, high-contrast modern palette and spacing for LibreGate.
type libreTheme struct {
	base fyne.Theme
	mode string // config.ThemeSystem, config.ThemeDark, config.ThemeLight
}

func newLibreTheme(mode string) *libreTheme {
	return &libreTheme{
		base: theme.DefaultTheme(),
		mode: mode,
	}
}

func (t *libreTheme) effectiveVariant(v fyne.ThemeVariant) fyne.ThemeVariant {
	switch t.mode {
	case config.ThemeDark:
		return theme.VariantDark
	case config.ThemeLight:
		return theme.VariantLight
	default:
		return v
	}
}

func (t *libreTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	v := t.effectiveVariant(variant)
	if v == theme.VariantLight {
		switch name {
		case theme.ColorNameBackground:
			return color.NRGBA{R: 241, G: 245, B: 249, A: 255} // #F1F5F9
		case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255} // #FFFFFF
		case theme.ColorNameInputBackground:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		case theme.ColorNameInputBorder:
			return color.NRGBA{R: 203, G: 213, B: 225, A: 255} // #CBD5E1
		case theme.ColorNameButton:
			return color.NRGBA{R: 226, G: 232, B: 240, A: 255} // #E2E8F0
		case theme.ColorNameHover:
			return color.NRGBA{R: 203, G: 213, B: 225, A: 140}
		case theme.ColorNameSelection:
			return color.NRGBA{R: 37, G: 99, B: 235, A: 38}
		case theme.ColorNamePrimary:
			return color.NRGBA{R: 37, G: 99, B: 235, A: 255} // #2563EB
		case theme.ColorNameSuccess:
			return color.NRGBA{R: 5, G: 150, B: 105, A: 255} // #059669
		case theme.ColorNameWarning:
			return color.NRGBA{R: 217, G: 119, B: 6, A: 255} // #D97706
		case theme.ColorNameError:
			return color.NRGBA{R: 220, G: 38, B: 38, A: 255} // #DC2626
		case theme.ColorNameSeparator:
			return color.NRGBA{R: 203, G: 213, B: 225, A: 255} // #CBD5E1
		case theme.ColorNameForeground:
			return color.NRGBA{R: 15, G: 23, B: 42, A: 255} // #0F172A
		case theme.ColorNamePlaceHolder:
			return color.NRGBA{R: 71, G: 85, B: 105, A: 255} // #475569, 5.6:1 or better on every light surface
		case theme.ColorNameForegroundOnPrimary, theme.ColorNameForegroundOnError, theme.ColorNameForegroundOnSuccess:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
		return t.base.Color(name, v)
	}

	// Dark theme palette (refined deep obsidian & slate)
	switch name {
	case theme.ColorNameBackground:
		return color.NRGBA{R: 11, G: 17, B: 32, A: 255} // #0B1120
	case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
		return color.NRGBA{R: 19, G: 28, B: 46, A: 255} // #131C2E
	case theme.ColorNameInputBackground:
		return color.NRGBA{R: 15, G: 23, B: 42, A: 255} // #0F172A
	case theme.ColorNameInputBorder:
		return color.NRGBA{R: 51, G: 65, B: 85, A: 255} // #334155
	case theme.ColorNameButton:
		return color.NRGBA{R: 30, G: 41, B: 59, A: 255} // #1E293B
	case theme.ColorNameHover:
		return color.NRGBA{R: 51, G: 65, B: 85, A: 160}
	case theme.ColorNameSelection:
		return color.NRGBA{R: 59, G: 130, B: 246, A: 60}
	case theme.ColorNamePrimary:
		return color.NRGBA{R: 59, G: 130, B: 246, A: 255} // #3B82F6
	case theme.ColorNameSuccess:
		return color.NRGBA{R: 16, G: 185, B: 129, A: 255} // #10B981
	case theme.ColorNameWarning:
		return color.NRGBA{R: 245, G: 158, B: 11, A: 255} // #F59E0B
	case theme.ColorNameError:
		return color.NRGBA{R: 239, G: 68, B: 68, A: 255} // #EF4444
	case theme.ColorNameSeparator:
		return color.NRGBA{R: 30, G: 41, B: 59, A: 255} // #1E293B
	case theme.ColorNameForeground:
		return color.NRGBA{R: 241, G: 245, B: 249, A: 255} // #F1F5F9
	case theme.ColorNameForegroundOnPrimary, theme.ColorNameForegroundOnError, theme.ColorNameForegroundOnSuccess:
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 148, G: 163, B: 184, A: 255} // #94A3B8
	}
	return t.base.Color(name, v)
}

var (
	iconStarFilled  = fyne.NewStaticResource("star-filled.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="#F59E0B"><path d="M12 2l3.09 6.26L22 9.27l-5 4.87 1.18 6.88L12 17.77l-6.18 3.25L7 14.14 2 9.27l6.91-1.01L12 2z"/></svg>`))
	iconStarOutline = fyne.NewStaticResource("star-outline.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="#64748B"><path d="M22 9.24l-7.19-.62L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21 12 17.27 18.18 21l-1.63-7.03L22 9.24zM12 15.4l-3.76 2.27 1-4.28-3.32-2.88 4.38-.38L12 6.1l1.71 4.04 4.38.38-3.32 2.88 1 4.28L12 15.4z"/></svg>`))
)

func (t *libreTheme) Font(style fyne.TextStyle) fyne.Resource {
	return t.base.Font(style)
}

func (t *libreTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *libreTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNamePadding:
		return 6
	case theme.SizeNameInnerPadding:
		return 9
	case theme.SizeNameInputRadius:
		return 8
	case theme.SizeNameText:
		return 13.5
	case theme.SizeNameSubHeadingText:
		return 15.5
	case theme.SizeNameHeadingText:
		return 19
	}
	return t.base.Size(name)
}

// stateAccentColor returns the semantic indicator color for a VPN connection state.
func stateAccentColor(state vpn.ConnectionState) color.NRGBA {
	switch state {
	case vpn.StateConnected:
		return color.NRGBA{R: 16, G: 185, B: 129, A: 255} // Emerald
	case vpn.StateConnecting, vpn.StateReconnecting, vpn.StateDisconnecting:
		return color.NRGBA{R: 245, G: 158, B: 11, A: 255} // Amber
	case vpn.StateError:
		return color.NRGBA{R: 239, G: 68, B: 68, A: 255} // Crimson
	default:
		return color.NRGBA{R: 100, G: 116, B: 139, A: 255} // Slate
	}
}

func surfaceCardColor() color.Color {
	return theme.Color(theme.ColorNameOverlayBackground)
}

func surfaceBorderColor() color.Color {
	return theme.Color(theme.ColorNameSeparator)
}

func mutedTextColor() color.Color {
	return theme.Color(theme.ColorNamePlaceHolder)
}

func primaryTextColor() color.Color {
	return theme.Color(theme.ColorNameForeground)
}

// textPalette holds the colors used for small colored text. Each one reads
// at 4.5:1 or better on the theme's page, card, hover and selected-row
// backgrounds; the light theme needs darker shades of the same hues.
type textPalette struct {
	good, medium, bad, info color.NRGBA
}

var (
	darkText = textPalette{
		good:   color.NRGBA{R: 16, G: 185, B: 129, A: 255},  // emerald-500
		medium: color.NRGBA{R: 245, G: 158, B: 11, A: 255},  // amber-500
		bad:    color.NRGBA{R: 248, G: 113, B: 113, A: 255}, // red-400
		info:   color.NRGBA{R: 56, G: 189, B: 248, A: 255},  // sky-400
	}
	lightText = textPalette{
		good:   color.NRGBA{R: 6, G: 95, B: 70, A: 255},   // emerald-800
		medium: color.NRGBA{R: 146, G: 64, B: 14, A: 255}, // amber-800
		bad:    color.NRGBA{R: 185, G: 28, B: 28, A: 255}, // red-700
		info:   color.NRGBA{R: 7, G: 89, B: 133, A: 255},  // sky-800
	}
)

// textColors returns the palette for the theme currently shown.
func textColors() textPalette {
	if isLightTheme() {
		return lightText
	}
	return darkText
}

// isLightTheme reports whether the current theme has a light background.
func isLightTheme() bool {
	r, g, b, _ := theme.Color(theme.ColorNameBackground).RGBA()
	return 0.2126*float64(r)+0.7152*float64(g)+0.0722*float64(b) > 0.5*0xffff
}

func pingQualityColor(ms int) color.Color {
	p := textColors()
	switch {
	case ms <= 0:
		return mutedTextColor()
	case ms <= 60:
		return p.good
	case ms <= 150:
		return p.medium
	default:
		return p.bad
	}
}

func pingNoReplyColor() color.Color {
	return textColors().bad
}

func speedQualityColor(bps int64) color.Color {
	p := textColors()
	switch {
	case bps >= 150_000_000:
		return p.good
	case bps >= 40_000_000:
		return p.info
	default:
		return primaryTextColor()
	}
}

// logLevelColor colors the level column of the log viewer.
func logLevelColor(level string) color.Color {
	p := textColors()
	switch level {
	case "ERROR":
		return p.bad
	case "WARN":
		return p.medium
	}
	return p.good
}

func protocolBadgeColor(proto string) color.NRGBA {
	switch proto {
	case "TCP":
		return color.NRGBA{R: 59, G: 130, B: 246, A: 42}
	case "UDP":
		return color.NRGBA{R: 139, G: 92, B: 246, A: 42}
	default:
		return color.NRGBA{R: 100, G: 116, B: 139, A: 32}
	}
}

func countryBadgeBg(custom bool) color.NRGBA {
	if custom {
		return color.NRGBA{R: 16, G: 185, B: 129, A: 45}
	}
	return color.NRGBA{R: 59, G: 130, B: 246, A: 38}
}

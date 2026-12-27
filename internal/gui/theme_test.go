package gui

import (
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/zrebar/LibreGate/internal/config"
)

// contrastRatio is the WCAG 2 contrast ratio between two opaque colors.
func contrastRatio(a, b color.Color) float64 {
	lum := func(c color.Color) float64 {
		r, g, bl, _ := c.RGBA()
		ch := func(v uint32) float64 {
			s := float64(v) / 0xffff
			if s <= 0.03928 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(bl)
	}
	la, lb := lum(a), lum(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// blend draws a possibly translucent color over an opaque background.
func blend(fg, bg color.Color) color.Color {
	n := color.NRGBAModel.Convert(fg).(color.NRGBA)
	b := color.NRGBAModel.Convert(bg).(color.NRGBA)
	a := float64(n.A) / 255
	mix := func(f, g uint8) uint8 { return uint8(math.Round(float64(f)*a + float64(g)*(1-a))) }
	return color.NRGBA{R: mix(n.R, b.R), G: mix(n.G, b.G), B: mix(n.B, b.B), A: 255}
}

func TestSmallTextContrast(t *testing.T) {
	for _, mode := range []string{config.ThemeLight, config.ThemeDark} {
		t.Run(mode, func(t *testing.T) {
			a := test.NewTempApp(t)
			a.Settings().SetTheme(newLibreTheme(mode))
			if isLightTheme() != (mode == config.ThemeLight) {
				t.Fatalf("isLightTheme() = %v", isLightTheme())
			}

			page := theme.Color(theme.ColorNameBackground)
			backgrounds := map[string]color.Color{
				"page":         page,
				"card":         theme.Color(theme.ColorNameOverlayBackground),
				"hovered row":  blend(theme.Color(theme.ColorNameHover), page),
				"selected row": blend(theme.Color(theme.ColorNameSelection), page),
			}
			p := textColors()
			texts := map[string]color.Color{
				"good (fast ping/speed, download)":  p.good,
				"medium (ping 61-150 ms)":           p.medium,
				"bad (slow ping, no reply, errors)": p.bad,
				"info (speed, upload)":              p.info,
				"muted text":                        mutedTextColor(),
			}
			for tn, tc := range texts {
				for bn, bc := range backgrounds {
					if r := contrastRatio(tc, bc); r < 4.5 {
						t.Errorf("%s on %s: %.2f:1, want at least 4.5:1", tn, bn, r)
					}
				}
			}
		})
	}
}

var _ fyne.Theme = (*libreTheme)(nil)

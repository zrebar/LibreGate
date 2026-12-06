package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"fyne.io/fyne/v2"

	"github.com/zrebar/LibreGate/internal/vpn"
)

type trayIconSet struct {
	base       fyne.Resource
	connected  fyne.Resource
	connecting fyne.Resource
	errorIcon  fyne.Resource
}

func newTrayIconSet(basePNG []byte) *trayIconSet {
	baseRes := fyne.NewStaticResource("tray-base.png", basePNG)
	return &trayIconSet{
		base:       baseRes,
		connected:  badgeTrayIcon(basePNG, "tray-connected.png", color.NRGBA{R: 16, G: 185, B: 129, A: 255}, baseRes),
		connecting: badgeTrayIcon(basePNG, "tray-connecting.png", color.NRGBA{R: 245, G: 158, B: 11, A: 255}, baseRes),
		errorIcon:  badgeTrayIcon(basePNG, "tray-error.png", color.NRGBA{R: 239, G: 68, B: 68, A: 255}, baseRes),
	}
}

func (s *trayIconSet) forState(state vpn.ConnectionState) fyne.Resource {
	if s == nil {
		return nil
	}
	switch state {
	case vpn.StateConnected:
		return s.connected
	case vpn.StateConnecting, vpn.StateReconnecting, vpn.StateDisconnecting:
		return s.connecting
	case vpn.StateError:
		return s.errorIcon
	default:
		return s.base
	}
}

// badgeTrayIcon overlays a crisp circular status badge onto the bottom-right corner of basePNG.
func badgeTrayIcon(basePNG []byte, name string, badgeColor color.NRGBA, fallback fyne.Resource) fyne.Resource {
	src, err := png.Decode(bytes.NewReader(basePNG))
	if err != nil {
		return fallback
	}
	bounds := src.Bounds()
	dst := image.NewNRGBA(bounds)
	draw.Draw(dst, bounds, src, bounds.Min, draw.Src)

	w := bounds.Dx()
	h := bounds.Dy()
	r := max(min(w, h)/5, 3)
	cx := bounds.Max.X - r - max(w/16, 1)
	cy := bounds.Max.Y - r - max(h/16, 1)
	borderR := r + max(r/4, 1)
	ringColor := color.NRGBA{R: 11, G: 17, B: 32, A: 240}

	for y := cy - borderR; y <= cy+borderR; y++ {
		if y < bounds.Min.Y || y >= bounds.Max.Y {
			continue
		}
		for x := cx - borderR; x <= cx+borderR; x++ {
			if x < bounds.Min.X || x >= bounds.Max.X {
				continue
			}
			dx := x - cx
			dy := y - cy
			distSq := dx*dx + dy*dy
			if distSq <= r*r {
				dst.SetNRGBA(x, y, badgeColor)
			} else if distSq <= borderR*borderR {
				dst.SetNRGBA(x, y, ringColor)
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return fallback
	}
	return fyne.NewStaticResource(name, buf.Bytes())
}

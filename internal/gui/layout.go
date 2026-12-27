package gui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// allProtocols is the protocol filter's "no filter" choice.
const allProtocols = "All protocols"

// minWidthLayout stretches its objects to fill the container and keeps the
// container at least width wide.
type minWidthLayout struct{ width float32 }

func (l minWidthLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	s := fyne.NewSize(l.width, 0)
	for _, o := range objects {
		s = s.Max(o.MinSize())
	}
	return s
}

func (l minWidthLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Resize(size)
		o.Move(fyne.NewPos(0, 0))
	}
}

// widestLabel returns the label that is widest in the current text style.
func widestLabel(labels []string) string {
	var best string
	var bestW float32
	for _, l := range labels {
		if w := fyne.MeasureText(l, theme.TextSize(), fyne.TextStyle{}).Width; w > bestW {
			best, bestW = l, w
		}
	}
	return best
}

// colSpec defines a column in the server table: either fixed pixel width or proportional flex weight.
type colSpec struct {
	fixed  float32
	weight float32
}

// serverColumns defines the shared column proportions for both the sticky header and every list row.
var serverColumns = []colSpec{
	{fixed: 38},    // Favorite star
	{weight: 1.15}, // Country badge + name
	{weight: 1.45}, // Server hostname + IP
	{fixed: 100},   // Speed
	{fixed: 82},    // Ping
	{fixed: 92},    // Protocol + Port pill
	{fixed: 68},    // Score
	{fixed: 112},   // Action button
}

type columnLayout struct {
	cols []colSpec
	gap  float32
	// trail is empty space kept at the right so the list's scrollbar never
	// covers the last column; the header keeps the same space to stay aligned.
	trail float32
}

func newServerRowLayout() fyne.Layout {
	return &columnLayout{cols: serverColumns, gap: 8, trail: theme.Size(theme.SizeNameScrollBar)}
}

func (l *columnLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var minW, minH float32
	for i, obj := range objects {
		if i >= len(l.cols) {
			break
		}
		ms := obj.MinSize()
		if l.cols[i].fixed > 0 {
			minW += l.cols[i].fixed
		} else {
			minW += max(ms.Width, 90)
		}
		if ms.Height > minH {
			minH = ms.Height
		}
	}
	if len(objects) > 1 {
		minW += l.gap * float32(len(objects)-1)
	}
	minW += l.trail
	return fyne.NewSize(minW, max(minH, 42))
}

func (l *columnLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	n := min(len(objects), len(l.cols))
	if n == 0 {
		return
	}

	var fixedTotal float32
	var weightTotal float32
	for i := 0; i < n; i++ {
		if l.cols[i].fixed > 0 {
			fixedTotal += l.cols[i].fixed
		} else {
			weightTotal += l.cols[i].weight
		}
	}

	gaps := l.gap * float32(n-1)
	flexSpace := max(size.Width-fixedTotal-gaps-l.trail, 0)

	x := float32(0)
	for i := 0; i < n; i++ {
		var w float32
		if l.cols[i].fixed > 0 {
			w = l.cols[i].fixed
		} else if weightTotal > 0 {
			w = flexSpace * (l.cols[i].weight / weightTotal)
		}

		obj := objects[i]
		h := obj.MinSize().Height
		if h <= 0 || h > size.Height {
			h = size.Height
		}
		y := (size.Height - h) / 2
		obj.Resize(fyne.NewSize(w, h))
		obj.Move(fyne.NewPos(x, y))
		x += w + l.gap
	}
}

package gui

import "fyne.io/fyne/v2"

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
}

func newServerRowLayout() fyne.Layout {
	return &columnLayout{cols: serverColumns, gap: 8}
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
	flexSpace := max(size.Width-fixedTotal-gaps, 0)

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

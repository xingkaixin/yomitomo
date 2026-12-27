package host

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"math"
)

func (h *Host) handleCaptureRegion(args []json.RawMessage) (any, error) {
	req, err := decodeArg[struct {
		X      int `json:"x"`
		Y      int `json:"y"`
		Width  int `json:"width"`
		Height int `json:"height"`
	}](args, 0)
	if err != nil || req.Width <= 0 || req.Height <= 0 || req.Width > 16384 || req.Height > 16384 {
		return nil, nil
	}
	h.mu.Lock()
	mv := h.mainView
	win := h.mainWin
	h.mu.Unlock()
	if mv == nil {
		return nil, nil
	}
	pngBytes, err := mv.CapturePage()
	if err != nil || len(pngBytes) == 0 {
		return nil, nil
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, nil
	}
	bounds := img.Bounds()
	imgW, imgH := bounds.Dx(), bounds.Dy()
	if imgW <= 0 || imgH <= 0 {
		return nil, nil
	}
	scaleX := 1.0
	scaleY := 1.0
	if win != nil {
		if w, h := win.Size(); w > 0 && h > 0 {
			scaleX = float64(imgW) / float64(w)
			scaleY = float64(imgH) / float64(h)
		}
	}
	x0 := clampInt(int(math.Round(float64(req.X)*scaleX)), 0, imgW-1)
	y0 := clampInt(int(math.Round(float64(req.Y)*scaleY)), 0, imgH-1)
	x1 := clampInt(int(math.Round(float64(req.X+req.Width)*scaleX)), x0+1, imgW)
	y1 := clampInt(int(math.Round(float64(req.Y+req.Height)*scaleY)), y0+1, imgH)
	cw, ch := x1-x0, y1-y0
	if cw <= 0 || ch <= 0 {
		return nil, nil
	}
	bgra := make([]byte, cw*ch*4)
	off := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			r, g, b, a := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			bgra[off] = byte(b >> 8)
			bgra[off+1] = byte(g >> 8)
			bgra[off+2] = byte(r >> 8)
			bgra[off+3] = byte(a >> 8)
			off += 4
		}
	}
	return map[string]any{
		"width":  cw,
		"height": ch,
		"pixels": base64.StdEncoding.EncodeToString(bgra),
	}, nil
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

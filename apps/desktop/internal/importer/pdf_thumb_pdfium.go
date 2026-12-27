package importer

import (
	"bytes"
	"context"
	"image/jpeg"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/pdfium"
)

const (
	pdfThumbTargetWidth = 300.0
	pdfThumbMaxHeight   = 600.0
	pdfThumbJPEGQuality = 72
)

var (
	pdfiumWasmMu   sync.Mutex
	pdfiumWasmFS   fs.FS
	pdfiumWasmData []byte
)

func SetPDFiumFS(files fs.FS) {
	pdfiumWasmMu.Lock()
	pdfiumWasmFS = files
	pdfiumWasmData = nil
	pdfiumWasmMu.Unlock()
}

func loadPDFiumWasm() ([]byte, error) {
	pdfiumWasmMu.Lock()
	if len(pdfiumWasmData) > 0 {
		data := pdfiumWasmData
		pdfiumWasmMu.Unlock()
		return data, nil
	}
	files := pdfiumWasmFS
	pdfiumWasmMu.Unlock()

	var (
		data []byte
		err  error
	)
	if files != nil {
		data, err = fs.ReadFile(files, "pdfium/pdfium.wasm")
	}
	if len(data) == 0 {
		for _, candidate := range []string{
			"node_modules/@embedpdf/pdfium/dist/pdfium.wasm",
			"apps/desktop/node_modules/@embedpdf/pdfium/dist/pdfium.wasm",
			"../../node_modules/@embedpdf/pdfium/dist/pdfium.wasm",
		} {
			if raw, readErr := os.ReadFile(filepath.FromSlash(candidate)); readErr == nil && len(raw) > 0 {
				data, err = raw, nil
				break
			}
		}
	}
	if len(data) == 0 {
		return nil, err
	}
	pdfiumWasmMu.Lock()
	pdfiumWasmData = data
	pdfiumWasmMu.Unlock()
	return data, nil
}

func RenderPDFThumbnailFromDocument(doc *pdfium.Document) ([]byte, int) {
	if doc == nil || len(doc.Pages) == 0 {
		return nil, 0
	}
	pageCount := len(doc.Pages)
	size := doc.Pages[0]
	w, h, ok := pdfThumbDimensions(float64(size.Width), float64(size.Height))
	if !ok {
		return nil, pageCount
	}
	img, err := doc.Render(0, w, h)
	if err != nil || img == nil {
		return nil, pageCount
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: pdfThumbJPEGQuality}); err != nil {
		return nil, pageCount
	}
	return out.Bytes(), pageCount
}

func RenderPDFThumbnailWithPDFium(ctx context.Context, wasm, pdfBytes []byte) ([]byte, int) {
	if len(wasm) == 0 || len(pdfBytes) == 0 {
		return nil, 0
	}
	doc, err := pdfium.Open(ctx, wasm, pdfBytes)
	if err != nil {
		return nil, 0
	}
	defer doc.Close()
	return RenderPDFThumbnailFromDocument(doc)
}

func pdfThumbDimensions(pageW, pageH float64) (int, int, bool) {
	if pageW <= 0 || pageH <= 0 || math.IsNaN(pageW) || math.IsNaN(pageH) {
		return 0, 0, false
	}
	scale := math.Min(pdfThumbTargetWidth/pageW, pdfThumbMaxHeight/pageH)
	if scale > 2.0 {
		scale = 2.0
	}
	if scale < 0.01 {
		return 0, 0, false
	}
	w := int(math.Round(pageW * scale))
	h := int(math.Round(pageH * scale))
	if w <= 0 || h <= 0 || w > 1200 || h > 2400 {
		return 0, 0, false
	}
	return w, h, true
}

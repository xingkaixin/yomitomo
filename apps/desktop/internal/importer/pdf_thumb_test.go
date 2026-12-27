package importer

import (
	"bytes"
	"errors"
	"image/jpeg"
	"os"
	"testing"
)

func TestRenderPDFThumbnailWithPDFium(t *testing.T) {
	wasm, err := os.ReadFile("../../node_modules/@embedpdf/pdfium/dist/pdfium.wasm")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("install desktop dependencies for PDFium")
	}
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../testdata/river.pdf")
	if err != nil {
		t.Fatal(err)
	}
	thumb, pageCount := RenderPDFThumbnailWithPDFium(t.Context(), wasm, raw)
	if pageCount < 1 {
		t.Fatalf("expected pageCount >= 1, got %d", pageCount)
	}
	if len(thumb) == 0 {
		t.Fatalf("expected non-empty JPEG thumbnail bytes")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(thumb))
	if err != nil {
		t.Fatalf("decode JPEG thumbnail: %v", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 300 || cfg.Height > 600 {
		t.Fatalf("unexpected thumbnail dimensions: %dx%d", cfg.Width, cfg.Height)
	}
}

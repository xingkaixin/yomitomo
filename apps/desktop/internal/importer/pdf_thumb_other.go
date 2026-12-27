//go:build !darwin

package importer

import (
	"context"
	"time"
)

func RenderPDFThumbnail(pdfBytes []byte) ([]byte, int) {
	wasm, err := loadPDFiumWasm()
	if err != nil || len(wasm) == 0 {
		return nil, 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return RenderPDFThumbnailWithPDFium(ctx, wasm, pdfBytes)
}

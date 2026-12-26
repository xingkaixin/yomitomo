//go:build !darwin

package importer

// RenderPDFThumbnail returns nil on non-macOS hosts where CoreGraphics is absent;
// full PDF viewing and rendering still runs via bundled pdfium.wasm.
func RenderPDFThumbnail(pdfBytes []byte) ([]byte, int) {
	return nil, 0
}

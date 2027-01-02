package pdfium

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/tetratelabs/wazero/api"
)

func loadTestWasm(t *testing.T) []byte {
	t.Helper()
	candidates := []string{
		"../../node_modules/@embedpdf/pdfium/dist/pdfium.wasm",
		"../frontend/dist/pdfium/pdfium.wasm",
	}
	if env := os.Getenv("YOMITOMO_PDFIUM_WASM"); env != "" {
		candidates = append(candidates, env)
	}
	for _, candidate := range candidates {
		data, err := os.ReadFile(candidate)
		if err == nil && len(data) > 0 {
			return data
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
	t.Skip("pdfium.wasm not installed")
	return nil
}

func makeTestPDF(rotate int, mediaBox string, text string) []byte {
	var buf bytes.Buffer
	var offsets []int
	writeObj := func(id int, body string) {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, body)
	}
	buf.WriteString("%PDF-1.4\n")
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [4 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	content := fmt.Sprintf("BT /F1 12 Tf 72 700 Td (%s) Tj T* (Second line 12345.) Tj ET\n", text)
	rot := ""
	if rotate != 0 {
		rot = fmt.Sprintf(" /Rotate %d", rotate)
	}
	writeObj(4, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [%s]%s /Resources << /Font << /F1 3 0 R >> >> /Contents 5 0 R >>", mediaBox, rot))
	writeObj(5, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return buf.Bytes()
}

func TestAffineGlyphsMatchPageToDeviceAcrossRotationsAndOrigins(t *testing.T) {
	wasm := loadTestWasm(t)
	cases := []struct {
		name     string
		rotate   int
		mediaBox string
	}{
		{name: "upright", rotate: 0, mediaBox: "0 0 612 792"},
		{name: "rot90", rotate: 90, mediaBox: "0 0 612 792"},
		{name: "rot180", rotate: 180, mediaBox: "0 0 612 792"},
		{name: "rot270", rotate: 270, mediaBox: "0 0 612 792"},
		{name: "offsetOrigin", rotate: 0, mediaBox: "36 48 648 840"},
		{name: "offsetRot90", rotate: 90, mediaBox: "-20 15 592 807"},
		{name: "fractionalSize", rotate: 0, mediaBox: "0 0 595.28 841.89"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Open(t.Context(), wasm, makeTestPDF(tc.rotate, tc.mediaBox, "River road glyphs test"))
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()

			got, err := doc.Text(0, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Glyphs) == 0 {
				t.Fatal("expected non-empty glyphs")
			}

			// Verify every glyph's affine transform directly against FPDF_PageToDevice.
			doc.mu.Lock()
			defer doc.mu.Unlock()
			page, err := doc.page(0)
			if err != nil {
				t.Fatal(err)
			}
			defer doc.call("FPDF_ClosePage", page)
			layer := doc.call("FPDFText_LoadPage", page)
			defer doc.call("FPDFText_ClosePage", layer)
			buf := doc.alloc(40)
			defer doc.call("free", buf)

			aff, ok := doc.pageToDeviceAffine(page, doc.Pages[0], buf)
			if !ok {
				t.Fatalf("expected affine matrix to succeed for %s", tc.name)
			}
			m := doc.module.Memory()
			w, h := uint64(doc.Pages[0].Width), uint64(doc.Pages[0].Height)
			refDevice := func(x, y float64) (float32, float32) {
				doc.call("FPDF_PageToDevice", page, 0, 0, w, h, 0, api.EncodeF64(x), api.EncodeF64(y), buf+32, buf+36)
				a, _ := m.ReadUint32Le(uint32(buf) + 32)
				b, _ := m.ReadUint32Le(uint32(buf) + 36)
				return float32(int32(a)), float32(int32(b))
			}
			for i := range got.Glyphs {
				if doc.call("FPDFText_GetLooseCharBox", layer, uint64(i), buf) == 0 {
					continue
				}
				l, _ := m.ReadFloat32Le(uint32(buf))
				top, _ := m.ReadFloat32Le(uint32(buf) + 4)
				r, _ := m.ReadFloat32Le(uint32(buf) + 8)
				bot, _ := m.ReadFloat32Le(uint32(buf) + 12)
				if l == r || top == bot {
					continue
				}
				rx1, ry1 := refDevice(float64(l), float64(top))
				rx2, ry2 := refDevice(float64(r), float64(bot))
				ax1, ay1 := aff.apply(float64(l), float64(top))
				ax2, ay2 := aff.apply(float64(r), float64(bot))
				if math.Abs(float64(ax1-rx1)) > 0 || math.Abs(float64(ay1-ry1)) > 0 ||
					math.Abs(float64(ax2-rx2)) > 0 || math.Abs(float64(ay2-ry2)) > 0 {
					t.Fatalf("char %d affine (%v,%v)-(%v,%v) != PageToDevice (%v,%v)-(%v,%v)",
						i, ax1, ay1, ax2, ay2, rx1, ry1, rx2, ry2)
				}
			}
		})
	}
}

func TestConcurrentOpenTextRenderAndCloseIsolation(t *testing.T) {
	wasm := loadTestWasm(t)
	pdfA := makeTestPDF(0, "0 0 612 792", "Document Alpha Content")
	pdfB := makeTestPDF(0, "0 0 500 700", "Document Beta Content")

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for g := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			pdf := pdfA
			want := "Alpha"
			if id%2 == 1 {
				pdf = pdfB
				want = "Beta"
			}
			for range 3 {
				doc, err := Open(context.Background(), wasm, pdf)
				if err != nil {
					errs <- err
					return
				}
				txt, err := doc.Text(0, true)
				if err != nil {
					doc.Close()
					errs <- err
					return
				}
				if !strings.Contains(txt.String(), want) {
					doc.Close()
					errs <- fmt.Errorf("isolation broken: got %q, want %q", txt.String(), want)
					return
				}
				if _, err := doc.Render(0, 120, 160); err != nil {
					doc.Close()
					errs <- err
					return
				}
				doc.Close()
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

package pdfium

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/tetratelabs/wazero/api"
)

type Size struct{ Width, Height float32 }

type Document struct {
	Bookmarks []Bookmark
	Pages     []Size
	mu        sync.Mutex
	calls
	doc uint64
}

func Open(ctx context.Context, wasm, pdf []byte) (*Document, error) {
	module, err := instantiate(ctx, wasm)
	if err != nil {
		return nil, err
	}
	d := &Document{calls: calls{ctx: ctx, module: module, functions: map[string]api.Function{}}}
	if err := d.load(pdf); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func (d *Document) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.module != nil {
		_ = d.module.Close(context.Background())
		d.module = nil
	}
	d.err = errors.New("PDF closed")
}

func (d *Document) load(data []byte) error {
	d.call("PDFiumExt_Init")
	buf := d.alloc(len(data))
	if d.err != nil {
		return d.err
	}
	if !d.module.Memory().Write(uint32(buf), data) {
		return errors.New("PDF is too large")
	}
	d.doc = d.call("FPDF_LoadMemDocument", buf, uint64(len(data)), 0)
	if d.err != nil {
		return d.err
	}
	if d.doc == 0 {
		return fmt.Errorf("cannot open PDF: PDFium error %d", d.call("FPDF_GetLastError"))
	}
	count := int(int32(d.call("FPDF_GetPageCount", d.doc)))
	if count <= 0 {
		return errors.New("PDF contains no pages")
	}
	ptr := d.alloc(8)
	defer d.call("free", ptr)
	for i := range count {
		if d.call("FPDF_GetPageSizeByIndexF", d.doc, uint64(i), ptr) == 0 {
			return fmt.Errorf("invalid PDF page %d", i+1)
		}
		w, _ := d.module.Memory().ReadFloat32Le(uint32(ptr))
		h, _ := d.module.Memory().ReadFloat32Le(uint32(ptr) + 4)
		if !(w > 0 && h > 0) || math.IsInf(float64(w+h), 0) {
			return errors.New("invalid PDF page size")
		}
		d.Pages = append(d.Pages, Size{w, h})
	}
	d.Bookmarks = d.bookmarks()
	return d.err
}

func (d *Document) page(index int) (uint64, error) {
	if index < 0 || index >= len(d.Pages) {
		return 0, fmt.Errorf("invalid PDF page %d", index+1)
	}
	handle := d.call("FPDF_LoadPage", d.doc, uint64(index))
	if d.err != nil {
		return 0, d.err
	}
	if handle == 0 {
		return 0, fmt.Errorf("cannot load PDF page %d", index+1)
	}
	return handle, nil
}

func (d *Document) Render(index, width, height int) (*image.RGBA, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	page, err := d.page(index)
	if err != nil {
		return nil, err
	}
	defer d.call("FPDF_ClosePage", page)
	if width < 1 || height < 1 || width > 16384 || height > 16384 {
		return nil, errors.New("invalid PDF bitmap size")
	}
	w, h := uint64(width), uint64(height)
	bitmap := d.call("FPDFBitmap_Create", w, h, 1)
	if bitmap == 0 {
		return nil, errors.New("cannot allocate PDF bitmap")
	}
	defer d.call("FPDFBitmap_Destroy", bitmap)
	d.call("FPDFBitmap_FillRect", bitmap, 0, 0, w, h, 0xffffffff)
	// FPDF_REVERSE_BYTE_ORDER gives the RGBA order used by the canvas.
	d.call("FPDF_RenderPageBitmap", bitmap, page, 0, 0, w, h, 0, 16)
	buffer := d.call("FPDFBitmap_GetBuffer", bitmap)
	pixels := d.read(buffer, width*height*4)
	if d.err != nil {
		return nil, d.err
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	copy(img.Pix, pixels)
	return img, nil
}

type Box struct{ X, Y, W, H float32 }
type Glyph struct {
	Box
	Tight    Box
	FontSize float32
	Run      uint32
}

type Text struct {
	Units  []uint16
	Glyphs []Glyph
}

func (t Text) String() string { return string(utf16.Decode(t.Units)) }

func (d *Document) Text(index int, geometry bool) (Text, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	page, err := d.page(index)
	if err != nil {
		return Text{}, err
	}
	defer d.call("FPDF_ClosePage", page)
	layer := d.call("FPDFText_LoadPage", page)
	if layer == 0 {
		return Text{}, d.err
	}
	defer d.call("FPDFText_ClosePage", layer)
	count := int(int32(d.call("FPDFText_CountChars", layer)))
	if count <= 0 {
		return Text{}, d.err
	}
	size := (count + 1) * 2
	buf := d.alloc(size)
	defer d.call("free", buf)
	n := int(d.call("FPDFText_GetText", layer, 0, uint64(count), buf))
	if n < 1 || n > count+1 {
		return Text{}, d.err
	}
	b := d.read(buf, size)
	if d.err != nil {
		return Text{}, d.err
	}
	text := Text{Units: make([]uint16, n-1)}
	for i := range text.Units {
		text.Units[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	if geometry {
		text.Glyphs = d.glyphs(page, layer, d.Pages[index], n-1)
	}
	return text, d.err
}

type pageAffine struct {
	a, c, e float64
	b, d, f float64
}

func (m pageAffine) apply(x, y float64) (float32, float32) {
	// Match PDFium's FXSYS_roundf(float) conversion in FPDF_PageToDevice.
	dx := float32(m.a*x + m.c*y + m.e)
	dy := float32(m.b*x + m.d*y + m.f)
	return float32(int32(math.Round(float64(dx)))), float32(int32(math.Round(float64(dy))))
}

func (d *Document) pageToDeviceAffine(page uint64, size Size, buf uint64) (pageAffine, bool) {
	devToPage := d.module.ExportedFunction("FPDF_DeviceToPage")
	pageToDev := d.fn("FPDF_PageToDevice")
	if devToPage == nil || pageToDev == nil || d.err != nil {
		return pageAffine{}, false
	}
	w, h := uint64(size.Width), uint64(size.Height)
	if w == 0 || h == 0 {
		return pageAffine{}, false
	}
	mem := d.module.Memory()
	sample := func(dx, dy uint64) (float64, float64, bool) {
		if d.callFn("FPDF_DeviceToPage", devToPage, page, 0, 0, w, h, 0, dx, dy, buf, buf+8) == 0 || d.err != nil {
			return 0, 0, false
		}
		px, ok1 := mem.ReadFloat64Le(uint32(buf))
		py, ok2 := mem.ReadFloat64Le(uint32(buf) + 8)
		return px, py, ok1 && ok2
	}
	// Invert the exact float64 DeviceToPage map so integer rounding in PageToDevice never skews scale.
	px0, py0, ok0 := sample(0, 0)
	px1, py1, ok1 := sample(w, 0)
	px2, py2, ok2 := sample(0, h)
	if !ok0 || !ok1 || !ok2 {
		return pageAffine{}, false
	}
	ax, ay := (px1-px0)/float64(w), (py1-py0)/float64(w)
	bx, by := (px2-px0)/float64(h), (py2-py0)/float64(h)
	det := ax*by - ay*bx
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return pageAffine{}, false
	}
	aff := pageAffine{
		a: by / det,
		c: -bx / det,
		b: -ay / det,
		d: ax / det,
	}
	aff.e = -(aff.a*px0 + aff.c*py0)
	aff.f = -(aff.b*px0 + aff.d*py0)

	check := [3][2]float64{{px0, py0}, {px1, py1}, {(px1 + px2) * 0.5, (py1 + py2) * 0.5}}
	for _, pt := range check {
		d.callFn("FPDF_PageToDevice", pageToDev, page, 0, 0, w, h, 0, api.EncodeF64(pt[0]), api.EncodeF64(pt[1]), buf+32, buf+36)
		rx, _ := mem.ReadUint32Le(uint32(buf) + 32)
		ry, _ := mem.ReadUint32Le(uint32(buf) + 36)
		gx, gy := aff.apply(pt[0], pt[1])
		if math.Abs(float64(gx)-float64(int32(rx))) > 1 || math.Abs(float64(gy)-float64(int32(ry))) > 1 {
			return pageAffine{}, false
		}
	}
	return aff, true
}

func (d *Document) glyphs(page, layer uint64, size Size, count int) []Glyph {
	buf := d.alloc(40)
	defer d.call("free", buf)
	m := d.module.Memory()

	var device func(x, y float64) (float32, float32)
	if aff, ok := d.pageToDeviceAffine(page, size, buf); ok {
		device = aff.apply
	} else {
		pageToDev := d.fn("FPDF_PageToDevice")
		w, h := uint64(size.Width), uint64(size.Height)
		device = func(x, y float64) (float32, float32) {
			d.callFn("FPDF_PageToDevice", pageToDev, page, 0, 0, w, h, 0, api.EncodeF64(x), api.EncodeF64(y), buf+32, buf+36)
			a, _ := m.ReadUint32Le(uint32(buf) + 32)
			b, _ := m.ReadUint32Le(uint32(buf) + 36)
			return float32(int32(a)), float32(int32(b))
		}
	}
	bounds := func(l, t, r, b float64) Box {
		x, y := device(l, t)
		u, v := device(r, b)
		return Box{min(x, u), min(y, v), max(1, max(x, u)-min(x, u)), max(1, max(y, v)-min(y, v))}
	}

	looseFn := d.fn("FPDFText_GetLooseCharBox")
	charFn := d.fn("FPDFText_GetCharBox")
	fontFn := d.fn("FPDFText_GetFontSize")
	objFn := d.fn("FPDFText_GetTextObject")
	if d.err != nil {
		return nil
	}

	out := make([]Glyph, count)
	st := &d.stack
	for i := range count {
		index := uint64(i)
		st[0], st[1], st[2] = layer, index, buf
		if err := looseFn.CallWithStack(d.ctx, st[:3]); err != nil {
			d.err = fmt.Errorf("FPDFText_GetLooseCharBox: %w", err)
			return nil
		}
		if st[0] == 0 {
			continue
		}
		left, _ := m.ReadFloat32Le(uint32(buf))
		top, _ := m.ReadFloat32Le(uint32(buf) + 4)
		right, _ := m.ReadFloat32Le(uint32(buf) + 8)
		bottom, _ := m.ReadFloat32Le(uint32(buf) + 12)
		if left == right || top == bottom {
			continue
		}
		box := bounds(float64(left), float64(top), float64(right), float64(bottom))
		tight := box
		st[0], st[1], st[2], st[3], st[4], st[5] = layer, index, buf, buf+8, buf+16, buf+24
		if err := charFn.CallWithStack(d.ctx, st[:6]); err != nil {
			d.err = fmt.Errorf("FPDFText_GetCharBox: %w", err)
			return nil
		}
		if st[0] != 0 {
			l, _ := m.ReadFloat64Le(uint32(buf))
			r, _ := m.ReadFloat64Le(uint32(buf) + 8)
			b, _ := m.ReadFloat64Le(uint32(buf) + 16)
			t, _ := m.ReadFloat64Le(uint32(buf) + 24)
			tight = bounds(l, t, r, b)
		}
		st[0], st[1] = layer, index
		if err := fontFn.CallWithStack(d.ctx, st[:2]); err != nil {
			d.err = fmt.Errorf("FPDFText_GetFontSize: %w", err)
			return nil
		}
		fontSize := float32(api.DecodeF64(st[0]))
		st[0], st[1] = layer, index
		if err := objFn.CallWithStack(d.ctx, st[:2]); err != nil {
			d.err = fmt.Errorf("FPDFText_GetTextObject: %w", err)
			return nil
		}
		out[i] = Glyph{
			Box:      box,
			Tight:    tight,
			FontSize: fontSize,
			Run:      uint32(st[0]),
		}
	}
	return out
}

type Bookmark struct {
	Title string
	Page  int
}

// The desktop table of contents lists the first level that has page targets.
func (d *Document) bookmarks() []Bookmark {
	var result []Bookmark
	seen := map[uint64]bool{}
	level := []uint64{0}
	for len(level) > 0 && len(result) == 0 {
		var next []uint64
		for _, parent := range level {
			node := d.call("FPDFBookmark_GetFirstChild", d.doc, parent)
			for node != 0 && !seen[node] {
				seen[node] = true
				next = append(next, node)
				dest := d.call("FPDFBookmark_GetDest", d.doc, node)
				if dest == 0 {
					if action := d.call("FPDFBookmark_GetAction", node); action != 0 {
						dest = d.call("FPDFAction_GetDest", d.doc, action)
					}
				}
				if dest != 0 {
					page := int(int32(d.call("FPDFDest_GetDestPageIndex", d.doc, dest)))
					if page >= 0 && page < len(d.Pages) {
						if name := d.bookmarkTitle(node); name != "" {
							result = append(result, Bookmark{Title: name, Page: page})
						}
					}
				}
				node = d.call("FPDFBookmark_GetNextSibling", d.doc, node)
			}
		}
		level = next
	}
	return result
}

func (d *Document) bookmarkTitle(node uint64) string {
	n := d.call("FPDFBookmark_GetTitle", node, 0, 0)
	if n <= 2 {
		return ""
	}
	buffer := d.alloc(int(n))
	defer d.call("free", buffer)
	if d.call("FPDFBookmark_GetTitle", node, buffer, n) != n {
		return ""
	}
	data := d.read(buffer, int(n))
	if len(data) < 2 {
		return ""
	}
	units := make([]uint16, n/2-1)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[i*2:])
	}
	return strings.TrimSpace(string(utf16.Decode(units)))
}

//go:build darwin

package importer

import (
	"bytes"
	"image"
	"image/jpeg"
	"math"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type cgPoint struct{ X, Y float64 }
type cgSize struct{ Width, Height float64 }
type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

const (
	kCGPDFMediaBox                 int32  = 0
	kCGImageAlphaPremultipliedLast uint32 = 1
	kCGBitmapByteOrder32Big        uint32 = 4 << 12
	pdfThumbTargetWidth                   = 300.0
	pdfThumbMaxHeight                     = 600.0
	pdfThumbJPEGQuality                   = 72
)

var (
	cgOnce sync.Once
	cgErr  error

	cgDataProviderCreateWithData func(info uintptr, data unsafe.Pointer, size uintptr, releaseData uintptr) uintptr
	cgDataProviderRelease        func(provider uintptr)
	cgPDFDocumentCreateWithProv  func(provider uintptr) uintptr
	cgPDFDocumentRelease         func(doc uintptr)
	cgPDFDocumentGetNumPages     func(doc uintptr) uintptr
	cgPDFDocumentGetPage         func(doc uintptr, pageNumber uintptr) uintptr
	cgPDFPageGetBoxRect          func(page uintptr, box int32) cgRect
	cgColorSpaceCreateDeviceRGB  func() uintptr
	cgColorSpaceRelease          func(cs uintptr)
	cgBitmapContextCreate        func(data unsafe.Pointer, width, height, bitsPerComp, bytesPerRow uintptr, space uintptr, bitmapInfo uint32) uintptr
	cgContextRelease             func(ctx uintptr)
	cgContextSetRGBFillColor     func(ctx uintptr, r, g, b, a float64)
	cgContextFillRect            func(ctx uintptr, rect cgRect)
	cgContextScaleCTM            func(ctx uintptr, sx, sy float64)
	cgContextTranslateCTM        func(ctx uintptr, tx, ty float64)
	cgContextDrawPDFPage         func(ctx uintptr, page uintptr)
)

func initCoreGraphics() error {
	cgOnce.Do(func() {
		lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY)
		if err != nil {
			cgErr = err
			return
		}
		purego.RegisterLibFunc(&cgDataProviderCreateWithData, lib, "CGDataProviderCreateWithData")
		purego.RegisterLibFunc(&cgDataProviderRelease, lib, "CGDataProviderRelease")
		purego.RegisterLibFunc(&cgPDFDocumentCreateWithProv, lib, "CGPDFDocumentCreateWithProvider")
		purego.RegisterLibFunc(&cgPDFDocumentRelease, lib, "CGPDFDocumentRelease")
		purego.RegisterLibFunc(&cgPDFDocumentGetNumPages, lib, "CGPDFDocumentGetNumberOfPages")
		purego.RegisterLibFunc(&cgPDFDocumentGetPage, lib, "CGPDFDocumentGetPage")
		purego.RegisterLibFunc(&cgPDFPageGetBoxRect, lib, "CGPDFPageGetBoxRect")
		purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, lib, "CGColorSpaceCreateDeviceRGB")
		purego.RegisterLibFunc(&cgColorSpaceRelease, lib, "CGColorSpaceRelease")
		purego.RegisterLibFunc(&cgBitmapContextCreate, lib, "CGBitmapContextCreate")
		purego.RegisterLibFunc(&cgContextRelease, lib, "CGContextRelease")
		purego.RegisterLibFunc(&cgContextSetRGBFillColor, lib, "CGContextSetRGBFillColor")
		purego.RegisterLibFunc(&cgContextFillRect, lib, "CGContextFillRect")
		purego.RegisterLibFunc(&cgContextScaleCTM, lib, "CGContextScaleCTM")
		purego.RegisterLibFunc(&cgContextTranslateCTM, lib, "CGContextTranslateCTM")
		purego.RegisterLibFunc(&cgContextDrawPDFPage, lib, "CGContextDrawPDFPage")
	})
	return cgErr
}

// RenderPDFThumbnail renders page 1 of a PDF into a 300px-wide JPEG thumbnail
// via macOS CoreGraphics (zero CGO, in-process) and returns the exact page count.
func RenderPDFThumbnail(pdfBytes []byte) (jpegBytes []byte, pageCount int) {
	if len(pdfBytes) == 0 || initCoreGraphics() != nil {
		return nil, 0
	}
	var pinner runtime.Pinner
	pinner.Pin(&pdfBytes[0])
	defer pinner.Unpin()

	prov := cgDataProviderCreateWithData(0, unsafe.Pointer(&pdfBytes[0]), uintptr(len(pdfBytes)), 0)
	if prov == 0 {
		return nil, 0
	}
	defer cgDataProviderRelease(prov)

	doc := cgPDFDocumentCreateWithProv(prov)
	if doc == 0 {
		return nil, 0
	}
	defer cgPDFDocumentRelease(doc)

	pageCount = int(cgPDFDocumentGetNumPages(doc))
	if pageCount <= 0 {
		return nil, 0
	}
	page := cgPDFDocumentGetPage(doc, 1)
	if page == 0 {
		return nil, pageCount
	}
	box := cgPDFPageGetBoxRect(page, kCGPDFMediaBox)
	if box.Size.Width <= 0 || box.Size.Height <= 0 || math.IsNaN(box.Size.Width) || math.IsNaN(box.Size.Height) {
		return nil, pageCount
	}

	scale := math.Min(pdfThumbTargetWidth/box.Size.Width, pdfThumbMaxHeight/box.Size.Height)
	if scale > 2.0 {
		scale = 2.0
	}
	if scale < 0.01 {
		return nil, pageCount
	}
	w := int(math.Round(box.Size.Width * scale))
	h := int(math.Round(box.Size.Height * scale))
	if w <= 0 || h <= 0 || w > 1200 || h > 2400 {
		return nil, pageCount
	}

	pixels := make([]byte, w*h*4)
	pinner.Pin(&pixels[0])

	cs := cgColorSpaceCreateDeviceRGB()
	if cs == 0 {
		return nil, pageCount
	}
	defer cgColorSpaceRelease(cs)

	ctx := cgBitmapContextCreate(
		unsafe.Pointer(&pixels[0]),
		uintptr(w), uintptr(h),
		8, uintptr(w*4),
		cs,
		kCGImageAlphaPremultipliedLast|kCGBitmapByteOrder32Big,
	)
	if ctx == 0 {
		return nil, pageCount
	}
	defer cgContextRelease(ctx)

	cgContextSetRGBFillColor(ctx, 1, 1, 1, 1)
	cgContextFillRect(ctx, cgRect{Size: cgSize{Width: float64(w), Height: float64(h)}})
	cgContextScaleCTM(ctx, scale, scale)
	if box.Origin.X != 0 || box.Origin.Y != 0 {
		cgContextTranslateCTM(ctx, -box.Origin.X, -box.Origin.Y)
	}
	cgContextDrawPDFPage(ctx, page)

	img := &image.RGBA{
		Pix:    pixels,
		Stride: w * 4,
		Rect:   image.Rect(0, 0, w, h),
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: pdfThumbJPEGQuality}); err != nil {
		return nil, pageCount
	}
	return out.Bytes(), pageCount
}

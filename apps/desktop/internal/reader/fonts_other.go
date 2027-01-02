//go:build !darwin

package reader

import "io/fs"

func (r *Resources) loadFonts(_ fs.FS) error {
	// Register CJK UI fallback asynchronously so window startup is not blocked.
	go func() { _ = r.ensurePlatformFonts() }()
	return nil
}

func (r *Resources) ensurePlatformFonts() error {
	if r == nil || r.Files == nil {
		return nil
	}
	r.platformFontsOnce.Do(func() {
		r.platformFontsErr = registerFonts(r.Files, "NotoSansSC-Regular")
	})
	return r.platformFontsErr
}

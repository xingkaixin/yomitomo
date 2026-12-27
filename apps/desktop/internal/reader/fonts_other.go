//go:build !darwin

package reader

import "io/fs"

func (r *Resources) loadFonts(files fs.FS) error {
	return registerFonts(files, "NotoSansSC-Regular")
}

//go:build !darwin

package reader

import (
	"fmt"
	"io/fs"

	"github.com/egoist/mygo/ui"
)

func (r *Resources) loadFonts(files fs.FS) error {
	for _, name := range []string{"SourceSerif4-Regular", "SourceSerif4-Bold", "NotoSerifSC-Regular", "NotoSansSC-Regular"} {
		font, err := fs.ReadFile(files, "styles/assets/fonts/"+name+".woff2")
		if err != nil {
			return err
		}
		if err := ui.RegisterFont(font, ""); err != nil {
			return fmt.Errorf("register %s: %w", name, err)
		}
	}
	return nil
}

package reader

import (
	"io/fs"

	"github.com/ebitengine/purego/objc"
)

func (r *Resources) loadFonts(_ fs.FS) error {
	// Electron resolves both Latin and CJK text to Songti SC on macOS.
	r.Light.Serif, r.Dark.Serif = "Songti SC", "Songti SC"

	// Match the reader's -webkit-font-smoothing: antialiased. Registration
	// is process-local and yields to the user's explicit preference.
	key := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "AppleFontSmoothing")
	zero := objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithInt:"), int32(0))
	values := objc.ID(objc.GetClass("NSDictionary")).Send(objc.RegisterName("dictionaryWithObject:forKey:"), zero, key)
	defaults := objc.ID(objc.GetClass("NSUserDefaults")).Send(objc.RegisterName("standardUserDefaults"))
	defaults.Send(objc.RegisterName("registerDefaults:"), values)
	return nil
}

func (r *Resources) ensurePlatformFonts() error {
	return nil
}

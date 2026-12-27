package reader

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"strings"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	_ "golang.org/x/image/webp"
)

type color struct{ s.Color }

func (c *color) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '[' {
		var pair [2]color
		if err := json.Unmarshal(b, &pair); err != nil {
			return err
		}
		c.Color = s.LightDark(pair[0].Color, pair[1].Color)
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		return err
	}
	if strings.HasPrefix(str, "rgba(") {
		var r, g, b uint8
		var alpha float32
		if _, err := fmt.Sscanf(strings.ReplaceAll(str, " ", ""), "rgba(%d,%d,%d,%f)", &r, &g, &b, &alpha); err != nil {
			return err
		}
		c.Color = s.RGBA(r, g, b, alpha)
		return nil
	}
	if strings.HasPrefix(str, "hsl(") {
		var h, sat, l float64
		if _, err := fmt.Sscanf(str, "hsl(%f %f%% %f%%)", &h, &sat, &l); err != nil {
			return err
		}
		l /= 100
		a := sat / 100 * min(l, 1-l)
		rgb := func(n float64) uint8 {
			k := math.Mod(n+h/30, 12)
			return uint8(math.Round((l - a*max(-1, min(k-3, 9-k, 1))) * 255))
		}
		c.Color = s.RGBA(rgb(0), rgb(8), rgb(4), 1)
		return nil
	}
	v, err := s.ParseHex(str)
	c.Color = v
	return err
}

type Theme struct {
	PrimaryAction struct {
		Background, Foreground, Border, HoverBackground color
		DisabledBackground, DisabledForeground          color
	}
	FieldBottom                                                                              color
	Card, Raised, Distill                                                                    struct{ Top, Bottom, Edge color }
	Background, Foreground, MutedForeground, Border                                          color
	BubbleMe, BubbleThem                                                                     struct{ Top, Bottom, Edge, Foreground color }
	Crate                                                                                    struct{ Top, Bottom, Edge, Inner color }
	CodeBackground, CodeForeground                                                           color
	Chart                                                                                    [3]color
	HalftonePaper, HalftoneInk                                                               color
	SurfaceTop, SurfaceBottom, Well, WellBottom, Field, Stroke, Faint, ShelfTop, ShelfBottom color
	InkTop, Contrast, OnContrast, Scrim, Danger                                              color
	Serif, UI                                                                                string
	Desk, Panel, Ink, Muted, Primary, Link, Edge, Selection                                  color
	Paper, Accent, AccentStrong, Selected, SelectedBorder                                    color
	Progress, Shadow                                                                         color
	DangerSurface, DangerLine, BrandSurface, Warning, Success, Error                         color
}

type paperColor struct {
	Value, Ink, Muted color
	Tone              string
}

type labels struct {
	RelativeTime                                                             map[string]string
	Search, CloseSearch, PreviousMatch, NextMatch                            string
	Cancel, SaveFailed, Library, Copy, Highlight, Thought, Post, Placeholder string
	Previous, Next, FontSize, Width, Paper                                   string
	EmptyTitle, EmptyDescription, EmptyGesture                               string
	AdjustStart, AdjustEnd                                                   string
	PaperNames                                                               []string
}

type icon struct{ *ui.SVG }

func (i *icon) UnmarshalJSON(data []byte) error {
	var svg string
	if err := json.Unmarshal(data, &svg); err != nil {
		return err
	}
	parsed, err := ui.ParseSVG([]byte(svg))
	i.SVG = parsed
	return err
}

type Preferences struct {
	PDFEyeCare        bool    `json:"pdfEyeCare"`
	FontSize          float64 `json:"fontSize"`
	ContentWidth      float64 `json:"contentWidth"`
	BackgroundColor   string  `json:"backgroundColor"`
	DistillationColor string  `json:"distillationColor"`
}

type Words map[string]string

func (w Words) T(key string, fields ...any) string {
	text := w[key]
	for i := 0; i+1 < len(fields); i += 2 {
		text = strings.ReplaceAll(text, "{{"+fmt.Sprint(fields[i])+"}}", fmt.Sprint(fields[i+1]))
	}
	return text
}

func (r *Resources) Locale(lang string) Words {
	key, _, _ := strings.Cut(lang, "-")
	if w := r.Words[key]; w != nil {
		return w
	}
	return r.Words["en"]
}

type Persona struct {
	ID, Kind, Name, Username, Pinyin, Role, Description, Introduction string
}

type LicensePackage struct {
	Name, Versions, License, Homepage string
}

type Resources struct {
	Books struct {
		Generated             []struct{ Color, Text color }
		Shell, Text, Markdown color
	}
	Logos               map[string]string
	Licenses            []LicensePackage
	Files               fs.FS `json:"-"`
	Providers           []store.LlmProvider
	Personas            map[string][]Persona
	Covers              map[string]string
	Media               map[string]string
	Sounds              map[string]*soundEffect
	Words               map[string]Words
	Symbols             map[string]icon
	Colors              []string
	Icons               struct{ Back, Previous, Next, FontSize, Width, Paper, Copy, Highlight, Thought, Search, Close icon }
	Defaults            Preferences
	LineHeight          float32
	Line                color
	Papers              []paperColor
	Light, Dark, System Theme
	Labels              map[string]labels
}

func (r *Resources) BookColors(id, canonical, title, contentHash string) (s.Color, s.Color) {
	if len(r.Books.Generated) == 0 {
		return r.Books.Shell.Color, s.Hex("#ffffff")
	}
	// The renderer seeds its generated cover with UTF-16 code units.
	hash := uint32(2166136261)
	for _, u := range utf16.Encode([]rune(strings.Join([]string{id, canonical, title, contentHash}, "|"))) {
		hash = (hash ^ uint32(u)) * 16777619
	}
	palette := r.Books.Generated[hash%uint32(len(r.Books.Generated))]
	return palette.Color.Color, palette.Text.Color
}

func (r *Resources) Theme(preference string) Theme {
	switch preference {
	case "system":
		return r.System
	case "dark":
		return r.Dark
	default:
		return r.Light
	}
}

func (r *Resources) paper(tone, current, previous string) paperColor {
	selected, _ := s.ParseHex(current)
	saved, _ := s.ParseHex(previous)
	fallback := r.Papers[0]
	for _, p := range r.Papers {
		if p.Tone != tone {
			continue
		}
		if p.Value.Color == selected {
			return p
		}
		if fallback.Tone != tone || p.Value.Color == saved {
			fallback = p
		}
	}
	return fallback
}

func Load(files fs.FS) (*Resources, error) {
	data, err := fs.ReadFile(files, "native-reader.json")
	if err != nil {
		return nil, err
	}
	r := Resources{Files: files}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	if len(r.Papers) == 0 || r.Defaults.FontSize == 0 || r.Defaults.ContentWidth == 0 || r.LineHeight == 0 {
		return nil, errors.New("missing native reader settings")
	}
	for _, l := range r.Labels {
		if len(l.PaperNames) != len(r.Papers) {
			return nil, errors.New("missing paper names")
		}
	}
	if err := registerFonts(files, "SourceSerif4-Regular", "SourceSerif4-Bold", "SourceSerif4-Italic", "NotoSerifSC-Regular", "JetBrainsMono-Regular", "JetBrainsMono-Bold"); err != nil {
		return nil, err
	}
	if err := r.loadFonts(files); err != nil {
		return nil, err
	}
	r.System.Serif, r.System.UI = r.Light.Serif, r.Light.UI
	return &r, nil
}

func registerFonts(files fs.FS, names ...string) error {
	for _, name := range names {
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

func (r *Resources) MediaImage(name string) *ui.Bitmap {
	if r.Media[name] == "" {
		return nil
	}
	raw, err := fs.ReadFile(r.Files, r.Media[name])
	if err != nil {
		return nil
	}
	img, _ := ui.DecodeBitmap(raw)
	return img
}

func Image(src ui.ImageSource) *ui.ImageElement {
	// MyGo only accepts the common ImageSource interface through a binding.
	return ui.Image(func() ui.ImageSource { return src })
}

func DataImage(src string) ui.ImageSource {
	if !strings.HasPrefix(src, "data:image/") {
		return nil
	}
	meta, data, ok := strings.Cut(src, ",")
	if !ok {
		return nil
	}
	if strings.HasSuffix(meta, ";base64") {
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return nil
		}
		image, _ := ui.DecodeImage(raw)
		return image
	}
	if strings.HasPrefix(meta, "data:image/svg+xml") {
		if decoded, err := url.PathUnescape(data); err == nil {
			if svg, err := ui.ParseSVG([]byte(decoded)); err == nil {
				return svg
			}
		}
	}
	return nil
}

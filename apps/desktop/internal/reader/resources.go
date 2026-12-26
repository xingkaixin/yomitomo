package reader

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type color struct{ s.Color }

func (c *color) UnmarshalJSON(b []byte) error {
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
	v, err := s.ParseHex(str)
	c.Color = v
	return err
}

type Theme struct {
	Serif, UI                                               string
	Desk, Panel, Ink, Muted, Primary, Link, Edge, Selection color
	Paper, Accent, AccentStrong                             color
	Track, Progress, Shadow                                 color
}

type paperColor struct {
	Value, Ink color
	Tone       string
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
	FontSize, ContentWidth             float64
	BackgroundColor, DistillationColor string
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

type Resources struct {
	Words       map[string]Words
	Symbols     map[string]icon
	Colors      []string
	Icons       struct{ Back, Previous, Next, FontSize, Width, Paper, Copy, Highlight, Thought, Search, Close icon }
	Defaults    Preferences
	LineHeight  float32
	Line        color
	Papers      []paperColor
	Light, Dark Theme
	Labels      map[string]labels
}

func Load(files fs.FS) (*Resources, error) {
	data, err := fs.ReadFile(files, "native-reader.json")
	if err != nil {
		return nil, err
	}
	var r Resources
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
	if err := r.loadFonts(files); err != nil {
		return nil, err
	}
	return &r, nil
}

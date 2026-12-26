package native

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"os"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"golang.org/x/image/draw"
)

func avatarFile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	img, kind, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	b := img.Bounds()
	if side := max(b.Dx(), b.Dy()); side > 256 && kind != "gif" {
		scale := func(n int) int { return max(1, int(math.Round(float64(n)*256/float64(side)))) }
		small := image.NewNRGBA(image.Rect(0, 0, scale(b.Dx()), scale(b.Dy())))
		draw.CatmullRom.Scale(small, small.Bounds(), img, b, draw.Src, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, small); err != nil {
			return "", err
		}
		raw, kind = buf.Bytes(), "png"
	}
	return "data:image/" + kind + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

func handle(value string) string {
	var b strings.Builder
	length := 0
	for _, r := range value {
		if !(unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-') {
			continue
		}
		length += utf16.RuneLen(r)
		if length > 32 {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (a *App) avatar(src, nick string, size float32) {
	t := a.theme
	if img := reader.DataImage(src); img != nil {
		reader.Image(img).Fit(ui.Cover).Style(s.Width(size), s.Height(size), s.Radius(size/2))
		return
	}
	name := []rune(strings.TrimSpace(nick))
	if len(name) == 0 {
		name = []rune(a.t("settings.profile.selfFallback"))
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.Radius(size/2), s.FontWeight(s.Semibold), s.FontSize(max(14, size*.34))).Children(func() { ui.Text(string(name[:min(len(name), 1)])).Style(s.Font(t.Serif)) })
}

func (a *App) profile() {
	t := a.theme
	p := a.data.Peek().User
	w := func(k string) string { return a.t("settings.profile." + k) }
	nick, user, picture := ui.NewSignal(p.Nickname), ui.NewSignal(p.Username), ui.NewSignal(p.Avatar)
	ui.Watch(user.Get, func(v, _ string) {
		if id := handle(v); id != v {
			user.Set(id)
		}
	})
	ui.Row().Style(s.Gap(12)).Children(func() {
		a.icon("profile", 20)
		ui.Column().Style(s.Gap(4)).Children(func() { ui.Text(w("title")).Style(s.FontSize(18), s.FontWeight(s.Semibold)); a.hint(w("description")) })
	})
	ui.Row().Style(s.Padding(14), s.Gap(16), s.Radius(12), s.Background(t.Well.Color), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Radius(38), s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color)).Children(func() {
			ui.Dynamic(func() { a.avatar(picture.Get(), nick.Get(), 76) })
		})
		a.menuItem("upload", w("uploadAvatar"), func() {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.opts.Window(), Filters: []mygo.FileFilter{{Name: w("uploadAvatar"), Extensions: []string{"png", "jpg", "jpeg", "webp", "gif"}}}})
			if err != nil || len(paths) == 0 {
				return
			}
			if img, err := avatarFile(paths[0]); err == nil {
				picture.Set(img)
			} else {
				a.notice.Set(w("saveFailed"))
			}
		}).Style(a.raised())
	})
	invalid := func() bool {
		return strings.TrimSpace(nick.Get()) == "" || user.Get() == "" || (user.Get() == p.Username && nick.Get() == p.Nickname && picture.Get() == p.Avatar)
	}
	save := func() {
		if invalid() {
			return
		}
		updated := p
		updated.Nickname, updated.Username, updated.Avatar = strings.TrimSpace(nick.Peek()), user.Peek(), picture.Peek()
		if a.save("user:save", updated) {
			a.close()
		}
	}
	ui.Row().Style(s.Gap(16), s.Align(s.Start)).Children(func() {
		for _, field := range []struct {
			k string
			v *ui.Signal[string]
		}{{"nickname", nick}, {"username", user}} {
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text(strings.ToUpper(w(field.k))).Style(s.FontSize(12), s.FontWeight(s.Semibold))
				a.hint(w(field.k + "Description"))
				a.input(field.v, w(field.k), "", save).Style(s.Height(44))
			})
		}
	})
	a.submitRow(w("save"), invalid, save)
}

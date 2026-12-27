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
	ui.Dynamic(func() {
		if img := a.coverImage(src); img != nil {
			reader.Image(img).Fit(ui.Cover).Style(s.Width(size), s.Height(size), s.Radius(size/2))
			return
		}
		name := []rune(strings.TrimSpace(nick))
		if len(name) == 0 {
			name = []rune(a.t("settings.profile.selfFallback"))
		}
		ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.Radius(size/2), s.FontWeight(s.Semibold), s.FontSize(max(14, size*.34))).Children(func() { ui.Text(string(name[:min(len(name), 1)])).Style(s.Font(t.Serif)) })
	})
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
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(38), s.Height(38), s.Align(s.Center), s.Justify(s.Center)).Draw(gradient(t.Well.Color, t.WellBottom.Color, 19)).Children(func() { a.icon("profile", 19) })
		ui.Column().Style(s.Gap(5)).Children(func() {
			ui.Text(w("title")).Style(s.FontSize(19), s.FixedLineHeight(22.8), s.FontWeight(s.Semibold))
			ui.Text(w("description")).Style(s.FontSize(13), s.FixedLineHeight(19.5), s.TextColor(t.MutedForeground.Color))
		})
	})
	ui.Row().Style(s.Padding(14), s.Gap(14), s.MarginBottom(-2), s.Align(s.Center)).Draw(gradient(t.Well.Color, t.WellBottom.Color, 12)).Children(func() {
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
				a.notify(noticeError, w("saveFailed"))
			}
		}).Style(a.flat(), s.FontSize(13), s.Height(40), s.PaddingX(14), s.Gap(8), s.FontWeight(s.Medium))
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
				ui.Text(strings.ToUpper(w(field.k))).Style(s.FontSize(12), s.FixedLineHeight(16), s.FontWeight(s.Semibold))
				ui.Text(w(field.k+"Description")).Style(s.FontSize(12), s.FixedLineHeight(17.4), s.TextColor(t.MutedForeground.Color))
				ui.Box().Style(s.MarginTop(4), s.Height(44)).Draw(a.fieldSurface(12)).Children(func() {
					a.input(field.v, w(field.k), "", save).Style(s.Height(s.Fill), s.Width(s.Fill), s.Radius(12), s.Background(s.Transparent))
				})
			})
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(16), s.PaddingTop(2), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Border.Alpha(.62))).Children(func() {
		ui.Button(w("cancel")).Style(dialogButton(a.raised())).OnClick(a.close)
		ui.Button("").Label(w("save")).Style(dialogButton(a.primary())).OnClick(save).Disabled(invalid).Children(func() { a.icon("save", 16); ui.Text(w("save")) })
	})
}

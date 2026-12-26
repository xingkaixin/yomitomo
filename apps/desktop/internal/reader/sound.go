package reader

import (
	"io/fs"
	"math/rand/v2"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/mp3"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type soundEffect struct {
	BaseVolume     float64
	ReplayBehavior string
	URLs           []string
	players        map[string]*audio.Player
}

func (r *Resources) PlaySound(id string, cfg store.ResolvedAppSettings) {
	effect := r.Sounds[id]
	if !cfg.SoundEffectsEnabled || cfg.SoundEffectsVolume <= 0 || effect == nil || len(effect.URLs) == 0 {
		return
	}
	path := effect.URLs[rand.IntN(len(effect.URLs))]
	player := effect.players[path]
	if player == nil {
		raw, err := fs.ReadFile(r.Files, path)
		if err != nil {
			return
		}
		sound, err := audio.DecodeSound(raw)
		if err != nil {
			return
		}
		player = sound.NewPlayer()
		if effect.players == nil {
			effect.players = make(map[string]*audio.Player)
		}
		effect.players[path] = player
	} else if effect.ReplayBehavior == "skip_while_playing" && player.Playing() {
		return
	}
	player.Stop()
	if id == "ui.slider_tick" {
		player.SetSpeed((620 + cfg.SoundEffectsVolume*580) / 910)
	}
	player.SetVolume(cfg.SoundEffectsVolume * effect.BaseVolume).Play()
}

func (v *View) sound(id string) {
	v.resources.PlaySound(id, v.opts.Settings)
}

func (v *View) panelSound(open, previous bool) {
	if open == previous {
		return
	}
	if open {
		v.sound("ui.panel_open")
	} else {
		v.sound("ui.panel_close")
	}
}

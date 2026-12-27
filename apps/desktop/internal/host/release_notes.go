package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/egoist/mygo"
)

const (
	remoteReleaseNotesBase     = "https://yomitomo.app/release-notes"
	remoteReleaseNotesTimeout  = 5 * time.Second
	remoteReleaseNotesMaxBytes = 256 * 1024
)

var releaseVersionRegexp = regexp.MustCompile(`^[\w.-]+$`)

var validHighlightTypes = map[string]bool{
	"new":        true,
	"changed":    true,
	"deprecated": true,
	"fixed":      true,
}

type releaseNoteHighlight struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

type userFacingReleaseNote struct {
	Version    string                 `json:"version"`
	Highlights []releaseNoteHighlight `json:"highlights"`
}

func (h *Host) handleReleaseNotesGet(ctx context.Context, args []json.RawMessage) (any, error) {
	var version, source, language string
	if len(args) > 0 {
		// Support either object arg { version, source, language } or positional args (version, source, language).
		var obj struct {
			Version  string `json:"version"`
			Source   string `json:"source"`
			Language string `json:"language"`
		}
		if json.Unmarshal(args[0], &obj) == nil && obj.Version != "" {
			version = obj.Version
			source = obj.Source
			language = obj.Language
		} else {
			version, _ = decodeArg[string](args, 0)
			source, _ = decodeArg[string](args, 1)
			language, _ = decodeArg[string](args, 2)
		}
	}
	if version == "" || !releaseVersionRegexp.MatchString(version) {
		return nil, nil
	}
	locale := normalizeReleaseLocale(language)
	if source == "" {
		source = "local"
	}
	if source == "local" {
		return readLocalReleaseNote(version, locale), nil
	}
	if remote := fetchRemoteReleaseNote(ctx, version, locale); remote != nil {
		return remote, nil
	}
	if mygo.App.IsPackaged() {
		return nil, nil
	}
	return readLocalReleaseNote(version, locale), nil
}

func normalizeReleaseLocale(lang string) string {
	switch lang {
	case "en", "ja", "zh-CN":
		return lang
	default:
		return "zh-CN"
	}
}

func readLocalReleaseNote(version, locale string) *userFacingReleaseNote {
	if note := loadLocalReleaseNoteFile(locale, version); note != nil {
		return note
	}
	if locale != "zh-CN" {
		return loadLocalReleaseNoteFile("zh-CN", version)
	}
	return nil
}

func loadLocalReleaseNoteFile(locale, version string) *userFacingReleaseNote {
	rel := filepath.Join("release-notes", locale, version+".json")
	candidates := []string{}
	if resDir, err := mygo.App.Path(mygo.PathResources); err == nil && resDir != "" {
		candidates = append(candidates, filepath.Join(resDir, rel))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "resources", rel),
			filepath.Join(exeDir, "..", "Resources", rel),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		cur := wd
		for i := 0; i < 6; i++ {
			candidates = append(candidates,
				filepath.Join(cur, "resources", rel),
				filepath.Join(cur, "apps", "desktop", "resources", rel),
			)
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if note := parseReleaseNoteJSON(raw); note != nil {
			return note
		}
	}
	return nil
}

func fetchRemoteReleaseNote(ctx context.Context, version, locale string) *userFacingReleaseNote {
	if note := fetchRemoteReleaseNoteURL(ctx, fmt.Sprintf("%s/%s/%s.json", remoteReleaseNotesBase, locale, version)); note != nil {
		return note
	}
	if locale != "zh-CN" {
		return fetchRemoteReleaseNoteURL(ctx, fmt.Sprintf("%s/zh-CN/%s.json", remoteReleaseNotesBase, version))
	}
	return nil
}

func fetchRemoteReleaseNoteURL(ctx context.Context, rawURL string) *userFacingReleaseNote {
	reqCtx, cancel := context.WithTimeout(ctx, remoteReleaseNotesTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	if resp.ContentLength > remoteReleaseNotesMaxBytes {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, remoteReleaseNotesMaxBytes+1))
	if err != nil || len(raw) > remoteReleaseNotesMaxBytes {
		return nil
	}
	return parseReleaseNoteJSON(raw)
}

func parseReleaseNoteJSON(raw []byte) *userFacingReleaseNote {
	var parsed struct {
		Version    string `json:"version"`
		Highlights []struct {
			Type        string `json:"type"`
			Title       string `json:"title"`
			Description string `json:"description,omitempty"`
			Body        string `json:"body,omitempty"`
		} `json:"highlights"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.Version == "" || parsed.Highlights == nil {
		return nil
	}
	filtered := make([]releaseNoteHighlight, 0, len(parsed.Highlights))
	for _, hl := range parsed.Highlights {
		if hl.Title != "" && validHighlightTypes[hl.Type] {
			desc := hl.Description
			if desc == "" {
				desc = hl.Body
			}
			filtered = append(filtered, releaseNoteHighlight{
				Type:        hl.Type,
				Title:       hl.Title,
				Description: desc,
			})
		}
	}
	return &userFacingReleaseNote{
		Version:    parsed.Version,
		Highlights: filtered,
	}
}

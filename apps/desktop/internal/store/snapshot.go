package store

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
)

func DefaultUser() UserProfile {
	return UserProfile{
		ID:              "user_local",
		Nickname:        "我",
		Username:        "me",
		Avatar:          "",
		AnnotationColor: "#f4c95d",
		UpdatedAt:       NowISO(),
	}
}

func (cfg ResolvedAppSettings) TaskProviderID(override *string) string {
	if override != nil && *override != "" {
		return *override
	}
	if cfg.DefaultProviderID != nil {
		return *cfg.DefaultProviderID
	}
	return ""
}

func DefaultSettings() ResolvedAppSettings {
	return ResolvedAppSettings{
		UILanguage:                         "zh-CN",
		ThemeID:                            "system",
		SoundEffectsEnabled:                true,
		SoundEffectsVolume:                 0.7,
		LibraryContentSources:              defaultLibraryContentSources(),
		BilingualTranslationTargetLanguage: "zh-CN",
		BilingualTranslationStyle:          "dashedLine",
		BilingualTranslationAiContextAware: false,
		MessageSendShortcut:                "enter",
		SelectionActionShortcuts: SelectionActionShortcuts{
			Copy:       "C",
			Annotate:   "A",
			Ask:        "Q",
			ReaderChat: "Q",
		},
		TelemetryEnabled: true,
		LogRetentionDays: 90,
	}
}

func defaultLibraryContentSources() []LibraryContentSourcePreference {
	return []LibraryContentSourcePreference{
		{ID: "web", Enabled: true},
		{ID: "ebook", Enabled: true},
		{ID: "pdf", Enabled: true},
		{ID: "text", Enabled: true},
		{ID: "weread", Enabled: true},
	}
}

func normalizeThemePreference(raw string) string {
	switch raw {
	case "light", "dark", "system":
		return raw
	case "default", "ink-paper", "beige-paper", "shadlingo", "lanmo":
		return "light"
	case "ink-black", "dusk-indigo", "shadlingo-dark":
		return "dark"
	default:
		return "system"
	}
}

func normalizeUILanguage(raw string) string {
	if raw == "en" || raw == "ja" {
		return raw
	}
	return "zh-CN"
}

func normalizeLibrarySources(raw json.RawMessage) []LibraryContentSourcePreference {
	defaults := defaultLibraryContentSources()
	if len(raw) == 0 {
		return defaults
	}
	var parsed []LibraryContentSourcePreference
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed) == 0 {
		return defaults
	}
	valid := map[string]bool{"web": true, "ebook": true, "pdf": true, "text": true, "weread": true}
	seen := map[string]bool{}
	out := make([]LibraryContentSourcePreference, 0, len(defaults))
	for _, p := range parsed {
		if !valid[p.ID] || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		out = append(out, p)
	}
	for _, d := range defaults {
		if !seen[d.ID] {
			out = append(out, d)
		}
	}
	anyEnabled := false
	for _, p := range out {
		if p.Enabled {
			anyEnabled = true
			break
		}
	}
	if !anyEnabled && len(out) > 0 {
		out[0].Enabled = true
	}
	return out
}

func normalizeProviderType(raw string) string {
	if raw == "openai" {
		return "openai-chat"
	}
	switch raw {
	case "openai-chat", "openai-responses", "anthropic", "gemini":
		return raw
	default:
		return "openai-chat"
	}
}

// ReadFullStore reads DesktopStore with all article summaries populated (used by backup restore).
func (s *Store) ReadFullStore(ctx context.Context) (DesktopStore, error) {
	st, err := s.ReadShellStore(ctx)
	if err != nil {
		return DesktopStore{}, err
	}
	arts, err := s.ListAllArticleSummaries(ctx)
	if err != nil {
		return DesktopStore{}, err
	}
	st.Articles = arts
	return st, nil
}

// ReadShellStore reads the Electron-compatible DesktopStore snapshot (articles=[]).
func (s *Store) ReadShellStore(ctx context.Context) (DesktopStore, error) {
	user, err := s.ReadUser(ctx)
	if err != nil {
		return DesktopStore{}, err
	}
	settings, err := s.ReadSettings(ctx)
	if err != nil {
		return DesktopStore{}, err
	}
	providers, err := s.ListProviders(ctx)
	if err != nil {
		return DesktopStore{}, err
	}
	agents, err := s.agentsWithPresets(ctx, providers, settings)
	if err != nil {
		return DesktopStore{}, err
	}
	collections, members, err := s.ReadCollectionsAndMembers(ctx)
	if err != nil {
		return DesktopStore{}, err
	}
	pins, err := s.ListPins(ctx)
	if err != nil {
		return DesktopStore{}, err
	}
	return DesktopStore{
		User:              user,
		Settings:          settings,
		Providers:         providers,
		Agents:            agents,
		Articles:          []ArticleSummaryRecord{},
		Collections:       collections,
		CollectionMembers: members,
		Pins:              pins,
	}, nil
}

func (s *Store) ReadUser(ctx context.Context) (UserProfile, error) {
	db, err := s.conn()
	if err != nil {
		return DefaultUser(), err
	}
	rows, err := db.Query(ctx, `SELECT id, nickname, username, avatar, annotation_color, updated_at FROM user_profiles LIMIT 1`)
	if err != nil || len(rows.Values) == 0 {
		return DefaultUser(), nil
	}
	r := rows.Values[0]
	return UserProfile{
		ID:              asString(r[0]),
		Nickname:        asString(r[1]),
		Username:        asString(r[2]),
		Avatar:          asString(r[3]),
		AnnotationColor: asString(r[4]),
		UpdatedAt:       asString(r[5]),
	}, nil
}

func (s *Store) SaveUser(ctx context.Context, input UserProfile) (UserProfile, error) {
	if s.readOnly {
		return UserProfile{}, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return UserProfile{}, err
	}
	cur, _ := s.ReadUser(ctx)
	if input.ID == "" {
		input.ID = cur.ID
		if input.ID == "" {
			input.ID = DefaultUser().ID
		}
	}
	if strings.TrimSpace(input.Nickname) == "" {
		input.Nickname = cur.Nickname
	}
	if strings.TrimSpace(input.Username) == "" {
		input.Username = cur.Username
	}
	if input.Avatar == "" {
		input.Avatar = cur.Avatar
	}
	if input.AnnotationColor == "" {
		input.AnnotationColor = cur.AnnotationColor
	}
	input.UpdatedAt = NowISO()

	_, err = db.Execute(ctx, `
		INSERT INTO user_profiles (id, nickname, username, avatar, annotation_color, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			nickname = excluded.nickname,
			username = excluded.username,
			avatar = excluded.avatar,
			annotation_color = excluded.annotation_color,
			updated_at = excluded.updated_at
	`, input.ID, input.Nickname, input.Username, input.Avatar, input.AnnotationColor, input.UpdatedAt)
	return input, err
}

func (s *Store) ReadSettings(ctx context.Context) (ResolvedAppSettings, error) {
	db, err := s.conn()
	if err != nil {
		return DefaultSettings(), err
	}
	rows, err := db.Query(ctx, `
		SELECT ui_language, theme_id, sound_effects_enabled, sound_effects_volume,
		       app_lock_enabled, app_lock_locked, app_lock_lock_on_startup, app_lock_shortcut,
		       library_page_size, library_content_sources,
		       default_provider_id, reading_assistant_provider_id, review_assistant_provider_id,
		       bilingual_translation_provider_id, bilingual_translation_target_language,
		       bilingual_translation_style, bilingual_translation_ai_context_aware,
		       message_send_shortcut, selection_action_shortcuts,
		       save_article_images, reading_memory_remote_consent,
		       telemetry_enabled, developer_mode_enabled, log_retention_days,
		       onboarding_completed_at, last_seen_version
		FROM app_settings LIMIT 1
	`)
	if err != nil || len(rows.Values) == 0 {
		return DefaultSettings(), err
	}
	r := rows.Values[0]
	out := DefaultSettings()
	out.UILanguage = normalizeUILanguage(asString(r[0]))
	out.ThemeID = normalizeThemePreference(asString(r[1]))
	if r[2] != nil {
		out.SoundEffectsEnabled = asBool(r[2])
	}
	if r[3] != nil {
		v := asFloat64(r[3])
		if v >= 0 && v <= 1 {
			out.SoundEffectsVolume = v
		}
	}
	out.AppLockEnabled = asBool(r[4])
	out.AppLockLocked = asBool(r[5])
	out.AppLockLockOnStartup = asBool(r[6])
	out.AppLockShortcut = asStringPtr(r[7])
	out.LibraryPageSize = asIntPtr(r[8])
	out.LibraryContentSources = normalizeLibrarySources(asRawJSON(r[9]))
	out.DefaultProviderID = asStringPtr(r[10])
	out.ReadingAssistantProviderID = asStringPtr(r[11])
	out.ReviewAssistantProviderID = asStringPtr(r[12])
	out.BilingualTranslationProviderID = asStringPtr(r[13])
	if lang := asString(r[14]); lang != "" {
		out.BilingualTranslationTargetLanguage = normalizeUILanguage(lang)
	}
	if style := asString(r[15]); style != "" {
		out.BilingualTranslationStyle = style
	}
	if r[16] != nil {
		out.BilingualTranslationAiContextAware = asBool(r[16])
	}
	if sc := asString(r[17]); sc == "mod-enter" || sc == "enter" {
		out.MessageSendShortcut = sc
	}
	if rawSC := asRawJSON(r[18]); len(rawSC) > 0 {
		var parsed SelectionActionShortcuts
		if json.Unmarshal(rawSC, &parsed) == nil {
			if parsed.Copy != "" {
				out.SelectionActionShortcuts.Copy = parsed.Copy
			}
			if parsed.Annotate != "" {
				out.SelectionActionShortcuts.Annotate = parsed.Annotate
			}
			if parsed.Ask != "" {
				out.SelectionActionShortcuts.Ask = parsed.Ask
			}
			if parsed.ReaderChat != "" {
				out.SelectionActionShortcuts.ReaderChat = parsed.ReaderChat
			}
		}
	}
	out.SaveArticleImages = asBool(r[19])
	out.ReadingMemoryRemoteConsent = asBool(r[20])
	if r[21] != nil {
		out.TelemetryEnabled = asBool(r[21])
	}
	out.DeveloperModeEnabled = asBool(r[22])
	if d := int(asInt64(r[23])); d > 0 {
		out.LogRetentionDays = d
	}
	out.OnboardingCompletedAt = asStringPtr(r[24])
	out.LastSeenVersion = asStringPtr(r[25])
	return out, nil
}

// SaveSettings merges a partial JSON settings patch into the persisted app_settings row.
func (s *Store) SaveSettings(ctx context.Context, patch map[string]any) (ResolvedAppSettings, error) {
	if s.readOnly {
		return ResolvedAppSettings{}, fmt.Errorf("database is read-only")
	}
	cur, err := s.ReadSettings(ctx)
	if err != nil {
		return ResolvedAppSettings{}, err
	}
	curBytes, _ := json.Marshal(cur)
	var merged map[string]any
	_ = json.Unmarshal(curBytes, &merged)
	for k, v := range patch {
		if k == "selectionActionShortcuts" {
			if sub, ok := v.(map[string]any); ok {
				existingSub, _ := merged[k].(map[string]any)
				if existingSub == nil {
					existingSub = map[string]any{}
				}
				for sk, sv := range sub {
					existingSub[sk] = sv
				}
				merged[k] = existingSub
				continue
			}
		}
		merged[k] = v
	}
	nextBytes, _ := json.Marshal(merged)
	var next ResolvedAppSettings
	if err := json.Unmarshal(nextBytes, &next); err != nil {
		return ResolvedAppSettings{}, err
	}
	next.UILanguage = normalizeUILanguage(next.UILanguage)
	next.ThemeID = normalizeThemePreference(next.ThemeID)
	if len(next.LibraryContentSources) == 0 {
		next.LibraryContentSources = defaultLibraryContentSources()
	}
	if next.LogRetentionDays <= 0 {
		next.LogRetentionDays = 90
	}
	if err := s.WriteSettings(ctx, next); err != nil {
		return ResolvedAppSettings{}, err
	}
	return next, nil
}

func (s *Store) WriteSettings(ctx context.Context, cfg ResolvedAppSettings) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	sourcesJSON, _ := json.Marshal(cfg.LibraryContentSources)
	shortcutsJSON, _ := json.Marshal(cfg.SelectionActionShortcuts)
	now := NowISO()
	_, err = db.Execute(ctx, `
		INSERT INTO app_settings (
			id, ui_language, theme_id, sound_effects_enabled, sound_effects_volume,
			app_lock_enabled, app_lock_locked, app_lock_lock_on_startup, app_lock_shortcut,
			library_page_size, library_content_sources,
			default_provider_id, reading_assistant_provider_id, review_assistant_provider_id,
			bilingual_translation_provider_id, bilingual_translation_target_language,
			bilingual_translation_style, bilingual_translation_ai_context_aware,
			message_send_shortcut, selection_action_shortcuts,
			save_article_images, reading_memory_remote_consent,
			telemetry_enabled, developer_mode_enabled, log_retention_days,
			onboarding_completed_at, last_seen_version, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			ui_language = excluded.ui_language,
			theme_id = excluded.theme_id,
			sound_effects_enabled = excluded.sound_effects_enabled,
			sound_effects_volume = excluded.sound_effects_volume,
			app_lock_enabled = excluded.app_lock_enabled,
			app_lock_locked = excluded.app_lock_locked,
			app_lock_lock_on_startup = excluded.app_lock_lock_on_startup,
			app_lock_shortcut = excluded.app_lock_shortcut,
			library_page_size = excluded.library_page_size,
			library_content_sources = excluded.library_content_sources,
			default_provider_id = excluded.default_provider_id,
			reading_assistant_provider_id = excluded.reading_assistant_provider_id,
			review_assistant_provider_id = excluded.review_assistant_provider_id,
			bilingual_translation_provider_id = excluded.bilingual_translation_provider_id,
			bilingual_translation_target_language = excluded.bilingual_translation_target_language,
			bilingual_translation_style = excluded.bilingual_translation_style,
			bilingual_translation_ai_context_aware = excluded.bilingual_translation_ai_context_aware,
			message_send_shortcut = excluded.message_send_shortcut,
			selection_action_shortcuts = excluded.selection_action_shortcuts,
			save_article_images = excluded.save_article_images,
			reading_memory_remote_consent = excluded.reading_memory_remote_consent,
			telemetry_enabled = excluded.telemetry_enabled,
			developer_mode_enabled = excluded.developer_mode_enabled,
			log_retention_days = excluded.log_retention_days,
			onboarding_completed_at = excluded.onboarding_completed_at,
			last_seen_version = excluded.last_seen_version,
			updated_at = excluded.updated_at
	`,
		"default", cfg.UILanguage, cfg.ThemeID, boolToInt(cfg.SoundEffectsEnabled), cfg.SoundEffectsVolume,
		boolToInt(cfg.AppLockEnabled), boolToInt(cfg.AppLockLocked), boolToInt(cfg.AppLockLockOnStartup), nullStringPtr(cfg.AppLockShortcut),
		nullIntPtr(cfg.LibraryPageSize), string(sourcesJSON),
		nullStringPtr(cfg.DefaultProviderID), nullStringPtr(cfg.ReadingAssistantProviderID), nullStringPtr(cfg.ReviewAssistantProviderID),
		nullStringPtr(cfg.BilingualTranslationProviderID), cfg.BilingualTranslationTargetLanguage,
		cfg.BilingualTranslationStyle, boolToInt(cfg.BilingualTranslationAiContextAware),
		cfg.MessageSendShortcut, string(shortcutsJSON),
		boolToInt(cfg.SaveArticleImages), boolToInt(cfg.ReadingMemoryRemoteConsent),
		boolToInt(cfg.TelemetryEnabled), boolToInt(cfg.DeveloperModeEnabled), cfg.LogRetentionDays,
		nullStringPtr(cfg.OnboardingCompletedAt), nullStringPtr(cfg.LastSeenVersion), now,
	)
	return err
}

func (s *Store) ListProviders(ctx context.Context) ([]LlmProvider, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if !s.objectExists(ctx, "providers") {
		return []LlmProvider{}, nil
	}
	rows, err := db.Query(ctx, `
		SELECT id, name, type, preset_id, logo, base_url, api_key_ref,
		       model_name, model_names, model_input_mode, reasoning_effort, created_at, updated_at
		FROM providers ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	out := make([]LlmProvider, 0, len(rows.Values))
	for _, r := range rows.Values {
		var modelNames []string
		if raw := asRawJSON(r[8]); len(raw) > 0 {
			_ = json.Unmarshal(raw, &modelNames)
		}
		keyRef := asString(r[6])
		mode := asString(r[9])
		if mode != "custom" {
			mode = "list"
		}
		effort := asString(r[10])
		if effort == "" {
			effort = "none"
		}
		out = append(out, LlmProvider{
			ID:              asString(r[0]),
			Name:            asString(r[1]),
			Type:            normalizeProviderType(asString(r[2])),
			PresetID:        asString(r[3]),
			Logo:            asString(r[4]),
			BaseURL:         asString(r[5]),
			APIKey:          "",
			HasAPIKey:       keyRef != "",
			APIKeyRef:       keyRef,
			ModelName:       asString(r[7]),
			ModelNames:      modelNames,
			ModelInputMode:  mode,
			ReasoningEffort: effort,
			CreatedAt:       asString(r[11]),
			UpdatedAt:       asString(r[12]),
		})
	}
	return out, nil
}

func (s *Store) GetProvider(ctx context.Context, id string) (*LlmProvider, error) {
	provs, err := s.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	for i := range provs {
		if provs[i].ID == id {
			return &provs[i], nil
		}
	}
	return nil, nil
}

func (s *Store) SaveProvider(ctx context.Context, p LlmProvider, apiKeyRef string) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	now := NowISO()
	if p.CreatedAt == "" {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	if p.ModelInputMode != "custom" {
		p.ModelInputMode = "list"
	}
	var namesJSON any
	if len(p.ModelNames) > 0 {
		b, _ := json.Marshal(p.ModelNames)
		namesJSON = string(b)
	}
	_, err = db.Execute(ctx, `
		INSERT INTO providers (id, name, type, preset_id, logo, base_url, api_key, api_key_ref, model_name, model_names, model_input_mode, reasoning_effort, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			type = excluded.type,
			preset_id = excluded.preset_id,
			logo = excluded.logo,
			base_url = excluded.base_url,
			api_key_ref = excluded.api_key_ref,
			model_name = excluded.model_name,
			model_names = excluded.model_names,
			model_input_mode = excluded.model_input_mode,
			reasoning_effort = excluded.reasoning_effort,
			updated_at = excluded.updated_at
	`, p.ID, p.Name, normalizeProviderType(p.Type), nullString(p.PresetID), nullString(p.Logo), p.BaseURL, nullString(apiKeyRef), p.ModelName, namesJSON, p.ModelInputMode, nullString(p.ReasoningEffort), p.CreatedAt, p.UpdatedAt)
	return err
}

func (s *Store) DeleteProvider(ctx context.Context, id string) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	if cfg, err := s.ReadSettings(ctx); err == nil {
		patch := map[string]any{}
		if cfg.DefaultProviderID != nil && *cfg.DefaultProviderID == id {
			patch["defaultProviderId"] = nil
		}
		if cfg.ReadingAssistantProviderID != nil && *cfg.ReadingAssistantProviderID == id {
			patch["readingAssistantProviderId"] = nil
		}
		if cfg.ReviewAssistantProviderID != nil && *cfg.ReviewAssistantProviderID == id {
			patch["reviewAssistantProviderId"] = nil
		}
		if cfg.BilingualTranslationProviderID != nil && *cfg.BilingualTranslationProviderID == id {
			patch["bilingualTranslationProviderId"] = nil
		}
		if len(patch) > 0 {
			_, _ = s.SaveSettings(ctx, patch)
		}
	}
	_, err = db.Execute(ctx, `DELETE FROM providers WHERE id = ?`, id)
	return err
}

type ChatGptOAuthAccount struct {
	ID                    string `json:"id"`
	HostID                string `json:"hostId"`
	ClientID              string `json:"clientId,omitempty"`
	CredentialRef         string `json:"credentialRef,omitempty"`
	AccountEmail          string `json:"accountEmail,omitempty"`
	AccountName           string `json:"accountName,omitempty"`
	AccountSubject        string `json:"accountSubject,omitempty"`
	ModelCapabilitiesJSON string `json:"modelCapabilitiesJson,omitempty"`
	Status                string `json:"status"`
	UpdatedAt             string `json:"updatedAt"`
}

func (s *Store) ReadChatGptOAuthAccount(ctx context.Context) (ChatGptOAuthAccount, error) {
	db, err := s.conn()
	if err != nil {
		return ChatGptOAuthAccount{ID: "default", Status: "disconnected"}, err
	}
	if !s.objectExists(ctx, "chatgpt_oauth_accounts") {
		return ChatGptOAuthAccount{ID: "default", HostID: "urn:uuid:" + RandomUUID(), Status: "disconnected"}, nil
	}
	rows, err := db.Query(ctx, `
		SELECT id, host_id, coalesce(client_id,''), coalesce(credential_ref,''),
		       coalesce(account_email,''), coalesce(account_name,''), coalesce(account_subject,''),
		       coalesce(model_capabilities_json,''), status, updated_at
		FROM chatgpt_oauth_accounts WHERE id = 'default' LIMIT 1
	`)
	if err != nil || len(rows.Values) == 0 {
		acc := ChatGptOAuthAccount{
			ID:        "default",
			HostID:    "urn:uuid:" + RandomUUID(),
			Status:    "disconnected",
			UpdatedAt: NowISO(),
		}
		if !s.readOnly {
			_ = s.SaveChatGptOAuthAccount(ctx, acc)
		}
		return acc, nil
	}
	r := rows.Values[0]
	status := asString(r[8])
	if status == "" {
		status = "disconnected"
	}
	hostID := asString(r[1])
	if hostID == "" {
		hostID = "urn:uuid:" + RandomUUID()
	}
	return ChatGptOAuthAccount{
		ID:                    asString(r[0]),
		HostID:                hostID,
		ClientID:              asString(r[2]),
		CredentialRef:         asString(r[3]),
		AccountEmail:          asString(r[4]),
		AccountName:           asString(r[5]),
		AccountSubject:        asString(r[6]),
		ModelCapabilitiesJSON: asString(r[7]),
		Status:                status,
		UpdatedAt:             asString(r[9]),
	}, nil
}

func (s *Store) SaveChatGptOAuthAccount(ctx context.Context, acc ChatGptOAuthAccount) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	if acc.ID == "" {
		acc.ID = "default"
	}
	if acc.HostID == "" {
		acc.HostID = "urn:uuid:" + RandomUUID()
	}
	if acc.Status == "" {
		acc.Status = "disconnected"
	}
	acc.UpdatedAt = NowISO()
	_, err = db.Execute(ctx, `
		INSERT INTO chatgpt_oauth_accounts (
			id, host_id, client_id, credential_ref, account_email, account_name,
			account_subject, model_capabilities_json, status, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			host_id = excluded.host_id,
			client_id = excluded.client_id,
			credential_ref = excluded.credential_ref,
			account_email = excluded.account_email,
			account_name = excluded.account_name,
			account_subject = excluded.account_subject,
			model_capabilities_json = excluded.model_capabilities_json,
			status = excluded.status,
			updated_at = excluded.updated_at
	`, acc.ID, acc.HostID, nullString(acc.ClientID), nullString(acc.CredentialRef),
		nullString(acc.AccountEmail), nullString(acc.AccountName), nullString(acc.AccountSubject),
		nullString(acc.ModelCapabilitiesJSON), acc.Status, acc.UpdatedAt)
	return err
}

func RandomUUID() string {
	h := RandomHex(16)
	return fmt.Sprintf("%s-%s-4%s-a%s-%s", h[0:8], h[8:12], h[13:16], h[17:20], h[20:32])
}

func (s *Store) LoadAgentPresets(assets fs.FS) error {
	raw, err := fs.ReadFile(assets, "agent-presets.json")
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, &s.agentPresets)
}

func (s *Store) agentsWithPresets(ctx context.Context, providers []LlmProvider, cfg ResolvedAppSettings) ([]Agent, error) {
	agents, err := s.ListAgents(ctx)
	if err != nil || len(providers) == 0 || s.readOnly || len(s.agentPresets) == 0 {
		return agents, err
	}
	providerID := providers[0].ID
	for _, p := range providers {
		if cfg.ReadingAssistantProviderID != nil && p.ID == *cfg.ReadingAssistantProviderID {
			providerID = p.ID
			break
		}
		if cfg.DefaultProviderID != nil && p.ID == *cfg.DefaultProviderID {
			providerID = p.ID
		}
	}
	existing := map[string]Agent{}
	for _, a := range agents {
		existing[a.PresetID] = a
	}
	changed := false
	for _, preset := range s.agentPresets {
		preset.ProviderID = providerID
		if saved, ok := existing[preset.PresetID]; ok {
			preset.ID, preset.ProviderID, preset.Enabled = saved.ID, saved.ProviderID, saved.Enabled
			preset.AnnotationColor, preset.AnnotationDensity = saved.AnnotationColor, saved.AnnotationDensity
			preset.CreatedAt, preset.UpdatedAt = saved.CreatedAt, saved.UpdatedAt
			if saved == preset {
				continue
			}
		}
		if err := s.SaveAgent(ctx, preset); err != nil {
			return nil, err
		}
		changed = true
	}
	if changed {
		return s.ListAgents(ctx)
	}
	return agents, nil
}

func (s *Store) ListAgents(ctx context.Context) ([]Agent, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if !s.objectExists(ctx, "agents") {
		return []Agent{}, nil
	}
	rows, err := db.Query(ctx, `
		SELECT id, kind, preset_id, enabled, provider_id, nickname, username, avatar,
		       annotation_color, annotation_density, temperature, soul, created_at, updated_at
		FROM agents ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	out := make([]Agent, 0, len(rows.Values))
	for _, r := range rows.Values {
		kind := asString(r[1])
		if kind != "review" {
			kind = "annotation"
		}
		density := asString(r[9])
		if density != "low" && density != "high" {
			density = "medium"
		}
		color := asString(r[8])
		if color == "" {
			color = "#8ab6d6"
		}
		out = append(out, Agent{
			ID:                asString(r[0]),
			Kind:              kind,
			PresetID:          asString(r[2]),
			Enabled:           asBool(r[3]),
			ProviderID:        asString(r[4]),
			Nickname:          asString(r[5]),
			Username:          asString(r[6]),
			Avatar:            asString(r[7]),
			AnnotationColor:   color,
			AnnotationDensity: density,
			Temperature:       asFloat64(r[10]),
			Soul:              asString(r[11]),
			CreatedAt:         asString(r[12]),
			UpdatedAt:         asString(r[13]),
		})
	}
	return out, nil
}

func (s *Store) SaveAgent(ctx context.Context, a Agent) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	now := NowISO()
	if a.CreatedAt == "" {
		a.CreatedAt = now
	}
	a.UpdatedAt = now
	if a.Kind != "review" {
		a.Kind = "annotation"
	}
	if a.AnnotationDensity == "" {
		a.AnnotationDensity = "medium"
	}
	if a.AnnotationColor == "" {
		a.AnnotationColor = "#8ab6d6"
	}
	_, err = db.Execute(ctx, `
		INSERT INTO agents (id, kind, preset_id, enabled, provider_id, nickname, username, avatar, annotation_color, annotation_density, temperature, soul, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			kind = excluded.kind,
			preset_id = excluded.preset_id,
			enabled = excluded.enabled,
			provider_id = excluded.provider_id,
			nickname = excluded.nickname,
			username = excluded.username,
			avatar = excluded.avatar,
			annotation_color = excluded.annotation_color,
			annotation_density = excluded.annotation_density,
			temperature = excluded.temperature,
			soul = excluded.soul,
			updated_at = excluded.updated_at
	`, a.ID, a.Kind, nullString(a.PresetID), boolToInt(a.Enabled), a.ProviderID, a.Nickname, a.Username, a.Avatar, a.AnnotationColor, a.AnnotationDensity, a.Temperature, a.Soul, a.CreatedAt, a.UpdatedAt)
	return err
}

func (s *Store) DeleteAgent(ctx context.Context, id string) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	_, err = db.Execute(ctx, `DELETE FROM agents WHERE id = ?`, id)
	return err
}

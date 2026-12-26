package llm

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/secrets"
	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
)

const (
	chatGptIssuer           = "https://auth.openai.com"
	chatGptDiscoveryURL     = "https://auth.openai.com/.well-known/openid-configuration"
	chatGptResource         = "https://api.openai.com/v1"
	chatGptDirectTokenScope = "chatgpt.tokens.use.direct"
	chatGptScopes           = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"
	chatGptDynamicClientID  = "dynamic_agent_client"
	chatGptCallbackPath     = "/auth/callback"
	chatGptAppNameHint      = "Yomitomo"
	chatGptSignInTimeout    = 5 * time.Minute
	chatGptClockTolerance   = 60 * time.Second
	chatGptRefreshMargin    = 180 * time.Second
	chatGptHTTPTimeout      = 30 * time.Second
)

var (
	ErrChatGptAuthRequired   = errors.New("CHATGPT_AUTH_REQUIRED")
	ErrChatGptReauthRequired = errors.New("CHATGPT_REAUTH_REQUIRED")
	chatGptClientIDPattern   = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,200}$`)
	chatGptReauthErrorCodes  = map[string]bool{
		"invalid_grant":             true,
		"invalid_refresh_token":     true,
		"token_expired":             true,
		"refresh_token_expired":     true,
		"refresh_token_invalidated": true,
		"refresh_token_reused":      true,
	}
)

type ChatGptAccountState struct {
	Status                 string `json:"status"`
	Email                  string `json:"email,omitempty"`
	Name                   string `json:"name,omitempty"`
	UpdatedAt              string `json:"updatedAt,omitempty"`
	HasSavedRegistration   bool   `json:"hasSavedRegistration,omitempty"`
	RemoteRevocationFailed bool   `json:"remoteRevocationFailed,omitempty"`
}

type chatGptStoredCredentials struct {
	AccessToken  string   `json:"accessToken"`
	RefreshToken string   `json:"refreshToken"`
	ExpiresAt    int64    `json:"expiresAt"` // Unix ms
	Scopes       []string `json:"scopes"`
}

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	RevocationEndpoint    string `json:"revocation_endpoint"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type ChatGptOAuthManager struct {
	store *store.Store
	vault *secrets.Vault
	http  *http.Client

	mu           sync.Mutex
	epoch        int64
	signInCancel context.CancelFunc
	discovery    *oidcDiscovery
	jwks         []jwkKey
	refreshMu    sync.Mutex
}

func NewChatGptOAuthManager(st *store.Store, vault *secrets.Vault) *ChatGptOAuthManager {
	return &ChatGptOAuthManager{
		store: st,
		vault: vault,
		http: &http.Client{
			Timeout: chatGptHTTPTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (m *ChatGptOAuthManager) Status(ctx context.Context) (ChatGptAccountState, error) {
	acc, err := m.store.ReadChatGptOAuthAccount(ctx)
	if err != nil {
		return ChatGptAccountState{Status: "disconnected"}, err
	}
	return accountToDTO(acc, false), nil
}

func accountToDTO(acc store.ChatGptOAuthAccount, remoteRevocationFailed bool) ChatGptAccountState {
	status := acc.Status
	if status == "" {
		status = "disconnected"
	}
	return ChatGptAccountState{
		Status:                 status,
		Email:                  acc.AccountEmail,
		Name:                   acc.AccountName,
		UpdatedAt:              acc.UpdatedAt,
		HasSavedRegistration:   status != "connected" && (acc.ClientID != "" || acc.CredentialRef != ""),
		RemoteRevocationFailed: remoteRevocationFailed,
	}
}

func (m *ChatGptOAuthManager) CancelSignIn() {
	m.mu.Lock()
	cancel := m.signInCancel
	m.signInCancel = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *ChatGptOAuthManager) ModelCapabilities(ctx context.Context) map[string][]string {
	acc, err := m.store.ReadChatGptOAuthAccount(ctx)
	if err != nil || acc.ModelCapabilitiesJSON == "" {
		return nil
	}
	var caps map[string][]string
	if json.Unmarshal([]byte(acc.ModelCapabilitiesJSON), &caps) != nil {
		return nil
	}
	return caps
}

func (m *ChatGptOAuthManager) SaveModelCapabilities(ctx context.Context, caps map[string][]string) {
	if len(caps) == 0 {
		return
	}
	acc, err := m.store.ReadChatGptOAuthAccount(ctx)
	if err != nil || acc.Status != "connected" {
		return
	}
	b, err := json.Marshal(caps)
	if err != nil {
		return
	}
	acc.ModelCapabilitiesJSON = string(b)
	_ = m.store.SaveChatGptOAuthAccount(ctx, acc)
}

func (m *ChatGptOAuthManager) SignIn(ctx context.Context, openBrowser func(string) error) (ChatGptAccountState, error) {
	m.CancelSignIn()
	signInCtx, cancel := context.WithTimeout(ctx, chatGptSignInTimeout)
	m.mu.Lock()
	m.signInCancel = cancel
	startEpoch := m.epoch
	m.mu.Unlock()
	defer func() {
		cancel()
		m.mu.Lock()
		m.signInCancel = nil
		m.mu.Unlock()
	}()

	disc, err := m.fetchDiscovery(signInCtx)
	if err != nil {
		return ChatGptAccountState{Status: "disconnected"}, fmt.Errorf("ChatGPT OIDC discovery failed: %w", err)
	}
	acc, err := m.store.ReadChatGptOAuthAccount(signInCtx)
	if err != nil {
		return ChatGptAccountState{Status: "disconnected"}, err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return ChatGptAccountState{Status: "disconnected"}, err
	}
	defer ln.Close()
	addr := ln.Addr().String()
	redirectURI := fmt.Sprintf("http://%s%s", addr, chatGptCallbackPath)

	state := randomBase64URL(32)
	nonce := randomBase64URL(32)
	codeVerifier := randomBase64URL(32)
	sum := sha256.Sum256([]byte(codeVerifier))
	codeChallenge := base64.RawURLEncoding.EncodeToString(sum[:])

	type callbackResult struct {
		code     string
		clientID string
		err      error
	}
	cbCh := make(chan callbackResult, 1)

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'")
			if r.Method != http.MethodGet || r.URL.Path != chatGptCallbackPath || r.Host != addr {
				http.Error(w, "Invalid callback request", http.StatusBadRequest)
				return
			}
			q := r.URL.Query()
			gotState := q.Get("state")
			if len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(gotState), []byte(state)) != 1 {
				http.Error(w, "Invalid state", http.StatusBadRequest)
				return
			}
			if errCode := q.Get("error"); errCode != "" {
				desc := q.Get("error_description")
				writeCallbackHTML(w, false, "Authentication was canceled or denied.")
				select {
				case cbCh <- callbackResult{err: fmt.Errorf("oauth error %s: %s", errCode, desc)}:
				default:
				}
				return
			}
			code := q.Get("code")
			if len(q["code"]) != 1 || code == "" {
				http.Error(w, "Missing authorization code", http.StatusBadRequest)
				return
			}
			returnedClientID := q.Get("client_id")
			if len(q["client_id"]) > 1 {
				http.Error(w, "Invalid client_id", http.StatusBadRequest)
				return
			}
			writeCallbackHTML(w, true, "Signed in to Yomitomo. You can close this tab and return to Yomitomo.")
			select {
			case cbCh <- callbackResult{code: code, clientID: returnedClientID}:
			default:
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(shutCtx)
		shutCancel()
	}()

	authURL, err := url.Parse(disc.AuthorizationEndpoint)
	if err != nil {
		return ChatGptAccountState{Status: "disconnected"}, err
	}
	q := authURL.Query()
	if acc.ClientID != "" {
		q.Set("client_id", acc.ClientID)
	} else {
		q.Set("client_id", chatGptDynamicClientID)
		q.Set("agent_name_hint", chatGptAppNameHint)
	}
	q.Set("response_type", "code")
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", chatGptScopes)
	q.Set("resource", chatGptResource)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge_method", "S256")
	q.Set("code_challenge", codeChallenge)
	q.Set("ext_agent_host_id", acc.HostID)
	if acc.Status != "disconnected" && acc.AccountEmail != "" {
		q.Set("login_hint", acc.AccountEmail)
	}
	if acc.Status == "reauth_required" {
		q.Set("prompt", "consent")
	}
	authURL.RawQuery = q.Encode()

	if err := openBrowser(authURL.String()); err != nil {
		return ChatGptAccountState{Status: acc.Status}, fmt.Errorf("failed to open browser: %w", err)
	}

	var cb callbackResult
	select {
	case <-signInCtx.Done():
		return m.Status(context.Background())
	case cb = <-cbCh:
	}
	if cb.err != nil {
		return m.Status(context.Background())
	}

	effectiveClientID := cb.clientID
	if effectiveClientID == "" {
		effectiveClientID = acc.ClientID
	}
	if effectiveClientID == "" || effectiveClientID == chatGptDynamicClientID || !chatGptClientIDPattern.MatchString(effectiveClientID) {
		return accountToDTO(acc, false), fmt.Errorf("invalid OAuth client_id")
	}
	if acc.ClientID != "" && acc.ClientID != effectiveClientID {
		return accountToDTO(acc, false), fmt.Errorf("mismatched OAuth client_id")
	}

	wasInitial := acc.ClientID == ""
	acc.ClientID = effectiveClientID
	_ = m.store.SaveChatGptOAuthAccount(signInCtx, acc)

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {effectiveClientID},
		"code":          {cb.code},
		"code_verifier": {codeVerifier},
		"redirect_uri":  {redirectURI},
		"resource":      {chatGptResource},
	}
	tokResp, err := m.postTokenForm(signInCtx, disc.TokenEndpoint, form)
	if err != nil {
		return accountToDTO(acc, false), err
	}

	if !hasDirectTokenScope(tokResp.Scope) {
		if wasInitial {
			acc.ClientID = ""
			_ = m.store.SaveChatGptOAuthAccount(context.Background(), acc)
		}
		return accountToDTO(acc, false), fmt.Errorf("plan_sharing_unavailable")
	}
	if !strings.EqualFold(tokResp.TokenType, "bearer") || tokResp.AccessToken == "" || tokResp.RefreshToken == "" || tokResp.ExpiresIn <= 0 {
		return accountToDTO(acc, false), fmt.Errorf("incomplete token response")
	}

	idClaims, err := m.verifyIDToken(signInCtx, disc.JWKSURI, tokResp.IDToken, effectiveClientID, nonce)
	if err != nil {
		return accountToDTO(acc, false), fmt.Errorf("ID token verification failed: %w", err)
	}
	if acc.AccountSubject != "" && acc.Status != "disconnected" && acc.AccountSubject != idClaims.Subject {
		if wasInitial {
			acc.ClientID = ""
			_ = m.store.SaveChatGptOAuthAccount(context.Background(), acc)
		}
		return accountToDTO(acc, false), fmt.Errorf("account_mismatch")
	}

	m.mu.Lock()
	if m.epoch != startEpoch {
		m.mu.Unlock()
		return m.Status(context.Background())
	}
	m.mu.Unlock()

	oldRef := acc.CredentialRef
	newRef := fmt.Sprintf("chatgpt-oauth:default:%s:credentials", store.RandomUUID())
	creds := chatGptStoredCredentials{
		AccessToken:  tokResp.AccessToken,
		RefreshToken: tokResp.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(tokResp.ExpiresIn) * time.Second).UnixMilli(),
		Scopes:       strings.Fields(tokResp.Scope),
	}
	credJSON, _ := json.Marshal(creds)
	if err := m.vault.Set(newRef, string(credJSON)); err != nil {
		return accountToDTO(acc, false), err
	}

	if wasInitial || (acc.AccountSubject != "" && acc.AccountSubject != idClaims.Subject) {
		acc.ModelCapabilitiesJSON = ""
	}
	acc.CredentialRef = newRef
	acc.AccountSubject = idClaims.Subject
	acc.AccountEmail = idClaims.Email
	acc.AccountName = idClaims.Name
	acc.Status = "connected"
	if err := m.store.SaveChatGptOAuthAccount(context.Background(), acc); err != nil {
		_ = m.vault.Delete(newRef)
		return accountToDTO(acc, false), err
	}
	if oldRef != "" && oldRef != newRef {
		_ = m.vault.Delete(oldRef)
	}
	return accountToDTO(acc, false), nil
}

func (m *ChatGptOAuthManager) Disconnect(ctx context.Context) (ChatGptAccountState, error) {
	m.CancelSignIn()
	m.mu.Lock()
	m.epoch++
	m.mu.Unlock()

	acc, err := m.store.ReadChatGptOAuthAccount(ctx)
	if err != nil {
		return ChatGptAccountState{Status: "disconnected"}, err
	}
	oldRef := acc.CredentialRef
	oldClientID := acc.ClientID

	var refreshToken string
	if oldRef != "" {
		if raw, ok, _ := m.vault.Get(oldRef); ok && raw != "" {
			var creds chatGptStoredCredentials
			if json.Unmarshal([]byte(raw), &creds) == nil {
				refreshToken = creds.RefreshToken
			}
		}
		_ = m.vault.Delete(oldRef)
	}

	acc.Status = "disconnected"
	acc.ClientID = ""
	acc.CredentialRef = ""
	acc.AccountEmail = ""
	acc.AccountName = ""
	acc.AccountSubject = ""
	acc.ModelCapabilitiesJSON = ""
	_ = m.store.SaveChatGptOAuthAccount(ctx, acc)

	revocationFailed := false
	if refreshToken != "" && oldClientID != "" {
		revCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if disc, dErr := m.fetchDiscovery(revCtx); dErr == nil && disc.RevocationEndpoint != "" {
			form := url.Values{
				"token":           {refreshToken},
				"token_type_hint": {"refresh_token"},
				"client_id":       {oldClientID},
			}
			req, _ := http.NewRequestWithContext(revCtx, http.MethodPost, disc.RevocationEndpoint, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			resp, rErr := m.http.Do(req)
			if rErr != nil || (resp != nil && resp.StatusCode >= 400) {
				revocationFailed = true
			}
			if resp != nil {
				resp.Body.Close()
			}
		}
		cancel()
	}
	return accountToDTO(acc, revocationFailed), nil
}

func (m *ChatGptOAuthManager) GetValidAccessToken(ctx context.Context) (string, error) {
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	acc, err := m.store.ReadChatGptOAuthAccount(ctx)
	if err != nil {
		return "", ErrChatGptAuthRequired
	}
	if acc.Status == "reauth_required" {
		return "", ErrChatGptReauthRequired
	}
	if acc.Status != "connected" || acc.CredentialRef == "" || acc.ClientID == "" {
		return "", ErrChatGptAuthRequired
	}
	raw, ok, _ := m.vault.Get(acc.CredentialRef)
	if !ok || raw == "" {
		return "", ErrChatGptReauthRequired
	}
	var creds chatGptStoredCredentials
	if json.Unmarshal([]byte(raw), &creds) != nil || creds.AccessToken == "" {
		return "", ErrChatGptReauthRequired
	}
	if time.Until(time.UnixMilli(creds.ExpiresAt)) > chatGptRefreshMargin {
		return creds.AccessToken, nil
	}
	if creds.RefreshToken == "" {
		return "", ErrChatGptReauthRequired
	}

	disc, err := m.fetchDiscovery(ctx)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {acc.ClientID},
		"refresh_token": {creds.RefreshToken},
		"resource":      {chatGptResource},
	}
	tokResp, oauthErrCode, err := m.postTokenFormDetailed(ctx, disc.TokenEndpoint, form)
	if err != nil {
		if chatGptReauthErrorCodes[oauthErrCode] {
			_ = m.vault.Delete(acc.CredentialRef)
			acc.CredentialRef = ""
			acc.Status = "reauth_required"
			_ = m.store.SaveChatGptOAuthAccount(context.Background(), acc)
			return "", ErrChatGptReauthRequired
		}
		return "", err
	}
	if tokResp.AccessToken == "" || tokResp.ExpiresIn <= 0 {
		return "", ErrChatGptReauthRequired
	}
	nextRefresh := tokResp.RefreshToken
	if nextRefresh == "" {
		nextRefresh = creds.RefreshToken
	}
	nextScopes := creds.Scopes
	if tokResp.Scope != "" {
		nextScopes = strings.Fields(tokResp.Scope)
	}
	if tokResp.IDToken != "" {
		if claims, vErr := m.verifyIDToken(ctx, disc.JWKSURI, tokResp.IDToken, acc.ClientID, ""); vErr == nil {
			if acc.AccountSubject != "" && claims.Subject != acc.AccountSubject {
				return "", ErrChatGptReauthRequired
			}
		}
	}
	nextCreds := chatGptStoredCredentials{
		AccessToken:  tokResp.AccessToken,
		RefreshToken: nextRefresh,
		ExpiresAt:    time.Now().Add(time.Duration(tokResp.ExpiresIn) * time.Second).UnixMilli(),
		Scopes:       nextScopes,
	}
	nextBytes, _ := json.Marshal(nextCreds)
	_ = m.vault.Set(acc.CredentialRef, string(nextBytes))
	return nextCreds.AccessToken, nil
}

func (m *ChatGptOAuthManager) fetchDiscovery(ctx context.Context) (*oidcDiscovery, error) {
	m.mu.Lock()
	if m.discovery != nil {
		d := *m.discovery
		m.mu.Unlock()
		return &d, nil
	}
	m.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, chatGptDiscoveryURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OIDC discovery HTTP %d", resp.StatusCode)
	}
	var disc oidcDiscovery
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&disc); err != nil {
		return nil, err
	}
	if disc.Issuer != chatGptIssuer {
		return nil, fmt.Errorf("unexpected OIDC issuer: %s", disc.Issuer)
	}
	for _, ep := range []string{disc.AuthorizationEndpoint, disc.TokenEndpoint, disc.JWKSURI} {
		if !hasOrigin(ep, chatGptIssuer) {
			return nil, fmt.Errorf("untrusted OIDC endpoint: %s", ep)
		}
	}
	if disc.RevocationEndpoint != "" && !hasOrigin(disc.RevocationEndpoint, chatGptIssuer) {
		disc.RevocationEndpoint = ""
	}
	m.mu.Lock()
	m.discovery = &disc
	m.mu.Unlock()
	return &disc, nil
}

type oauthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func (m *ChatGptOAuthManager) postTokenForm(ctx context.Context, endpoint string, form url.Values) (*oauthTokenResponse, error) {
	res, _, err := m.postTokenFormDetailed(ctx, endpoint, form)
	return res, err
}

func (m *ChatGptOAuthManager) postTokenFormDetailed(ctx context.Context, endpoint string, form url.Values) (*oauthTokenResponse, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	var parsed oauthTokenResponse
	_ = json.Unmarshal(raw, &parsed)
	if resp.StatusCode >= 400 || parsed.Error != "" {
		msg := parsed.ErrorDesc
		if msg == "" {
			msg = parsed.Error
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, parsed.Error, fmt.Errorf("OAuth token error: %s", msg)
	}
	return &parsed, "", nil
}

type idTokenClaims struct {
	Issuer  string `json:"iss"`
	Subject string `json:"sub"`
	Aud     any    `json:"aud"`
	Azp     string `json:"azp"`
	Exp     int64  `json:"exp"`
	Iat     int64  `json:"iat"`
	Nonce   string `json:"nonce"`
	Email   string `json:"email"`
	Name    string `json:"name"`
}

func (m *ChatGptOAuthManager) verifyIDToken(ctx context.Context, jwksURI, token, clientID, expectedNonce string) (*idTokenClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("malformed JWT")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerBytes, &hdr); err != nil || hdr.Alg != "RS256" {
		return nil, fmt.Errorf("unsupported JWT alg: %s", hdr.Alg)
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	signingInput := []byte(parts[0] + "." + parts[1])
	digest := sha256.Sum256(signingInput)

	keys, err := m.fetchJWKS(ctx, jwksURI, false)
	if err != nil {
		return nil, err
	}
	verified := verifyRSAWithJWKS(keys, hdr.Kid, digest[:], sigBytes)
	if !verified {
		keys, err = m.fetchJWKS(ctx, jwksURI, true)
		if err == nil {
			verified = verifyRSAWithJWKS(keys, hdr.Kid, digest[:], sigBytes)
		}
	}
	if !verified {
		return nil, fmt.Errorf("invalid JWT signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims idTokenClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	tol := int64(chatGptClockTolerance.Seconds())
	if claims.Issuer != chatGptIssuer {
		return nil, fmt.Errorf("invalid issuer")
	}
	if claims.Subject == "" {
		return nil, fmt.Errorf("missing subject")
	}
	if claims.Exp <= now-tol {
		return nil, fmt.Errorf("token expired")
	}
	if claims.Iat > now+tol {
		return nil, fmt.Errorf("token issued in future")
	}
	if expectedNonce != "" && claims.Nonce != expectedNonce {
		return nil, fmt.Errorf("nonce mismatch")
	}
	if !audienceMatches(claims.Aud, claims.Azp, clientID) {
		return nil, fmt.Errorf("audience mismatch")
	}
	return &claims, nil
}

func (m *ChatGptOAuthManager) fetchJWKS(ctx context.Context, jwksURI string, force bool) ([]jwkKey, error) {
	m.mu.Lock()
	if !force && len(m.jwks) > 0 {
		out := append([]jwkKey(nil), m.jwks...)
		m.mu.Unlock()
		return out, nil
	}
	m.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return nil, err
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Keys []jwkKey `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&body); err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.jwks = body.Keys
	m.mu.Unlock()
	return body.Keys, nil
}

func verifyRSAWithJWKS(keys []jwkKey, kid string, digest, sig []byte) bool {
	for _, k := range keys {
		if k.Kty != "RSA" {
			continue
		}
		if kid != "" && k.Kid != "" && k.Kid != kid {
			continue
		}
		pub := jwkToRSAPublicKey(k)
		if pub == nil {
			continue
		}
		if rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest, sig) == nil {
			return true
		}
	}
	return false
}

func jwkToRSAPublicKey(k jwkKey) *rsa.PublicKey {
	nb, err1 := base64.RawURLEncoding.DecodeString(k.N)
	eb, err2 := base64.RawURLEncoding.DecodeString(k.E)
	if err1 != nil || err2 != nil || len(nb) == 0 || len(eb) == 0 {
		return nil
	}
	n := new(big.Int).SetBytes(nb)
	e := int(new(big.Int).SetBytes(eb).Int64())
	if e <= 0 {
		return nil
	}
	return &rsa.PublicKey{N: n, E: e}
}

func audienceMatches(aud any, azp, clientID string) bool {
	if azp != "" && azp != clientID {
		return false
	}
	switch v := aud.(type) {
	case string:
		return v == clientID
	case []any:
		found := false
		for _, item := range v {
			if s, ok := item.(string); ok && s == clientID {
				found = true
			}
		}
		if !found {
			return false
		}
		if len(v) > 1 && azp != clientID {
			return false
		}
		return true
	default:
		return false
	}
}

func hasDirectTokenScope(scope string) bool {
	for _, s := range strings.Fields(scope) {
		if s == chatGptDirectTokenScope {
			return true
		}
	}
	return false
}

func hasOrigin(rawURL, expectedOrigin string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme+"://"+u.Host, expectedOrigin)
}

func randomBase64URL(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func writeCallbackHTML(w http.ResponseWriter, ok bool, message string) {
	title := "Return to Yomitomo"
	if !ok {
		title = "Sign-in incomplete"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title>
<style>body{font-family:-apple-system,BlinkMacSystemFont,sans-serif;background:#f6f2ea;color:#1c1a17;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0}main{max-width:420px;padding:28px 32px;background:#fff;border-radius:16px;box-shadow:0 12px 32px rgba(0,0,0,.08)}h1{font-size:18px;margin:0 0 8px}p{font-size:14px;color:#57534e;margin:0;line-height:1.5}</style>
</head><body><main><h1>%s</h1><p>%s</p></main><script>try{history.replaceState(null,"","/auth/complete")}catch(e){}</script></body></html>`, title, title, message)
}

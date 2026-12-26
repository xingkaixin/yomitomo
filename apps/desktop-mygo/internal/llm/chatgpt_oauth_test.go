package llm

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVerifyChatGptIDTokenRS256(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen rsa: %v", err)
	}
	jwk := jwkKey{
		Kty: "RSA",
		Kid: "kid-1",
		Alg: "RS256",
		N:   base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(priv.PublicKey.E)).Bytes()),
	}
	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []jwkKey{jwk}})
	}))
	defer jwksSrv.Close()

	signJWT := func(claims map[string]any) string {
		hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "kid-1", "typ": "JWT"})
		pl, _ := json.Marshal(claims)
		input := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pl)
		digest := sha256.Sum256([]byte(input))
		sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return input + "." + base64.RawURLEncoding.EncodeToString(sig)
	}

	mgr := &ChatGptOAuthManager{http: jwksSrv.Client()}
	now := time.Now().Unix()

	validTok := signJWT(map[string]any{
		"iss":   chatGptIssuer,
		"sub":   "user_123",
		"aud":   "client_abc",
		"exp":   now + 600,
		"iat":   now,
		"nonce": "nonce_xyz",
		"email": "reader@example.com",
		"name":  "Reader",
	})
	claims, err := mgr.verifyIDToken(context.Background(), jwksSrv.URL, validTok, "client_abc", "nonce_xyz")
	if err != nil {
		t.Fatalf("expected valid ID token, got err: %v", err)
	}
	if claims.Subject != "user_123" || claims.Email != "reader@example.com" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := mgr.verifyIDToken(context.Background(), jwksSrv.URL, validTok, "client_abc", "wrong_nonce"); err == nil {
		t.Fatalf("expected nonce mismatch error")
	}
	if _, err := mgr.verifyIDToken(context.Background(), jwksSrv.URL, validTok, "wrong_client", "nonce_xyz"); err == nil {
		t.Fatalf("expected audience mismatch error")
	}
}

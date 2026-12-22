package bitrix

// OAuth: staff sign in to the dashboard with their Bitrix24 account (a server-side local application).
// The tokens it returns also let the dashboard make changes as that person, so Bitrix24's history
// shows their name. Tokens are stored sealed (AES-GCM, CRM_TOKEN_KEY); the format matches the old
// Cloudflare Worker's (base64url(iv) "." base64url(ciphertext+tag)), so its D1 rows can be imported.

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type OAuthOptions struct {
	PortalURL    string // https://eduline.bitrix24.com
	ClientID     string
	ClientSecret string
	TokenURL     string // https://oauth.bitrix.info/oauth/token/
	SealKey      string // base64url 32 bytes
	HTTP         *http.Client
}

type OAuth struct {
	o    OAuthOptions
	aead cipher.AEAD
}

// NewOAuth returns nil when sign-in with Bitrix24 is not set up (any setting missing).
func NewOAuth(o OAuthOptions) (*OAuth, error) {
	if o.PortalURL == "" || o.ClientID == "" || o.ClientSecret == "" || o.SealKey == "" {
		return nil, nil
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{Timeout: 15 * time.Second}
	}
	if o.TokenURL == "" {
		o.TokenURL = "https://oauth.bitrix.info/oauth/token/"
	}
	key, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(o.SealKey, "="))
	if err != nil || len(key) != 32 {
		return nil, errors.New("CRM_TOKEN_KEY must be 32 bytes, base64url")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	o.PortalURL = strings.TrimRight(o.PortalURL, "/")
	return &OAuth{o: o, aead: aead}, nil
}

// AuthorizeURL is where the browser goes to sign in; Bitrix24 sends it back to redirectURI with ?code&state.
func (a *OAuth) AuthorizeURL(state, redirectURI string) string {
	q := url.Values{"client_id": {a.o.ClientID}, "state": {state}, "redirect_uri": {redirectURI}}
	return a.o.PortalURL + "/oauth/authorize/?" + q.Encode()
}

type Token struct {
	Access    string
	Refresh   string
	ExpiresAt time.Time
	UserID    int64
}

type tokenResponse struct {
	AccessToken  string          `json:"access_token"`
	RefreshToken string          `json:"refresh_token"`
	ExpiresIn    json.Number     `json:"expires_in"`
	Expires      json.Number     `json:"expires"`
	UserID       json.RawMessage `json:"user_id"`
	// domain is the server that issued the token: oauth.bitrix.info for this flow, not the portal.
	// client_endpoint is the portal's REST address ("https://eduline.bitrix24.com/rest/").
	Domain         string `json:"domain"`
	ClientEndpoint string `json:"client_endpoint"`
	Error          string `json:"error"`
	ErrorDesc      string `json:"error_description"`
}

// portalHost is the portal the token belongs to. oauth.bitrix.info names the portal in client_endpoint and puts
// its own name in domain; domain is only the portal when no client_endpoint came (an older or a direct answer).
func (t tokenResponse) portalHost() string {
	if t.ClientEndpoint != "" {
		if u, err := url.Parse(t.ClientEndpoint); err == nil && u.Host != "" {
			return u.Host
		}
	}
	if strings.EqualFold(t.Domain, "oauth.bitrix.info") {
		return ""
	}
	return t.Domain
}

// Exchange trades the code from the callback for tokens.
func (a *OAuth) Exchange(ctx context.Context, code string) (Token, error) {
	return a.tokenCall(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}})
}

// Refresh trades a refresh token for new tokens (refresh tokens last about 4 weeks unused).
func (a *OAuth) Refresh(ctx context.Context, refreshToken string) (Token, error) {
	return a.tokenCall(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
}

// ErrTokenRefused: Bitrix24 says the code or refresh token itself is no longer good, so trying again won't help. Any
// other error (no answer, a server error, a wrong app setting) says nothing about the token.
var ErrTokenRefused = errors.New("bitrix oauth: token refused")

func (a *OAuth) tokenCall(ctx context.Context, q url.Values) (Token, error) {
	q.Set("client_id", a.o.ClientID)
	q.Set("client_secret", a.o.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.o.TokenURL+"?"+q.Encode(), nil)
	if err != nil {
		return Token{}, err
	}
	res, err := a.o.HTTP.Do(req)
	if err != nil {
		return Token{}, err
	}
	defer res.Body.Close()
	var t tokenResponse
	if err := json.NewDecoder(res.Body).Decode(&t); err != nil {
		return Token{}, fmt.Errorf("bitrix oauth: bad response (%d)", res.StatusCode)
	}
	switch t.Error {
	case "invalid_grant", "invalid_token", "expired_token":
		return Token{}, fmt.Errorf("%w: %s %s", ErrTokenRefused, t.Error, t.ErrorDesc)
	}
	if t.Error != "" || t.AccessToken == "" {
		return Token{}, fmt.Errorf("bitrix oauth: %s %s", t.Error, t.ErrorDesc)
	}
	// The token must be for our portal, not another portal that has the same app installed.
	if host := t.portalHost(); host != "" {
		if u, err := url.Parse(a.o.PortalURL); err == nil && !strings.EqualFold(host, u.Host) {
			return Token{}, fmt.Errorf("bitrix oauth: token is for %s, not %s", host, u.Host)
		}
	}
	out := Token{Access: t.AccessToken, Refresh: t.RefreshToken}
	if n, err := t.Expires.Int64(); err == nil && n > 0 {
		out.ExpiresAt = time.Unix(n, 0)
	} else if n, err := t.ExpiresIn.Int64(); err == nil && n > 0 {
		out.ExpiresAt = time.Now().Add(time.Duration(n) * time.Second)
	} else {
		out.ExpiresAt = time.Now().Add(time.Hour)
	}
	out.UserID, _ = strconv.ParseInt(strings.Trim(string(t.UserID), `"`), 10, 64)
	return out, nil
}

type User struct {
	ID    int64
	Email string
	Name  string
	// Employee: a member of the company (USER_TYPE "employee", or in a department when the portal doesn't say),
	// not an extranet collaborator or an e-mail-only user.
	Employee bool
}

// CurrentUser asks the portal who the token belongs to (user.current).
func (a *OAuth) CurrentUser(ctx context.Context, accessToken string) (User, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.o.PortalURL+"/rest/user.current.json",
		strings.NewReader(url.Values{"auth": {accessToken}}.Encode()))
	if err != nil {
		return User{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := a.o.HTTP.Do(req)
	if err != nil {
		return User{}, err
	}
	defer res.Body.Close()
	var body struct {
		Result struct {
			ID       json.RawMessage `json:"ID"`
			Email    string          `json:"EMAIL"`
			Name     string          `json:"NAME"`
			LastName string          `json:"LAST_NAME"`
			UserType string          `json:"USER_TYPE"`
			Depts    json.RawMessage `json:"UF_DEPARTMENT"`
		} `json:"result"`
		Error     string `json:"error"`
		ErrorDesc string `json:"error_description"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return User{}, fmt.Errorf("bitrix user.current: bad response (%d)", res.StatusCode)
	}
	if body.Error != "" {
		return User{}, fmt.Errorf("bitrix user.current: %s %s", body.Error, body.ErrorDesc)
	}
	id, _ := strconv.ParseInt(strings.Trim(string(body.Result.ID), `"`), 10, 64)
	if id == 0 {
		return User{}, errors.New("bitrix user.current: no user id")
	}
	employee := body.Result.UserType == "employee"
	if body.Result.UserType == "" {
		var depts []json.RawMessage
		employee = json.Unmarshal(body.Result.Depts, &depts) == nil && len(depts) > 0
	}
	return User{ID: id, Email: strings.ToLower(strings.TrimSpace(body.Result.Email)),
		Name: strings.TrimSpace(body.Result.Name + " " + body.Result.LastName), Employee: employee}, nil
}

// IsPortalAdmin asks the portal whether the token's user administers it (user.admin).
func (a *OAuth) IsPortalAdmin(ctx context.Context, accessToken string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.o.PortalURL+"/rest/user.admin.json",
		strings.NewReader(url.Values{"auth": {accessToken}}.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := a.o.HTTP.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	var body struct {
		Result    bool   `json:"result"`
		Error     string `json:"error"`
		ErrorDesc string `json:"error_description"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return false, fmt.Errorf("bitrix user.admin: bad response (%d)", res.StatusCode)
	}
	if body.Error != "" {
		return false, fmt.Errorf("bitrix user.admin: %s %s", body.Error, body.ErrorDesc)
	}
	return body.Result, nil
}

// Seal encrypts a token for storage.
func (a *OAuth) Seal(plain string) (string, error) {
	iv := make([]byte, a.aead.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	ct := a.aead.Seal(nil, iv, []byte(plain), nil)
	return base64.RawURLEncoding.EncodeToString(iv) + "." + base64.RawURLEncoding.EncodeToString(ct), nil
}

// Open decrypts a sealed token.
func (a *OAuth) Open(sealed string) (string, error) {
	ivs, cts, ok := strings.Cut(sealed, ".")
	if !ok {
		return "", errors.New("sealed token: bad format")
	}
	iv, err := base64.RawURLEncoding.DecodeString(ivs)
	if err != nil {
		return "", err
	}
	ct, err := base64.RawURLEncoding.DecodeString(cts)
	if err != nil {
		return "", err
	}
	if len(iv) != a.aead.NonceSize() {
		return "", errors.New("sealed token: bad iv")
	}
	pt, err := a.aead.Open(nil, iv, ct, nil)
	return string(pt), err
}

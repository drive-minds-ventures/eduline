package social

// Meta's Graph API: the calls this module makes, and nothing else of the module talks to Meta. Written from
// developers.facebook.com as it was on 26 Dec 2026 (docs/FACEBOOK_INSTAGRAM.md lists the pages and what they leave open).

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/netip"
	"net/textproto"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const (
	callTimeout = 25 * time.Second
	maxAnswer   = 1 << 20
)

type graph struct {
	base, appID, secret string
	api, files          *http.Client
}

// graphError is Meta's own "no", with its numbers.
type graphError struct {
	Status  int    `json:"-"`
	Code    int    `json:"code"`
	Subcode int    `json:"error_subcode"`
	Message string `json:"message"`
}

func (e *graphError) Error() string {
	return fmt.Sprintf("meta: %d/%d %s", e.Code, e.Subcode, e.Message)
}

// tokenGone: the page's key no longer works (it ended, or someone changed a password or a role).
func (e *graphError) tokenGone() bool { return e.Code == 190 }

func (g *graph) proof(token string) string {
	mac := hmac.New(sha256.New, []byte(g.secret))
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

// call: the key goes in a header, never in the address, so no log or error can show it.
func (g *graph) call(ctx context.Context, method, path, token string, query url.Values, contentType string, body io.Reader, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if query == nil {
		query = url.Values{}
	}
	query.Set("appsecret_proof", g.proof(token))
	req, err := http.NewRequestWithContext(ctx, method, g.base+"/"+path+"?"+query.Encode(), body)
	if err != nil {
		return errors.New("meta: bad address")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := g.api.Do(req)
	if err != nil {
		return plainErr(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return plainErr(err)
	}
	if res.StatusCode >= 300 {
		var e struct {
			Error *graphError `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != nil && e.Error.Code != 0 && res.StatusCode < 500 {
			e.Error.Status = res.StatusCode
			return e.Error
		}
		return fmt.Errorf("meta: HTTP %d", res.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// plainErr drops the address from a network error: it has the proof in it.
func plainErr(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return fmt.Errorf("meta: %w", err)
}

type pageInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Instagram *struct {
		ID       string `json:"id"`
		Username string `json:"username"`
	} `json:"instagram_business_account"`
}

// page says whose key it is. A key without the Instagram permission still tells the page.
func (g *graph) page(ctx context.Context, token string) (p pageInfo, err error) {
	err = g.call(ctx, http.MethodGet, "me", token, url.Values{"fields": {"id,name,instagram_business_account{id,username}"}}, "", nil, &p)
	var e *graphError
	if errors.As(err, &e) && !e.tokenGone() {
		p = pageInfo{}
		err = g.call(ctx, http.MethodGet, "me", token, url.Values{"fields": {"id,name"}}, "", nil, &p)
	}
	return p, err
}

// tokenEnds is when the key ends; nil = never, or we can't tell (META_APP_ID is not set).
func (g *graph) tokenEnds(ctx context.Context, token string) *time.Time {
	if g.appID == "" {
		return nil
	}
	var out struct {
		Data struct {
			ExpiresAt int64 `json:"expires_at"`
		} `json:"data"`
	}
	if err := g.call(ctx, http.MethodGet, "debug_token", g.appID+"|"+g.secret, url.Values{"input_token": {token}}, "", nil, &out); err != nil || out.Data.ExpiresAt <= 0 {
		return nil
	}
	t := time.Unix(out.Data.ExpiresAt, 0)
	return &t
}

// subscribedFields: messages (with Instagram's echoes), replies sent from elsewhere, a button pressed, and messages while
// another app holds the chat (standby).
const subscribedFields = "messages,message_echoes,messaging_postbacks,standby"

func (g *graph) subscribe(ctx context.Context, page, token string) error {
	return g.call(ctx, http.MethodPost, url.PathEscape(page)+"/subscribed_apps", token, url.Values{"subscribed_fields": {subscribedFields}}, "", nil, nil)
}

func (g *graph) unsubscribe(ctx context.Context, page, token string) error {
	return g.call(ctx, http.MethodDelete, url.PathEscape(page)+"/subscribed_apps", token, nil, "", nil, nil)
}

type profile struct {
	Name      string `json:"name"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

func (g *graph) profile(ctx context.Context, channel, person, token string) (p profile, err error) {
	fields := "name,first_name,last_name"
	if channel == instagram {
		fields = "name,username"
	}
	err = g.call(ctx, http.MethodGet, url.PathEscape(person), token, url.Values{"fields": {fields}}, "", nil, &p)
	return p, err
}

type outgoing struct {
	Page, Person, Token string
	Late                bool // past 24 hours: sent as a person's own answer (HUMAN_AGENT)
	Text                string
	File                []byte
	FileName, FileMIME  string
}

func (g *graph) send(ctx context.Context, x outgoing) (mid string, err error) {
	recipient := map[string]string{"id": x.Person}
	kind, tag := "RESPONSE", ""
	if x.Late {
		kind, tag = "MESSAGE_TAG", "HUMAN_AGENT"
	}
	var body bytes.Buffer
	contentType := "application/json"
	if x.File == nil {
		in := map[string]any{"recipient": recipient, "messaging_type": kind, "message": map[string]string{"text": x.Text}}
		if tag != "" {
			in["tag"] = tag
		}
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return "", err
		}
	} else {
		w := multipart.NewWriter(&body)
		what := "file"
		if strings.HasPrefix(x.FileMIME, "image/") {
			what = "image"
		}
		to, _ := json.Marshal(recipient)
		message, _ := json.Marshal(map[string]any{"attachment": map[string]any{"type": what, "payload": map[string]any{}}})
		fields := [][2]string{{"recipient", string(to)}, {"messaging_type", kind}, {"message", string(message)}}
		if tag != "" {
			fields = append(fields, [2]string{"tag", tag})
		}
		for _, f := range fields {
			if err := w.WriteField(f[0], f[1]); err != nil {
				return "", err
			}
		}
		head := textproto.MIMEHeader{}
		head.Set("Content-Disposition", `form-data; name="filedata"; filename="`+x.FileName+`"`)
		head.Set("Content-Type", x.FileMIME)
		part, err := w.CreatePart(head)
		if err != nil {
			return "", err
		}
		if _, err := part.Write(x.File); err != nil {
			return "", err
		}
		if err := w.Close(); err != nil {
			return "", err
		}
		contentType = w.FormDataContentType()
	}
	var out struct {
		MessageID string `json:"message_id"`
	}
	if err := g.call(ctx, http.MethodPost, url.PathEscape(x.Page)+"/messages", x.Token, nil, contentType, &body, &out); err != nil {
		return "", err
	}
	if out.MessageID == "" {
		return "", errors.New("meta: no message id")
	}
	return out.MessageID, nil
}

// fetch copies a file a person sent, before Meta's address for it ends.
func (g *graph) fetch(ctx context.Context, address string) ([]byte, string, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, "", errRefusedFile
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", errRefusedFile
	}
	res, err := g.files.Do(req)
	if err != nil {
		return nil, "", plainErr(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("meta: file: HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxFileIn+1))
	if err != nil {
		return nil, "", plainErr(err)
	}
	if len(b) > maxFileIn {
		return nil, "", errRefusedFile
	}
	return b, res.Header.Get("Content-Type"), nil
}

var errRefusedFile = errors.New("social: a file we don't take")

// publicOnly is an HTTP client for addresses that come in from outside: only https, only addresses on the public
// internet, so nobody can make the server read something inside our own network.
func publicOnly() *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		at, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		if ip := at.Addr().Unmap(); !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) || at.Port() != 443 {
			return errRefusedFile
		}
		return nil
	}}
	return &http.Client{Timeout: time.Minute, Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 3 || r.URL.Scheme != "https" {
				return errRefusedFile
			}
			return nil
		}}
}

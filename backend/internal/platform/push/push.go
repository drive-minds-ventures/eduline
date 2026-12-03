// Package push delivers one message to device tokens. The app is Expo, so production uses the
// Expo Push Service (it fans out to APNs and FCM with the credentials uploaded to EAS).
// Who gets what, and the log, live in modules/notifications; this package only talks to the provider.
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

type Message struct {
	Title string         `json:"title"`
	Body  string         `json:"body"`
	Data  map[string]any `json:"data,omitempty"` // {"route": "/journey"} opens that screen on tap
}

// Result per token, same order as the input. Err != nil means that token failed;
// Invalid means the token should be deleted (app uninstalled).
type Result struct {
	Token   string
	Invalid bool
	Err     error
}

type Sender interface {
	Send(ctx context.Context, tokens []string, m Message) ([]Result, error)
}

func New(driver, expoAccessToken string) Sender {
	if driver == "expo" {
		return &expo{token: expoAccessToken, http: &http.Client{Timeout: 15 * time.Second}}
	}
	return logSender{}
}

type logSender struct{}

func (logSender) Send(ctx context.Context, tokens []string, m Message) ([]Result, error) {
	slog.InfoContext(ctx, "push (log driver)", "tokens", len(tokens), "title", m.Title)
	out := make([]Result, len(tokens))
	for i, t := range tokens {
		out[i] = Result{Token: t}
	}
	return out, nil
}

type expo struct {
	token string
	http  *http.Client
}

func (e *expo) Send(ctx context.Context, tokens []string, m Message) ([]Result, error) {
	type msg struct {
		To    string         `json:"to"`
		Title string         `json:"title"`
		Body  string         `json:"body"`
		Data  map[string]any `json:"data,omitempty"`
		Sound string         `json:"sound"`
	}
	out := make([]Result, 0, len(tokens))
	// Expo accepts up to 100 messages per request.
	for start := 0; start < len(tokens); start += 100 {
		batch := tokens[start:min(start+100, len(tokens))]
		msgs := make([]msg, len(batch))
		for i, t := range batch {
			msgs[i] = msg{To: t, Title: m.Title, Body: m.Body, Data: m.Data, Sound: "default"}
		}
		body, _ := json.Marshal(msgs)
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://exp.host/--/api/v2/push/send", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if e.token != "" {
			req.Header.Set("Authorization", "Bearer "+e.token)
		}
		res, err := e.http.Do(req)
		if err != nil {
			return out, err
		}
		var parsed struct {
			Data []struct {
				Status  string `json:"status"`
				Message string `json:"message"`
				Details struct {
					Error string `json:"error"`
				} `json:"details"`
			} `json:"data"`
		}
		err = json.NewDecoder(res.Body).Decode(&parsed)
		res.Body.Close()
		if err != nil || res.StatusCode >= 300 {
			return out, fmt.Errorf("expo push: status %d: %v", res.StatusCode, err)
		}
		for i, t := range batch {
			r := Result{Token: t}
			if i < len(parsed.Data) && parsed.Data[i].Status == "error" {
				r.Err = fmt.Errorf("%s", parsed.Data[i].Message)
				r.Invalid = parsed.Data[i].Details.Error == "DeviceNotRegistered"
			}
			out = append(out, r)
		}
	}
	// TODO(Bel): poll push receipts (/push/getReceipts) from a job to catch late failures.
	return out, nil
}

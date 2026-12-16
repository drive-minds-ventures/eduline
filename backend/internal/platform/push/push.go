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

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
)

type Message struct {
	Title string         `json:"title"`
	Body  string         `json:"body"`
	Data  map[string]any `json:"data,omitempty"` // {"route": "/journey"} opens that screen on tap
}

// Result per token, same order as the input. Err != nil means that token failed;
// Invalid means the token should be deleted (app uninstalled).
// TicketID is set when the provider accepted the message: that only means "queued". Whether Apple or
// Google took it is known later, from Receipts.
type Result struct {
	Token    string
	TicketID string
	Invalid  bool
	Err      error
}

// Receipt is the provider's final word on one ticket. Err == nil means delivered to APNs/FCM.
type Receipt struct {
	Invalid bool // the token should be deleted (DeviceNotRegistered)
	Err     error
}

type Sender interface {
	Send(ctx context.Context, tokens []string, m Message) ([]Result, error)
	// Receipts looks up tickets from Send. A ticket missing from the map has no receipt yet: ask again later.
	Receipts(ctx context.Context, ticketIDs []string) (map[string]Receipt, error)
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

func (logSender) Receipts(context.Context, []string) (map[string]Receipt, error) {
	return map[string]Receipt{}, nil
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
			if ctx.Err() == nil {
				telemetry.CaptureError(ctx, "Expo push request failed", "expo_push")
			}
			return out, err
		}
		var parsed struct {
			Data []struct {
				Status  string `json:"status"`
				ID      string `json:"id"`
				Message string `json:"message"`
				Details struct {
					Error string `json:"error"`
				} `json:"details"`
			} `json:"data"`
		}
		err = json.NewDecoder(res.Body).Decode(&parsed)
		res.Body.Close()
		if err != nil || res.StatusCode >= 300 {
			telemetry.CaptureError(ctx, "Expo push response failed", "expo_push")
			return out, fmt.Errorf("expo push: status %d: %w", res.StatusCode, err)
		}
		for i, t := range batch {
			r := Result{Token: t}
			switch {
			case i >= len(parsed.Data):
				r.Err = fmt.Errorf("expo push: no ticket returned")
			case parsed.Data[i].Status == "error":
				r.Err = fmt.Errorf("%s", errText(parsed.Data[i].Details.Error, parsed.Data[i].Message))
				r.Invalid = parsed.Data[i].Details.Error == "DeviceNotRegistered"
			default:
				r.TicketID = parsed.Data[i].ID
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// Receipts asks Expo what APNs/FCM said about each ticket. Expo keeps receipts for 24 hours; they are usually
// ready within minutes of the send.
func (e *expo) Receipts(ctx context.Context, ticketIDs []string) (map[string]Receipt, error) {
	out := make(map[string]Receipt, len(ticketIDs))
	// Expo accepts up to 1000 ids per request.
	for start := 0; start < len(ticketIDs); start += 1000 {
		body, _ := json.Marshal(map[string][]string{"ids": ticketIDs[start:min(start+1000, len(ticketIDs))]})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://exp.host/--/api/v2/push/getReceipts", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if e.token != "" {
			req.Header.Set("Authorization", "Bearer "+e.token)
		}
		res, err := e.http.Do(req)
		if err != nil {
			return out, err
		}
		var parsed struct {
			Data map[string]struct {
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
			return out, fmt.Errorf("expo receipts: status %d: %w", res.StatusCode, err)
		}
		for id, r := range parsed.Data {
			var rec Receipt
			if r.Status == "error" {
				rec.Err = fmt.Errorf("%s", errText(r.Details.Error, r.Message))
				rec.Invalid = r.Details.Error == "DeviceNotRegistered"
			}
			out[id] = rec
		}
	}
	return out, nil
}

// errText puts Expo's error code (DeviceNotRegistered, InvalidCredentials, ...) in front of its message, so
// push_error can be grouped by cause.
func errText(code, msg string) string {
	if code == "" {
		return msg
	}
	return code + ": " + msg
}

// Package mail sends transactional e-mail (password-reset codes…). Only the "log" driver exists until an
// e-mail provider is chosen: it writes the message to the server log, which is fine for local dev only.
// TODO(Bel + Myangaa): add a provider driver (SES, Postmark, Resend…) and an SMS sender for phone OTP.
package mail

import (
	"context"
	"log/slog"
)

type Message struct {
	To, Subject, Text string
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

func New(driver, from string) Sender { return logSender{from: from} }

type logSender struct{ from string }

func (l logSender) Send(ctx context.Context, m Message) error {
	slog.InfoContext(ctx, "mail (log driver — not delivered)", "to", m.To, "subject", m.Subject, "text", m.Text)
	return nil
}

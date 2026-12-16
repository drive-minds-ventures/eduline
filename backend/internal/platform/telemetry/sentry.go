package telemetry

import (
	"context"
	"net/http"
	"time"

	"github.com/getsentry/sentry-go"
	sentryhttp "github.com/getsentry/sentry-go/http"
)

// InitErrors enables error reporting for the API process and job worker.
func InitErrors(dsn, environment string) (func(), error) {
	if dsn == "" {
		return func() {}, nil
	}
	err := sentry.Init(sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      environment,
		AttachStacktrace: true,
		BeforeSend:       scrubError,
	})
	return func() { sentry.Flush(2 * time.Second) }, err
}

func ErrorMiddleware() func(http.Handler) http.Handler {
	return sentryhttp.New(sentryhttp.Options{Repanic: true}).Handle
}

// CaptureError takes a fixed description so provider responses and personal data stay out of Sentry.
func CaptureError(ctx context.Context, description, component string) {
	hub := sentry.GetHubFromContext(ctx)
	if hub == nil {
		hub = sentry.CurrentHub()
	}
	if hub.Client() == nil {
		return
	}
	event := sentry.NewEvent()
	event.Level = sentry.LevelError
	event.Exception = []sentry.Exception{{Type: description, Stacktrace: sentry.NewStacktrace()}}
	if component != "" {
		event.Tags = map[string]string{"component": component}
	}
	hub.Client().CaptureEvent(event, &sentry.EventHint{Context: ctx}, hub.Scope())
}

func scrubError(event *sentry.Event, hint *sentry.EventHint) *sentry.Event {
	source := event.Exception
	if len(source) == 0 {
		if event.Level != sentry.LevelFatal {
			return nil
		}
		// The Go SDK represents panics with non-error values as fatal messages.
		exception := sentry.Exception{Type: "Go panic"}
		for _, thread := range event.Threads {
			if thread.Current {
				exception.Stacktrace = thread.Stacktrace
				break
			}
		}
		source = []sentry.Exception{exception}
	}
	exceptions := make([]sentry.Exception, 0, len(source))
	for _, exception := range source {
		var stack *sentry.Stacktrace
		if exception.Stacktrace != nil {
			stack = &sentry.Stacktrace{}
			for _, frame := range exception.Stacktrace.Frames {
				stack.Frames = append(stack.Frames, sentry.Frame{
					Function: frame.Function, Module: frame.Module, Filename: frame.Filename,
					Lineno: frame.Lineno, Colno: frame.Colno, InApp: frame.InApp,
				})
			}
		}
		exceptions = append(exceptions, sentry.Exception{Type: exception.Type, Stacktrace: stack})
	}
	tags := make(map[string]string)
	if hint != nil && hint.Context != nil {
		tags["area"] = requestArea(hint.Context)
	}
	switch component := event.Tags["component"]; component {
	case "bitrix", "expo_push", "bitrix.event", "bitrix.link", "push.send", "chat.attachment.delete", "account.deletion", "crm.tokens.keepalive", "unknown":
		tags["component"] = component
	}
	return &sentry.Event{
		EventID: event.EventID, Timestamp: event.Timestamp, Level: event.Level, Platform: event.Platform,
		Environment: event.Environment, Release: event.Release, Sdk: event.Sdk, Exception: exceptions, Tags: tags,
	}
}

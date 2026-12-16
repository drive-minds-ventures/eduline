package telemetry

import (
	"context"
	"strings"

	"github.com/go-chi/chi/v5"
)

func requestArea(ctx context.Context) string {
	if route := chi.RouteContext(ctx); route != nil {
		return routeArea(route.RoutePattern())
	}
	return "other"
}

// routeArea accepts registered route templates. Its return values are a fixed vocabulary for dashboards and errors.
func routeArea(route string) string {
	if strings.HasPrefix(route, "/webhooks/") {
		return "bitrix"
	}
	key := strings.TrimPrefix(strings.TrimPrefix(route, "/admin"), "/v1/")
	if key == "me/diagnostics" {
		return "other"
	}
	resource, _, _ := strings.Cut(key, "/")
	switch {
	case resource == "crm" && strings.Contains(key, "/documents"):
		return "documents"
	case resource == "crm" && strings.Contains(key, "/chat"):
		return "chat"
	case resource == "guardian" && strings.Contains(key, "/contract"), resource == "students" && strings.HasSuffix(key, "/contract"):
		return "contracts"
	}
	switch resource {
	case "auth", "me", "accounts", "students", "groups", "packages":
		return "intake"
	case "journey", "applications", "application-status", "schools":
		return "applications"
	case "finance", "payments":
		return "payments"
	case "contract":
		return "contracts"
	case "devices", "announcements", "notifications":
		return "notifications"
	case "crm", "bitrix":
		return "bitrix"
	case "training", "documents", "guardian", "chat":
		return resource
	default:
		return "other"
	}
}

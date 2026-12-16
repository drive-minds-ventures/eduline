package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/trace"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/telemetry"
)

type queryTracer struct{}
type querySpanKey struct{}

func (queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	ctx, span := telemetry.StartDependency(ctx, "PostgreSQL query")
	if span == nil {
		return ctx
	}
	return context.WithValue(ctx, querySpanKey{}, span)
}

func (queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span, _ := ctx.Value(querySpanKey{}).(trace.Span)
	telemetry.EndDependency(span, data.Err != nil)
}

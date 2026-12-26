// Package tracing shows where the time of a request or a job goes. It sends nothing unless an address is set.
package tracing

import (
	"context"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const scope = "communityos"

// Setup starts sending traces if OTEL_EXPORTER_OTLP_ENDPOINT is set. The other standard variables of
// OpenTelemetry work too, such as OTEL_TRACES_SAMPLER. The function it returns sends what is left.
func Setup(ctx context.Context, name, release string) (func(context.Context) error, error) {
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
		return func(context.Context) error { return nil }, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, err
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter), sdktrace.WithResource(resource.NewSchemaless(
		attribute.String("service.name", scope+"-"+name), attribute.String("service.version", release),
	)))
	otel.SetTracerProvider(provider)
	return provider.Shutdown, nil
}

// Start opens a span. Call the function it returns with the error that ended the work, if any.
func Start(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, func(error)) {
	ctx, span := otel.Tracer(scope).Start(ctx, name, trace.WithAttributes(attrs...))
	return ctx, func(err error) {
		if err != nil {
			// The text could hold values that somebody typed. The log has it, with the same ID.
			span.SetStatus(codes.Error, "failed")
		}
		span.End()
	}
}

// ID is the trace that ctx belongs to, or nothing.
func ID(ctx context.Context) string {
	if s := trace.SpanContextFromContext(ctx); s.IsSampled() {
		return s.TraceID().String()
	}
	return ""
}

// Queries makes a span of each query. It holds the name of the query, never its text or values.
type Queries struct{}

func (Queries) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if !trace.SpanFromContext(ctx).IsRecording() {
		return ctx
	}
	ctx, _ = otel.Tracer(scope).Start(ctx, "sql "+nameOf(q.SQL), trace.WithSpanKind(trace.SpanKindClient))
	return ctx
}

func (Queries) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, end pgx.TraceQueryEndData) {
	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() {
		return
	}
	if end.Err != nil {
		span.SetStatus(codes.Error, "failed")
	}
	span.End()
}

// nameOf reads the comment that the generator writes above each query: "-- name: GetUser :one".
func nameOf(sql string) string {
	if rest, ok := strings.CutPrefix(sql, "-- name: "); ok {
		name, _, _ := strings.Cut(rest, " ")
		return name
	}
	word, _, _ := strings.Cut(strings.TrimSpace(sql), " ")
	return strings.ToLower(word)
}

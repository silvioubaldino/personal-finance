package metrics

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const importMeterName = "personal-finance/import"

var (
	importInstrumentsOnce sync.Once

	importConfirmDuration metric.Float64Histogram
	importConfirmLines    metric.Int64Histogram
	importLockWait        metric.Float64Histogram
)

func initImportInstruments() {
	importInstrumentsOnce.Do(func() {
		meter := otel.GetMeterProvider().Meter(importMeterName)
		seconds := []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 20, 30, 60}

		importConfirmDuration, _ = meter.Float64Histogram(
			"import_confirm_duration_seconds",
			metric.WithDescription("Import confirm duration in seconds."),
			metric.WithUnit("s"),
			metric.WithExplicitBucketBoundaries(seconds...),
		)
		importConfirmLines, _ = meter.Int64Histogram(
			"import_confirm_lines",
			metric.WithDescription("Number of document lines per import confirm."),
			metric.WithExplicitBucketBoundaries(1, 10, 25, 50, 100, 200, 500, 1000),
		)
		importLockWait, _ = meter.Float64Histogram(
			"import_lock_wait_seconds",
			metric.WithDescription("Time spent waiting for the account import lock."),
			metric.WithUnit("s"),
			metric.WithExplicitBucketBoundaries(seconds...),
		)
	})
}

func RecordImportConfirm(ctx context.Context, kind string, lines int, elapsed time.Duration) {
	initImportInstruments()
	attrs := metric.WithAttributes(attribute.String("kind", kind))
	importConfirmDuration.Record(ctx, elapsed.Seconds(), attrs)
	importConfirmLines.Record(ctx, int64(lines), attrs)
}

func RecordImportLockWait(ctx context.Context, kind string, elapsed time.Duration) {
	initImportInstruments()
	importLockWait.Record(ctx, elapsed.Seconds(), metric.WithAttributes(attribute.String("kind", kind)))
}

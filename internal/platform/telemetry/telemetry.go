package telemetry

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"sync"

	"github.com/gin-gonic/gin"
)

type Emitter interface {
	Emit(ctx context.Context, event string, fields map[string]any)
}

type SlogEmitter struct {
	logger *slog.Logger
}

func NewEmitter(logger *slog.Logger) SlogEmitter {
	return SlogEmitter{logger: logger}
}

func (e SlogEmitter) Emit(ctx context.Context, event string, fields map[string]any) {
	if e.logger == nil {
		return
	}
	args := []any{"event", event}
	for key, value := range fields {
		args = append(args, key, value)
	}
	e.logger.InfoContext(ctx, "event", args...)
}

type Metrics struct {
	mu       sync.Mutex
	counters map[string]float64
}

func NewMetrics() *Metrics {
	return &Metrics{counters: map[string]float64{}}
}

func (m *Metrics) Inc(key string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.counters[key]++
	m.mu.Unlock()
}

func (m *Metrics) Add(key string, delta float64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.counters[key] += delta
	m.mu.Unlock()
}

func (m *Metrics) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Content-Type", "text/plain; version=0.0.4")
		m.mu.Lock()
		keys := make([]string, 0, len(m.counters))
		for key := range m.counters {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		c.Status(http.StatusOK)
		for _, key := range keys {
			_, _ = fmt.Fprintf(c.Writer, "%s %g\n", key, m.counters[key])
		}
		m.mu.Unlock()
	}
}

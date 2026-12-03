// Package metrics exposes Prometheus metrics for HTTP traffic and the background pipeline.
package metrics

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request latency by route and status.",
		Buckets: []float64{.002, .005, .01, .025, .05, .1, .25, .5, 1, 2.5},
	}, []string{"method", "route", "status"})

	FanoutPosts = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "feed_fanout_posts_total",
		Help: "Posts processed by the fan-out worker, by mode (push | skipped_celebrity).",
	}, []string{"mode"})

	FanoutWrites = promauto.NewCounter(prometheus.CounterOpts{
		Name: "feed_fanout_timeline_writes_total",
		Help: "Timeline entries written by fan-out.",
	})

	FeedReads = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "feed_reads_total",
		Help: "Feed reads, by whether the Redis timeline existed (hit) or was rebuilt from Postgres (rebuild).",
	}, []string{"timeline"})

	EventsRelayed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "outbox_events_relayed_total",
		Help: "Outbox rows published to the Redis stream.",
	})

	EventsHandled = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "stream_events_handled_total",
		Help: "Stream events handled by workers, by topic and result.",
	}, []string{"topic", "result"})

	MediaProcessing = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "media_processing_seconds",
		Help:    "Time to decode, resize and store one uploaded image.",
		Buckets: []float64{.05, .1, .25, .5, 1, 2, 5},
	})

	WSConnections = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "ws_connections",
		Help: "Open WebSocket connections on this instance.",
	})
)

// Middleware records latency per matched route (not per raw URL, to keep label cardinality bounded).
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		HTTPDuration.WithLabelValues(c.Request.Method, route, strconv.Itoa(c.Writer.Status())).Observe(time.Since(start).Seconds())
	}
}

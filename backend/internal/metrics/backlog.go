package metrics

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"smart-campaign-composer/internal/delivery"
)

const backlogTimeout = 2 * time.Second

// BacklogSource knows how many messages are waiting.
type BacklogSource interface {
	Backlog(ctx context.Context) (map[delivery.Channel]delivery.Backlog, error)
}

// backlogCollector asks the database whenever Prometheus asks for metrics.
type backlogCollector struct {
	source  BacklogSource
	waiting *prometheus.Desc
	delay   *prometheus.Desc
}

// RegisterBacklog belongs into one process only. The queue is shared, so
// several workers would report the same messages again.
func RegisterBacklog(registry prometheus.Registerer, source BacklogSource) {
	registry.MustRegister(&backlogCollector{
		source: source,
		waiting: prometheus.NewDesc(namespace+"_queue_messages",
			"Messages that are waiting, because they are still to be written (preparing), could not be written (set_aside), it is not their turn (due) or not their time (later).",
			[]string{"channel", "state"}, nil),
		delay: prometheus.NewDesc(namespace+"_queue_delay_seconds",
			"How long the oldest message is overdue.", []string{"channel"}, nil),
	})
}

func (c *backlogCollector) Describe(descriptions chan<- *prometheus.Desc) {
	descriptions <- c.waiting
	descriptions <- c.delay
}

func (c *backlogCollector) Collect(metrics chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), backlogTimeout)
	defer cancel()

	backlogs, err := c.source.Backlog(ctx)
	if err != nil {
		metrics <- prometheus.NewInvalidMetric(c.waiting, err)
		return
	}
	for channel, backlog := range backlogs {
		metrics <- prometheus.MustNewConstMetric(c.waiting, prometheus.GaugeValue, float64(backlog.Preparing), string(channel), "preparing")
		metrics <- prometheus.MustNewConstMetric(c.waiting, prometheus.GaugeValue, float64(backlog.SetAside), string(channel), "set_aside")
		metrics <- prometheus.MustNewConstMetric(c.waiting, prometheus.GaugeValue, float64(backlog.Due), string(channel), "due")
		metrics <- prometheus.MustNewConstMetric(c.waiting, prometheus.GaugeValue, float64(backlog.Later), string(channel), "later")
		metrics <- prometheus.MustNewConstMetric(c.delay, prometheus.GaugeValue, backlog.Delay.Seconds(), string(channel))
	}
}

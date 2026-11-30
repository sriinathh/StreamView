package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/sriinathh/streamview/internal/metrics"
	"github.com/sriinathh/streamview/internal/models"
)

// Producer publishes events to a partitioned Kafka/Redpanda topic.
type Producer struct {
	writer  *kafka.Writer
	topic   string
	brokers []string
	log     *slog.Logger
}

// NewProducer creates a new high-reliability Kafka/Redpanda producer.
// It uses RequiredAcks = RequireAll (-1) to guarantee durability before acknowledgment.
func NewProducer(brokers []string, topic string, writeTimeout time.Duration, log *slog.Logger) (*Producer, error) {
	if len(brokers) == 0 {
		return nil, fmt.Errorf("at least one broker address is required")
	}
	if topic == "" {
		return nil, fmt.Errorf("topic name cannot be empty")
	}
	if log == nil {
		log = slog.Default()
	}

	// Ensure topic exists or auto-create it with Redpanda
	ensureTopic(brokers[0], topic, log)

	writer := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.Hash{}, // Murmur2/Consistent hash on stream_id
		MaxAttempts:  5,
		RequiredAcks: kafka.RequireAll, // Wait for all in-sync replicas to acknowledge
		WriteTimeout: writeTimeout,
		BatchTimeout: 5 * time.Millisecond,
		BatchSize:    100,
		Async:        false, // Synchronous delivery wait
		Compression:  kafka.Snappy,
	}

	log.Info("initialized Kafka/Redpanda producer", "brokers", brokers, "topic", topic)
	return &Producer{
		writer:  writer,
		topic:   topic,
		brokers: append([]string(nil), brokers...),
		log:     log,
	}, nil
}

func (p *Producer) Ping(ctx context.Context) error {
	if len(p.brokers) == 0 {
		return fmt.Errorf("no broker addresses configured")
	}
	dialer := &kafka.Dialer{Timeout: time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", p.brokers[0])
	if err != nil {
		return fmt.Errorf("connect to broker %s: %w", p.brokers[0], err)
	}
	return conn.Close()
}

// Publish serializes and writes an event to Redpanda synchronously.
// The event StreamID is used as the message partition key.
func (p *Producer) Publish(ctx context.Context, event *models.Event) error {
	payloadBytes, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(event.StreamID),
		Value: payloadBytes,
		Time:  event.IngestedAt,
		Headers: []kafka.Header{
			{Key: "event_id", Value: []byte(event.ID)},
			{Key: "stream_id", Value: []byte(event.StreamID)},
		},
	}

	start := time.Now()
	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		metrics.Get().ObserveBrokerPublish(time.Since(start), false)
		p.log.Error("failed to publish message to broker", "stream_id", event.StreamID, "event_id", event.ID, "error", err)
		return fmt.Errorf("broker publish failure: %w", err)
	}

	metrics.Get().ObserveBrokerPublish(time.Since(start), true)
	p.log.Debug("published message to broker",
		"stream_id", event.StreamID,
		"event_id", event.ID,
		"duration_ms", time.Since(start).Milliseconds(),
	)
	return nil
}

// Close flushes and shuts down the producer writer.
func (p *Producer) Close() error {
	return p.writer.Close()
}

// ensureTopic attempts to verify or create the topic via Kafka connection if not exists.
func ensureTopic(brokerAddr, topic string, log *slog.Logger) {
	conn, err := kafka.Dial("tcp", brokerAddr)
	if err != nil {
		log.Warn("could not connect to broker to verify topic", "addr", brokerAddr, "error", err)
		return
	}
	defer conn.Close()

	controller, err := conn.Controller()
	if err != nil {
		log.Warn("could not determine broker controller", "error", err)
		return
	}

	controllerConn, err := kafka.Dial("tcp", net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port)))
	if err != nil {
		log.Warn("could not connect to broker controller", "error", err)
		return
	}
	defer controllerConn.Close()

	topicConfigs := []kafka.TopicConfig{
		{
			Topic:             topic,
			NumPartitions:     3,
			ReplicationFactor: 1,
		},
	}

	_ = controllerConn.CreateTopics(topicConfigs...)
}

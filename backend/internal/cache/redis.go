package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sriinathh/streamview/internal/config"
)

const (
	// Cache Key Namespaces
	KeyStreamsList = "streamview:streams:list"
	KeyViewsList   = "streamview:views:list"

	// Default Expiration Policies
	TTLStreamsList = 60 * time.Second
	TTLStreamItem  = 60 * time.Second
	TTLViewsList   = 60 * time.Second
	TTLViewData    = 15 * time.Second

	// Pub/Sub Channels
	ChannelEvents           = "streamview:channel:events"
	ChannelViewInvalidation = "streamview:channel:view_invalidation"
)

// RedisClient wraps go-redis client with graceful degradation and safe serialization.
type RedisClient struct {
	client *redis.Client
	logger *slog.Logger
}

// NewRedisClient initializes the Redis client using the configured URL or host:port.
func NewRedisClient(ctx context.Context, cfg config.RedisConfig, log *slog.Logger) (*RedisClient, error) {
	if !cfg.Enabled {
		log.Info("Redis caching is disabled by configuration")
		return nil, nil
	}

	var opts *redis.Options
	if cfg.URL != "" {
		parsedOpts, err := redis.ParseURL(cfg.URL)
		if err == nil {
			opts = parsedOpts
		}
	}

	if opts == nil {
		opts = &redis.Options{
			Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
			Password:     cfg.Password,
			DB:           cfg.DB,
			DialTimeout:  cfg.DialTimeout,
			ReadTimeout:  cfg.ReadTimeout,
			WriteTimeout: cfg.WriteTimeout,
		}
	} else {
		if cfg.DialTimeout > 0 {
			opts.DialTimeout = cfg.DialTimeout
		}
		if cfg.ReadTimeout > 0 {
			opts.ReadTimeout = cfg.ReadTimeout
		}
		if cfg.WriteTimeout > 0 {
			opts.WriteTimeout = cfg.WriteTimeout
		}
	}

	log.Info("initializing Redis client", "addr", opts.Addr, "db", opts.DB)

	rdb := redis.NewClient(opts)

	// Test connection with timeout
	pingCtx, cancel := context.WithTimeout(ctx, opts.DialTimeout)
	defer cancel()

	if err := rdb.Ping(pingCtx).Err(); err != nil {
		// Log warning and allow server to proceed if Redis is temporarily unreachable
		log.Warn("could not connect to Redis on startup (caching will be disabled)", "addr", opts.Addr, "error", err)
		return &RedisClient{client: nil, logger: log}, nil
	}

	log.Info("Redis connected successfully", "addr", opts.Addr)

	return &RedisClient{
		client: rdb,
		logger: log,
	}, nil
}

// KeyStreamItem formats the cache key for a single stream.
func KeyStreamItem(id string) string {
	return fmt.Sprintf("streamview:stream:%s", id)
}

// KeyViewData formats the cache key for a materialized view table.
func KeyViewData(viewID string) string {
	return fmt.Sprintf("streamview:view:%s:data", viewID)
}

// IsAvailable checks if the Redis client is initialized.
func (c *RedisClient) IsAvailable() bool {
	return c != nil && c.client != nil
}

// Ping checks Redis connectivity.
func (c *RedisClient) Ping(ctx context.Context) error {
	if !c.IsAvailable() {
		return errors.New("redis client not initialized")
	}
	ctx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()
	return c.client.Ping(ctx).Err()
}

// Get retrieves a JSON-serialized object from Redis cache.
func (c *RedisClient) Get(ctx context.Context, key string, dest any) bool {
	if !c.IsAvailable() {
		return false
	}

	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	val, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		return false
	}

	if err := json.Unmarshal(val, dest); err != nil {
		c.logger.Debug("failed to unmarshal cached JSON", "key", key, "error", err)
		return false
	}

	return true
}

// Set serializes and stores an object in Redis with the given expiration TTL.
func (c *RedisClient) Set(ctx context.Context, key string, val any, expiration time.Duration) {
	if !c.IsAvailable() {
		return
	}

	bytes, err := json.Marshal(val)
	if err != nil {
		c.logger.Debug("failed to marshal cache value", "key", key, "error", err)
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	if err := c.client.Set(ctx, key, bytes, expiration).Err(); err != nil {
		c.logger.Debug("failed to set cache key", "key", key, "error", err)
	}
}

// Del deletes one or more keys from the cache.
func (c *RedisClient) Del(ctx context.Context, keys ...string) {
	if !c.IsAvailable() || len(keys) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	if err := c.client.Del(ctx, keys...).Err(); err != nil {
		c.logger.Debug("failed to delete cache keys", "keys", keys, "error", err)
	}
}

// Publish sends a non-durable notification message to a Redis Pub/Sub channel.
func (c *RedisClient) Publish(ctx context.Context, channel string, message any) {
	if !c.IsAvailable() {
		return
	}

	payload, err := json.Marshal(message)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	_ = c.client.Publish(ctx, channel, payload).Err()
}

// Subscribe listens on a Redis Pub/Sub channel and returns a channel of string messages.
func (c *RedisClient) Subscribe(ctx context.Context, channel string) (<-chan string, func(), error) {
	if !c.IsAvailable() {
		return nil, func() {}, errors.New("redis client not initialized")
	}

	pubsub := c.client.Subscribe(ctx, channel)
	ch := make(chan string, 100)

	go func() {
		defer close(ch)
		msgChan := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				_ = pubsub.Close()
				return
			case msg, ok := <-msgChan:
				if !ok {
					return
				}
				var val string
				if err := json.Unmarshal([]byte(msg.Payload), &val); err == nil {
					ch <- val
				} else {
					ch <- msg.Payload
				}
			}
		}
	}()

	cleanup := func() {
		_ = pubsub.Close()
	}

	return ch, cleanup, nil
}

// Close gracefully closes the Redis client connection.
func (c *RedisClient) Close() error {
	if c != nil && c.client != nil {
		c.logger.Info("closing Redis client connection")
		return c.client.Close()
	}
	return nil
}

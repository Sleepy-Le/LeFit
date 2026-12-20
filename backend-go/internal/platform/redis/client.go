package redisclient

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

type Options struct {
	URL          string
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	PoolSize     int
}

func New(ctx context.Context, options Options) (*goredis.Client, error) {
	parsed, err := goredis.ParseURL(options.URL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	if options.DialTimeout > 0 {
		parsed.DialTimeout = options.DialTimeout
	}
	if options.ReadTimeout > 0 {
		parsed.ReadTimeout = options.ReadTimeout
	}
	if options.WriteTimeout > 0 {
		parsed.WriteTimeout = options.WriteTimeout
	}
	if options.PoolSize > 0 {
		parsed.PoolSize = options.PoolSize
	}
	parsed.MaxRetries = -1
	client := goredis.NewClient(parsed)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return client, nil
}

func Health(ctx context.Context, client *goredis.Client) error {
	if client == nil {
		return fmt.Errorf("redis is not configured")
	}
	return client.Ping(ctx).Err()
}

func Close(client *goredis.Client) error {
	if client == nil {
		return nil
	}
	return client.Close()
}

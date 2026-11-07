package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"openruntimes/handler/internal/platform/httpx"
)

const commandTimeout = 2 * time.Second

type Cache struct {
	http  *httpx.Client
	base  string
	token string
	retry *int
}

func Open(rawURL, token string) (*Cache, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("UPSTASH_REDIS_REST_URL must be http(s), got %q", parsed.Scheme)
	}
	if token == "" {
		return nil, errors.New("UPSTASH_REDIS_REST_TOKEN is not configured")
	}

	once := 1
	return &Cache{http: httpx.New(), base: strings.TrimRight(rawURL, "/"), token: token, retry: &once}, nil
}

type response struct {
	Result *string `json:"result"`
	Error  *string `json:"error"`
}

func (c *Cache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	var payload response
	if err := c.command(ctx, []string{"GET", key}, &payload); err != nil {
		return nil, false, err
	}
	if payload.Result == nil {
		return nil, false, nil
	}
	return []byte(*payload.Result), true, nil
}

func (c *Cache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	args := []string{"SET", key, string(value)}
	if ttl > 0 {
		args = append(args, "EX", strconv.Itoa(int(ttl.Seconds())))
	}

	var payload response
	return c.command(ctx, args, &payload)
}

func (c *Cache) command(ctx context.Context, args []string, out *response) error {
	body, err := json.Marshal(args)
	if err != nil {
		return err
	}

	request := httpx.Request{
		Method:  "POST",
		URL:     c.base,
		Timeout: commandTimeout,
		Retries: c.retry,
		Headers: map[string]string{
			"Authorization": "Bearer " + c.token,
			"Content-Type":  "application/json",
		},
		Body: body,
	}
	if err := c.http.FetchJSON(ctx, request, out); err != nil {
		return err
	}
	if out.Error != nil {
		return errors.New(*out.Error)
	}
	return nil
}

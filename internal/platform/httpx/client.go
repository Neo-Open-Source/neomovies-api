package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/go-retryablehttp"
)

type Error struct {
	Kind   string
	Status int
	Msg    string
	URL    string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s (%s)", e.Kind, e.Msg, Redact(e.URL))
}

type Request struct {
	Method  string
	URL     string
	Timeout time.Duration
	Headers map[string]string
	Body    []byte
	Retries *int
}

type Client struct {
	mu      sync.Mutex
	clients map[int]*retryablehttp.Client
}

func New() *Client {
	return &Client{clients: map[int]*retryablehttp.Client{}}
}

func (c *Client) client(retries int) *retryablehttp.Client {
	c.mu.Lock()
	defer c.mu.Unlock()

	if client, ok := c.clients[retries]; ok {
		return client
	}
	client := newHTTPClient(retries)
	c.clients[retries] = client
	return client
}

func newHTTPClient(retries int) *retryablehttp.Client {
	retry := retryablehttp.NewClient()
	retry.RetryMax = retries
	retry.RetryWaitMin = 250 * time.Millisecond
	retry.RetryWaitMax = 4 * time.Second
	retry.Logger = nil
	retry.ErrorHandler = func(resp *http.Response, err error, numTries int) (*http.Response, error) {
		return resp, err
	}
	return retry
}

func (c *Client) FetchJSON(ctx context.Context, request Request, out any) error {
	timeout := request.Timeout
	if timeout == 0 {
		timeout = 8 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	method := request.Method
	if method == "" {
		method = http.MethodGet
	}

	var body any
	if len(request.Body) > 0 {
		body = request.Body
	}

	retries := 2
	if request.Retries != nil {
		retries = *request.Retries
	}
	client := c.client(retries)

	req, err := retryablehttp.NewRequest(method, request.URL, body)
	if err != nil {
		return err
	}
	req = req.WithContext(ctx)
	req.Header.Set("Accept", "application/json")
	for key, value := range request.Headers {
		req.Header.Set(key, value)
	}

	res, err := client.Do(req)
	if err != nil {
		return wrapTransport(err, request.URL, timeout)
	}
	defer res.Body.Close()

	responseBody, err := io.ReadAll(res.Body)
	if err != nil {
		return wrapTransport(err, request.URL, timeout)
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &Error{Kind: "HttpError", Status: res.StatusCode, Msg: fmt.Sprintf("HTTP %d", res.StatusCode), URL: request.URL}
	}
	if len(strings.TrimSpace(string(responseBody))) == 0 {
		return nil
	}
	if err := json.Unmarshal(responseBody, out); err != nil {
		return &Error{Kind: "ResponseParseError", Status: res.StatusCode, Msg: "Invalid JSON response", URL: request.URL}
	}
	return nil
}

func wrapTransport(err error, url string, timeout time.Duration) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{
			Kind:   "TimeoutError",
			Status: http.StatusGatewayTimeout,
			Msg:    fmt.Sprintf("Request timed out after %dms", timeout.Milliseconds()),
			URL:    url,
		}
	}
	return &Error{Kind: "HttpError", Status: http.StatusInternalServerError, Msg: err.Error(), URL: url}
}

var secretQuery = regexp.MustCompile(`(?i)([?&](?:token|api[_-]?key|access[_-]?token|key|secret)=)[^&\s)]+`)

func Redact(value string) string {
	return secretQuery.ReplaceAllString(value, "${1}<redacted>")
}

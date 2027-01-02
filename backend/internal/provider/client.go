// Package provider talks to the company that delivers SMS and email.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"smart-campaign-composer/internal/delivery"
)

const (
	maxRetryAfter   = 10 * time.Minute
	idleConnections = 100
)

type Client struct {
	url  string
	http *http.Client
}

func NewClient(baseURL string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = idleConnections
	return &Client{
		url: baseURL + "/messages",
		http: &http.Client{
			Transport: transport, Timeout: delivery.SendTimeout,
			// The data of customers goes to the configured address only, wherever
			// the answer points to.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type requestBody struct {
	Channel delivery.Channel `json:"channel"`
	To      string           `json:"to"`
	Subject string           `json:"subject,omitempty"`
	Text    string           `json:"text"`
}

// Send makes exactly one attempt. The caller decides about another one.
func (c *Client) Send(ctx context.Context, letter delivery.Letter) delivery.Outcome {
	request, err := c.newRequest(ctx, letter)
	if err != nil {
		return delivery.Outcome{Kind: delivery.Rejected}
	}
	response, err := c.http.Do(request)
	if err != nil {
		return delivery.Outcome{Kind: explainError(err)}
	}
	defer response.Body.Close()
	return delivery.Outcome{
		Kind:       explainStatus(response.StatusCode),
		RetryAfter: readRetryAfter(response.Header.Get("Retry-After")),
	}
}

func (c *Client) newRequest(ctx context.Context, letter delivery.Letter) (*http.Request, error) {
	body, err := json.Marshal(requestBody{
		Channel: letter.Channel, To: letter.To, Subject: letter.Subject, Text: letter.Text,
	})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", letter.ID)
	// net/http silently repeats a request with this header when the connection
	// breaks. A provider that ignores the key would then deliver twice.
	// Without GetBody the request cannot be repeated.
	request.GetBody = nil
	return request, nil
}

// explainError separates a request that never left from one without an answer.
func explainError(err error) delivery.OutcomeKind {
	var network *net.OpError
	if errors.As(err, &network) && network.Op == "dial" {
		return delivery.Unavailable
	}
	return delivery.NoAnswer
}

// explainStatus trusts only 429 and 503 to mean "not processed". Any other
// server error may have happened after the message was delivered.
func explainStatus(status int) delivery.OutcomeKind {
	switch {
	case status >= 200 && status < 300:
		return delivery.Delivered
	case status >= 300 && status < 400:
		// A wrong address, like a wrong key, is not the fault of the message.
		return delivery.Unauthorized
	case status == http.StatusTooManyRequests:
		return delivery.Throttled
	case status == http.StatusServiceUnavailable:
		return delivery.Unavailable
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		return delivery.Unauthorized
	case status >= 400 && status < 500:
		return delivery.Rejected
	default:
		return delivery.NoAnswer
	}
}

// readRetryAfter understands both forms of the header: seconds and a date.
func readRetryAfter(header string) time.Duration {
	pause := time.Duration(0)
	if seconds, err := strconv.Atoi(header); err == nil {
		pause = time.Duration(min(seconds, int(maxRetryAfter.Seconds()))) * time.Second
	} else if date, err := http.ParseTime(header); err == nil {
		pause = time.Until(date)
	}
	return min(max(pause, 0), maxRetryAfter)
}

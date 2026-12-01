package report

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	matchesPath = "/api/gs/matches/"

	defaultQueueSize   = 256
	defaultMaxAttempts = 8
	defaultBaseDelay   = time.Second
	defaultMaxDelay    = time.Minute
	requestTimeout     = 10 * time.Second
	maxErrorBodyBytes  = 1024
)

var (
	// errPermanent marks a failure that retrying won't fix (e.g. a 4xx response).
	errPermanent = errors.New("permanent failure")
	errBadStatus = errors.New("unexpected response status")
	errClosed    = errors.New("reporter is closed")
	errQueueFull = errors.New("queue is full")
)

// Reporter sends match reports to the content server in the background,
// retrying on network errors and 5xx responses. Reports are idempotent on
// the content server side, so a retry never creates a duplicate.
//
// A Reporter created without a base URL is disabled: Report only logs.
type Reporter struct {
	url   string
	token string
	http  *http.Client

	mu     sync.Mutex // guards queue against sends after Close
	closed bool
	queue  chan MatchReport
	done   chan struct{}

	// ctx is cancelled by Close when the drain deadline passes,
	// interrupting in-flight requests and retry waits.
	ctx    context.Context //nolint:containedctx
	cancel context.CancelFunc

	maxAttempts int
	baseDelay   time.Duration
	maxDelay    time.Duration
}

// Option configures a Reporter.
type Option func(*Reporter)

// WithRetry overrides the retry policy.
func WithRetry(maxAttempts int, baseDelay, maxDelay time.Duration) Option {
	return func(r *Reporter) {
		r.maxAttempts = maxAttempts
		r.baseDelay = baseDelay
		r.maxDelay = maxDelay
	}
}

// WithHTTPClient overrides the HTTP client.
func WithHTTPClient(c *http.Client) Option {
	return func(r *Reporter) {
		r.http = c
	}
}

// NewReporter creates a Reporter for the content server at baseURL
// (e.g. "http://localhost:8080") and starts its worker. An empty baseURL
// disables reporting.
func NewReporter(baseURL, token string, opts ...Option) *Reporter {
	ctx, cancel := context.WithCancel(context.Background())

	r := &Reporter{
		token:       token,
		http:        &http.Client{Timeout: requestTimeout},
		queue:       make(chan MatchReport, defaultQueueSize),
		done:        make(chan struct{}),
		ctx:         ctx,
		cancel:      cancel,
		maxAttempts: defaultMaxAttempts,
		baseDelay:   defaultBaseDelay,
		maxDelay:    defaultMaxDelay,
	}
	if baseURL != "" {
		r.url = strings.TrimRight(baseURL, "/") + matchesPath
	}

	for _, opt := range opts {
		opt(r)
	}

	if r.url == "" {
		log.Printf("[report] content server URL is not set, match reports are disabled")
		close(r.done)
		return r
	}
	if r.token == "" {
		log.Printf("[report] content server token is not set, reports will be rejected")
	}

	go r.run()
	return r
}

// Report queues a match report for sending. It never blocks: if the queue
// is full, the report is dropped and logged so it can be resent by hand.
func (r *Reporter) Report(m MatchReport) {
	if r.url == "" {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		r.drop(m, errClosed)
		return
	}

	select {
	case r.queue <- m:
	default:
		r.drop(m, errQueueFull)
	}
}

// Close stops accepting reports and waits for the queued ones to be sent
// until ctx is done. Whatever is left after that is logged and dropped.
func (r *Reporter) Close(ctx context.Context) {
	if r.url == "" {
		return
	}

	r.mu.Lock()
	if !r.closed {
		r.closed = true
		close(r.queue)
	}
	r.mu.Unlock()

	select {
	case <-r.done:
	case <-ctx.Done():
		r.cancel()
		<-r.done
	}
	r.cancel()
}

func (r *Reporter) run() {
	defer close(r.done)

	for m := range r.queue {
		err := r.sendWithRetry(m)
		if err != nil {
			r.drop(m, err)
			continue
		}
		log.Printf("[report] match %s reported", m.ID)
	}
}

func (r *Reporter) sendWithRetry(m MatchReport) error {
	body, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	delay := r.baseDelay
	for attempt := 1; ; attempt++ {
		err = r.send(body)
		if err == nil || errors.Is(err, errPermanent) || attempt >= r.maxAttempts {
			return err
		}

		log.Printf("[report] match %s: attempt %d failed, retrying in %s: %v", m.ID, attempt, delay, err)

		select {
		case <-time.After(delay):
		case <-r.ctx.Done():
			return fmt.Errorf("shutting down: %w", err)
		}

		delay = min(delay*2, r.maxDelay)
	}
}

func (r *Reporter) send(body []byte) error {
	req, err := http.NewRequestWithContext(r.ctx, http.MethodPost, r.url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("new request: %w: %w", errPermanent, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.token)

	resp, err := r.http.Do(req) //nolint:gosec // the URL comes from the server config, not from user input
	if err != nil {
		return fmt.Errorf("post: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}

	msg, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes))
	err = fmt.Errorf("%w %d: %s", errBadStatus, resp.StatusCode, bytes.TrimSpace(msg))

	if resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode == http.StatusTooManyRequests {
		return err
	}

	return fmt.Errorf("%w: %w", errPermanent, err)
}

// drop logs a report that could not be delivered, with its full body,
// so that it can be resent manually.
func (r *Reporter) drop(m MatchReport, reason error) {
	body, err := json.Marshal(m)
	if err != nil {
		log.Printf("[report] match %s NOT reported: %v; marshal report: %v", m.ID, reason, err)
		return
	}
	log.Printf("[report] match %s NOT reported: %v; report: %s", m.ID, reason, body)
}

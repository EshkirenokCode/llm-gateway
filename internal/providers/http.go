package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
)

// HTTP forwards the supported chat contract to an OpenAI-compatible endpoint.
// Each attempt has one deadline covering both headers and the response body.
type HTTP struct {
	base, key string
	client    *http.Client
}

func NewHTTP(base, key string, timeout time.Duration) *HTTP {
	return &HTTP{
		base: strings.TrimRight(base, "/"),
		key:  key,
		client: &http.Client{
			Timeout:       timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}
func (p *HTTP) Name() string { return "compatible" }

type UpstreamError struct{ Status int }

func (e *UpstreamError) Error() string { return fmt.Sprintf("upstream HTTP %d", e.Status) }

func (p *HTTP) request(ctx context.Context, req ChatRequest) (*http.Response, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	if p.key != "" {
		r.Header.Set("Authorization", "Bearer "+p.key)
	}
	resp, err := p.client.Do(r)
	if err != nil {
		return nil, upstreamFailure(err, "upstream transport failed")
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, &UpstreamError{resp.StatusCode}
	}
	return resp, nil
}
func (p *HTTP) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	resp, err := p.request(ctx, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil {
		return nil, upstreamFailure(err, "upstream response read failed")
	}
	if len(payload) > 8<<20 {
		return nil, fmt.Errorf("upstream response could not be read within limits")
	}
	var result ChatResponse
	if err = json.Unmarshal(payload, &result); err != nil {
		return nil, fmt.Errorf("invalid upstream JSON")
	}
	if result.ID == "" || len(result.Choices) != 1 || !validUsage(result.Usage) {
		return nil, fmt.Errorf("invalid upstream completion")
	}
	return &result, nil
}
func (p *HTTP) ChatStream(ctx context.Context, req ChatRequest) (ChatStream, error) {
	req.Stream = true
	req.StreamOptions = &StreamOptions{IncludeUsage: true}
	resp, err := p.request(ctx, req)
	if err != nil {
		return nil, err
	}
	contentType, _, parseErr := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if parseErr != nil || contentType != "text/event-stream" {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("upstream did not return an event stream")
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Split(scanEventLine)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	s := &httpStream{body: resp.Body, scanner: scanner, model: req.Model, created: time.Now().Unix()}
	// Read the first event before the gateway commits its response headers.
	first, err := s.read()
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	if s.id == "" {
		_ = s.Close()
		return nil, fmt.Errorf("upstream stream missing completion ID")
	}
	s.first = &first
	return s, nil
}

type httpStream struct {
	body      io.ReadCloser
	scanner   *bufio.Scanner
	id, model string
	created   int64
	first     *Chunk
	done      bool
	started   bool
}

func (s *httpStream) ID() string     { return s.id }
func (s *httpStream) Model() string  { return s.model }
func (s *httpStream) Created() int64 { return s.created }
func (s *httpStream) Close() error   { return s.body.Close() }
func (s *httpStream) Recv() (Chunk, error) {
	if s.first != nil {
		c := *s.first
		s.first = nil
		return c, nil
	}
	return s.read()
}
func (s *httpStream) read() (Chunk, error) {
	if s.done {
		return Chunk{}, io.EOF
	}
	var data []string
	eventBytes := 0
	for s.scanner.Scan() {
		line := s.scanner.Text()
		if !s.started {
			line = strings.TrimPrefix(line, "\ufeff")
			s.started = true
		}
		if strings.HasPrefix(line, "data:") {
			eventBytes += len(line) + 1
			if eventBytes > 1<<20 {
				return Chunk{}, fmt.Errorf("upstream stream event exceeds 1048576 bytes")
			}
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			continue
		}
		if line != "" || len(data) == 0 {
			continue
		}
		payload := strings.Join(data, "\n")
		data = nil
		eventBytes = 0
		if payload == "[DONE]" {
			s.done = true
			return Chunk{}, io.EOF
		}
		var event struct {
			ID      string `json:"id"`
			Model   string `json:"model"`
			Created int64  `json:"created"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *Usage          `json:"usage"`
			Error json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			return Chunk{}, fmt.Errorf("invalid upstream stream event")
		}
		hasError := len(event.Error) > 0 && string(event.Error) != "null"
		missingPayload := len(event.Choices) == 0 && event.Usage == nil
		if hasError || missingPayload || len(event.Choices) > 1 {
			return Chunk{}, fmt.Errorf("invalid upstream stream event")
		}
		if (event.ID != "" && s.id != "" && event.ID != s.id) ||
			(event.Model != "" && s.id != "" && event.Model != s.model) ||
			(event.Created != 0 && s.id != "" && event.Created != s.created) {
			return Chunk{}, fmt.Errorf("upstream stream metadata changed")
		}
		if !validUsage(event.Usage) {
			return Chunk{}, fmt.Errorf("invalid upstream usage")
		}
		if event.ID != "" {
			s.id = event.ID
		}
		if event.Model != "" {
			s.model = event.Model
		}
		if event.Created != 0 {
			s.created = event.Created
		}
		c := Chunk{Usage: event.Usage}

		if len(event.Choices) > 0 {
			c.Delta = event.Choices[0].Delta.Content
			c.FinishReason = event.Choices[0].FinishReason
		}
		return c, nil
	}
	if err := s.scanner.Err(); err != nil {
		return Chunk{}, upstreamFailure(err, "upstream stream read failed")
	}
	return Chunk{}, fmt.Errorf("upstream stream ended without DONE")
}

// Keep cancellation and deadline classification without exposing URLs or keys.
func upstreamFailure(err error, message string) error {
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("%s: %w", message, context.Canceled)
	}
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
		return fmt.Errorf("%s: %w", message, context.DeadlineExceeded)
	}
	return errors.New(message)
}

func validUsage(usage *Usage) bool {
	return usage == nil || (usage.PromptTokens >= 0 && usage.CompletionTokens >= 0 && usage.TotalTokens >= 0)
}

// SSE permits CR, LF and CRLF. A trailing CR needs another read to distinguish CRLF.
func scanEventLine(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		if data[i] == '\r' && i+1 == len(data) && !atEOF {
			return 0, nil, nil
		}
		advance = i + 1
		if data[i] == '\r' && i+1 < len(data) && data[i+1] == '\n' {
			advance++
		}
		return advance, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

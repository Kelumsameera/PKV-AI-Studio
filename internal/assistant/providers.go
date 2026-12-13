package assistant

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Usage counts the tokens a plan used.
type Usage struct {
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
}

const maxReply = 4 << 20

// request sends JSON and decodes the reply.
func request(ctx context.Context, method, address, key string, body, out any) error {
	reply, err := send(ctx, method, address, key, body)
	if err != nil {
		return err
	}
	defer reply.Close()
	return json.NewDecoder(io.LimitReader(reply, maxReply)).Decode(out)
}

// lines sends JSON and reads a streamed reply line by line.
func lines(ctx context.Context, address, key string, body any, each func([]byte) error) error {
	reply, err := send(ctx, http.MethodPost, address, key, body)
	if err != nil {
		return err
	}
	defer reply.Close()
	scan := bufio.NewScanner(io.LimitReader(reply, maxReply))
	scan.Buffer(nil, 1<<20)
	for scan.Scan() {
		if line := bytes.TrimSpace(scan.Bytes()); len(line) > 0 {
			if err := each(line); err != nil {
				return err
			}
		}
	}
	return scan.Err()
}

// send turns service errors into readable ones. The caller closes the reply.
func send(ctx context.Context, method, address, key string, body any) (io.ReadCloser, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	// A redirect could carry the key to another host.
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("the AI service at %s cannot be reached. Check that it is running", req.URL.Host)
	}
	if res.StatusCode == http.StatusOK {
		return res.Body, nil
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 300))
	return nil, fmt.Errorf("the AI service answered %s: %s", res.Status, bytes.TrimSpace(data))
}

func ollamaChat(ctx context.Context, c connection, system string, history []message, emit func(string)) (string, Usage, error) {
	size := len(system)
	for _, m := range history {
		size += len(m.Content)
	}
	// Ollama silently drops the start of a prompt that does not fit, so ask for enough room.
	window := max(8192, size/3+4096)
	if window > 65536 {
		return "", Usage{}, invalid("this project is too large for a local model")
	}
	var text strings.Builder
	var usage Usage
	err := lines(ctx, c.endpoint+"/api/chat", c.key, map[string]any{
		"model": c.model, "messages": append([]message{{"system", system}}, history...), "stream": true, "format": answer(), "think": false,
		"options": map[string]any{"num_ctx": window, "num_predict": 4096, "temperature": 0.1 + 0.15*float64(len(history)-1)},
	}, func(line []byte) error {
		var part struct {
			Message message `json:"message"`
			Error   string  `json:"error"`
			Input   int64   `json:"prompt_eval_count"`
			Output  int64   `json:"eval_count"`
		}
		if err := json.Unmarshal(line, &part); err != nil {
			return err
		}
		if part.Error != "" {
			return errors.New("Ollama: " + part.Error)
		}
		text.WriteString(part.Message.Content)
		emit(part.Message.Content)
		usage = Usage{usage.Input + part.Input, usage.Output + part.Output}
		return nil
	})
	return text.String(), usage, err
}

func ollamaModels(ctx context.Context, c connection) ([]string, error) {
	var out struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	err := request(ctx, http.MethodGet, c.endpoint+"/api/tags", c.key, nil, &out)
	var names []string
	for _, m := range out.Models {
		names = append(names, m.Name)
	}
	return names, err
}

func openaiChat(ctx context.Context, c connection, system string, history []message, emit func(string)) (string, Usage, error) {
	var text strings.Builder
	var usage Usage
	err := lines(ctx, c.endpoint+"/chat/completions", c.key, map[string]any{
		"model": c.model, "messages": append([]message{{"system", system}}, history...), "response_format": map[string]string{"type": "json_object"},
		"stream": true, "stream_options": map[string]bool{"include_usage": true},
	}, func(line []byte) error {
		data, ok := bytes.CutPrefix(line, []byte("data:"))
		if data = bytes.TrimSpace(data); !ok || bytes.Equal(data, []byte("[DONE]")) {
			return nil
		}
		var part struct {
			Choices []struct {
				Delta message `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				Input  int64 `json:"prompt_tokens"`
				Output int64 `json:"completion_tokens"`
			} `json:"usage"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(data, &part); err != nil {
			return err
		}
		if part.Error != nil {
			return errors.New("the AI service reported: " + part.Error.Message)
		}
		if len(part.Choices) > 0 {
			text.WriteString(part.Choices[0].Delta.Content)
			emit(part.Choices[0].Delta.Content)
		}
		if part.Usage != nil {
			usage = Usage{part.Usage.Input, part.Usage.Output}
		}
		return nil
	})
	return text.String(), usage, err
}

func openaiModels(ctx context.Context, c connection) ([]string, error) {
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err := request(ctx, http.MethodGet, c.endpoint+"/models", c.key, nil, &out)
	var names []string
	for _, m := range out.Data {
		names = append(names, m.ID)
	}
	return names, err
}

func claudeClient(c connection) anthropic.Client {
	return anthropic.NewClient(option.WithAPIKey(c.key))
}

func claudeChat(ctx context.Context, c connection, system string, history []message, emit func(string)) (string, Usage, error) {
	params := anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: 32000,
		System:    []anthropic.BetaTextBlockParam{{Text: system, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()}},
	}
	// These models may decline a harmless request; the service then retries it on another model.
	if strings.HasPrefix(c.model, "claude-opus-5") || strings.HasPrefix(c.model, "claude-fable-5") || c.model == "claude-sonnet-5-5" {
		params.Betas = []anthropic.AnthropicBeta{"server-side-fallback-2026-07-01"}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	for _, m := range history {
		blocks := []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(m.Content)}
		if m.Role == "assistant" {
			params.Messages = append(params.Messages, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocks}})
		} else {
			params.Messages = append(params.Messages, anthropic.NewBetaUserMessage(blocks...))
		}
	}
	client := claudeClient(c)
	stream := client.Beta.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	var res anthropic.BetaMessage
	for stream.Next() {
		event := stream.Current()
		if err := res.Accumulate(event); err != nil {
			return "", Usage{}, err
		}
		if d, ok := event.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
			emit(d.Delta.Text)
		}
	}
	if err := stream.Err(); err != nil {
		return "", Usage{}, claudeError(err)
	}
	usage := Usage{res.Usage.InputTokens + res.Usage.CacheReadInputTokens + res.Usage.CacheCreationInputTokens, res.Usage.OutputTokens}
	switch res.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return "", usage, errors.New("Claude declined this request")
	case anthropic.BetaStopReasonMaxTokens:
		return "", usage, errors.New("the plan was too long. Ask for a smaller change")
	}
	var text strings.Builder
	for _, block := range res.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	return text.String(), usage, nil
}

func claudeModels(ctx context.Context, c connection) ([]string, error) {
	client := claudeClient(c)
	page, err := client.Models.List(ctx, anthropic.ModelListParams{Limit: anthropic.Int(100)})
	if err != nil {
		return nil, claudeError(err)
	}
	var names []string
	for _, m := range page.Data {
		names = append(names, m.ID)
	}
	return names, nil
}

func claudeError(err error) error {
	var e *anthropic.Error
	if !errors.As(err, &e) {
		return fmt.Errorf("Claude cannot be reached: %w", err)
	}
	switch e.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return errors.New("Claude rejected the API key")
	case http.StatusNotFound:
		return errors.New("this key cannot use the chosen Claude model")
	case http.StatusTooManyRequests:
		return errors.New("Claude's rate limit was reached. Try again in a minute")
	}
	return fmt.Errorf("Claude answered with status %d", e.StatusCode)
}

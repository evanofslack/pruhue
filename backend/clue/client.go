package clue

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/evanofslack/prulights/schedule"
)

// Ranker orders the palette for a night, most likely first, and says which
// model did it.
type Ranker interface {
	Rank(ctx context.Context, n Night, examples []Example) (ranking []schedule.ColorKey, model string, err error)
}

// Client is a Ranker on an OpenAI-style chat completions api (OpenRouter).
type Client struct {
	Endpoint string // base url, before /chat/completions
	APIKey   string
	Model    string
	HTTP     *http.Client
}

// NewClient is a Client with a timeout.
func NewClient(endpoint, apiKey, model string) *Client {
	return &Client{Endpoint: strings.TrimRight(endpoint, "/"), APIKey: apiKey, Model: model,
		HTTP: &http.Client{Timeout: 2 * time.Minute}}
}

const instructions = `You help price nights in a guessing game about the Prudential Tower in Boston.
Most nights the tower's top is lit in one to three colors for a cause, which the Prudential Center lists on its
calendar. Players see only a night's date and cause, and guess its colors.

Rank all of the palette's colors from most to least likely to be among the night's colors. Judge from the cause:
the organization's own colors, an awareness ribbon, a flag, a team, a holiday or the season, and from how the tower
has lit causes before (below). A cause the tower has lit before usually gets the same colors again. Put every
palette key in the ranking exactly once.`

// system is the prompt's fixed part: the instructions, the palette and the
// examples, the same for every night of a month so a provider can cache it.
func system(examples []Example) string {
	var b strings.Builder
	b.WriteString(instructions)
	b.WriteString("\n\nPalette (key: name):\n")
	for _, c := range schedule.Palette() {
		fmt.Fprintf(&b, "%s: %s\n", c.Key, c.Label)
	}
	b.WriteString("\nHow the tower lit causes in the year before (date: cause -> colors):\n")
	for _, e := range examples {
		keys := make([]string, len(e.Colors))
		for i, k := range e.Colors {
			keys[i] = string(k)
		}
		fmt.Fprintf(&b, "%s: %s -> %s\n", e.Date, e.Cause, strings.Join(keys, ", "))
	}
	return b.String()
}

// user is the night itself.
func user(n Night) string {
	s := fmt.Sprintf("Night: %s\nCause: %s\n", n.Date.Time().Format("Monday, January 2, 2006"), n.Cause)
	if n.Host != "" {
		s += "Cause's website: " + n.Host + "\n"
	}
	return s
}

func schema() map[string]any {
	keys := Keys()
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"ranking": map[string]any{
				"type":        "array",
				"description": "every palette key once, most likely first",
				"items":       map[string]any{"type": "string", "enum": keys},
			},
		},
		"required":             []string{"ranking"},
		"additionalProperties": false,
	}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type request struct {
	Model          string    `json:"model"`
	Messages       []message `json:"messages"`
	ResponseFormat any       `json:"response_format"`
	Temperature    float64   `json:"temperature"`
}

type response struct {
	Model   string `json:"model"`
	Choices []struct {
		Message      message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"error"`
}

// Rank asks the model once. A reply that isn't a ranking is ErrBadOutput.
func (c *Client) Rank(ctx context.Context, n Night, examples []Example) ([]schedule.ColorKey, string, error) {
	body, err := json.Marshal(request{
		Model: c.Model,
		Messages: []message{
			{Role: "system", Content: system(examples)},
			{Role: "user", Content: user(n)},
		},
		ResponseFormat: map[string]any{
			"type":        "json_schema",
			"json_schema": map[string]any{"name": "ranking", "strict": true, "schema": schema()},
		},
	})
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, "", err
	}
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("llm: %s: %s", res.Status, strings.TrimSpace(string(b[:min(len(b), 300)])))
	}
	var out response
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, "", fmt.Errorf("llm: %w", err)
	}
	if out.Error != nil {
		return nil, "", fmt.Errorf("llm: %v: %s", out.Error.Code, out.Error.Message)
	}
	model := out.Model
	if model == "" {
		model = c.Model
	}
	if len(out.Choices) == 0 {
		return nil, model, fmt.Errorf("%w: no answer", ErrBadOutput)
	}
	ranking, err := parse(out.Choices[0].Message.Content)
	if err != nil {
		return nil, model, fmt.Errorf("%w (finish %s)", err, out.Choices[0].FinishReason)
	}
	return ranking, model, nil
}

// parse reads {"ranking": [...]}, fenced or not, and checks it.
func parse(content string) ([]schedule.ColorKey, error) {
	s := strings.TrimSpace(content)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	var v struct {
		Ranking []schedule.ColorKey `json:"ranking"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(s)), &v); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadOutput, err)
	}
	if err := Check(v.Ranking); err != nil {
		return nil, err
	}
	return v.Ranking, nil
}

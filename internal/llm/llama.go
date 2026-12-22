package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// llamaBackend speaks the OpenAI-style POST /v1/chat/completions served by
// llama.cpp and llama-swap. host must not include the /v1 suffix.
type llamaBackend struct{ host string }

type llamaReq struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	Stream         bool            `json:"stream"`
	MaxTokens      int             `json:"max_tokens"`
	Temperature    float64         `json:"temperature"`
	TopP           float64         `json:"top_p"`
	TopK           int             `json:"top_k"`
	RepeatPenalty  float64         `json:"repeat_penalty"`
	RepeatLastN    int             `json:"repeat_last_n"`
	TemplateKwargs map[string]any  `json:"chat_template_kwargs"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type llamaResp struct {
	Choices []struct {
		Message      chatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
}

func (b llamaBackend) name() string      { return "llama.cpp" }
func (b llamaBackend) url() string       { return b.host + "/v1/chat/completions" }
func (b llamaBackend) modelHint() string { return "see " + b.host + "/v1/models" }

func (b llamaBackend) body(r chatRequest) any {
	body := llamaReq{
		Model:         r.model,
		Messages:      []chatMessage{{Role: "user", Content: r.prompt}},
		Stream:        false,
		MaxTokens:     r.numPredict,
		Temperature:   temperature,
		TopP:          topP,
		TopK:          topK,
		RepeatPenalty: repeatPenalty,
		RepeatLastN:   repeatLastN,
		// Thinking would eat the token budget and break JSON mode.
		TemplateKwargs: map[string]any{"enable_thinking": false},
	}
	if r.jsonFormat {
		body.ResponseFormat = &responseFormat{Type: "json_object"}
	}
	return body
}

func (b llamaBackend) parse(resp *http.Response, data []byte) (string, string, error) {
	msg := llamaErrorMessage(data)
	if resp.StatusCode != http.StatusOK {
		if msg == "" {
			msg = strings.TrimSpace(string(data)) // e.g. llama-swap's "404 page not found"
		}
		err := fmt.Errorf("llama.cpp %s: %s", resp.Status, msg)
		if resp.StatusCode == http.StatusNotFound {
			err = fmt.Errorf("%w — check the host and model (%s)", err, b.modelHint())
		}
		return "", "", err
	}
	if msg != "" {
		return "", "", fmt.Errorf("llama.cpp: %s", msg)
	}
	var out llamaResp
	if err := json.Unmarshal(data, &out); err != nil {
		return "", "", fmt.Errorf("decode llama.cpp response: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", "", errors.New("llama.cpp response has no choices")
	}
	choice := out.Choices[0]
	stop := ""
	if choice.FinishReason != "" {
		stop = "finish_reason: " + choice.FinishReason
	}
	return choice.Message.Content, stop, nil
}

// llamaErrorMessage returns the message from an {"error": {"message": "..."}}
// or {"error": "..."} body, or "" when data is neither.
func llamaErrorMessage(data []byte) string {
	var body struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(data, &body) != nil || len(body.Error) == 0 {
		return ""
	}
	var obj struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body.Error, &obj) == nil {
		return obj.Message
	}
	var s string
	_ = json.Unmarshal(body.Error, &s)
	return s
}

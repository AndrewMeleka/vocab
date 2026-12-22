package llm

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// ollamaBackend speaks Ollama's native POST /api/chat.
type ollamaBackend struct{ host string }

type ollamaReq struct {
	Model    string         `json:"model"`
	Messages []chatMessage  `json:"messages"`
	Stream   bool           `json:"stream"`
	Format   string         `json:"format,omitempty"`
	Think    bool           `json:"think"`
	Opts     map[string]any `json:"options,omitempty"`
}

type ollamaResp struct {
	Message    chatMessage `json:"message"`
	Error      string      `json:"error,omitempty"`
	DoneReason string      `json:"done_reason,omitempty"`
}

func (b ollamaBackend) name() string      { return "ollama" }
func (b ollamaBackend) url() string       { return b.host + "/api/chat" }
func (b ollamaBackend) modelHint() string { return "`ollama list` on the host" }

func (b ollamaBackend) body(r chatRequest) any {
	body := ollamaReq{
		Model:    r.model,
		Messages: []chatMessage{{Role: "user", Content: r.prompt}},
		Stream:   false,
		Think:    false, // disable Qwen3-style thinking; required for JSON-format compat
		Opts: map[string]any{
			"num_predict":    r.numPredict,
			"temperature":    temperature,
			"top_p":          topP,
			"top_k":          topK,
			"repeat_penalty": repeatPenalty,
			"repeat_last_n":  repeatLastN,
		},
	}
	if r.jsonFormat {
		body.Format = "json"
	}
	return body
}

func (b ollamaBackend) parse(resp *http.Response, data []byte) (string, string, error) {
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("ollama %s: %s", resp.Status, string(data))
	}
	var out ollamaResp
	if err := json.Unmarshal(data, &out); err != nil {
		return "", "", fmt.Errorf("decode ollama response: %w", err)
	}
	if out.Error != "" {
		return "", "", fmt.Errorf("ollama: %s", out.Error)
	}
	stop := ""
	if out.DoneReason != "" {
		stop = "done_reason: " + out.DoneReason
	}
	return out.Message.Content, stop, nil
}

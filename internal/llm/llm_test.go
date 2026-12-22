package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/andrewnageh/vocab/internal/config"
)

type captured struct {
	method, path string
	body         map[string]any
}

// serve starts a server replying with status and reply, recording the request.
func serve(t *testing.T, status int, reply string) (string, *captured) {
	t.Helper()
	got := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path = r.Method, r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&got.body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got
}

func client(provider, host string) *Client {
	return New(config.Config{Provider: provider, Host: host, Model: "m"})
}

// reply wraps content in the provider's success envelope.
func reply(t *testing.T, provider, content, stop string) string {
	t.Helper()
	msg := map[string]any{"role": "assistant", "content": content}
	var v any = map[string]any{"message": msg, "done_reason": stop}
	if provider == config.ProviderLlama {
		v = map[string]any{"choices": []any{map[string]any{"message": msg, "finish_reason": stop}}}
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wantBody(provider, prompt string, jsonMode bool) map[string]any {
	msgs := []any{map[string]any{"role": "user", "content": prompt}}
	if provider == config.ProviderOllama {
		body := map[string]any{
			"model": "m", "messages": msgs, "stream": false, "think": false,
			"options": map[string]any{
				"num_predict": 1024.0, "temperature": 0.3, "top_p": 0.9,
				"top_k": 40.0, "repeat_penalty": 1.4, "repeat_last_n": 256.0,
			},
		}
		if jsonMode {
			body["format"] = "json"
		}
		return body
	}
	body := map[string]any{
		"model": "m", "messages": msgs, "stream": false,
		"max_tokens": 1024.0, "temperature": 0.3, "top_p": 0.9,
		"top_k": 40.0, "repeat_penalty": 1.4, "repeat_last_n": 256.0,
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	}
	if jsonMode {
		body["response_format"] = map[string]any{"type": "json_object"}
	}
	return body
}

func TestRequest(t *testing.T) {
	paths := map[string]string{
		config.ProviderOllama: "/api/chat",
		config.ProviderLlama:  "/v1/chat/completions",
	}
	for provider, path := range paths {
		for _, jsonMode := range []bool{false, true} {
			host, got := serve(t, 200, reply(t, provider, " hello\n", "stop"))
			out, err := client(provider, host).generate(context.Background(), "hi", jsonMode)
			if err != nil {
				t.Fatalf("%s: %v", provider, err)
			}
			if out != "hello" {
				t.Errorf("%s: content = %q", provider, out)
			}
			if got.method != http.MethodPost || got.path != path {
				t.Errorf("%s: request = %s %s", provider, got.method, got.path)
			}
			if want := wantBody(provider, "hi", jsonMode); !reflect.DeepEqual(got.body, want) {
				t.Errorf("%s json=%v: body\n got %v\nwant %v", provider, jsonMode, got.body, want)
			}
		}
	}
}

func TestDefine(t *testing.T) {
	for _, provider := range []string{config.ProviderOllama, config.ProviderLlama} {
		host, _ := serve(t, 200, reply(t, provider, `{"word":"w","definition":"d","examples":["a","b"]}`, "stop"))
		d, err := client(provider, host).Define(context.Background(), "w")
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if want := (Definition{Word: "w", Definition: "d", Examples: []string{"a", "b"}}); !reflect.DeepEqual(d, want) {
			t.Errorf("%s: got %+v", provider, d)
		}
	}
}

func TestErrors(t *testing.T) {
	const o, l = config.ProviderOllama, config.ProviderLlama
	tests := []struct {
		name, provider string
		status         int
		reply          string
		want           []string
		notWant        string
	}{
		{"ollama error body", o, 500, `{"error":"boom"}`, []string{"ollama 500", "boom"}, ""},
		{"ollama error in 200", o, 200, `{"error":"boom"}`, []string{"ollama: boom"}, ""},
		{"ollama plain 404", o, 404, "404 page not found\n", []string{"ollama 404", "page not found"}, ""},
		{"ollama empty", o, 200, reply(t, o, "", "length"), []string{"empty response", "done_reason: length", "ollama list"}, "/v1/models"},
		{"llama error body", l, 500, `{"error":{"message":"boom","code":500}}`, []string{"llama.cpp 500", ": boom"}, "{"},
		{"llama string error", l, 400, `{"error":"boom"}`, []string{"llama.cpp 400", ": boom"}, "{"},
		{"llama error in 200", l, 200, `{"error":{"message":"boom"}}`, []string{"llama.cpp: boom"}, ""},
		{"llama plain 404", l, 404, "404 page not found\n", []string{"404 page not found", "/v1/models"}, "ollama"},
		{"llama empty", l, 200, reply(t, l, "", "length"), []string{"empty response", "finish_reason: length", "/v1/models"}, "ollama"},
		{"llama no choices", l, 200, `{"choices":[]}`, []string{"no choices"}, ""},
		{"llama not json", l, 200, "<html>", []string{"decode llama.cpp response"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host, _ := serve(t, tt.status, tt.reply)
			err := client(tt.provider, host).Ping(context.Background())
			if err == nil {
				t.Fatal("want error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not contain %q", err, w)
				}
			}
			if tt.notWant != "" && strings.Contains(err.Error(), tt.notWant) {
				t.Errorf("error %q contains %q", err, tt.notWant)
			}
		})
	}
}

func TestLlamaHostForms(t *testing.T) {
	for _, suffix := range []string{"", "/", "/v1", "/v1/"} {
		host, got := serve(t, 200, reply(t, config.ProviderLlama, "ok", "stop"))
		if err := client(config.ProviderLlama, host+suffix).Ping(context.Background()); err != nil {
			t.Errorf("%q: %v", suffix, err)
		}
		if got.path != "/v1/chat/completions" {
			t.Errorf("%q: path = %s", suffix, got.path)
		}
	}
}

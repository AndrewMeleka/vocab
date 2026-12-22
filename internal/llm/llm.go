// Package llm is the dictionary/tutor client. Prompts and parsing are shared;
// the wire format of each server lives behind the backend interface.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/andrewnageh/vocab/internal/config"
)

// RequestTimeout bounds one model request. It is generous because llama-swap
// loads models on demand, so the first request can be slow. Callers should
// budget one RequestTimeout per sequential request in their contexts.
const RequestTimeout = 180 * time.Second

// Sampling settings shared by every backend.
const (
	temperature   = 0.3
	topP          = 0.9
	topK          = 40
	repeatPenalty = 1.4
	repeatLastN   = 256
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// chatRequest is the provider-neutral form of a single-turn request.
type chatRequest struct {
	model      string
	prompt     string
	jsonFormat bool
	numPredict int
}

// backend translates between chatRequest and one server's HTTP API.
type backend interface {
	// name identifies the server in error messages.
	name() string
	// url is the chat endpoint.
	url() string
	// body returns the value to send as the JSON request body.
	body(r chatRequest) any
	// parse extracts the reply text from a response. stopInfo describes why
	// generation ended and may be empty.
	parse(resp *http.Response, data []byte) (content, stopInfo string, err error)
	// modelHint tells the user how to check that the model is available.
	modelHint() string
}

type Client struct {
	host    string
	model   string
	http    *http.Client
	backend backend
}

func New(cfg config.Config) *Client {
	c := &Client{
		host:  strings.TrimRight(cfg.Host, "/"),
		model: cfg.Model,
		http:  &http.Client{Timeout: RequestTimeout},
	}
	if cfg.Provider == config.ProviderLlama {
		c.host = strings.TrimRight(strings.TrimSuffix(c.host, "/v1"), "/")
		c.backend = llamaBackend{host: c.host}
	} else {
		c.backend = ollamaBackend{host: c.host}
	}
	return c
}

func (c *Client) Host() string  { return c.host }
func (c *Client) Model() string { return c.model }

func (c *Client) generate(ctx context.Context, prompt string, jsonFormat bool) (string, error) {
	return c.generateN(ctx, prompt, jsonFormat, 1024)
}

// generateN is generate with an explicit output-token budget. Long list outputs
// (e.g. dozens of topic words in one response) need more than the 1024 default,
// otherwise the JSON is truncated mid-array and only a partial list survives.
func (c *Client) generateN(ctx context.Context, prompt string, jsonFormat bool, numPredict int) (string, error) {
	buf, err := json.Marshal(c.backend.body(chatRequest{
		model:      c.model,
		prompt:     prompt,
		jsonFormat: jsonFormat,
		numPredict: numPredict,
	}))
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.backend.url(), bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s unreachable at %s: %w", c.backend.name(), c.host, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read %s response: %w", c.backend.name(), err)
	}
	content, stopInfo, err := c.backend.parse(resp, data)
	if err != nil {
		return "", err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		hint := ""
		if stopInfo != "" {
			hint = fmt.Sprintf(" (%s)", stopInfo)
		}
		return "", fmt.Errorf("model %q on %s returned empty response%s — verify the model is installed (%s) and supports JSON output",
			c.model, c.host, hint, c.backend.modelHint())
	}
	return content, nil
}

// Ping does a tiny generate call to verify the host+model are reachable.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.generate(ctx, "Respond with the single word: ok", false)
	return err
}

type Definition struct {
	Word       string   `json:"word"`
	Definition string   `json:"definition"`
	Examples   []string `json:"examples"`
}

func (c *Client) Define(ctx context.Context, word string) (Definition, error) {
	prompt := fmt.Sprintf(`You are an English dictionary. Define the word %q.
Respond ONLY with JSON of shape:
{"word": "...", "definition": "one clear sentence", "examples": ["sentence 1", "sentence 2", "sentence 3"]}
Examples should be natural usage in distinct contexts.`, word)
	raw, err := c.generate(ctx, prompt, true)
	if err != nil {
		return Definition{}, err
	}
	var d Definition
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return Definition{}, fmt.Errorf("parse definition JSON: %w (raw: %s)", err, raw)
	}
	if d.Word == "" {
		d.Word = word
	}
	return d, nil
}

func (c *Client) MoreExamples(ctx context.Context, word, definition string, existing []string) ([]string, error) {
	prompt := fmt.Sprintf(`Provide 3 NEW example sentences using the English word %q.
Definition: %s
Avoid these existing examples: %s
Respond ONLY with JSON: {"examples": ["...", "...", "..."]}`,
		word, definition, strings.Join(existing, " | "))
	raw, err := c.generate(ctx, prompt, true)
	if err != nil {
		return nil, err
	}
	var out struct {
		Examples []string `json:"examples"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, fmt.Errorf("parse examples JSON: %w (raw: %s)", err, raw)
	}
	return out.Examples, nil
}

func (c *Client) MicroStory(ctx context.Context, words []string) (string, error) {
	prompt := fmt.Sprintf(`Write a vivid micro-story (under 120 words) that naturally uses ALL of these English words at least once: %s.
Bold each target word using **double asterisks**. Return only the story, no preamble.`,
		strings.Join(words, ", "))
	out, err := c.generate(ctx, prompt, false)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

type Suggestion struct {
	Word string `json:"word"`
	Hint string `json:"hint"`
}

type WordValidation struct {
	Valid bool   `json:"valid"`
	Type  string `json:"type"`
}

// ValidateEnglishWord checks whether word is a real English dictionary word and
// returns its part-of-speech. Used as the AI gate in `add` for words missing
// from the local WordNet seed.
func (c *Client) ValidateEnglishWord(ctx context.Context, word string) (WordValidation, error) {
	prompt := fmt.Sprintf(`Is %q a real word in the standard English dictionary?
Respond ONLY with JSON: {"valid": true|false, "type": "noun|verb|adj|adv|pron|prep|conj|interj|phrase"}.
If "valid" is false, set "type" to an empty string.
Do NOT accept proper nouns, brand names, slang neologisms, or typos.`, word)
	raw, err := c.generate(ctx, prompt, true)
	if err != nil {
		return WordValidation{}, err
	}
	var v WordValidation
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return WordValidation{}, fmt.Errorf("parse validation JSON: %w (raw: %s)", err, raw)
	}
	return v, nil
}

// SuggestTopic asks the model for n English words related to a given topic,
// avoiding any word in exclude. When broaden is true the relevance bar is relaxed
// to closely-related and adjacent vocabulary — used once a narrow topic's core
// words are exhausted and we still need to reach the requested count.
func (c *Client) SuggestTopic(ctx context.Context, topic string, n int, exclude []string, broaden bool) ([]Suggestion, error) {
	relevance := "Each word MUST be unique within the response and genuinely relevant to the topic.\n" +
		"Prefer rich, expressive words a learner would find useful for the topic (not too obscure, not trivial)."
	if broaden {
		relevance = "Each word MUST be unique within the response.\n" +
			"Include words closely related or adjacent to the topic — tools, materials, actions, " +
			"qualities, and concepts one encounters in that context — so long as a learner would " +
			"reasonably associate them with the topic."
	}
	prompt := fmt.Sprintf(`Suggest %d distinct English vocabulary words related to the topic %q.
Each entry's "word" MUST be a single English word — no spaces, no punctuation, no digits.
%s
Respond ONLY with JSON: {"words": [{"word": "<single english word>", "hint": "very short reason it relates to the topic"}]}`,
		n, topic, relevance)
	if len(exclude) > 0 {
		prompt += fmt.Sprintf("\nDo NOT repeat any of these already-known words: %s", strings.Join(exclude, ", "))
	}
	// Budget ~24 tokens per requested word for the JSON list, with headroom, so a
	// large batch isn't truncated mid-array.
	numPredict := max(n*24+256, 1024)
	return c.suggestN(ctx, prompt, numPredict)
}

func (c *Client) suggestN(ctx context.Context, prompt string, numPredict int) ([]Suggestion, error) {
	raw, err := c.generateN(ctx, prompt, true, numPredict)
	if err != nil {
		return nil, err
	}
	var parsed []Suggestion
	var out struct {
		Words []Suggestion `json:"words"`
	}
	if jerr := json.Unmarshal([]byte(raw), &out); jerr == nil {
		parsed = out.Words
	} else {
		parsed = salvageSuggestions(raw)
		if len(parsed) == 0 {
			return nil, fmt.Errorf("parse suggestions JSON: %w (raw: %s)", jerr, raw)
		}
	}
	return cleanSuggestions(parsed), nil
}

func cleanSuggestions(in []Suggestion) []Suggestion {
	seen := map[string]bool{}
	var clean []Suggestion
	for _, s := range in {
		w := strings.ToLower(strings.TrimSpace(s.Word))
		if w == "" || !isSingleWord(w) || seen[w] {
			continue
		}
		seen[w] = true
		s.Word = w
		clean = append(clean, s)
	}
	return clean
}

var suggestionObjectRe = regexp.MustCompile(`\{\s*"word"\s*:\s*"([^"]+)"\s*,\s*"hint"\s*:\s*"([^"]*)"\s*\}`)

// salvageSuggestions extracts complete {"word","hint"} objects from a possibly
// truncated raw response — useful when a token loop ate the closing braces.
func salvageSuggestions(raw string) []Suggestion {
	matches := suggestionObjectRe.FindAllStringSubmatch(raw, -1)
	out := make([]Suggestion, 0, len(matches))
	for _, m := range matches {
		out = append(out, Suggestion{Word: m[1], Hint: m[2]})
	}
	return out
}

func isSingleWord(s string) bool {
	if len(s) == 0 || len(s) > 40 {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '\'') {
			return false
		}
	}
	return true
}

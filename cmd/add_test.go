package cmd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andrewnageh/vocab/internal/config"
	"github.com/andrewnageh/vocab/internal/llm"
	"github.com/andrewnageh/vocab/internal/store"
)

func TestAddWord(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	s, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// The fake model accepts every word except "blorptang".
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		reply := `{"valid":true,"type":"noun","definition":"a test word","examples":["one","two"]}`
		if strings.Contains(string(body), "blorptang") {
			reply = `{"valid":false,"type":""}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": reply}})
	}))
	defer srv.Close()
	up := llm.New(config.Config{Host: srv.URL, Model: "m"})
	down := llm.New(config.Config{Host: "http://127.0.0.1:1", Model: "m"})
	ctx := context.Background()

	check := func(word string, cards, examples int) {
		t.Helper()
		if got := s.CountCards(); got != cards {
			t.Errorf("%s: cards = %d, want %d", word, got, cards)
		}
		c, _ := s.Find(word)
		if c == nil {
			t.Fatalf("%s: not in collection", word)
		}
		if len(c.Examples) != examples {
			t.Errorf("%s: examples = %v, want %d", word, c.Examples, examples)
		}
	}
	add := func(c *llm.Client, word string) {
		t.Helper()
		if err := addWord(ctx, c, s, word); err != nil {
			t.Fatalf("%s: %v", word, err)
		}
	}

	// Unknown word: defined by the model.
	add(up, "zzunknown")
	check("zzunknown", 1, 2)

	// Adding it again shows it without a new card or any model call.
	calls = 0
	add(up, "zzunknown")
	check("zzunknown", 1, 2)
	if calls != 0 {
		t.Errorf("re-add made %d model calls", calls)
	}

	// Dictionary word without examples: still added when the model is down, and
	// the examples are filled in on a later add.
	id, err := s.InsertWord("zzbare", "a bare word", "noun")
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	add(down, "zzbare")
	check("zzbare", 2, 0)
	add(up, "zzbare")
	check("zzbare", 2, 2)

	// Invalid word: rejected, nothing stored.
	if err := addWord(ctx, up, s, "blorptang"); err == nil {
		t.Error("blorptang: want error")
	}
	if w, _ := s.FindWord("blorptang"); w != nil || s.CountCards() != 2 {
		t.Error("blorptang was stored")
	}
}

package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/andrewnageh/vocab/internal/config"
	"github.com/andrewnageh/vocab/internal/llm"
	"github.com/andrewnageh/vocab/internal/store"
)

var addCmd = &cobra.Command{
	Use:   "add <word> [word...]",
	Short: "Look up one or more words and add them to your collection, with examples",
	Long: `Look up one or more words, show their definition and examples, and add them to
your collection. Words come from the local dictionary first, with an AI fallback.

Quote a phrase to add it as a single entry: vocab add "give up"`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		s, err := store.Load()
		if err != nil {
			return err
		}
		defer s.Close()

		client := llm.New(cfg)
		failed := 0
		for i, arg := range args {
			word := strings.ToLower(strings.TrimSpace(arg))
			if word == "" {
				continue
			}
			if i > 0 {
				fmt.Println()
			}
			if err := addWord(cmd.Context(), client, s, word); err != nil {
				if len(args) == 1 {
					return err
				}
				failed++
				fmt.Println(warnStyle.Render(fmt.Sprintf("✗ %q: %v", word, err)))
			}
		}
		if failed > 0 {
			return fmt.Errorf("%d of %d words could not be added", failed, len(args))
		}
		return nil
	},
}

// addWord prints word's definition and examples and makes sure it is in the
// collection. A word that already has a card is shown without changing it.
func addWord(ctx context.Context, client *llm.Client, s *store.Store, word string) error {
	w, err := s.FindWord(word)
	if err != nil {
		return err
	}
	if w == nil {
		if w, err = defineNewWord(ctx, client, s, word); err != nil {
			return err
		}
	}

	// Add the card before generating examples, so a dictionary word is still
	// added when the model is unavailable.
	card, _ := s.Find(w.Name)
	if card == nil {
		if _, err := s.CreateCard(w.ID, time.Now()); err != nil {
			return err
		}
	}

	fmt.Print(wordStyle.Render(w.Name))
	if w.Type != "" {
		fmt.Print("  " + typeStyle.Render("("+w.Type+")"))
	}
	fmt.Printf("\n  %s\n", w.Definition)

	examples, err := s.Examples(w.ID)
	if err != nil {
		return err
	}
	if len(examples) == 0 {
		fmt.Printf("\nNo stored examples — generating via %s…\n", client.Model())
		examples, err = generateExamples(ctx, client, s, w)
		if err != nil {
			fmt.Println(warnStyle.Render(fmt.Sprintf("could not generate examples: %v", err)))
		}
	}
	if len(examples) > 0 {
		fmt.Println("\n" + headingStyle.Render("Examples:"))
		for _, ex := range examples {
			fmt.Printf("  • %s\n", ex)
		}
	}

	if card != nil {
		fmt.Printf("\n✓ Already in your collection — box %d, due %s\n",
			card.Box, card.NextDueAt.Format("2006-01-02"))
	} else {
		fmt.Println("\n✓ Added to your collection")
	}
	return nil
}

// defineNewWord validates and defines a word missing from the local dictionary,
// then stores it there with its examples.
func defineNewWord(parentCtx context.Context, client *llm.Client, s *store.Store, word string) (*store.Word, error) {
	ctx, cancel := context.WithTimeout(parentCtx, 2*llm.RequestTimeout)
	defer cancel()

	fmt.Printf("Not in local dictionary — validating via %s…\n", client.Model())
	v, err := client.ValidateEnglishWord(ctx, word)
	if err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}
	if !v.Valid {
		return nil, fmt.Errorf("%q is not in the English dictionary — refusing to add", word)
	}

	fmt.Printf("Fetching definition + examples…\n\n")
	def, err := client.Define(ctx, word)
	if err != nil {
		return nil, fmt.Errorf("define: %w", err)
	}
	id, err := s.InsertWord(word, def.Definition, v.Type)
	if err != nil {
		return nil, err
	}
	if err := s.AddExamples(id, def.Examples); err != nil {
		return nil, err
	}
	return &store.Word{ID: id, Name: word, Definition: def.Definition, Type: v.Type}, nil
}

func generateExamples(parentCtx context.Context, client *llm.Client, s *store.Store, w *store.Word) ([]string, error) {
	ctx, cancel := context.WithTimeout(parentCtx, llm.RequestTimeout)
	defer cancel()
	examples, err := client.MoreExamples(ctx, w.Name, w.Definition, nil)
	if err != nil {
		return nil, err
	}
	return examples, s.AddExamples(w.ID, examples)
}

func init() {
	rootCmd.AddCommand(addCmd)
}

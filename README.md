# 🧠 vocab

> An AI-powered, spaced-repetition vocabulary trainer that lives in your terminal.

`vocab` helps you grow your English vocabulary using a **Leitner spaced-repetition system** and a local **LLM** (via [Ollama](https://ollama.com) or [llama.cpp](https://github.com/ggml-org/llama.cpp)) that doubles as your dictionary and tutor — generating definitions, example sentences, word suggestions, and even micro-stories woven from the words you're learning.

Everything runs **locally**: your collection lives in a SQLite database and the model runs on your own machine. No accounts, no cloud, no API keys.

---

## ✨ Features

- 📚 **Offline dictionary** — ships with a WordNet-seeded SQLite dictionary, so common words resolve instantly without touching the model.
- 🤖 **AI fallback** — unknown words are validated, defined, and given example sentences by your local model.
- 🗂️ **Leitner spaced repetition** — cards move through 5 boxes with configurable review intervals (`1, 3, 7, 14, 30` days by default).
- 🖥️ **Interactive dashboard** — a clean terminal UI (built with [Bubble Tea](https://github.com/charmbracelet/bubbletea)) showing your collection at a glance.
- 📝 **Review mode** — flip cards, mark them *knew* / *forgot*, pull more examples on demand, or test your spelling.
- 💡 **Word suggestions, anytime** — fresh words sampled from the dictionary (or AI by topic).
- 📖 **Micro-stories** — the model weaves your due/recent words into a short story to reinforce them in context.
- ➕ **Look up and add in one step** — see the definition and examples while adding one or more words: `vocab add hello world`.
- 🎚️ **Configurable** — provider, model, host, suggestion/story word counts, and box intervals all live in a simple TOML file.

---

## 🚀 Installation

**Prerequisites**

- An LLM server, either:
  - [Ollama](https://ollama.com) running locally with a model pulled:

    ```sh
    ollama pull llama3.2
    ```

  - or an OpenAI-compatible server such as [llama.cpp](https://github.com/ggml-org/llama.cpp)
    or llama-swap (see [Configuration](#️-configuration)).

- _(Optional)_ A system **text-to-speech** binary, used only by the **spelling
  test** in review mode to read words aloud. `vocab` uses the first one it finds:

  | Platform | Binary | How to get it |
  | --- | --- | --- |
  | macOS | `say` | Bundled with macOS — nothing to install. |
  | Linux | `espeak` | `sudo apt install espeak` (or your distro's equivalent). |
  | Linux | `spd-say` | Ships with `speech-dispatcher` (`sudo apt install speech-dispatcher`). |

  If none are available, every other feature still works — only the spelling
  test's audio is skipped.

### Quick install (recommended)

Grab a prebuilt binary for your platform with a single command:

```sh
curl -fsSL https://raw.githubusercontent.com/AndrewMeleka/vocab/main/install.sh | sh
```

This downloads the latest release, verifies its checksum, and installs `vocab`
to `/usr/local/bin` (falling back to `~/.local/bin` if that isn't writable).

Install a specific version or choose the location:

```sh
curl -fsSL https://raw.githubusercontent.com/AndrewMeleka/vocab/main/install.sh | VERSION=v0.1.0 sh
curl -fsSL https://raw.githubusercontent.com/AndrewMeleka/vocab/main/install.sh | BIN_DIR=$HOME/bin sh
```

Prefer not to pipe to a shell? Download the archive for your platform from the
[releases page](https://github.com/AndrewMeleka/vocab/releases), extract it, and
move the `vocab` binary onto your `PATH`.

### Build from source

Requires [Go](https://go.dev/dl/) 1.26+.

```sh
git clone https://github.com/AndrewMeleka/vocab.git
cd vocab
go build -o bin/vocab .
```

The binary is now at `./bin/vocab`. (Move it onto your `PATH` to run it as just `vocab`.)

---

## ⚡ Quick start

```sh
# Look up a word and add it to your collection (offline lookup, AI fallback)
vocab add serendipity

# Add several at once; quote a phrase to keep it together
vocab add hello ephemeral "give up"

# Get word suggestions (anytime) and add them to your collection
vocab suggest --add

# Review everything due today
vocab review

# Open the interactive dashboard
vocab
```

---

## 📋 Commands

| Command | What it does |
| --- | --- |
| `vocab` | Open the interactive dashboard (default when run with no args). |
| `vocab add <word> [word...]` | Show the definition and examples of one or more words and add them to your collection — local dictionary first, AI fallback if unknown. |
| `vocab review` | Review all cards due today in the interactive review UI. |
| `vocab suggest` | Suggest new words to learn — run it anytime (local dictionary, or AI by topic). |
| `vocab story` | Generate a micro-story using your recent / due words. |
| `vocab list` | List your cards, with due status and Leitner box. |
| `vocab remove <word>` | Remove a card from your collection (dictionary entry is kept). Alias: `rm`. |
| `vocab reset` | Delete every card from your collection (asks for confirmation). |
| `vocab config` | Show config, DB stats, and verify the LLM connection. |

### Useful flags

```sh
vocab list --box 2                 # filter to a specific Leitner box (0–4)
vocab suggest --add                # add all suggestions to your collection
vocab suggest --count 5            # suggest 5 words instead of the default 3
vocab suggest --topic kitchen      # use AI to suggest words about a topic
vocab suggest --topic kitchen --add # …and add them (AI-defines new words first)
vocab reset --yes                  # skip the confirmation prompt
```

---

## ⌨️ Keybindings

**Dashboard**

| Key | Action |
| --- | --- |
| `r` | Start reviewing due cards |
| `q` / `esc` / `ctrl+c` | Quit |

**Review**

| Key | Action |
| --- | --- |
| `space` / `enter` | Reveal the card |
| `j` | Mark as *knew* (card promotes to the next box) |
| `f` | Mark as *forgot* (card resets) |
| `e` | Generate more examples |
| `s` | Spell-test mode |
| `q` / `esc` | Quit |

---

## ⚙️ Configuration

On first run, `vocab` writes a config file and a SQLite database to `~/.config/vocab/`:

- `~/.config/vocab/config.toml` — settings
- `~/.config/vocab/vocab.db` — dictionary + your collection

Run `vocab config` to see the resolved paths and stats.

```toml
# ~/.config/vocab/config.toml
provider           = "ollama"
host               = "http://localhost:11434"
model              = "llama3.2"
suggest_word_count = 3
story_word_count   = 5
box_interval_days  = [1, 3, 7, 14, 30]   # Leitner intervals per box
```

To use an OpenAI-compatible server such as llama.cpp's `llama-server` or
[llama-swap](https://github.com/mostlygeek/llama-swap), set `provider = "llama"`:

```toml
provider = "llama"
host     = "http://localhost:8080"   # with or without a trailing /v1
model    = "gemma-4-31b"             # an id listed at {host}/v1/models
```

| Setting | Description |
| --- | --- |
| `provider` | `ollama` (default) or `llama` (llama.cpp, llama-swap, and other OpenAI-compatible servers). |
| `host` | Base URL of the server. The older `ollama_host` key is still read when `host` is not set. |
| `model` | Model used for definitions, examples, and stories. |
| `suggest_word_count` | How many new words `suggest` offers. |
| `story_word_count` | How many words `story` weaves together. |
| `box_interval_days` | Days until next review for each of the 5 Leitner boxes. |

---

## 🧩 How it works

1. **Lookups hit the local dictionary first.** A WordNet-seeded SQLite store resolves most words instantly and offline.
2. **Unknown words fall back to the model.** The model validates the word is real English, then generates a definition and example sentences, which are saved back to the dictionary.
3. **Spaced repetition schedules your reviews.** Each card lives in a Leitner box; getting it right promotes it (longer interval), getting it wrong resets it (review again soon).
4. **The model reinforces in context** via word suggestions and micro-stories built from words you're actively learning.

---

## 🛠️ Tech stack

- **[Go](https://go.dev)** + **[Cobra](https://github.com/spf13/cobra)** for the CLI
- **[Bubble Tea](https://github.com/charmbracelet/bubbletea)** + **[Lip Gloss](https://github.com/charmbracelet/lipgloss)** for the terminal UI
- **[modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)** — pure-Go SQLite (no CGo)
- **[Ollama](https://ollama.com)** or **[llama.cpp](https://github.com/ggml-org/llama.cpp)** for local LLM inference
- **WordNet 3.1** as the seed dictionary

---

## 📄 License

See [LICENSE](LICENSE) if present, otherwise all rights reserved by the author.

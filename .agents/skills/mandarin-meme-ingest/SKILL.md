---
name: mandarin-meme-ingest
description: >-
  Ingest real Mandarin memes / 表情包 from memes/inbox/ into Corvidae's Meme Feed
  (visual OCR, HSK-friendly tokenization, Pinyin, cultural joke explanation, asset
  filing, and YAML validation), or generate fresh HSK 1-3 template memes targeted
  at the user's decks/Mandarin/ and decks/marked.yaml vocabulary.
---

# Mandarin Meme Ingest & Generation Workflow

Use this skill whenever the user asks to:
- Ingest, process, or import real Mandarin memes / screenshots placed in `memes/inbox/`.
- Generate new HSK 1–3 Mandarin template memes for Corvidae's Meme Feed (especially targeting words in `decks/marked.yaml` or due cards in `decks/Mandarin/`).

---

## Workflow A: Ingest Real Memes from `memes/inbox/`

### 1. Discover Inbox Images
List image files in `memes/inbox/` (`.png`, `.jpg`, `.jpeg`, `.webp`, `.gif`), ignoring `.gitkeep` and subdirectories.
If `memes/inbox/` has no images, tell the user to drop meme screenshots into `memes/inbox/` and re-run.

### 2. Visually Inspect Each Image
For each image in `memes/inbox/`:
- Call `read_file` directly on the image path to inspect the meme visually (no external OCR tools needed).
- Read all Chinese captions, speech bubbles, or overlay text accurately.
- Understand the visual context (facial expression, reaction, template, or cultural reference).

### 3. Build the Structured YAML Entry
Create a unique ID in the format `real-YYYYMMDD-NNN` (check `memes/real_memes.yaml` first to avoid duplicate IDs).
Move the image from `memes/inbox/<file>` to `memes/assets/<id>.<ext>` (preserving extension).

Segment the Chinese text into natural, learner-friendly **HSK word tokens**:
- `hanzi`: Simplified Chinese word (or punctuation mark).
- `pinyin`: Tone-marked Pinyin (e.g. `wèishénme`, `kāfēi`). Leave empty `""` for punctuation.
- `tone`: Primary tone number `1`–`5` (use `0` for punctuation). For multi-syllable words, use the tone of the stressed/first syllable for color coding.
- `meaning`: Concise English gloss (1–4 words) fitting the meme's context.

Also include:
- `level`: Estimate `HSK1`, `HSK2`, `HSK3`, or `HSK4+`.
- `tags`: 2–4 short lowercase tags (e.g. `[slang, 表情包, daily]`).
- `source`: Short source hint if known or provided by user (e.g. `"Xiaohongshu"`, `"Bilibili"`, `"Reddit"`).
- `translation`: Natural English translation of the meme.
- `joke_note`: A rich, enjoyable 2–4 sentence mini-breakdown explaining:
  1. **Why it's funny / visual gag** (the contrast between image and caption, deadpan delivery, etc.).
  2. **Cultural / WeChat context** (how and when native Chinese speakers actually send this sticker, or any 谐音梗 homophone puns / internet slang).
  3. **A memorable grammar or vocab nugget** (1 quick takeaway the learner can reuse right away).

Example entry to append under `memes:` in `memes/real_memes.yaml`:
```yaml
  - id: real-20261207-001
    kind: real
    image: assets/real-20261207-001.jpg
    level: HSK2
    tags: [slang, 表情包]
    source: "Xiaohongshu"
    panels:
      - label: caption
        tokens:
          - { hanzi: "我", pinyin: "wǒ", tone: 3, meaning: "I / me" }
          - { hanzi: "真的", pinyin: "zhēnde", tone: 1, meaning: "really" }
          - { hanzi: "会", pinyin: "huì", tone: 4, meaning: "will" }
          - { hanzi: "谢", pinyin: "xiè", tone: 4, meaning: "thank (sarcastic: 'I'm so done')" }
    translation: "I'm honestly so done (lit. 'I will really thank you')."
    joke_note: "'我真的会谢' is Chinese internet slang expressing exasperation—similar to 'thanks, I hate it'."
```

> Note: If `memes/real_memes.yaml` currently has `memes: []`, replace `memes: []` with `memes:` followed by the list entries.

### 4. Validate & Report
Run the built-in validator from the repository root:
```bash
go run . --validate-memes
```
Fix any reported schema or path errors before finishing.
Then summarize the ingested memes and remind the user they can click **↻ Reload** (or press `r`) in the browser Meme Feed to see them immediately without restarting Corvidae.

---

## Workflow B: Generate Deck-Targeted HSK 1–3 Template Memes

### 1. Sample Target Vocabulary
- Read `decks/marked.yaml` (if present) and a few files from `decks/Mandarin/` (`Basics/`, `Conversation/`, `Topics/`, `Balatro/`, etc.) to gather Mandarin words the user is actively learning or has starred.
- Read existing IDs in `memes/template_memes.yaml` so every new meme gets a unique `tpl-<slug>` ID.

### 2. Author Short, Funny HSK 1–3 Memes
- Keep captions short (HSK 1–3 one-liners, 3–10 words per panel) so they are effortless to scroll silently.
- Use only the 6 supported offline SVG templates:
  - `drake` (2 panels: `reject`, `approve`)
  - `two_buttons` (2–3 panels: `left`, `right`, optional `reaction`)
  - `expanding_brain` (3–4 escalating panels)
  - `distracted` (3 panels: distraction, me, ignored responsibility)
  - `panda_react` (1–2 caption panels for deadpan 熊猫头 humor)
  - `doge` (1–2 caption panels for inner-monologue humor)
- Add an optional `punchline` fill-in challenge to roughly 1 in 4 memes (`panel_index`, `token_index`, and 4 plausible `options` including the exact answer `hanzi`).

### 3. Append & Validate
Append the new entries to `memes/template_memes.yaml` and run:
```bash
go run . --validate-memes
```
Verify exit code 0 and tell the user how many new memes were added and which target words were featured.

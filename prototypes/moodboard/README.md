# Moodboard prototype

Throwaway experiment. Question: when an AI concept image is rebuilt from real mebel.kz products, does the feeling survive?

Add `GEMINI_API_KEY=...` to `.env` in the project root, then:

```
uv run prototypes/moodboard/server.py
```

Open http://localhost:8010.

1. Gemini turns the wishes into different concepts and draws them.
2. A vision model lists the furniture in the chosen concept (role, colour, position in the image).
3. Code filters products by size and price; image embeddings find the most similar ones.
4. The vision model scores the shortlist; code picks the best-scoring set within the budget.
5. Optional: the image model draws the room with the chosen products.

Not included: exact placement (no solver or floor plan). The final picture is only a visualization.

Runs, photos and embeddings are kept in `.cache/` (not committed). Models can be changed with
`GEMINI_TEXT_MODEL`, `GEMINI_IMAGE_MODEL` and `GEMINI_EMBED_MODEL`.

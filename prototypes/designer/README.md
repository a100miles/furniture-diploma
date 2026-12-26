# Room designer prototype (end to end)

Wishes -> concept -> real mebel.kz products -> solver -> editable 3D room -> shopping list.

Needs Go, `npm install` in `frontend/` (three.js) and `GEMINI_API_KEY=...` in `.env` in the project root.

```
uv run prototypes/designer/app.py
```

Open http://localhost:8020. A design can be reopened by its address (`#<run>/<concept>`).

1. **Brief.** Gemini turns the wishes into a room purpose, furniture roles and concepts.
2. **Concepts.** The image model draws each concept from photos of real products that fit the room, the door and the budget. Without this step (see `../moodboard`) it draws furniture the store does not have.
3. **Taste.** A vision model scores 16 products per role, 0 to 10. This runs once per concept. "How to choose furniture" sets what they are compared with: the words of the brief (no picture, fastest), the concept picture, or whole sets of products. `experiment/` compares the three.
4. **Layout.** The Go solver (`core/cmd/designer -taste`) picks products and positions together. It tries the best matches first and relaxes only when no complete layout exists.
   Kitchens and dining tables are not store products: `generic.py` places generated pieces first and the solver works around them. Places named in the wishes are followed as far as the hard rules allow; an empty middle of the room shrinks when it would rule out the best products.
5. **3D.** three.js shows parametric models with catalogue dimensions. Every edit is checked with the solver's own rules (`core/cmd/designer -check`).
6. **Picture.** The image model turns the 3D view into a photo with the real products. It is a visualization, not a measurement.

Limits: rectangular rooms with one door and one window; living rooms, bedrooms, home offices, kitchens and studios; the solver scores a studio with the rules of its main function; decor (rug, curtains, lamp, plant, TV) is not in the catalogue or the price; no accounts.

Runs are kept in `.cache/` (not committed). Photos and embeddings are shared with `../moodboard/.cache`.

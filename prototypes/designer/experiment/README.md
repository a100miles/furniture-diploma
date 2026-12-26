# Does the generated picture help to choose furniture?

Three ways of choosing products, compared on the same 15 requests (`requests.json`):

| Method | How products are chosen |
|---|---|
| `text` (baseline) | A vision model scores every product photo against the words of the brief. No picture. |
| `image` | The image model draws the concept, then products are scored by how well they fit that picture. |
| `sets` | The solver builds up to 6 affordable sets from the `text` scores, the vision model picks the best whole set by product photos. No picture. |

Same for all: brief, room, budget, solver, rules, up to 16 candidates per role. `image` also searches candidates by the furniture in its picture, as it does in the app.

**Blind comparison.** Every design becomes one card: the 3D layout in the same neutral room, and photos of its real products. Names, prices, the concept picture and the method are not shown. The order is random.

**Main result:** ranking by people. The unit is the request; pairs are compared with an exact sign test. The automatic judge is only a preliminary check.

```
uv run experiment.py run      # about $0.1 per request, finished requests are skipped
uv run experiment.py render   # needs playwright-cli
uv run experiment.py judge
uv run experiment.py vote     # http://localhost:8030, open the page anew for every person
uv run experiment.py report   # results/report.md
```

Limits:
- One run per request; the models are not deterministic.
- The automatic judge is a different model from the one that chooses, but from the same vendor. It also works like `sets` (whole sets by photos), which may favour that method.
- With 15 requests only a large difference can be proven: at least 12 of 15 wins for p < 0.05.
- Times include the first download and embedding of product photos.

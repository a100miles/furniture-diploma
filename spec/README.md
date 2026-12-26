# spec

The contract of the AI designer. Design rationale: [../docs/ai-designer/system-design.md](../docs/ai-designer/system-design.md).

| File | Content |
|------|---------|
| [conventions.md](conventions.md) | Units, frames, rotation, room and wall frames, attachment pose formulas |
| [validator.md](validator.md) | Hard rules H1-H8, exact algorithms, fixture format |
| [taxonomy.json](taxonomy.json) | Product types, the role of each type, enrichment flags |
| [schemas/product.schema.json](schemas/product.schema.json) | Enriched catalogue product |
| `fixtures/validator/*.json` | Conformance cases every validator implementation must pass |

The Go types in `core/internal/designer/model` mirror these documents. When they disagree, this directory wins and the code is fixed.

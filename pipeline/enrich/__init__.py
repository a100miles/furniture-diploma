"""Catalogue enrichment: turns raw store rows into products the layout engine can use.

Steps (see docs/ai-designer/system-design.md section 6): type, dimension sanity,
footprint shape, product family, colour, flags and confidence.
"""

from .pipeline import enrich_all, enrich_item

__all__ = ["enrich_item", "enrich_all"]

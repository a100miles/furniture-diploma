"""FastAPI adapter for the Python AI service, designed to sit behind the planned Go core API.

Run from the repository root: uvicorn ai.api:app --port 8001
"""
import time
from functools import lru_cache
from typing import Annotated

from fastapi import Depends, FastAPI, HTTPException, Path, Query, Request as HttpRequest
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse
from pydantic import ValidationError

from .config import Settings
from .designer import Core
from .geometry import as_placed, missed_walls, order, solve_set, verify
from .index import E5, Index, Unavailable
from .preferences import INTERPRET, SELECT, Preferences, Selection, preferred_order
from .provider import connect
from .apartment import reconstruct
from .floorplan import Reader, Segmenter, analyze, decode
from .schemas import Apartment, FloorPlanAnalysis, FloorPlanRequest, PlanRequest, PlanResponse
from .schemas import Category, LayoutRequest, LayoutResponse, Product, Request, Response, Store
from .service import recommend, reference

settings = Settings.load()
app = FastAPI(title="aula AI", version="0.2.0",
              description="RAG-enhanced Qwen recommendations grounded in an indexed furniture catalogue.")
app.add_middleware(CORSMiddleware, allow_origins=[o.strip() for o in settings.cors.split(",") if o.strip()],
                   allow_methods=["GET", "POST"], allow_headers=["Content-Type"])


@lru_cache(maxsize=1)
def get_index() -> Index:
    return Index(settings.data / "aula.sqlite", E5(settings.data))


@lru_cache(maxsize=1)
def get_segmenter() -> Segmenter:
    return Segmenter(settings.data / "dfp" / "floorplan.onnx")


@lru_cache(maxsize=1)
def get_reader() -> Reader | None:
    """OCR is optional: without it, sizes come from doorways and room areas."""
    try:
        return Reader()
    except Unavailable:
        return None


def get_provider():
    return connect(settings)


def get_designer():
    return Core(settings.core_url)


@app.exception_handler(Unavailable)
async def unavailable(_: HttpRequest, error: Unavailable):
    return JSONResponse(status_code=503, content={"detail": str(error)})


@app.exception_handler(ValidationError)
async def corrupt_metadata(_: HttpRequest, error: ValidationError):
    return JSONResponse(status_code=503, content={"detail": "Invalid indexed record. Rebuild the source."})


def index_status():
    """Index counts without failing the health check when the embedder cannot load."""
    try:
        return app.dependency_overrides.get(get_index, get_index)().counts(), None
    except Unavailable as exc:
        return {}, str(exc)


@app.get("/v1/health")
def health(provider=Depends(get_provider), designer=Depends(get_designer)):
    counts, error = index_status()
    available = provider.available()
    return dict(service="ok", model=settings.model, provider=settings.provider, model_available=available,
                source=settings.source, counts=counts, index_error=error,
                floorplan_model=(settings.data / "dfp" / "floorplan.onnx").exists(),
                designer_available=designer.available(),
                ready=available and bool(counts.get(settings.source)))


@app.get("/v1/health/model")
def model_health(provider=Depends(get_provider)):
    started = time.perf_counter()
    available = provider.available()
    return dict(provider=settings.provider, model=settings.model, available=available,
                checked_ms=round((time.perf_counter() - started) * 1000),
                detail=None if available else "Add GEMINI_API_KEY to .env." if settings.provider == "gemini" else "Start the local Qwen server or check AULA_BASE_URL and AULA_MODEL.")


def require_catalog(index: Index, source: Store) -> int:
    count = index.counts().get(source, 0)
    if not count:
        raise Unavailable(f"No {source} catalogue is indexed. Import an authorized snapshot first.")
    return count


@app.get("/v1/catalog", response_model=list[Product])
def catalog(q: Annotated[str, Query(min_length=1, max_length=500)], category: Category | None = None,
            max_price: Annotated[int | None, Query(gt=0)] = None,
            limit: Annotated[int, Query(ge=1, le=50)] = 10, source: Store | None = None, index: Index = Depends(get_index)):
    """Semantic search over the configured marketplace source."""
    source = source or settings.source
    require_catalog(index, source)
    hits = index.search(q, "catalog", limit, source=source, category=category, max_price=max_price)
    items = []
    for doc, _ in hits:
        product = Product.model_validate(doc.metadata)
        if product.available is not False and (max_price is None or product.price_kzt <= max_price):
            items.append(product)
            if len(items) == limit:
                break
    return items


@app.get("/v1/products/{product_id}", response_model=Product)
def product(product_id: Annotated[str, Path(max_length=200, pattern=r"^[a-z_]+:.+$")],
            index: Index = Depends(get_index)):
    """Exact lookup by stable ID, e.g. to refresh a product saved in a project."""
    source, external = product_id.split(":", 1)
    if source not in Store.__args__:
        raise HTTPException(404, "Unknown store.")
    doc = index.get("catalog", [(source, external)]).get((source, external))
    if not doc:
        raise HTTPException(404, "Product is not in the indexed catalogue.")
    return Product.model_validate(doc.metadata)


@app.post("/v1/recommendations", response_model=Response)
def suggestions(body: Request, index: Index = Depends(get_index), provider=Depends(get_provider),
                designer=Depends(get_designer)):
    return recommend(body, index, provider, settings.model_copy(update={"source": body.source or settings.source}),
                     designer)


@app.post("/v1/layout", response_model=LayoutResponse)
def layout(body: LayoutRequest, index: Index = Depends(get_index), provider=Depends(get_provider)):
    """Arrange all pieces. Only a nonempty instruction invokes Qwen."""
    keys = [tuple(i.split(":", 1)) if ":" in i else (i, "") for i in body.product_ids]
    docs = index.get("catalog", keys) if keys else {}
    response = LayoutResponse(status="empty")
    products: list = list(body.pieces)
    for key, given in zip(keys, body.product_ids):
        if key in docs:
            products.append(Product.model_validate(docs[key].metadata))
        else:
            response.unplaced.append(given)
            response.warnings.append(f"{given} is not in the indexed catalogue.")
    preferences = Preferences(wishes=[], open_center=False)
    if body.instructions:
        categories = {p.category for p in products}
        targets = categories | {p.category for p in body.existing}
        found = provider.generate(INTERPRET, dict(request=body.instructions, categories=sorted(targets)), Preferences)
        preferences = found.applicable(categories, targets, body.room)
        if not preferences.wishes and not preferences.open_center:
            raise HTTPException(422, "Choose a piece and location in the room, such as ‘sofa against the back wall’.")
    return solve(body.room, body.existing, products, index, preferences, response)


@app.post("/v1/floorplan", response_model=FloorPlanAnalysis)
def floorplan(body: FloorPlanRequest, segmenter: Segmenter = Depends(get_segmenter),
              reader: Reader | None = Depends(get_reader)):
    """Recognise rooms, doors and windows in a plan image with the DeepFloorplan CNN.

    Sizes come from printed room sizes (OCR) when found, else doorways or room areas, and must be
    confirmed by the user. The image is not stored.
    """
    try:
        image = decode(body.image)
    except ValueError as exc:
        raise HTTPException(422, str(exc)) from None
    return analyze(image, segmenter, reader)


@app.post("/v1/apartment", response_model=Apartment)
def apartment(body: FloorPlanRequest, segmenter: Segmenter = Depends(get_segmenter),
              reader: Reader | None = Depends(get_reader)):
    """Rebuild a whole flat from a plan image: walls, doors, windows and named rooms in metres.

    The scale comes from printed room sizes when they match the walls. The image is not stored.
    """
    try:
        image = decode(body.image)
    except ValueError as exc:
        raise HTTPException(422, str(exc)) from None
    return reconstruct(image, segmenter, reader)


@app.post("/v1/plan", response_model=PlanResponse)
def floor_plan(body: PlanRequest, index: Index = Depends(get_index), provider=Depends(get_provider)):
    """Furnish a confirmed image region with the planner's supplied demo catalogue."""
    options = {p.id: p for p in body.options}
    selection = provider.generate(SELECT, body.model_dump(), Selection)
    response = PlanResponse(status="empty", style=body.style or selection.style)
    remaining = body.budget
    products = []
    for key in selection.choices:
        item = options.get(key)
        if not item:
            response.warnings.append("An unknown sample was omitted.")
        elif item.price_kzt > remaining:
            response.warnings.append(f"{item.name} exceeds the remaining budget.")
        else:
            products.append(item)
            remaining -= item.price_kzt
    categories = {p.category for p in products}
    return solve(body.room, [], products, index, selection.applicable(categories, categories, body.room), response)


def solve(room, existing, products, index: Index, preferences: Preferences, response: LayoutResponse):
    query = " ".join(p.category.replace("_", " ") for p in products) or "room layout"
    examples = [doc for doc, _ in index.search(query, "spatial", settings.top_k)] if products else []
    response.references = [reference(doc, snippet=True) for doc in examples]
    ordered = sorted(products, key=lambda p: (order(p.category), -p.width * p.depth))
    placed = []
    for item, spot in solve_set(room, existing, list(preferred_order(ordered, preferences)), examples, preferences):
        if spot:
            response.placements.append(spot)
            placed.append(as_placed(item, spot))
        else:
            response.unplaced.append(item.id)
    if placed and not verify(room, existing, placed).ok:
        raise Unavailable("Layout failed its final validation. Nothing was placed.")
    response.warnings.extend(missed_walls(room, placed, preferences))
    response.status = "empty" if not placed else "partial" if response.unplaced else "validated_set"
    return response

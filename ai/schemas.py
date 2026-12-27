from datetime import datetime
from typing import Literal, Annotated
from urllib.parse import urlsplit

from pydantic import BaseModel, ConfigDict, Field, field_validator, model_validator

Category = Literal["sofa","armchair","coffee_table","desk","bookshelf","bed","tv_stand","wardrobe","office_chair","nightstand"]
Store = Literal["market_kz","mebel_kz","lifedeco_kz"]
Collection = Literal["design","spatial","dialogue","catalog"]
Style = Literal["modern","classic","loft","minimalist","scandinavian"]
Rotation = Literal[0,90,180,270]
Language = Literal["en","ru","kk"]
Short = Annotated[str, Field(min_length=1,max_length=100)]
Dimension = Annotated[float,Field(ge=0.1,le=5)]
Money = Annotated[int, Field(gt=0,le=10**12,strict=True)]


class Schema(BaseModel):
    model_config = ConfigDict(extra="forbid",allow_inf_nan=False,str_strip_whitespace=True)


class Document(Schema):
    collection: Collection
    source: Short
    source_id: str = Field(min_length=1,max_length=300)
    text: str = Field(min_length=1,max_length=4000)
    metadata: dict = Field(default_factory=dict)


class Size(Schema):
    width: Dimension
    depth: Dimension
    height: Dimension


class Product(Size):
    id: str
    source: Store
    external_id: Short
    category: Category
    subcategory: str | None = None
    name: str = Field(min_length=1,max_length=300)
    price_kzt: Money
    material: str | None = None
    color: str | None = None
    style: str | None = None
    description: str | None = None
    url: str
    image_url: str | None = None
    available: bool | None = None
    collected_at: datetime

    @model_validator(mode="after")
    def provenance(self):
        if self.id != f"{self.source}:{self.external_id}":
            raise ValueError("unstable_id")
        expected = self.source.replace("_",".")
        link = urlsplit(self.url)
        if link.scheme != "https" or link.hostname not in (expected,"www."+expected) or link.username or "\\" in self.url:
            raise ValueError("wrong_store_url")
        if self.image_url and (urlsplit(self.image_url).scheme != "https" or not urlsplit(self.image_url).hostname):
            raise ValueError("invalid_image_url")
        if self.collected_at.tzinfo is None:
            raise ValueError("missing_timezone")
        return self


class Opening(Schema):
    """A door: its centre from the left or back end of a wall, and its width."""
    wall: Literal["back","front","left","right"]
    offset: float = Field(ge=0)
    width: float = Field(default=.9,gt=.4,le=2)


class Window(Opening):
    """The clearance strip in front of a window must stay free of anything taller than the sill."""
    clearance: float = Field(gt=0,le=5)
    width: float = Field(gt=0,le=50)
    sill: float = Field(default=0,ge=0,le=3)


class Passage(Opening):
    width: float = Field(gt=0, le=50)


class Doorway(Schema):
    offset: float = Field(ge=0)
    width: float = Field(gt=0, le=50)


class Partition(Schema):
    """A wall inside the room. at is its middle line across, the rest is measured along it."""
    along: Literal["x", "z"]
    at: float = Field(ge=0)
    from_: float = Field(alias="from", ge=0)
    to: float = Field(gt=0)
    doors: list[Doorway] = Field(default_factory=list, max_length=8)


class Room(Schema):
    width: float = Field(ge=1,le=50)
    length: float = Field(ge=1,le=50)
    height: float = Field(ge=1,le=50)
    doors: list[Opening] = Field(default_factory=list,max_length=12)
    windows: list[Window] = Field(default_factory=list,max_length=12)
    open: list[Passage] = Field(default_factory=list, max_length=32)
    walls: list[Partition] = Field(default_factory=list, max_length=16)

    @model_validator(mode="after")
    def check_openings(self):
        for part in self.doors + self.windows + self.open:
            length = self.width if part.wall in ("front","back") else self.length
            if not part.width/2 - 1e-6 <= part.offset <= length-part.width/2 + 1e-6:
                raise ValueError("Opening extends beyond its wall")
        for wall in self.walls:
            length, across = (self.width, self.length) if wall.along == "x" else (self.length, self.width)
            if not (wall.from_ < wall.to <= length + 1e-6 and wall.at <= across):
                raise ValueError("Interior wall extends beyond the room")
        return self


class Placed(Size):
    item_id: str = Field(min_length=1,max_length=120)
    x: float
    z: float
    rotation: Rotation
    price_kzt: Money
    category: Category


class Request(Schema):
    source: Store | None = None
    query: str = Field(min_length=1,max_length=1000)
    room: Room
    budget: Money
    category: Literal["Sofas","Chairs","Tables","Storage","Beds"] | None = None
    style: Style | None = None
    existing: list[Placed] = Field(default_factory=list,max_length=50)
    previous_query: str | None = Field(None,max_length=1000)

    @field_validator("query")
    @classmethod
    def meaningful(cls,value):
        if not any(c.isalpha() for c in value):
            raise ValueError("Describe the furniture you need")
        return value


class Need(Schema):
    category: Category
    quantity: int = Field(ge=1,le=6)
    colors: list[Short] = Field(max_length=5)
    materials: list[Short] = Field(max_length=5)
    style: Style | None


class Extracted(Schema):
    """What Qwen may propose. Language and all hard limits are decided in code."""
    room_type: str | None
    width_m: float | None = Field(gt=0)
    length_m: float | None = Field(gt=0)
    height_m: float | None = Field(gt=0)
    budget_kzt: Money | None
    needs: list[Need] = Field(max_length=6)
    spatial: list[Short] = Field(max_length=8)
    existing_furniture: list[Short] = Field(max_length=12)
    constraints: list[Short] = Field(max_length=8)
    missing: list[Literal["category","quantity","room","budget","other"]] = Field(max_length=5)


class Intent(Extracted):
    language: Language
    avoid: list[Short] = Field(default_factory=list, max_length=20)  # colours, materials and styles the shopper ruled out


class Reference(Schema):
    source: str
    source_id: str
    collection: Collection
    kind: str | None = None
    snippet: str | None = Field(None,max_length=240)


class Placement(Size):
    item_id: str
    x: float
    z: float
    rotation: Rotation
    relationships: list[str] = Field(default_factory=list)
    validation: Literal["validated"] = "validated"


class Result(Schema):
    product: Product
    reasons: list[str]
    placement: Placement
    reference: Reference


class Response(Schema):
    """individual: each result fits the current room on its own.
    validated_set: all results were placed together and passed every hard check."""
    source: Store
    intent: Intent
    budget_kzt: int  # spending cap for this request: an amount it states, else the planner budget
    remaining_kzt: int  # what new pieces may cost: min(cap, planner budget - placed furniture)
    status: Literal["clarify","empty","individual","validated_set"]
    question: str | None = None
    advice: str | None = None
    warnings: list[str] = Field(default_factory=list)
    results: list[Result] = Field(default_factory=list)
    references: list[Reference] = Field(default_factory=list)


class Piece(Size):
    """A piece to arrange by its size and kind alone, e.g. a demo sample that no catalogue lists."""
    id: str = Field(min_length=1,max_length=120)
    category: Category


class LayoutRequest(Schema):
    room: Room
    instructions: str | None = Field(default=None, min_length=1, max_length=1000)
    existing: list[Placed] = Field(default_factory=list,max_length=50)
    product_ids: list[str] = Field(default_factory=list,max_length=12)
    pieces: list[Piece] = Field(default_factory=list,max_length=30)

    @model_validator(mode="after")
    def check_items(self):
        ids = self.product_ids + [p.id for p in self.pieces]
        if not ids:
            raise ValueError("Name at least one product or piece to place")
        if len(set(ids)) != len(ids):
            raise ValueError("Each product or piece may appear once")
        return self


class LayoutResponse(Schema):
    status: Literal["validated_set","partial","empty"]
    placements: list[Placement] = Field(default_factory=list)
    unplaced: list[str] = Field(default_factory=list)
    warnings: list[str] = Field(default_factory=list)
    references: list[Reference] = Field(default_factory=list)


class Sample(Piece):
    name: Short
    finish: Short
    price_kzt: Money
    styles: list[Style] = Field(max_length=5)


class PlanRequest(Schema):
    room: Room
    instructions: str = Field(min_length=1, max_length=1000)
    options: list[Sample] = Field(min_length=1, max_length=30)
    budget: Money
    style: Style | None = None


class PlanResponse(LayoutResponse):
    style: Style | None = None


class FloorPlanRequest(Schema):
    # Base64 PNG, JPEG or WebP, optionally as a data URL. About 15 MB decoded at most.
    image: str = Field(min_length=16, max_length=21_000_000)


class PlanScale(Schema):
    metres_per_pixel: float | None = Field(default=None, gt=0)
    # printed: sizes, areas or dimension lines read from the plan by OCR; learned: the network's estimate.
    # Without our network: doors, from interior doorway widths; typical, from usual room areas.
    source: Literal["printed", "learned", "doors", "typical", "none"] = "none"
    labels_used: int = Field(default=0, ge=0)
    doors_used: int = Field(ge=0)
    confidence: Literal["none", "low", "medium", "high"]
    basis: str


class PlanOpening(Schema):
    """centre and span are fractions of the wall, measured from the left or back end."""
    kind: Literal["door", "window"]
    wall: Literal["back", "left", "front", "right"]
    centre: float = Field(ge=0, le=1)
    span: float = Field(gt=0, le=1)
    guessed: bool = True


class PlanRoom(Schema):
    """Largest rectangle of free floor inside one recognised room, in image pixels."""
    id: str
    type: Literal["closet", "bathroom", "living", "bedroom", "hall", "balcony", "kitchen", "room"]
    x: float
    y: float
    width: float = Field(gt=0)
    height: float = Field(gt=0)
    rectangular: bool
    width_m: float | None = None
    length_m: float | None = None
    # The size above was printed on the plan inside this room, not derived from a scale.
    printed: bool = False
    openings: list[PlanOpening] = Field(default_factory=list)


class FloorPlanAnalysis(Schema):
    model: str
    image_width: int
    image_height: int
    scale: PlanScale
    rooms: list[PlanRoom] = Field(default_factory=list)
    warnings: list[str] = Field(default_factory=list)


class Rect(Schema):
    """Axis-aligned footprint in metres: x to the right, z down the plan."""
    x0: float
    z0: float
    x1: float
    z1: float


class ApartmentOpening(Rect):
    kind: Literal["door", "window"]


class RoomSpan(Schema):
    """A stretch of one room wall: centre offset from the left or back end, and width, in metres."""
    wall: Literal["back", "left", "front", "right"]
    offset: float = Field(ge=0)
    width: float = Field(gt=0)


class ApartmentRoom(Schema):
    id: str
    name: str = Field(max_length=100)
    x: float
    z: float
    width: float = Field(gt=0)
    length: float = Field(gt=0)
    # The size was printed on the plan and placed as given; otherwise it is measured from the walls.
    printed: bool = False
    note: str | None = None
    doors: list[RoomSpan] = Field(default_factory=list)
    windows: list[RoomSpan] = Field(default_factory=list)
    # Edges with no wall, such as dashed open-plan boundaries.
    open: list[RoomSpan] = Field(default_factory=list)


class Apartment(Schema):
    model: str
    scale: PlanScale
    width: float = 0
    length: float = 0
    height: float = 2.7
    # Where the apartment's origin lies in the image sent, for overlays.
    image: dict | None = None
    walls: list[Rect] = Field(default_factory=list)
    openings: list[ApartmentOpening] = Field(default_factory=list)
    rooms: list[ApartmentRoom] = Field(default_factory=list)
    warnings: list[str] = Field(default_factory=list)

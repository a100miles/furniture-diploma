"""Translate user preferences to soft layout scores. Only the solver produces coordinates."""
import math
from typing import Literal

from pydantic import Field

from backend.app.geometry import Rect
from backend.app.layout import Placed as Anchor, front_dir
from backend.app.models import Placement
from .schemas import Category, Room, Schema, Style


class Wish(Schema):
    category: Category
    location: Literal["left_wall", "right_wall", "back_wall", "front_wall", "center", "corner",
                      "near_window", "away_from_door", "any"]
    relation: Literal["near", "beside", "facing", "opposite", "in_front_of", "away_from", "none"]
    target: Category | None


class Preferences(Schema):
    wishes: list[Wish] = Field(max_length=12)
    open_center: bool

    def applicable(self, subjects: set[str], targets: set[str], room: Room) -> "Preferences":
        """Ignore filler entries and relationships to pieces or openings that are absent."""
        valid = []
        for wish in self.wishes:
            if wish.category not in subjects:
                continue
            location = wish.location
            if (location == "near_window" and not room.windows) or (location == "away_from_door" and not room.doors):
                location = "any"
            relation = wish.relation if wish.target in targets else "none"
            if location != "any" or relation != "none":
                valid.append(wish.model_copy(update={"location": location, "relation": relation}))
        # “Sofa on the left opposite the TV” and “TV opposite the sofa on
        # the left” should anchor the same piece. Score symmetric relations
        # when the second piece is placed so the wall need not be sacrificed.
        fixed = {w.category for w in valid if w.location.endswith("_wall")}
        ordered = []
        for wish in valid:
            if (wish.category in fixed and wish.target in subjects - fixed
                    and wish.relation in ("opposite", "near", "away_from")):
                if wish.location != "any":
                    ordered.append(wish.model_copy(update={"relation": "none", "target": None}))
                wish = Wish(category=wish.target, location="any", relation=wish.relation, target=wish.category)
            if wish not in ordered:
                ordered.append(wish)
        return Preferences(wishes=ordered, open_center=self.open_center)


class Selection(Preferences):
    choices: list[str] = Field(max_length=12)
    style: Style | None


INTERPRET = """Read the user's furniture arrangement request (English, Russian or Kazakh).
Extract only explicit spatial preferences for the available categories. Use location 'any' when
no area is specified. For a relation between pieces, target is the other category.
Otherwise use relation 'none' and target null. 'Near the window' is location near_window.
'Against the far wall' means back_wall. Use open_center only if requested. Omit unmentioned pieces.
Use front_wall ONLY when the user explicitly says the front wall. "In front of another piece"
means location any and relation in_front_of, regardless of which wall the other piece is on.
Example: sofa along right wall, armchair facing sofa, coffee table in front of sofa =>
{"wishes":[{"category":"sofa","location":"right_wall","relation":"none","target":null},
{"category":"armchair","location":"any","relation":"facing","target":"sofa"},
{"category":"coffee_table","location":"any","relation":"in_front_of","target":"sofa"}],"open_center":false}.
Do not provide coordinates."""

SELECT = INTERPRET + """
Also recommend furniture for this measured room from the supplied demo options.
For choices use ONLY the exact id strings from options, in priority order. Repeat an id only
when several copies are needed. Respect the requested uses, style, available space and total
budget. If specific pieces are requested select those. For a general room purpose select a
small complementary set. Return the requested style or null."""


def preferred_order(products, preferences: Preferences):
    """Place the target of a relation first, preserving solver order where possible."""
    pending = list(products)
    while pending:
        remaining = {p.category for p in pending}
        waiting = {w.category for w in preferences.wishes if w.target in remaining and w.relation != "none"}
        index = next((i for i, p in enumerate(pending) if p.category not in waiting), 0)
        yield pending.pop(index)


def preference_score(preferences: Preferences, category: str, room: Room, spot: Placement,
                     rect: Rect, placed: list[Anchor]) -> float:
    """Penalties in metres, with a facing bonus. Called only for legal candidates."""
    cx, cz = room.width / 2, room.length / 2
    center = math.hypot(spot.x - cx, spot.z - cz)
    score = 0.
    if preferences.open_center:
        score -= 12 * max(0., min(cx, cz) * .65 - distance(rect, cx, cz))
    for wish in preferences.wishes:
        if wish.category != category:
            continue
        walls = {"left_wall": (rect.x0, 90), "right_wall": (room.width - rect.x1, 270),
                 "back_wall": (rect.z0, 0), "front_wall": (room.length - rect.z1, 180)}
        location = wish.location
        if location in walls:
            gap, rotation = walls[location]
            score -= 16 * gap + (0 if spot.rotation == rotation else 4)
        elif location == "center":
            score -= 16 * center
        elif location == "corner":
            score -= 12 * (min(rect.x0, room.width - rect.x1) + min(rect.z0, room.length - rect.z1))
        elif location in ("near_window", "away_from_door"):
            openings = room.windows if location == "near_window" else room.doors
            if openings:
                points = [dict(back=(o.offset, 0), front=(o.offset, room.length),
                               left=(0, o.offset), right=(room.width, o.offset))[o.wall] for o in openings]
                gap = min(math.hypot(spot.x - x, spot.z - z) for x, z in points)
                score += (-10 if location == "near_window" else 6) * gap
        if not wish.target or wish.relation == "none":
            continue
        target = next((a for a in placed if a.item.category == wish.target), None)
        if not target:
            continue
        dx, dz = target.placement.x - spot.x, target.placement.z - spot.z
        length = math.hypot(dx, dz) or 1
        fx, fz = front_dir(spot.rotation)
        tx, tz = front_dir(target.placement.rotation)
        facing = (dx * fx + dz * fz) / length
        along = -(dx * tx + dz * tz)
        across = abs(dx * tz - dz * tx)
        if wish.relation == "facing":
            score += 16 * facing
        elif wish.relation == "opposite":
            score += 12 * (facing + along / length) - 5 * across + min(length, 3)
        elif wish.relation == "in_front_of":
            score += 15 * along / length - 4 * across - max(0., length - 1.5)
        elif wish.relation == "beside":
            score -= 10 * abs(along) + 5 * length
        elif wish.relation == "near":
            score -= 6 * length
        elif wish.relation == "away_from":
            score += 6 * length
    return score


def distance(rect: Rect, x: float, z: float) -> float:
    return math.hypot(max(rect.x0 - x, 0, x - rect.x1), max(rect.z0 - z, 0, z - rect.z1))

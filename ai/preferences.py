"""What Qwen may read from an arrangement request. The Go solver turns it into positions."""
from typing import Literal

from pydantic import Field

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

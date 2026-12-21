"""Research adapters. Preserve scene coordinates as evidence only."""
import json
import math
from collections import Counter
from pathlib import Path

import numpy as np

from .schemas import Document, Schema, Size, Short

RELATIONS = ("above","left of","in front of","closely left of","closely in front of",
             "below","right of","behind","closely right of","closely behind")


class AssetMapping(Schema):
    """A team-reviewed link. A similar category alone never establishes a match."""
    model_id: Short
    product_id: str
    measured_size_m: Size
    license_reference: Short


def future(row):
    category = row["category"]
    if not category:
        raise ValueError("missing_category")
    attrs = {k:row.get(k) for k in ("super-category","category","style","theme","material")}
    return Document(source="future",source_id=row["model_id"],collection="design",
                    text="Furniture metadata: "+", ".join(str(v) for v in attrs.values() if v),metadata=attrs)


def front_rooms(path: Path):
    data = json.loads(path.read_text(encoding="utf-8-sig"))
    furniture = {item["uid"]:item for item in data["furniture"] if item.get("valid",True)}
    for room in data["scene"]["room"]:
        objects = []
        for child in room["children"]:
            item = furniture.get(child["ref"])
            if item is None:
                continue
            objects.append(dict(model_id=item["jid"],category=item.get("category") or item.get("title"),
                                position=child["pos"],rotation=child["rot"],scale=child.get("scale")))
        yield dict(scene=path.stem, room_id=room["instanceid"], room_type=room["type"], objects=objects)


def front(row):
    objects = row["objects"]
    if not objects:
        raise ValueError("empty_room")
    for o in objects:
        if len(o["position"])!=3 or len(o["rotation"])!=4 or not all(
            math.isfinite(v) for v in o["position"]+o["rotation"]
        ):
            raise ValueError("invalid_transform")
    names = [o["category"] or o["model_id"] for o in objects]
    pairs = []
    for i, obj in enumerate(objects):
        if len(objects)<2:
            break
        j = min((k for k in range(len(objects)) if k!=i),
                key=lambda k:math.dist(obj["position"][::2],objects[k]["position"][::2]))
        pairs.append([i,"nearest centre",j])
    text = f"Observed {row['room_type']} arrangement: "+", ".join(names)
    for i,rel,j in pairs[:10]:
        text += f". {names[i]} {rel}: {names[j]}"
    return Document(source="front",source_id=f"{row['scene']}:{row['room_id']}",collection="spatial",
                    text=text[:3000],metadata={**row,"relations":pairs,"kind":"observed"})


# InstructScene (3D-FRONT) labels -> aula categories. Lamps, stools, chairs and
# other labels without a planner category stay out of aggregated patterns.
CANONICAL = {
    "multi_seat_sofa": "sofa", "loveseat_sofa": "sofa", "l_shaped_sofa": "sofa", "chaise_longue_sofa": "sofa",
    "lazy_sofa": "sofa", "sofa": "sofa", "armchair": "armchair", "lounge_chair": "armchair",
    "chinese_chair": "armchair", "double_bed": "bed", "single_bed": "bed", "kids_bed": "bed",
    "bookshelf": "bookshelf", "shelf": "bookshelf", "coffee_table": "coffee_table", "tv_stand": "tv_stand",
    "wardrobe": "wardrobe", "nightstand": "nightstand", "desk": "desk", "dining_table": "dining_table",
    "dining_chair": "dining_chair", "cabinet": "cabinet", "console_table": "console_table",
    "dressing_table": "dressing_table", "corner_side_table": "side_table", "round_end_table": "side_table",
}
ROOMS = {"bedroom": "bedroom", "livingroom": "living room", "diningroom": "dining room"}


def labels_for(folder: Path) -> list[str]:
    stats = next((p/"dataset_stats.txt" for p in (folder,folder.parent) if (p/"dataset_stats.txt").exists()),None)
    if not stats:
        raise ValueError("missing_dataset_stats")
    return json.loads(stats.read_text(encoding="utf8"))["class_labels"]


def scene_objects(folder: Path, labels: list[str]):
    """(scene_uid, room_type, objects, relations) of one scene. Sizes are half-extents (ATISS layout)."""
    with np.load(folder/"boxes.npz",allow_pickle=False) as boxes:
        scene = str(boxes["scene_uid"])
        room_type = str(boxes["scene_type"])
        classes = [labels[i] for i in boxes["class_labels"].argmax(axis=1)]
        sizes = boxes["sizes"] if "sizes" in boxes.files else np.zeros((len(classes),3))
        objects = [dict(category=c,kind=CANONICAL.get(c),model_id=str(j),position=p.tolist(),
                        angle_rad=float(a[0]),half=[float(v) for v in h])
                   for c,j,p,a,h in zip(classes,boxes["jids"],boxes["translations"],boxes["angles"],sizes,
                                        strict=True)]
    if not all(math.isfinite(v) for o in objects for v in [*o["position"],o["angle_rad"],*o["half"]]):
        raise ValueError("invalid_transform")
    relations = np.load(folder/"relations.npy",allow_pickle=False).tolist()
    for s,p,o in relations:
        if not (0<=s<len(classes) and 0<=p<len(RELATIONS) and 0<=o<len(classes)):
            raise ValueError("invalid_relation")
    return scene, room_type, objects, relations


def scene_folders(root: Path):
    """Scene folders of a fetched corpus: <root>/<room>/<scene>/boxes.npz (see ai.fetch_instructscene)."""
    for stats in sorted(root.glob("*/dataset_stats.txt")):
        yield from (p for p in sorted(stats.parent.iterdir()) if (p/"boxes.npz").is_file())


def instruct_scene(folder: Path):
    scene, room_type, objects, relations = scene_objects(folder, labels_for(folder))
    for n,(s,p,o) in enumerate(relations):
        relation = RELATIONS[p]
        a, b = (objects[i]["category"].replace("_"," ") for i in (s,o))
        yield dict(scene_id=scene,room_type=room_type,relation_id=n,
                   subject={k:v for k,v in objects[s].items() if k!="kind"},
                   object={k:v for k,v in objects[o].items() if k!="kind"},predicate=relation,indices=[s,o],
                   instruction=f"Place the {a} {relation} the {b}.",kind="derived-template")


def instruct_corpus(root: Path, minimum: int = 10):
    """Furniture pairs counted over every scene: one row per (room, pair of categories).

    InstructScene's directional predicates ("left of", "in front of") are taken
    in the scene's fixed axes, not from the furniture's facing: a coffee table is
    "left of" a sofa about as often as "in front of" it, and "closely" does not
    track distance (beds and flush nightstands are rarely "close"). Rows therefore
    state only how many scenes record a relation between the pair; predicate
    counts are kept as metadata for research. A pair is
    counted once per scene and kept when it occurs in at least `minimum` scenes.
    A scene that fails to parse is reported as a rejected row.
    """
    counts, close, predicates, totals = Counter(), Counter(), {}, Counter()
    for folder in scene_folders(root):
        try:
            _, _, objects, relations = scene_objects(folder, labels_for(folder))
        except (OSError, ValueError, KeyError, IndexError) as exc:
            yield dict(kind="rejected", reason=f"scene: {str(exc)[:80]}")
            continue
        room_type = folder.parent.name  # bedroom, livingroom or diningroom (scene_type splits bedrooms)
        totals[room_type] += 1
        seen: dict[tuple, set] = {}
        for s,p,o in relations:
            a, b = objects[s]["kind"], objects[o]["kind"]
            if a and b and a != b:
                seen.setdefault((room_type, *sorted((a, b))), set()).add(RELATIONS[p])
        for key, names in seen.items():
            counts[key] += 1
            close[key] += any(n.startswith("closely") for n in names)
            predicates.setdefault(key, Counter()).update(names)
    if not totals:
        raise ValueError("no_scenes")
    for key, n in sorted(counts.items()):
        if n >= minimum:
            room_type, a, b = key
            yield dict(kind="aggregated-derived", room_type=room_type, pair=[a, b], scenes=n, close=close[key],
                       total=totals[room_type], predicates=dict(sorted(predicates[key].items())))


def instruction(row):
    if row["kind"]=="rejected":
        raise ValueError(row["reason"])
    if row["kind"]=="aggregated-derived":
        room = ROOMS.get(row["room_type"], row["room_type"])
        a, b = (("an " if v[0] in "aeiou" else "a ")+v.replace("_"," ") for v in row["pair"])
        text = (f"{room} layouts: {row['scenes']} of {row['total']} InstructScene {room}s "
                f"record a spatial relation between {a} and {b}.")
        return Document(source="instruct",collection="spatial",text=text,
                        source_id=f"{row['room_type']}:{row['pair'][0]}:{row['pair'][1]}",
                        metadata={**row,"share":round(row["scenes"]/row["total"],3)})
    pair = [row["subject"]["category"],row["object"]["category"]]
    return Document(source="instruct",source_id=f"{row['scene_id']}:{row['relation_id']}",
                    collection="spatial",text=f"{row['room_type']} example: {row['instruction']}",
                    metadata={**row,"pair":pair})


def dialogue_rows(data):
    for dialog in data["dialogue_data"]:
        previous = None
        for turn in dialog["dialogue"]:
            if dialog.get("domain",turn.get("domain",data.get("domain"))) != "furniture":
                continue
            yield dict(turn=turn,previous=previous,dialogue_idx=dialog["dialogue_idx"],split=data["split"])
            previous = turn.get("transcript")


def dialogue(source,row):
    turn = row["turn"]
    user,answer = turn["transcript"],turn["system_transcript"]
    if not user or not answer:
        raise ValueError("empty_turn")
    if source=="simmc":
        kind = "human-wizard-of-oz"
        acts = turn.get("turn_label")
    else:
        kind = "simulated-human-paraphrased"
        acts = turn.get("transcript_annotated")
    key = f"{row['split']}:{row['dialogue_idx']}:{turn['turn_idx']}"
    return Document(source=source,source_id=key,collection="dialogue",
        text=f"Furniture shopper: {user} Assistant: {answer}",
        metadata=dict(kind=kind,user=user,assistant=answer,previous=row["previous"],acts=acts))

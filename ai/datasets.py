"""Research adapters. Preserve scene coordinates as evidence only."""
import json
import math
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


def instruct_scene(folder: Path):
    stats = next((p/"dataset_stats.txt" for p in (folder,folder.parent) if (p/"dataset_stats.txt").exists()),None)
    if not stats:
        raise ValueError("missing_dataset_stats")
    labels = json.loads(stats.read_text(encoding="utf8"))["class_labels"]
    with np.load(folder/"boxes.npz",allow_pickle=False) as boxes:
        scene = str(boxes["scene_uid"])
        room_type = str(boxes["scene_type"])
        classes = [labels[i] for i in boxes["class_labels"].argmax(axis=1)]
        objects = [dict(category=c,model_id=str(j),position=p.tolist(),angle_rad=float(a[0]))
                   for c,j,p,a in zip(classes,boxes["jids"],boxes["translations"],boxes["angles"],strict=True)]
    for n,(s,p,o) in enumerate(np.load(folder/"relations.npy",allow_pickle=False).tolist()):
        if not (0<=s<len(classes) and 0<=p<len(RELATIONS) and 0<=o<len(classes)):
            raise ValueError("invalid_relation")
        relation = RELATIONS[p]
        yield dict(scene_id=scene,room_type=room_type,relation_id=n,
                   subject=objects[s],object=objects[o],predicate=relation,indices=[s,o],
                   instruction=f"Place the {classes[s].replace('_',' ')} {relation} the {classes[o].replace('_',' ')}.",
                   kind="derived-template")


def instruction(row):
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

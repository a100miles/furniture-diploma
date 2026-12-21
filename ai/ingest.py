"""One atomic, bounded snapshot per source. Run with python -m ai.ingest."""
import argparse
import csv
import json
from collections import Counter
from pathlib import Path

from pydantic import ValidationError
from pipeline.catalog_pipeline.normalize import Rejected
from .catalog import product_document
from .config import Settings
from .datasets import dialogue_rows,dialogue,front_rooms,front,future,instruct_corpus,instruct_scene,instruction
from .index import E5, Index
from .schemas import Document

SOURCES = ("design","front","future","instruct","simmc","simmc2","market_kz","mebel_kz")


def rows(source,path):
    if source=="front":
        yield from front_rooms(path)
    elif source=="instruct" and path.is_dir():
        # One scene folder (relations kept one by one) or a fetched corpus (aggregated patterns).
        yield from instruct_scene(path) if (path/"boxes.npz").is_file() else instruct_corpus(path)
    else:
        with path.open(encoding="utf-8-sig",newline="") as f:
            if path.suffix.lower()==".csv":
                yield from csv.DictReader(f)
            elif path.suffix.lower()==".jsonl":
                for line in f:
                    if line.strip():
                        try:
                            yield json.loads(line)
                        except json.JSONDecodeError:
                            yield None
            else:
                data = json.load(f)
                if source in ("simmc","simmc2"):
                    yield from dialogue_rows(data)
                elif isinstance(data,list):
                    yield from data
                else:
                    raise ValueError("expected_array")


def convert(source,row):
    if not isinstance(row,dict):
        raise ValueError("invalid_record")
    if source in ("market_kz","mebel_kz"):
        return product_document(source,row)
    if source in ("simmc","simmc2"):
        return dialogue(source,row)
    if source=="front":
        return front(row)
    if source=="future":
        return future(row)
    if source=="instruct":
        return instruction(row)
    return Document(source="design",collection="design",source_id=row["id"],text=row["text"],
                    metadata={"kind":"project-guidance","reference":row["reference"]})


def prepare(source,path,limit):
    docs = {}
    rejected,missing = Counter(),Counter()
    try:
        for row in rows(source,path):
            try:
                doc = convert(source,row)
                if doc.source_id in docs:
                    raise ValueError("duplicate_id")
                docs[doc.source_id] = doc
                missing.update(k for k,v in doc.metadata.items() if v is None)
            except ValidationError as exc:
                err=exc.errors()[0]
                rejected[f"{err['loc']}:{err['type']}"]+=1
            except (KeyError,Rejected,ValueError,TypeError,AttributeError,IndexError) as exc:
                rejected[str(exc)[:100]]+=1
            if len(docs)>=limit:
                break
    except (OSError,ValueError,TypeError,KeyError,IndexError) as exc:
        # Never replace a previous snapshot after a file-level read failure.
        rejected[f"file: {str(exc)[:120]}"]+=1
        docs.clear()
    return list(docs.values()),dict(source=source,accepted=len(docs),missing=missing,rejected=rejected)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source",choices=SOURCES)
    parser.add_argument("path",type=Path)
    parser.add_argument("--limit",type=int,default=100)
    args=parser.parse_args()
    if args.limit<1:
        parser.error("limit must be positive")
    cfg=Settings.load()
    docs,report=prepare(args.source,args.path,args.limit)
    print(json.dumps(report,ensure_ascii=False),flush=True)
    if not docs:
        raise SystemExit("No valid records. Previous snapshot retained.")
    Index(cfg.data/"aula.sqlite",E5(cfg.data)).replace(args.source,docs)


if __name__=="__main__":
    main()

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
from .datasets import dialogue_rows,dialogue,pattern,procthor_corpus
from .index import E5, Index
from .schemas import Document

SOURCES = ("design","procthor","simmc","simmc2","market_kz","mebel_kz","lifedeco_kz")


def rows(source,path):
    if source=="procthor":
        yield from procthor_corpus(path)  # a folder written by ai.fetch_procthor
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
    if source in ("market_kz","mebel_kz","lifedeco_kz"):
        return product_document(source,row)
    if source in ("simmc","simmc2"):
        return dialogue(source,row)
    if source=="procthor":
        return pattern(row)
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
    parser.add_argument("source",help=f"one of {', '.join(SOURCES)}; with --drop, any source name")
    parser.add_argument("path",type=Path,nargs="?")
    parser.add_argument("--limit",type=int,default=100)
    parser.add_argument("--drop",action="store_true",help="remove this source from the index")
    args=parser.parse_args()
    cfg=Settings.load()
    if args.drop:
        removed=Index(cfg.data/"aula.sqlite",E5(cfg.data)).drop(args.source)
        print(json.dumps(dict(source=args.source,removed=removed)))
        return
    if args.source not in SOURCES or args.path is None:
        parser.error(f"source must be one of {', '.join(SOURCES)}, followed by a path")
    if args.limit<1:
        parser.error("limit must be positive")
    docs,report=prepare(args.source,args.path,args.limit)
    print(json.dumps(report,ensure_ascii=False),flush=True)
    if not docs:
        raise SystemExit("No valid records. Previous snapshot retained.")
    Index(cfg.data/"aula.sqlite",E5(cfg.data)).replace(args.source,docs)


if __name__=="__main__":
    main()

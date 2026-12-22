"""Small exact cosine index. Replace Index with pgvector at the service boundary."""
import json
import sqlite3
from contextlib import closing
from pathlib import Path
from typing import Protocol

import numpy as np
from .schemas import Document, Collection


class Unavailable(Exception):
    """An actionable error safe to display to a planner user."""


class Encoder(Protocol):
    name: str
    def encode(self, texts: list[str], *, query: bool) -> np.ndarray: ...


class E5:
    name = "intfloat/multilingual-e5-small@614241f622f53c4eeff9890bdc4f31cfecc418b3"

    def __init__(self, directory: Path):
        import onnxruntime as ort
        from tokenizers import Tokenizer

        try:
            self.tokenizer = Tokenizer.from_file(str(directory/"tokenizer.json"))
            self.tokenizer.enable_truncation(max_length=256)
            self.tokenizer.enable_padding(pad_id=1,pad_token="<pad>")
            opts = ort.SessionOptions()
            opts.intra_op_num_threads = 4
            self.session = ort.InferenceSession(str(directory/"model.onnx"),opts,providers=["CPUExecutionProvider"])
        except Exception as exc:
            raise Unavailable("Cannot load E5. Check model.onnx and tokenizer.json.") from exc

    def encode(self, texts, *, query):
        prefix = "query: " if query else "passage: "
        try:
            tokens = self.tokenizer.encode_batch([prefix+t for t in texts])
            ids = np.asarray([t.ids for t in tokens],dtype=np.int64)
            mask = np.asarray([t.attention_mask for t in tokens],dtype=np.int64)
            output = self.session.run(None,dict(input_ids=ids, attention_mask=mask,token_type_ids=np.zeros_like(ids)))[0]
            pooled = (output * mask[:,:,None]).sum(axis=1) / mask.sum(axis=1,keepdims=True)
            return (pooled / np.linalg.norm(pooled,axis=1,keepdims=True)).astype("float32")
        except Exception as exc:
            raise Unavailable("E5 encoding failed. Check the embedding files.") from exc


class Index:
    def __init__(self, path: Path, encoder: Encoder):
        self.path = path
        self.encoder = encoder

    def drop(self, source: str) -> int:
        """Remove every document of a source no longer used. Returns how many were removed."""
        if not self.path.exists():
            return 0
        with closing(sqlite3.connect(self.path)) as db, db:
            try:
                return db.execute("DELETE FROM docs WHERE source=?", (source,)).rowcount
            except sqlite3.OperationalError:
                return 0

    def replace(self, source: str, docs: list[Document]):
        if not docs or any(d.source != source for d in docs):
            raise ValueError("Expected a non-empty snapshot for one source")
        rows = []
        for start in range(0,len(docs),16):
            batch = docs[start:start+16]
            vectors = self.encoder.encode([d.text for d in batch],query=False)
            for d,v in zip(batch,vectors,strict=True):
                rows.append((source,d.source_id,d.collection,d.text,json.dumps(d.metadata,ensure_ascii=False),
                             v.astype("float32").tobytes(), self.encoder.name))
        self.path.parent.mkdir(parents=True,exist_ok=True)
        with closing(sqlite3.connect(self.path)) as db, db:
            db.execute("""CREATE TABLE IF NOT EXISTS docs(
              source TEXT, source_id TEXT, collection TEXT, text TEXT, metadata TEXT,
              vector BLOB, encoder TEXT, PRIMARY KEY(source,source_id))""")
            db.execute("DELETE FROM docs WHERE source=?",(source,))
            db.executemany("INSERT INTO docs VALUES(?,?,?,?,?,?,?)",rows)

    def _read(self, sql, params):
        if not self.path.is_file():
            raise Unavailable("Index missing. Import knowledge and a catalogue first.")
        try:
            with closing(sqlite3.connect(self.path)) as db:
                return db.execute(sql,params).fetchall()
        except sqlite3.Error as exc:
            raise Unavailable("Cannot read index. Check the database and rebuild it.") from exc

    def has_snapshot(self, source: str) -> bool:
        """Also detect snapshots made with an older encoder before seeding a new store."""
        return self.path.is_file() and bool(self._read("SELECT 1 FROM docs WHERE source=? LIMIT 1", (source,)))

    def counts(self):
        return dict(self._read("SELECT source,count(*) FROM docs WHERE encoder=? GROUP BY source",(self.encoder.name,)))

    def get(self, collection: Collection, keys: list[tuple[str, str]]) -> dict[tuple[str, str], Document]:
        """Exact lookup by (source, source_id). Missing keys are simply absent."""
        found = {}
        for source, key in dict.fromkeys(keys):
            for origin, source_id, text, raw in self._read(
                "SELECT source,source_id,text,metadata FROM docs WHERE encoder=? AND collection=? AND source=? AND source_id=?",
                (self.encoder.name, collection, source, key),
            ):
                found[(origin, source_id)] = Document(collection=collection, source=origin, source_id=source_id,
                                                      text=text, metadata=json.loads(raw))
        return found

    def search(self, query: str, collection: Collection, k: int, *, source=None, category=None, max_price=None):
        sql = "SELECT source,source_id,text,metadata,vector FROM docs WHERE encoder=? AND collection=?"
        args = [self.encoder.name, collection]
        if source:
            sql += " AND source=?"
            args.append(source)
        if category:
            sql += " AND json_extract(metadata,'$.category')=?"
            args.append(category)
        if collection == "catalog":
            # Restrict the vectors before scoring and taking the top k so
            # expensive or sold-out matches never crowd out eligible listings.
            sql += " AND json_extract(metadata,'$.available') IS NOT 0"
            if max_price is not None:
                sql += " AND json_extract(metadata,'$.price_kzt') <= ?"
                args.append(max_price)
        rows = self._read(sql+" ORDER BY source,source_id",args)
        if not rows:
            return []
        vec = self.encoder.encode([query],query=True)[0]
        try:
            matrix = np.stack([np.frombuffer(row[4],dtype=np.float32) for row in rows])
            scores = matrix @ vec
            hits = []
            for i in np.argsort(-scores,kind="stable")[:k]:
                origin, key, text, raw, _ = rows[i]
                hits.append((Document(collection=collection,source=origin,source_id=key,text=text,metadata=json.loads(raw)),float(scores[i])))
            return hits
        except (TypeError,ValueError) as exc:
            raise Unavailable("Invalid vector index. Rebuild the affected source.") from exc

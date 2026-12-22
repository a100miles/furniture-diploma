import pytest

from ai import dev
from ai.config import Settings
from ai.index import Index, Unavailable

from .conftest import HashEncoder, KNOWLEDGE


def test_local_setup_only_seeds_missing_collections(tmp_path, monkeypatch):
    cfg = Settings(data=tmp_path, source="lifedeco_kz")
    monkeypatch.setattr(dev, "E5", lambda directory: HashEncoder())
    monkeypatch.setattr(dev, "SNAPSHOTS", {"design": KNOWLEDGE, "lifedeco_kz": dev.SNAPSHOTS["lifedeco_kz"]})
    index = Index(tmp_path / "aula.sqlite", HashEncoder())

    with pytest.raises(Unavailable, match="Missing lifedeco_kz"):
        dev.check_catalogues(cfg, check_only=True)
    assert not index.path.exists()

    dev.check_catalogues(cfg, check_only=False)
    assert index.has_snapshot("lifedeco_kz") and index.counts()["design"] > 0
    initial = index.path.read_bytes()
    monkeypatch.setattr(dev, "prepare", lambda *args: pytest.fail("An existing collection would be replaced"))
    dev.check_catalogues(cfg, check_only=False)
    dev.check_catalogues(cfg, check_only=True)
    assert index.path.read_bytes() == initial


def test_setup_preserves_snapshots_from_other_encoders(tmp_path, monkeypatch):
    cfg = Settings(data=tmp_path, source="lifedeco_kz")
    monkeypatch.setattr(dev, "E5", lambda directory: HashEncoder())
    monkeypatch.setattr(dev, "SNAPSHOTS", {"lifedeco_kz": dev.SNAPSHOTS["lifedeco_kz"]})
    encoder = HashEncoder()
    encoder.name = "old-encoder"
    prior = Index(tmp_path / "aula.sqlite", encoder)
    prior.replace("lifedeco_kz", dev.prepare("lifedeco_kz", dev.SNAPSHOTS["lifedeco_kz"], 1)[0])
    with pytest.raises(Unavailable, match="Re-index"):
        dev.check_catalogues(cfg, check_only=False)
    assert prior.counts()["lifedeco_kz"] == 1

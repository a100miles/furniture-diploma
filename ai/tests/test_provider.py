import json

import httpx
import pytest

from ai.config import Settings, load_env
from ai.index import Unavailable
from ai.provider import Qwen, connect, extract
from ai.schemas import Extracted

from .conftest import MockProvider, extracted, need, request


class Reply:
    def __init__(self, payload, status=200):
        self.payload, self.status_code = payload, status

    def raise_for_status(self):
        if self.status_code >= 400:
            raise httpx.HTTPStatusError("bad", request=httpx.Request("POST", "http://x"), response=None)

    def json(self):
        return self.payload


def chat(content):
    return Reply({"choices": [{"message": {"content": content}}]})


def test_llama_request_uses_strict_json_schema(monkeypatch):
    sent = {}

    def post(url, json, timeout, trust_env):
        sent.update(url=url, body=json, timeout=timeout)
        return chat(__import__("json").dumps(extracted(needs=[need("sofa")])))

    monkeypatch.setattr(httpx, "post", post)
    result = Qwen(Settings(timeout=12)).generate("task", {"query": "sofa"}, Extracted)
    assert result.needs[0].category == "sofa"
    assert sent["url"].endswith("/v1/chat/completions") and sent["timeout"] == 12
    assert sent["body"]["temperature"] == 0
    assert sent["body"]["response_format"]["json_schema"]["strict"] is True


def test_ollama_request_uses_format_schema(monkeypatch):
    sent = {}

    def post(url, json, timeout, trust_env):
        sent.update(url=url, body=json)
        return Reply({"message": {"content": __import__("json").dumps(extracted())}})

    monkeypatch.setattr(httpx, "post", post)
    Qwen(Settings(provider="ollama", base_url="http://127.0.0.1:11434")).generate("t", {}, Extracted)
    assert sent["url"].endswith("/api/chat") and sent["body"]["format"]["title"] == "Extracted"


@pytest.mark.parametrize("behaviour,message", [
    (httpx.ReadTimeout("slow"), "timed out"),
    (httpx.ConnectError("down"), "inference failed"),
    (chat("not json"), "invalid structured data"),
    (chat(json.dumps({**extracted(), "needs": [{"category": "lamp"}]})), "invalid structured data"),
    (chat(json.dumps({**extracted(), "price_of_sofa": 1})), "invalid structured data"),
    (Reply({}, 500), "inference failed"),
])
def test_inference_errors_become_actionable(monkeypatch, behaviour, message):
    def post(*args, **kwargs):
        if isinstance(behaviour, Exception):
            raise behaviour
        return behaviour

    monkeypatch.setattr(httpx, "post", post)
    with pytest.raises(Unavailable, match=message):
        Qwen(Settings()).generate("t", {}, Extracted)


def test_availability_requires_the_configured_alias(monkeypatch):
    monkeypatch.setattr(httpx, "get", lambda *a, **k: Reply({"data": [{"id": "qwen3-4b-instruct-2507"}]}))
    assert Qwen(Settings()).available()
    assert not Qwen(Settings(model="other")).available()

    def down(*a, **k):
        raise httpx.ConnectError("refused")

    monkeypatch.setattr(httpx, "get", down)
    assert not Qwen(Settings()).available()


def test_extract_decides_language_in_code():
    # Even if a model would call this Kazakh, the response language comes from the script.
    provider = MockProvider(extracted(needs=[need("sofa", colors=["бежевый"])], budget_kzt=550000))
    intent = extract(provider, request("Найди бежевый диван для гостиной до 550 000 тенге"))
    assert intent.language == "ru" and intent.budget_kzt == 550000
    assert provider.calls[0][1] == {"query": "Найди бежевый диван для гостиной до 550 000 тенге",
                                    "previous_query": None}


def test_extract_drops_numbers_the_user_never_wrote():
    provider = MockProvider(extracted(needs=[need("sofa")], budget_kzt=100, width_m=9, length_m=9,
                                      missing=["room", "room"]))
    intent = extract(provider, request("a cosy sofa please"))
    assert (intent.budget_kzt, intent.width_m, intent.length_m) == (None, None, None)
    assert intent.missing == ["room"]


def test_extract_drops_implausible_dimensions():
    provider = MockProvider(extracted(needs=[need("sofa")], width_m=400, length_m=3))
    intent = extract(provider, request("sofa for a 400 by 3 room"))
    assert intent.width_m is None and intent.length_m == 3


def test_unrequested_colours_materials_and_styles_do_not_bias_recommendations():
    provider = MockProvider(extracted(needs=[need("sofa", colors=["black"], materials=["fabric"], style="modern")]))
    intent = extract(provider, request("Нужен диван у правой стены до 450 000 тенге"))
    assert intent.needs[0].model_dump() == need("sofa")
    intent = extract(provider, request("из ткани", previous_query="Нужен чёрный диван в современном стиле"))
    assert intent.needs[0].model_dump() == need("sofa", colors=["black"], materials=["fabric"], style="modern")


def test_gemini_request_keeps_the_key_out_of_the_url(monkeypatch):
    sent = {}

    def post(url, json, headers, timeout):
        sent.update(url=url, body=json, headers=headers)
        text = __import__("json").dumps(extracted(needs=[need("sofa")]))
        return Reply({"candidates": [{"content": {"parts": [{"text": "hm", "thought": True}, {"text": text}]}}]})

    monkeypatch.setattr(httpx, "post", post)
    monkeypatch.setenv("GEMINI_API_KEY", "secret")
    provider = connect(Settings(provider="gemini", model="gemini-3.8-flash"))
    assert provider.available() and provider.generate("task", {"query": "sofa"}, Extracted).needs[0].category == "sofa"
    assert sent["url"].endswith("/gemini-3.8-flash:generateContent") and "secret" not in sent["url"]
    assert sent["headers"] == {"x-goog-api-key": "secret"}
    assert sent["body"]["generationConfig"]["responseJsonSchema"]["title"] == "Extracted"


def test_gemini_without_a_key_is_unavailable(monkeypatch):
    monkeypatch.delenv("GEMINI_API_KEY", raising=False)
    provider = connect(Settings(provider="gemini"))
    assert not provider.available()
    with pytest.raises(Unavailable, match="GEMINI_API_KEY"):
        provider.generate("task", {}, Extracted)


def test_env_file_does_not_override_the_environment(monkeypatch, tmp_path):
    file = tmp_path / ".env"
    file.write_text('# note\nAULA_TEST_A="file"\nAULA_TEST_B=file   # why\n')
    monkeypatch.setenv("AULA_TEST_A", "real")
    monkeypatch.setenv("AULA_TEST_B", "gone")
    monkeypatch.delenv("AULA_TEST_B")
    load_env(file)
    import os
    assert (os.environ["AULA_TEST_A"], os.environ["AULA_TEST_B"]) == ("real", "file")

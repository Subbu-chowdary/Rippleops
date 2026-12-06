"""Gemini Embedding client with deterministic mock fallback for tests/offline."""

from __future__ import annotations

import hashlib
import math
import os
from typing import Protocol

import httpx

from rippleops_ingest.logging_setup import get_logger

log = get_logger("ingest.embeddings")


class Embedder(Protocol):
    def embed_documents(self, texts: list[str]) -> list[list[float]]: ...

    @property
    def model(self) -> str: ...

    @property
    def dimensions(self) -> int: ...


def embedding_dims() -> int:
    return int(os.getenv("RIPPLEOPS_EMBEDDING_DIMS", "768"))


def _env_name() -> str:
    return os.getenv("RIPPLEOPS_ENV", os.getenv("ENV", "development")).lower()


def _allow_mock() -> bool:
    return os.getenv("RIPPLEOPS_ALLOW_MOCK_EMBEDDINGS", "").lower() in ("1", "true", "yes")


def _fail_loud() -> bool:
    if os.getenv("RIPPLEOPS_FAIL_LOUD_EMBEDDINGS", "").lower() in ("1", "true", "yes"):
        return True
    return _env_name() in ("production", "prod")


def make_embedder() -> Embedder:
    mode = os.getenv("RIPPLEOPS_EMBEDDING_MODE", "auto").lower()
    api_key = os.getenv("GEMINI_API_KEY", "").strip()

    if mode == "mock":
        if _fail_loud() and not _allow_mock():
            raise RuntimeError(
                "mock embeddings forbidden in production; set GEMINI_API_KEY "
                "or RIPPLEOPS_ALLOW_MOCK_EMBEDDINGS=true for explicit override"
            )
        log.info("embedder_mock", dims=embedding_dims(), env=_env_name())
        return MockEmbedder(dimensions=embedding_dims())

    if mode == "local":
        return LocalEmbedder(model_name=os.getenv("RIPPLEOPS_LOCAL_EMBED_MODEL", LOCAL_DEFAULT_MODEL), dimensions=embedding_dims())

    if mode == "auto" and not api_key:
        if _fail_loud() and not _allow_mock():
            raise RuntimeError(
                "GEMINI_API_KEY required (auto mode refused silent mock). "
                "Set RIPPLEOPS_EMBEDDING_MODE=mock only for tests/dev, or provide an API key."
            )
        log.warning(
            "embedder_mock_fallback",
            reason="missing_GEMINI_API_KEY",
            dims=embedding_dims(),
            env=_env_name(),
        )
        return MockEmbedder(dimensions=embedding_dims())

    if not api_key:
        raise RuntimeError("GEMINI_API_KEY required for gemini embedding mode")

    log.info("embedder_gemini", model=os.getenv("GEMINI_EMBEDDING_MODEL", "gemini-embedding-001"))
    return GeminiEmbedder(
        api_key=api_key,
        model=os.getenv("GEMINI_EMBEDDING_MODEL", "gemini-embedding-001"),
        dimensions=embedding_dims(),
    )


class MockEmbedder:
    """Stable hash embedding so hybrid search works offline/tests.

    Prefers the Rust fast-path (`RIPPLEOPS_FAST_URL`) when reachable; falls back to pure Python.
    """

    def __init__(self, dimensions: int = 768) -> None:
        self._dims = dimensions
        self._model = "mock-hash-v1"
        self._fast_url = os.getenv("RIPPLEOPS_FAST_URL", "").rstrip("/")

    @property
    def model(self) -> str:
        return self._model

    @property
    def dimensions(self) -> int:
        return self._dims

    def embed_documents(self, texts: list[str]) -> list[list[float]]:
        if self._fast_url and texts:
            try:
                r = httpx.post(
                    f"{self._fast_url}/v1/embed/hash",
                    json={"texts": texts, "dims": self._dims},
                    timeout=30.0,
                )
                if r.status_code < 400:
                    data = r.json()
                    vectors = data.get("embeddings") or []
                    if len(vectors) == len(texts):
                        self._model = str(data.get("model") or "rust-hash-v1")
                        return [[float(x) for x in v] for v in vectors]
            except Exception as e:  # noqa: BLE001
                log.warning("rust_fast_embed_fallback", error=str(e))
        return [_hash_embed(t, self._dims) for t in texts]


LOCAL_DEFAULT_MODEL = "sentence-transformers/paraphrase-multilingual-MiniLM-L12-v2"


class LocalEmbedder:
    """Semantic embeddings on this machine (fastembed, ONNX on CPU): no language model, no API, no key.

    The default model is multilingual (Hindi among others), 384 numbers per text, about 220 MB, downloaded once into
    the fastembed cache. Vectors are padded with zeros to the store's size (768 by default): cosine similarity is the
    same with or without the padding, and the graph's vector index keeps its size. Install with
    ``pip install -r requirements-local-embed.txt``. Questions are embedded by the same model through ``/v1/embed``,
    so set RIPPLEOPS_EMBEDDING_MODE=local for the graph service too. Changing the model needs a fresh ingest.
    """

    _models: dict[str, object] = {}

    def __init__(self, model_name: str = LOCAL_DEFAULT_MODEL, dimensions: int = 768) -> None:
        self._name = model_name
        self._dims = dimensions

    @property
    def model(self) -> str:
        return f"local:{self._name}"

    @property
    def dimensions(self) -> int:
        return self._dims

    def _engine(self):  # noqa: ANN202
        if self._name not in LocalEmbedder._models:
            try:
                from fastembed import TextEmbedding
            except ImportError as e:  # pragma: no cover - depends on the optional install
                raise RuntimeError("local embeddings need fastembed: pip install -r requirements-local-embed.txt") from e
            LocalEmbedder._models[self._name] = TextEmbedding(model_name=self._name)
        return LocalEmbedder._models[self._name]

    def embed_documents(self, texts: list[str]) -> list[list[float]]:
        if not texts:
            return []
        out = []
        for vec in self._engine().embed(texts):
            v = [float(x) for x in vec]
            if len(v) > self._dims:
                raise RuntimeError(f"model gives {len(v)} numbers but the store holds {self._dims}; raise RIPPLEOPS_EMBEDDING_DIMS")
            out.append(_l2_normalize(v) + [0.0] * (self._dims - len(v)))
        return out


class GeminiEmbedder:
    def __init__(self, api_key: str, model: str, dimensions: int = 768) -> None:
        self._api_key = api_key
        self._model = model
        self._dims = dimensions
        self._base = os.getenv(
            "GEMINI_API_BASE",
            "https://generativelanguage.googleapis.com/v1beta",
        )

    @property
    def model(self) -> str:
        return self._model

    @property
    def dimensions(self) -> int:
        return self._dims

    def embed_documents(self, texts: list[str]) -> list[list[float]]:
        out: list[list[float]] = []
        batch_size = int(os.getenv("RIPPLEOPS_EMBED_BATCH", "16"))
        for i in range(0, len(texts), batch_size):
            batch = texts[i : i + batch_size]
            out.extend(self._embed_batch(batch))
        return out

    def _embed_batch(self, texts: list[str]) -> list[list[float]]:
        url = f"{self._base}/models/{self._model}:batchEmbedContents"
        requests = []
        for t in texts:
            req: dict = {
                "model": f"models/{self._model}",
                "content": {"parts": [{"text": t}]},
                "taskType": "RETRIEVAL_DOCUMENT",
            }
            if self._dims:
                req["outputDimensionality"] = self._dims
            requests.append(req)
        payload = {"requests": requests}
        try:
            # The key goes in a header, never the URL: the error log below would otherwise print it.
            r = httpx.post(
                url,
                headers={"x-goog-api-key": self._api_key},
                json=payload,
                timeout=60.0,
            )
            if r.status_code >= 400:
                log.warning("gemini_batch_failed_fallback_single", status=r.status_code, body=r.text[:200])
                return [self._embed_one(t) for t in texts]
            data = r.json()
            embeddings = data.get("embeddings") or []
            vectors: list[list[float]] = []
            for emb in embeddings:
                values = emb.get("values") or emb.get("value") or []
                vectors.append(_fit_dims([float(x) for x in values], self._dims))
            if len(vectors) != len(texts):
                log.warning("gemini_batch_size_mismatch", got=len(vectors), want=len(texts))
                return [self._embed_one(t) for t in texts]
            return vectors
        except Exception as e:  # noqa: BLE001
            log.exception("gemini_embed_error", error=str(e))
            return [self._embed_one(t) for t in texts]

    def _embed_one(self, text: str) -> list[float]:
        url = f"{self._base}/models/{self._model}:embedContent"
        body: dict = {
            "model": f"models/{self._model}",
            "content": {"parts": [{"text": text}]},
            "taskType": "RETRIEVAL_DOCUMENT",
        }
        if self._dims:
            body["outputDimensionality"] = self._dims
        r = httpx.post(url, headers={"x-goog-api-key": self._api_key}, json=body, timeout=60.0)
        r.raise_for_status()
        data = r.json()
        values = (data.get("embedding") or {}).get("values") or []
        return _fit_dims([float(x) for x in values], self._dims)


def _fit_dims(vec: list[float], dims: int) -> list[float]:
    if len(vec) == dims:
        return _l2_normalize(vec)
    if len(vec) > dims:
        return _l2_normalize(vec[:dims])
    return _l2_normalize(vec + [0.0] * (dims - len(vec)))


def _hash_embed(text: str, dims: int) -> list[float]:
    vec = [0.0] * dims
    tokens = text.lower().split()
    if not tokens:
        tokens = ["empty"]
    for tok in tokens:
        digest = hashlib.sha256(tok.encode("utf-8")).digest()
        for i in range(0, len(digest) - 1, 2):
            idx = digest[i] % dims
            sign = 1.0 if digest[i + 1] % 2 == 0 else -1.0
            vec[idx] += sign
    return _l2_normalize(vec)


def _l2_normalize(vec: list[float]) -> list[float]:
    norm = math.sqrt(sum(x * x for x in vec)) or 1.0
    return [x / norm for x in vec]

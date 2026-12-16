"""Embedding sidecar for Third Brain Sec.

Loads a SentenceTransformer model and exposes /embed and /health endpoints.
Configure the model via MODEL_NAME env var (default: intfloat/multilingual-e5-small).
"""

import os

from flask import Flask, jsonify, request
from sentence_transformers import SentenceTransformer

MODEL_NAME = os.environ.get("MODEL_NAME", "intfloat/multilingual-e5-small")

app = Flask(__name__)
model = SentenceTransformer(MODEL_NAME)


@app.route("/health", methods=["GET"])
def health():
    dim = model.get_sentence_embedding_dimension()
    return jsonify({"status": "ok", "model": MODEL_NAME, "dimension": dim})


@app.route("/embed", methods=["POST"])
def embed():
    data = request.get_json(force=True)
    texts = data.get("texts", [])
    prefix = data.get("prefix", "")

    if not texts:
        return jsonify({"error": "texts must be a non-empty list"}), 400

    prefixed = [prefix + t for t in texts]
    vectors = model.encode(prefixed, normalize_embeddings=True)
    embeddings = [v.tolist() for v in vectors]

    return jsonify({"embeddings": embeddings})


if __name__ == "__main__":
    port = int(os.environ.get("PORT", "8090"))
    app.run(host="127.0.0.1", port=port)

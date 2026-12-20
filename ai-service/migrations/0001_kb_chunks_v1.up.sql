CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS {table} (
    chunk_id TEXT PRIMARY KEY,
    doc_id TEXT NOT NULL,
    doc_version INT NOT NULL,
    section_path TEXT NOT NULL,
    chunk_index INT NOT NULL,
    source_name TEXT NOT NULL,
    published_at BIGINT NOT NULL,
    tags TEXT NOT NULL DEFAULT '',
    text TEXT NOT NULL,
    text_seg TEXT NOT NULL,
    tsv TSVECTOR NOT NULL,
    dense VECTOR(1024) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS {dense_index}
    ON {table} USING hnsw (dense vector_cosine_ops)
    WITH (m = 16, ef_construction = 200);

CREATE INDEX IF NOT EXISTS {tsv_index}
    ON {table} USING gin (tsv);

CREATE INDEX IF NOT EXISTS {doc_index}
    ON {table} (doc_id, doc_version);
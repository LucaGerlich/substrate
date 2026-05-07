-- Full-text search index using tsvector.
CREATE TABLE IF NOT EXISTS search_index (
    slug TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    content TEXT NOT NULL,
    section TEXT NOT NULL DEFAULT '',
    tags TEXT NOT NULL DEFAULT '',
    tsv tsvector GENERATED ALWAYS AS (
        to_tsvector('english', coalesce(title,'') || ' ' || coalesce(content,'') || ' ' || coalesce(tags,''))
    ) STORED
);

CREATE INDEX IF NOT EXISTS idx_search_tsv ON search_index USING GIN(tsv);

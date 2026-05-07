-- Full-text search index using FTS5.
CREATE VIRTUAL TABLE IF NOT EXISTS search_index USING fts5(
    slug,
    title,
    content,
    section,
    tags
);

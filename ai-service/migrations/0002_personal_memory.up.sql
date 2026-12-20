CREATE EXTENSION IF NOT EXISTS vector;
CREATE TABLE IF NOT EXISTS personal_memory_v1 (
    user_id bigint NOT NULL,
    id bigint NOT NULL,
    consent bigint NOT NULL,
    version bigint NOT NULL,
    source text,
    date_from date,
    date_to date,
    tsv tsvector,
    dense vector(1024),
    PRIMARY KEY(user_id,id),
    CHECK ((dense IS NULL AND tsv IS NULL AND source IS NULL AND date_from IS NULL AND date_to IS NULL)
        OR (dense IS NOT NULL AND tsv IS NOT NULL AND source IS NOT NULL AND date_from IS NOT NULL AND date_to IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS memory_owner_window ON personal_memory_v1(user_id,consent,source,date_to,date_from) WHERE dense IS NOT NULL;
CREATE INDEX IF NOT EXISTS memory_terms ON personal_memory_v1 USING gin(tsv);
ALTER TABLE personal_memory_v1 ENABLE ROW LEVEL SECURITY;
ALTER TABLE personal_memory_v1 FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS owner_only ON personal_memory_v1;
CREATE POLICY owner_only ON personal_memory_v1
 USING (user_id = nullif(current_setting('lefit.owner',true),'')::bigint)
 WITH CHECK (user_id = nullif(current_setting('lefit.owner',true),'')::bigint);

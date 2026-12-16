-- +goose Up
ALTER TABLE movies
    ADD COLUMN genre text,
    ADD COLUMN duration_minutes integer,
    ADD COLUMN wikidata_id text,
    ADD COLUMN poster_image_url text,
    ADD COLUMN ratings double precision;


-- +goose Down
ALTER TABLE movies
    DROP COLUMN genre,
    DROP COLUMN duration_minutes,
    DROP COLUMN wikidata_id,
    DROP COLUMN poster_image_url,
    DROP COLUMN ratings;


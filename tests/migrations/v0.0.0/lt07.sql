WITH hoo AS (
    SELECT y
    FROM foo
),

boo AS (
    SELECT b
    FROM hoo
)

SELECT
    hoo.y,
    boo.b
FROM hoo
INNER JOIN boo ON hoo.y = boo.b;

WITH zoo AS (
    SELECT a
    FROM foo
)

SELECT *
FROM zoo

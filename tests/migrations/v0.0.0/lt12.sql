SELECT a
FROM foo;


-- Ensuring the last line is not indented so is just a
-- newline.

SELECT a
FROM
    foo;


-- Even when ending on a semi-colon, ensure there is a
-- newline after.

SELECT a
FROM foo
;

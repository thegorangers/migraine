SELECT
    SUM(
        1 + SUM(
            2 + 3
        )
    ) AS col
FROM test_table;


SELECT
    a,
    b
FROM foo;

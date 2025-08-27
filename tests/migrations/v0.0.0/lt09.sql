select
    a,
    b
from foo;

-- Single select target on the same line as the ``SELECT``
-- keyword.

select a
from foo;

-- When select targets span multiple lines, however they
-- can still be on a new line.

select
    SUM(
        1 + SUM(
            2 + 3
        )
    ) as col
from test_table;

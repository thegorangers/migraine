# The other half of a two-repository contract

`migrations.tar.b64` is the payload the operator archives and unpacks into
`/work/history` — byte-identical to the fixture in migraine-operator's
`internal/controller/testdata`, captured from a running release.

It is here so this side can assert what it actually receives. The operator's
tests prove the archive is unpacked; these prove the resolver finds down
migrations in what unpacking leaves behind. Neither claim is worth much alone:
the defect that shipped was the archive being mounted unopened, which each
side's tests called correct.

Refresh both copies together, by copying from a live release.

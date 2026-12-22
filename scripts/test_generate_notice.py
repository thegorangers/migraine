import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from generate_notice import LicenseAuditError, generate_notice


MIT = """MIT License

Copyright (c) 2025 Example

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction.
The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.
"""

BSD = """Copyright (c) 2025 Example
Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met.
Neither the name of the copyright holder nor the names of its contributors
may be used to endorse or promote products derived from this software.
"""


class GenerateNoticeTest(unittest.TestCase):
    def make_repo(self, root: Path, license_texts: list[str]) -> None:
        packages = [{"ImportPath": "example/app", "Module": {"Path": "example/app", "Dir": str(root)}}]
        for index, text in enumerate(license_texts):
            module = root / f"module-{index}"
            module.mkdir()
            (module / "LICENSE").write_text(text)
            packages.append({
                "ImportPath": f"example/dependency-{index}",
                "Module": {"Path": f"example/dependency-{index}", "Version": f"v1.0.{index}", "Dir": str(module)},
            })
        go = root / "go"
        go.write_text("#!/usr/bin/env python3\nimport sys\nsys.stdout.write(" + repr("".join(json.dumps(p) for p in packages)) + ")\n")
        go.chmod(0o755)

    def test_generates_index_and_full_license_texts(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.make_repo(root, [MIT, BSD])
            with mock.patch.dict(os.environ, {"GO_BIN": str(root / "go")}):
                generate_notice(root)
            notice = (root / "NOTICE.md").read_text()
            self.assertIn("example/dependency-0", notice)
            self.assertIn("MIT", notice)
            self.assertIn("BSD-3-Clause", notice)
            copied = list((root / "third_party").glob("*/LICENSE"))
            self.assertEqual(len(copied), 2)
            self.assertEqual(sorted(p.read_text() for p in copied), sorted([MIT, BSD]))

    def test_unknown_license_fails_closed(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.make_repo(root, ["Proprietary; no redistribution permitted"])
            with self.assertRaises(LicenseAuditError):
                with mock.patch.dict(os.environ, {"GO_BIN": str(root / "go")}):
                    generate_notice(root)
            self.assertFalse((root / "NOTICE.md").exists())

    def test_missing_license_fails_closed(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.make_repo(root, [MIT])
            (root / "module-0" / "LICENSE").unlink()
            with self.assertRaises(LicenseAuditError):
                with mock.patch.dict(os.environ, {"GO_BIN": str(root / "go")}):
                    generate_notice(root)


if __name__ == "__main__":
    unittest.main()

#!/usr/bin/env python3
"""Audit production Go dependencies and generate redistributable notices."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
from urllib.parse import quote


class LicenseAuditError(RuntimeError):
    pass


def classify_license(text: str) -> str:
    if "This project is covered by two different licenses: MIT and Apache" in text:
        return "MIT OR Apache-2.0"
    if "Apache License" in text and "Version 2.0, January 2004" in text:
        return "Apache-2.0"
    if "Redistribution and use in source and binary forms" in text:
        return "BSD-3-Clause"
    if "Permission is hereby granted, free of charge" in text and (
        "above copyright notice" in text or "copyright notice" in text
    ):
        return "MIT"
    raise LicenseAuditError("unrecognized license text")


def license_files(module_dir: Path) -> list[Path]:
    return sorted(
        path
        for path in module_dir.iterdir()
        if path.is_file()
        and any(word in path.name.upper() for word in ("LICENSE", "LICENCE", "COPYING", "NOTICE"))
    )


def generate_notice(root: Path, output_root: Path | None = None) -> None:
    output = root if output_root is None else output_root
    go_bin = os.environ.get("GO_BIN", "go")
    result = subprocess.run(
        [go_bin, "list", "-deps", "-json", "./..."],
        cwd=root,
        check=True,
        capture_output=True,
        text=True,
    )
    decoder = json.JSONDecoder()
    offset = 0
    modules: dict[str, tuple[str, Path]] = {}
    while offset < len(result.stdout):
        while offset < len(result.stdout) and result.stdout[offset].isspace():
            offset += 1
        if offset >= len(result.stdout):
            break
        package, offset = decoder.raw_decode(result.stdout, offset)
        module = package.get("Module")
        if not module or not module.get("Dir") or not module.get("Path"):
            continue
        module_dir = Path(module["Dir"])
        if module_dir.resolve() == root.resolve():
            continue
        if not module.get("Version"):
            raise LicenseAuditError(f"module {module['Path']} has no pinned version")
        modules[module["Path"]] = (module["Version"], module_dir)

    audited: list[tuple[str, str, str, Path, list[Path]]] = []
    for module, (version, module_dir) in sorted(modules.items()):
        files = license_files(module_dir)
        license_texts = [p for p in files if "NOTICE" not in p.name.upper()]
        if not license_texts:
            raise LicenseAuditError(f"module {module}@{version} has no root license")
        kinds = sorted({classify_license(path.read_text(encoding="utf-8")) for path in license_texts})
        if len(kinds) != 1:
            raise LicenseAuditError(f"module {module}@{version} has conflicting root licenses")
        audited.append((module, version, kinds[0], module_dir, files))

    third_party = output / "third_party"
    third_party.mkdir(exist_ok=True)
    lines = [
        "# Third-party notices",
        "",
        "Migraine is licensed under the MIT License. The production Go binary includes",
        "the following dependencies. Full license and notice texts are preserved under",
        "`third_party/` and included in release archives.",
        "",
        "This inventory is generated from `go list -deps -json ./...`; standard-library",
        "packages and Migraine itself are excluded.",
        "",
        "| Module | Version | License | Files |",
        "|---|---|---|---|",
    ]
    for module, version, kind, _module_dir, files in audited:
        destination = third_party / quote(f"{module}@{version}", safe="")
        destination.mkdir(exist_ok=True)
        links = []
        for source in files:
            target = destination / source.name
            shutil.copyfile(source, target)
            links.append(f"[{source.name}](third_party/{destination.name}/{source.name})")
        lines.append(f"| `{module}` | `{version}` | {kind} | {', '.join(links)} |")
    lines.append("")
    (output / "NOTICE.md").write_text("\n".join(lines), encoding="utf-8")


def check_current(root: Path) -> None:
    with tempfile.TemporaryDirectory() as tmp:
        regenerated = Path(tmp)
        generate_notice(root, regenerated)
        mismatch = (regenerated / "NOTICE.md").read_bytes() != (root / "NOTICE.md").read_bytes()
        for path in (regenerated / "third_party").rglob("*"):
            relative = path.relative_to(regenerated)
            current = root / relative
            if path.is_file() and (not current.is_file() or path.read_bytes() != current.read_bytes()):
                mismatch = True
        for path in (root / "third_party").rglob("*"):
            if path.is_file() and not (regenerated / path.relative_to(root)).is_file():
                mismatch = True
        if mismatch:
            raise LicenseAuditError("NOTICE.md or third_party is stale; run scripts/generate_notice.py")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    try:
        if args.check:
            check_current(root)
            print("License audit and generated notices are current")
        else:
            generate_notice(root)
            print("Generated NOTICE.md and third_party notices")
        return 0
    except (LicenseAuditError, OSError, subprocess.CalledProcessError, json.JSONDecodeError) as exc:
        print(f"License audit failed: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())

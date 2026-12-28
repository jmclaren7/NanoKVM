#!/usr/bin/env python3
"""Fail if a binary in the repository is not the one recorded in
docs/prebuilt-binaries.md: changed, new, or gone.

A binary is any tracked file that is not UTF-8 text, whatever its name. Images,
fonts and icons are left out, but only when both the name and the first bytes
say so.

Usage: scripts/ci/check-binaries.py
"""

import hashlib
import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
RECORD = "docs/prebuilt-binaries.md"

# | `path` | size | `sha256` | what it is | origin | last changed upstream |
ROW = re.compile(r"\| `([^`]+)` \| ([\d,]+) \| `([0-9a-f]{64})` \|(.+)\|(.+)\|(.+)\|")

MEDIA = {
    ".gif": b"GIF8",
    ".ico": b"\x00\x00\x01\x00",
    ".jpeg": b"\xff\xd8\xff",
    ".jpg": b"\xff\xd8\xff",
    ".otf": b"OTTO",
    ".png": b"\x89PNG\r\n\x1a\n",
    ".ttf": b"\x00\x01\x00\x00",
    ".webp": b"RIFF",
    ".woff": b"wOFF",
    ".woff2": b"wOF2",
}

SUBMODULE = "160000"
REGULAR = ("100644", "100755")


def is_binary(path, data):
    magic = MEDIA.get(os.path.splitext(path)[1].lower())
    if magic and data.startswith(magic):
        return False
    # Git LFS leaves a small text file in place of the content.
    if b"\x00" in data or data.startswith(b"version https://git-lfs"):
        return True
    try:
        data.decode("utf-8")
    except UnicodeDecodeError:
        return True
    return False


def binaries_in_tree():
    listing = subprocess.run(
        ["git", "ls-files", "-s", "-z"], cwd=ROOT, check=True, stdout=subprocess.PIPE
    ).stdout
    found, submodules = {}, []
    for entry in filter(None, os.fsdecode(listing).split("\0")):
        details, path = entry.split("\t", 1)
        mode = details.split()[0]
        full = os.path.join(ROOT, path)
        if mode == SUBMODULE:
            submodules.append(path)
        elif mode in REGULAR and os.path.isfile(full):
            with open(full, "rb") as file:
                data = file.read()
            if is_binary(path, data):
                found[path] = (len(data), hashlib.sha256(data).hexdigest())
    return found, submodules


def recorded_binaries():
    recorded, problems = {}, []
    with open(os.path.join(ROOT, RECORD), encoding="utf-8") as file:
        for line in file:
            row = ROW.fullmatch(line.strip())
            if not row:
                continue
            path = row[1]
            if path in recorded:
                problems.append(f"recorded twice: {path}")
            if not all(row[column].strip() for column in (4, 5, 6)):
                problems.append(f"incomplete row: {path}")
            recorded[path] = (int(row[2].replace(",", "")), row[3])
    return recorded, problems


def describe(entry):
    size, digest = entry
    return f"{size:,} | `{digest}`"


def main():
    found, submodules = binaries_in_tree()
    recorded, problems = recorded_binaries()

    for path in sorted(found.keys() | recorded.keys()):
        tree, record = found.get(path), recorded.get(path)
        if record is None:
            problems.append(f"not recorded:   {path}\n    in the tree: {describe(tree)}")
        elif tree is None:
            problems.append(f"recorded but gone, or no longer a binary: {path}")
        elif tree != record:
            problems.append(
                f"changed:        {path}\n"
                f"    in the tree: {describe(tree)}\n"
                f"    recorded:    {describe(record)}"
            )
    for path in submodules:
        problems.append(f"submodule, whose content this cannot check: {path}")

    if problems:
        print(f"[ERROR] the binaries do not match {RECORD}:\n", file=sys.stderr)
        print("\n".join("  " + problem for problem in problems), file=sys.stderr)
        print(
            f"""
Nobody can review the content of these files, and they run as root or in the
kernel of the device. Before you update {RECORD}:

  - Find the commit that changed the file and its reason:
        git log -3 --stat -- <file>
    If this pull request should not have changed it, restore the file.
  - Find out where the new file comes from. Write "not known" if that is the
    result; do not only replace the hash.
  - Then correct the row: size, hash, description, origin and commit. Delete the
    row of a file that was removed on purpose.""",
            file=sys.stderr,
        )
        return 1

    print(f"[OK] {len(found)} binaries match {RECORD}")
    return 0


if __name__ == "__main__":
    sys.exit(main())

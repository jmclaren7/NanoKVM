#!/usr/bin/env python3
"""Fail if an unpacked package holds a library that none of its programs needs, or
lacks one that they need.

The libraries are binaries without reviewed source, so the package should hold no
more of them than it has to. A library counts as needed if a program asks for it,
directly or through other libraries (ELF DT_NEEDED). One that a program would load
later by name (dlopen) is not seen. So far, nothing in the package does that.

Usage: scripts/ci/check-libraries.py <package directory>
"""

import os
import struct
import sys

LIBRARIES = "server/dl_lib"

# In the base system of the device.
SYSTEM = {"libatomic.so.1", "libc.so", "libgcc_s.so.1", "libstdc++.so.6"}

PT_LOAD, PT_DYNAMIC = 1, 2
DT_NULL, DT_NEEDED, DT_STRTAB = 0, 1, 5


def needed_by(path):
    """The names of the libraries that a file asks for. None if it is not a 64-bit
    little-endian ELF file, which is all that runs on the device."""
    with open(path, "rb") as file:
        if file.read(6) != b"\x7fELF\x02\x01":
            return None
        file.seek(0)
        data = file.read()

    (offset,) = struct.unpack_from("<Q", data, 32)
    size, count = struct.unpack_from("<HH", data, 54)
    segments = [
        struct.unpack_from("<IIQQQQ", data, offset + size * index) for index in range(count)
    ]

    names, table = [], None
    for kind, _, start, _, _, length in segments:
        if kind != PT_DYNAMIC:
            continue
        for tag, value in struct.iter_unpack("<qQ", data[start : start + length]):
            if tag == DT_NULL:
                break
            if tag == DT_NEEDED:
                names.append(value)
            elif tag == DT_STRTAB:
                table = value
    if not names:
        return []

    # The table is given as an address in memory. Find it in the file.
    for kind, _, start, address, _, length in segments:
        if kind == PT_LOAD and address <= table < address + length:
            table += start - address
            return [data[table + name : data.index(b"\0", table + name)].decode() for name in names]
    raise ValueError(f"{path}: no string table")


def main():
    if len(sys.argv) != 2 or not os.path.isdir(sys.argv[1]):
        sys.exit(f"Usage: {sys.argv[0]} <package directory>")
    package = sys.argv[1]
    folder = os.path.join(package, LIBRARIES)

    libraries = {name: needed_by(os.path.join(folder, name)) for name in os.listdir(folder)}
    problems = [f"not a library: {name}" for name in sorted(libraries) if libraries[name] is None]

    wanted = []
    for parent, _, names in os.walk(package):
        if parent == folder:
            continue
        for name in names:
            path = os.path.join(parent, name)
            if os.path.isfile(path) and not os.path.islink(path):
                program = os.path.relpath(path, package)
                wanted += [(library, program) for library in needed_by(path) or []]

    used = set()
    while wanted:
        library, user = wanted.pop()
        if library in used or library in SYSTEM:
            continue
        used.add(library)
        if library in libraries:
            wanted += [(name, library) for name in libraries[library] or []]
        else:
            problems.append(f"missing:       {library}, which {user} needs")

    problems += [f"not needed:    {name}" for name in sorted(set(libraries) - used)]
    if problems:
        print(f"[ERROR] {LIBRARIES} in the package is not what its programs need:", file=sys.stderr)
        print("\n".join("  " + problem for problem in problems), file=sys.stderr)
        print(
            f"\nRemove what nothing needs from {LIBRARIES}/, and its row from"
            " docs/prebuilt-binaries.md.",
            file=sys.stderr,
        )
        return 1

    print(f"[OK] the programs need all {len(libraries)} libraries in {LIBRARIES}, and no others")
    return 0


if __name__ == "__main__":
    sys.exit(main())

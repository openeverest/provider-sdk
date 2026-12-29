#!/usr/bin/env python3
# Copyright (C) 2026 The OpenEverest Contributors
# SPDX-License-Identifier: Apache-2.0

"""Check or add OpenEverest copyright lines in Go and TypeScript sources.

Adapted from the OpenEverest provider and core copyright tools.
Exit 1 for missing headers in check mode, 2 for an error, and 0 otherwise.
"""

import argparse
import os
import re
import subprocess
import sys
from datetime import date
from pathlib import Path


EXTENSIONS = (".go", ".ts", ".tsx")
COPYRIGHT = f"// Copyright (C) {date.today().year} The OpenEverest Contributors"
PRESENT = re.compile(r"^// Copyright \(C\) [0-9]{4} The OpenEverest Contributors\r?$", re.M)
PERCONA = re.compile(r"^// Copyright \(C\) [0-9]{4}(?:-[0-9]{4})? Percona[^\r\n]*", re.M)
HEADER = f"""\
{COPYRIGHT}
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
"""


def tracked_sources():
    paths = subprocess.check_output(["git", "ls-files", "-z", "--", *("*" + ext for ext in EXTENSIONS)])
    return [Path(os.fsdecode(path)) for path in paths.split(b"\0") if path]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="Report missing headers without editing files.")
    parser.add_argument("paths", nargs="*", type=Path, help="Source files (default: Git-tracked sources).")
    args = parser.parse_args()

    missing = False
    try:
        for path in args.paths or tracked_sources():
            if path.suffix not in EXTENSIONS:
                continue
            with path.open(encoding="utf-8", newline="") as source:
                content = source.read()
            if PRESENT.search(content):
                continue
            if args.check:
                print(f"Missing OpenEverest copyright: {path}", file=sys.stderr)
                missing = True
                continue

            newline = "\r\n" if "\r\n" in content else "\n"
            if existing := PERCONA.search(content):
                end = existing.end()
                updated = content[:end] + newline + COPYRIGHT + content[end:]
            else:
                updated = HEADER.replace("\n", newline) + newline + content
            with path.open("w", encoding="utf-8", newline="") as source:
                source.write(updated)
            print(f"Updated: {path}")
    except (OSError, UnicodeError, subprocess.CalledProcessError) as exc:
        print(f"Copyright check could not read or update the sources: {exc}", file=sys.stderr)
        return 2

    if missing:
        print("Run python3 hack/add_copyright.py and commit the changes.", file=sys.stderr)
    return int(missing)


if __name__ == "__main__":
    sys.exit(main())

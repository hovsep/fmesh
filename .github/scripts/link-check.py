#!/usr/bin/env python3
"""Checks the links in every Markdown file of one or more git checkouts.

  link-check.py <checkout> [<checkout> ...]

- A relative link must point at a file or directory that exists (the #anchor
  is not checked). In a GitHub wiki source directory (docs/wiki) a bare page
  name such as (Ports) points at Ports.md.
- An http(s) link must answer below 400. 429 and 5xx are retried. Links to
  localhost and example hosts are skipped.
- CHANGELOG.md is skipped: it records links as they were at each release.

Exit status 1 lists every broken link as file:line.
"""

import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor

LINK = re.compile(r"\[[^\]]*\]\(\s*<?([^)\s>]+)>?(?:\s+\"[^\"]*\")?\s*\)|href=\"([^\"]+)\"")
SKIP_HOSTS = ("localhost", "127.0.0.1", "example.com", "example.org")
WIKI_DIRS = ("docs/wiki",)


def markdown_files(root):
    out = subprocess.run(["git", "-C", root, "ls-files", "*.md"], capture_output=True, text=True, check=True)
    return [os.path.join(root, f) for f in out.stdout.split() if os.path.basename(f) != "CHANGELOG.md"]


def links(path):
    in_fence = False
    with open(path, errors="replace") as f:
        for n, line in enumerate(f, 1):
            if line.lstrip().startswith("```"):
                in_fence = not in_fence
                continue
            if in_fence:
                continue
            line = re.sub(r"`[^`]*`", "", line)
            for m in LINK.finditer(line):
                yield n, m.group(1) or m.group(2)


def local_ok(root, path, target):
    target = urllib.parse.unquote(target.split("#", 1)[0].split("?", 1)[0])
    if not target:
        return True
    base = root if target.startswith("/") else os.path.dirname(path)
    full = os.path.normpath(os.path.join(base, target.lstrip("/")))
    if os.path.exists(full):
        return True
    rel = os.path.relpath(os.path.dirname(path), root)
    return rel in WIKI_DIRS and os.path.exists(full + ".md")


def fetch(url):
    for attempt in range(4):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": "link-check"})
            with urllib.request.urlopen(req, timeout=30):
                return None
        except urllib.error.HTTPError as e:
            if e.code == 429 or e.code >= 500:
                time.sleep(10 * (attempt + 1))
                continue
            return f"answers {e.code}"
        except Exception as e:
            err = str(e)
            time.sleep(5)
    return f"failed: {err}" if "err" in locals() else "kept answering 429/5xx"


def main(roots):
    problems = []
    remote = {}
    for root in roots:
        for path in markdown_files(root):
            for n, target in links(path):
                where = f"{os.path.relpath(path)}:{n}"
                if target.startswith(("mailto:", "#")):
                    continue
                if re.match(r"https?://", target):
                    host = urllib.parse.urlparse(target).hostname or ""
                    if not host.endswith(SKIP_HOSTS):
                        remote.setdefault(target.split("#", 1)[0], []).append(where)
                elif not local_ok(root, path, target):
                    problems.append(f"{where}: {target} does not exist")

    with ThreadPoolExecutor(8) as pool:
        for url, err in zip(remote, pool.map(fetch, remote)):
            if err:
                problems.extend(f"{w}: {url} {err}" for w in remote[url])

    gha = os.environ.get("GITHUB_ACTIONS")
    for p in sorted(problems):
        print(f"::error::{p}" if gha else p)
    print(f"{len(remote)} external links, {len(problems)} problems")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:] or ["."]))

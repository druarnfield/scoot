#!/usr/bin/env python3
"""Append one line to a wayfinder map's "Decisions so far" section.

Usage: record_decision.py <map-issue-number> <ticket-issue-number> "<one-line gist>"

The line is "- [<ticket title>](<ticket url>): <gist>". The map body is fetched
fresh immediately before the edit, because other sessions edit the map too. If
the ticket is already listed, nothing is changed.
"""
import json
import subprocess
import sys
import tempfile


def gh(*args: str) -> str:
    return subprocess.run(["gh", *args], check=True, capture_output=True, text=True).stdout


def main() -> int:
    if len(sys.argv) != 4:
        print(__doc__, file=sys.stderr)
        return 2
    map_no, ticket_no, gist = sys.argv[1], sys.argv[2], sys.argv[3].strip()

    ticket = json.loads(gh("issue", "view", ticket_no, "--json", "title,url"))
    body = json.loads(gh("issue", "view", map_no, "--json", "body"))["body"]

    if ticket["url"] + ")" in body.split("## Not yet specified")[0]:
        print(f"already recorded: {ticket['title']}")
        return 0

    marker = "\n## Not yet specified"
    if marker not in body or "## Decisions so far" not in body:
        print("map body has no 'Decisions so far' / 'Not yet specified' sections", file=sys.stderr)
        return 1

    line = f"- [{ticket['title']}]({ticket['url']}): {gist}\n"
    head, tail = body.split(marker, 1)
    body = head.rstrip("\n") + "\n" + line + marker + tail

    with tempfile.NamedTemporaryFile("w", suffix=".md", delete=False) as f:
        f.write(body)
    gh("issue", "edit", map_no, "--body-file", f.name)
    print(f"recorded: {ticket['title']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())

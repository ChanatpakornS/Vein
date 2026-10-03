#!/usr/bin/env python3
"""Report which acceptance criteria of a story are proven by passing tests.

Reads the ACs from a story (`- **AC-01 Title.** ...`), the tickets in
docs/ticket (front matter `acs`, `deferred`, `id`, `story`, `plan`), and test
results. A test proves an AC when its name carries the AC id, for example the
Go subtest `t.Run("AC-24/Ann books Ward 5A", ...)` or the function
`TestAC24ReferenceScenarios`.

Test results come from `--run` (runs `go test -json ./...` in every Go module
under --src) and from `--results FILE`, which accepts `go test -json` output
or the JSON reporter output of Vitest, Jest or Playwright.

Status of one AC:
  fail         a test naming it failed
  skipped      a test naming it was skipped (never counts as proof)
  pass         tests pass, and some ticket delivers it in full
  partial      tests pass, but every ticket naming it defers part of it
  deferred     no tests yet, and every ticket naming it defers it
  missing      no tests, though a ticket claims to deliver it in full
  not started  no ticket and no test names it

--check exits 1 when a Go package fails without running its tests (a build
error), or when the scope is not acceptable:
  with --ticket or --plan: an AC in a selected ticket is fail or skipped, or
    has no passing test and is not in that ticket's `deferred` list;
  otherwise (whole story): any AC of the story is not `pass`.

Standard library only. Exit codes: 0 ok, 1 check failed, 2 bad input.
"""
import argparse
import json
import re
import shutil
import subprocess
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]

STORY_AC_RE = re.compile(r"\*\*(AC-\d+)\s+(.+?)\.?\*\*")
# "AC-24", "AC24" or "TestAC24"; not the "ac" inside a longer word such as "TRAC12".
TEST_AC_RE = re.compile(r"(?:(?<![A-Za-z])|(?<=Test))AC-?(\d{2,3})")
FRONT_MATTER_RE = re.compile(r"\A---\n(.*?)\n---\n", re.DOTALL)

def fail_input(message):
    print(f"ac_coverage: {message}", file=sys.stderr)
    sys.exit(2)


def norm_ac(number):
    return f"AC-{int(number):02d}"


def parse_story(path):
    try:
        text = path.read_text(encoding="utf-8")
    except OSError as err:
        fail_input(f"cannot read story {path}: {err}")
    title = next((line[2:].strip() for line in text.splitlines() if line.startswith("# ")), path.stem)
    acs = {}
    for ac_id, ac_title in STORY_AC_RE.findall(text):
        acs.setdefault(norm_ac(ac_id[3:]), ac_title.strip())
    if not acs:
        fail_input(f"no '**AC-NN Title.**' entries found in {path}")
    return title, acs


def parse_list(value):
    value = value.strip()
    if value.startswith("[") and value.endswith("]"):
        value = value[1:-1]
    return [item.strip() for item in value.split(",") if item.strip()]


def parse_ticket(path):
    match = FRONT_MATTER_RE.match(path.read_text(encoding="utf-8"))
    if not match:
        return None
    fields = {}
    for line in match.group(1).splitlines():
        key, sep, value = line.partition(":")
        if sep:
            fields[key.strip()] = value.strip()
    return {
        "id": fields.get("id", path.stem),
        "story": fields.get("story", ""),
        "plan": fields.get("plan", ""),
        "status": fields.get("status", ""),
        "acs": [norm_ac(a[3:]) for a in parse_list(fields.get("acs", "")) if a.startswith("AC-")],
        "deferred": {norm_ac(a[3:]) for a in parse_list(fields.get("deferred", "")) if a.startswith("AC-")},
    }


def load_tickets(ticket_dir, story_path):
    story_rel = story_path.resolve().relative_to(REPO_ROOT).as_posix() if story_path.resolve().is_relative_to(REPO_ROOT) else str(story_path)
    tickets = []
    for path in sorted(ticket_dir.glob("VEIN-*.md")):
        ticket = parse_ticket(path)
        if ticket and ticket["story"].strip() == story_rel and ticket["status"] != "dropped":
            tickets.append(ticket)
    return tickets


def results_from_go(lines, broken):
    """Final pass/fail/skip per test from `go test -json` output.

    Adds to broken every package that failed without a failing test, which is
    how a build error shows up.
    """
    outcome = {}
    failed_pkgs, pkgs_with_failed_test = set(), set()
    for line in lines:
        line = line.strip()
        if not line.startswith("{"):
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        pkg, test, action = event.get("Package", ""), event.get("Test"), event.get("Action")
        if test and action in ("pass", "fail", "skip"):
            outcome[f"{pkg}.{test}"] = action
            if action == "fail":
                pkgs_with_failed_test.add(pkg)
        elif not test and action == "fail":
            failed_pkgs.add(pkg)
    broken.update(failed_pkgs - pkgs_with_failed_test)
    return outcome


def results_from_js(doc):
    """Pass/fail/skip per test from Vitest/Jest or Playwright JSON reporters."""
    outcome = {}
    for file_result in doc.get("testResults", []):
        for assertion in file_result.get("assertionResults", []):
            name = f"{file_result.get('name', '')} {assertion.get('fullName') or assertion.get('title', '')}"
            status = assertion.get("status")
            outcome[name] = {"passed": "pass", "failed": "fail"}.get(status, "skip")

    def walk(suite, prefix):
        title = " ".join(p for p in (prefix, suite.get("title", "")) if p)
        for spec in suite.get("specs", []):
            statuses = [t.get("status") for t in spec.get("tests", [])]
            if statuses and all(s == "skipped" for s in statuses):
                result = "skip"
            elif spec.get("ok") and "flaky" not in statuses:
                result = "pass"
            else:
                result = "fail"  # a flaky pass is not proof
            outcome[f"{title} {spec.get('title', '')}"] = result
        for child in suite.get("suites", []):
            walk(child, title)

    for suite in doc.get("suites", []):
        walk(suite, "")
    return outcome


def load_results_file(path, broken):
    try:
        text = path.read_text(encoding="utf-8")
    except OSError as err:
        fail_input(f"cannot read results {path}: {err}")
    try:
        doc = json.loads(text)
    except json.JSONDecodeError:
        return results_from_go(text.splitlines(), broken)  # one JSON event per line
    if isinstance(doc, dict) and ("testResults" in doc or "suites" in doc):
        return results_from_js(doc)
    return results_from_go(text.splitlines(), broken)


def run_go_tests(src_dir, broken):
    if shutil.which("go") is None:
        fail_input("--run needs the go toolchain on PATH")
    outcome = {}
    skip_dirs = {"node_modules", "vendor", ".git"}
    for go_mod in sorted(src_dir.rglob("go.mod")):
        if skip_dirs & set(go_mod.parts):
            continue
        print(f"ac_coverage: go test -json ./... in {go_mod.parent}", file=sys.stderr)
        proc = subprocess.run(
            ["go", "test", "-json", "-count=1", "./..."],
            cwd=go_mod.parent, capture_output=True, text=True, check=False,
        )
        if proc.returncode != 0 and not proc.stdout.strip():
            fail_input(f"go test failed before running tests in {go_mod.parent}:\n{proc.stderr.strip()}")
        outcome.update(results_from_go(proc.stdout.splitlines(), broken))
    return outcome


def tests_by_ac(outcome):
    by_ac = {}
    for name, result in outcome.items():
        for number in set(TEST_AC_RE.findall(name)):
            by_ac.setdefault(norm_ac(number), []).append((name, result))
    return by_ac


def ac_status(results, tickets_naming):
    counts = {r: sum(1 for _, res in results if res == r) for r in ("pass", "fail", "skip")}
    all_defer = bool(tickets_naming) and all(deferred for _, deferred in tickets_naming)
    if counts["fail"]:
        return "fail"
    if counts["skip"]:
        return "skipped"
    if counts["pass"]:
        return "partial" if all_defer else "pass"
    if not tickets_naming:
        return "not started"
    return "deferred" if all_defer else "missing"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--story", required=True, type=Path, help="story file, e.g. docs/stories/2026-10-03-vein-m1-design.md")
    parser.add_argument("--tickets", type=Path, default=REPO_ROOT / "docs" / "ticket", help="ticket directory")
    parser.add_argument("--src", type=Path, default=REPO_ROOT / "src", help="where --run looks for Go modules")
    parser.add_argument("--run", action="store_true", help="run go test -json in every Go module under --src")
    parser.add_argument("--results", type=Path, action="append", default=[], help="test results JSON; repeatable")
    parser.add_argument("--ticket", action="append", default=[], help="limit the check to this ticket id; repeatable")
    parser.add_argument("--plan", help="limit the check to tickets whose plan field starts with this path")
    parser.add_argument("--check", action="store_true", help="exit 1 when the scope is not acceptable")
    parser.add_argument("--list-tests", action="store_true", help="list the tests found for each AC")
    args = parser.parse_args()

    story_title, story_acs = parse_story(args.story)
    tickets = load_tickets(args.tickets, args.story)

    outcome, broken = {}, set()
    if args.run:
        outcome.update(run_go_tests(args.src, broken))
    for path in args.results:
        outcome.update(load_results_file(path, broken))
    by_ac = tests_by_ac(outcome)

    selected = tickets
    if args.ticket or args.plan:
        wanted = set(args.ticket)
        selected = [t for t in tickets if t["id"] in wanted or (args.plan and t["plan"].startswith(args.plan))]
        unknown = wanted - {t["id"] for t in tickets}
        if unknown:
            fail_input(f"no ticket for this story with id {', '.join(sorted(unknown))}")
        if not selected:
            fail_input(f"no ticket for this story has a plan starting with {args.plan}")
    scoped = bool(args.ticket or args.plan)
    scope_acs = sorted({ac for t in selected for ac in t["acs"]}) if scoped else sorted(story_acs)

    rows = []
    status_of = {}
    for ac in scope_acs:
        naming = [(t["id"], ac in t["deferred"]) for t in tickets if ac in t["acs"]]
        results = by_ac.get(ac, [])
        status_of[ac] = ac_status(results, naming)
        ticket_cell = ", ".join(f"{tid} (deferred)" if deferred else tid for tid, deferred in naming) or "—"
        counts = [f"{sum(1 for _, r in results if r == k)} {k}" for k in ("pass", "fail", "skip")]
        test_cell = ", ".join(c for c in counts if not c.startswith("0 ")) or "none"
        rows.append(f"| {ac} | {story_acs.get(ac, '(not in story)')} | {ticket_cell} | {test_cell} | {status_of[ac]} |")

    scope_label = f"tickets {', '.join(t['id'] for t in selected)}" if scoped else "whole story"
    print(f"# AC coverage — {story_title}\n")
    print(f"Scope: {scope_label} ({len(scope_acs)} ACs). Tests read: {len(outcome)}.\n")
    print("| AC | Title | Tickets | Tests | Status |")
    print("|---|---|---|---|---|")
    print("\n".join(rows))
    order = ["pass", "partial", "deferred", "fail", "skipped", "missing", "not started"]
    print("\nSummary: " + " · ".join(f"{s} {list(status_of.values()).count(s)}" for s in order))

    if args.list_tests:
        print("\n## Tests by AC\n")
        for ac in scope_acs:
            for name, result in sorted(by_ac.get(ac, [])):
                print(f"- {ac} `{name}` — {result}")

    if broken:
        print(f"\nPackages that failed without running their tests: {', '.join(sorted(broken))}")
    unknown_acs = sorted(set(by_ac) - set(story_acs))
    if unknown_acs:
        print(f"\nWarning: tests name ACs that are not in the story: {', '.join(unknown_acs)}")

    if not args.check:
        return 0
    problems = [f"package {pkg} broken" for pkg in sorted(broken)]
    if scoped:
        for ticket in selected:
            for ac in ticket["acs"]:
                status = status_of[ac]
                has_pass = any(r == "pass" for _, r in by_ac.get(ac, []))
                if status in ("fail", "skipped") or (not has_pass and ac not in ticket["deferred"]):
                    problems.append(f"{ticket['id']} {ac} {status}")
    else:
        for status in ("fail", "skipped", "missing", "partial", "deferred", "not started"):
            ids = [ac for ac, s in status_of.items() if s == status]
            if len(ids) > 8:
                problems.append(f"{status}: {len(ids)} ACs")
            elif ids:
                problems.append(f"{status}: {', '.join(ids)}")
    if problems:
        print(f"\nCheck: FAIL ({'; '.join(problems)})")
        return 1
    print("\nCheck: PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())

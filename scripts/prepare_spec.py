#!/usr/bin/env python3
"""Make this SDK's openapi.yaml from the Meadow API's full OpenAPI file.

    scripts/prepare_spec.py <full openapi.yaml> [--source-commit <sha>]

It writes ./openapi.yaml. The SDK covers Meadow's own operations, so the
model routes (the Models tag) and the components only they use are left
out: callers keep the official OpenAI and Anthropic SDKs for model calls.
The operations the SDK has no method for yet (EXCLUDED_OPERATIONS and the
other EXCLUDED_ names) are left out the same way.

The examples in the API's file were recorded against a running server.
This copy is public, so every example value is rebuilt from made-up
patterns: ids keep their prefix and length and become zeros plus a few hex
digits of their hash, timestamps run one minute apart from
2026-01-01T00:00:00Z in their original order, measurements are rounded to
one significant digit, and notes on how an example was recorded are
dropped. spec_examples_test.go checks the result.

The same input always gives the same output. Needs Python 3.10 or newer
and PyYAML 6.0.3; scripts/update-spec runs it with both.
"""
from __future__ import annotations

import argparse
import hashlib
import math
import re
import sys
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path

import yaml

# Example ids and other recorded values. An id is made up when its random
# part starts with zeros (`prj_0000a1b2`, `img_00c4`). A value in ALLOWED is
# kept as it is.

ALLOWED: frozenset[str] = frozenset()
MEADOW_PREFIXES = "mch|net|prj|key|img|exec|exe|bctx|ctx|evt|whevt|req|acct|bud|aud|msg|rs"


@dataclass(frozen=True)
class Rule:
    """One kind of value. `pattern` has a `val` group and may have `pre` and
    `post` groups, which the fix keeps."""

    name: str
    pattern: re.Pattern[str]
    upper: bool = False
    # A value this returns True for is accepted. None: never accepted.
    accept: Callable[[str], bool] | None = None
    # The replacement for `val`. None: a made-up value of the same shape.
    replace: Callable[[str], str] | None = None


def looks_made_up(value: str) -> bool:
    chars = [c for c in value if c.isalnum()]
    need = min(4, len(chars) - 2)
    return all(c == "0" for c in chars[:need])


def made_up(value: str, upper: bool = False) -> str:
    """Zeros, then the last two to four characters from the value's hash.
    Separators stay where they are."""
    digest = hashlib.sha256(value.encode()).hexdigest()
    if upper:
        digest = digest.upper()
    places = [i for i, c in enumerate(value) if c.isalnum()]
    keep = max(2, min(4, len(places) - 4))
    zeros = len(places) - keep
    chars = list(value)
    for n, i in enumerate(places):
        chars[i] = "0" if n < zeros else digest[n - zeros]
    return "".join(chars)


RULES = (
    Rule(
        "meadow id",
        re.compile(rf"\b(?P<pre>(?:{MEADOW_PREFIXES})_)(?P<val>[0-9a-f]{{4,}})\b"),
        accept=looks_made_up,
    ),
    Rule("modal id", re.compile(r"\b(?P<pre>(?:sb|im|ta)-)(?P<val>[A-Za-z0-9]{10,})\b"), True, looks_made_up),
    Rule(
        "time-sortable id",
        re.compile(r"\b(?P<pre>(?:mch|prj|key|img|req|msg|toolu)_)(?P<val>01[0-9A-Za-z]{4,})\b"),
    ),
    Rule("provider id", re.compile(r"\b(?P<pre>(?:chatcmpl|gen|resp)-)(?P<val>[0-9A-Za-z]{8,})\b"), True, looks_made_up),
    Rule(
        "uuid",
        re.compile(
            r"(?<![0-9A-Za-z])(?P<val>[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?![0-9A-Za-z])"
        ),
        accept=looks_made_up,
    ),
    Rule(
        "short dashed id",
        re.compile(r"(?<![0-9a-f])(?=[0-9a-f-]{0,12}[a-f])(?P<val>[0-9a-f]{8}-[0-9a-f]{4})(?![0-9a-f]|-[0-9a-f])"),
        accept=looks_made_up,
    ),
    Rule("fingerprint", re.compile(r"(?<![0-9A-Za-z])(?P<val>[0-9a-f]{64})(?![0-9A-Za-z])"), accept=looks_made_up),
    Rule(
        "hex id",
        re.compile(
            r"(?<![0-9A-Za-z_.:/-])(?<!commit )(?=[0-9a-f]{0,7}[a-f])(?=[0-9a-f]{0,7}[0-9])"
            r"(?P<val>[0-9a-f]{8})(?![0-9A-Za-z_-])"
        ),
        accept=looks_made_up,
    ),
    Rule(
        "cursor",
        re.compile(r"(?P<pre>\bnext_cursor[\"']?\s*:\s*[\"']?|\bcursor=)(?P<val>[A-Za-z0-9_=+/%-]{6,})"),
        accept=looks_made_up,
    ),
    Rule("microseconds", re.compile(r"(?P<pre>\d{2}:\d{2}:\d{2}\.\d{3})(?P<val>\d+)"), replace=lambda _: ""),
    Rule(
        "host",
        re.compile(r"\b(?P<val>[a-z]\d{2,})(?P<post>\.(?:[a-z0-9-]+\.)*example)\b"),
        replace=lambda _: "host",
    ),
    Rule("port", re.compile(r"(?P<pre>\bport[\"']?\s*:\s*)(?P<val>[1-6]\d{4})\b"), replace=lambda _: "2222"),
)


def is_real(rule: Rule, match: re.Match[str]) -> bool:
    if match.group(0) in ALLOWED:
        return False
    return not (rule.accept and rule.accept(match.group("val")))


def _fixed(rule: Rule, match: re.Match[str]) -> str:
    if not is_real(rule, match):
        return match.group(0)
    value = match.group("val")
    new = rule.replace(value) if rule.replace else made_up(value, rule.upper)
    groups = match.groupdict()
    return (groups.get("pre") or "") + new + (groups.get("post") or "")


def scrub_ids(text: str) -> str:
    """Replace every id and other recorded value in text with a made-up one.
    The same value always maps to the same made-up value, so examples that
    refer to each other still agree."""
    for rule in RULES:
        text = rule.pattern.sub(lambda m, rule=rule: _fixed(rule, m), text)
    return text


# The spec copy.

EXCLUDED_TAGS = frozenset({"Models", "MCP secrets", "Provider webhooks", "Service"})
# Operations this SDK has no method for yet. Each id must be in the API's
# spec, so a stale entry fails the script. An operation the API adds lands in
# the copy, and coverage_test.go fails until it gets a method or a line here.
EXCLUDED_PATH_PREFIXES = ("/v1/providers/starsling/",)
EXCLUDED_OPERATIONS = frozenset(
    {
        # Machines: exec attach and ports, the extra file calls, code contexts.
        "attachExec",
        "listExecPorts",
        "chmodFile",
        "setFilePermissions",
        "createSymlink",
        "searchFileContents",
        "searchFiles",
        "findInFiles",
        "replaceInFiles",
        "bulkWriteFiles",
        "bulkReadFiles",
        "signFileLink",
        "revokeFileLinks",
        "watchFiles",
        "listMachineCodeContexts",
        "deleteMachineCodeContext",
        "restartMachineCodeContext",
        # Machines: desktop detail, recordings, MCP, mounts and sidecars.
        "getDesktopInfo",
        "listDesktopWindows",
        "getDesktopA11yTree",
        "findDesktopA11yNodes",
        "runDesktopA11yAction",
        "listDesktopRecordings",
        "startDesktopRecording",
        "deleteDesktopRecording",
        "stopDesktopRecording",
        "downloadDesktopRecording",
        "createMCPToken",
        "mountMachineSnapshot",
        "unmountMachineSnapshot",
        "listMachineSidecars",
        "startMachineSidecar",
        "getMachineSidecar",
        "terminateMachineSidecar",
        "execInMachineSidecar",
        "downloadMachineSidecarFile",
        "uploadMachineSidecarFile",
        # Volumes, providers and images.
        "forkVolume",
        "getProviderAccountFacts",
        "listProviderTemplates",
        "cleanupProviderTemplates",
        "listProviderTemplateTags",
        "assignProviderTemplateTags",
        "deleteProviderTemplateTags",
        "getImageBuildLogs",
        # Keys, provider keys and people.
        "createMyWorkspace",
        "createPlaygroundKey",
        "putProviderKeyZDR",
        "deleteProviderKeyZDR",
        "startBoatOAuth",
        "finishBoatOAuth",
        "signOut",
        # Machine connections, environments, agent conversations and private agent logins.
        "createMachineConnection",
        "deleteMachineConnection",
        "listMachineConversations",
        "promptMachineAgent",
        "steerMachineAgent",
        "interruptMachineAgent",
        "streamMachineEvents",
        "startMachineAgentLogin",
        "getMachineAgentLogin",
        "submitMachineAgentLoginCode",
        "cancelMachineAgentLogin",
        "listMachineEnvironments",
        "createMachineEnvironment",
        "getMachineEnvironment",
        "updateMachineEnvironment",
        "deleteMachineEnvironment",
        "addMachineEnvironmentRepo",
        "deleteMachineEnvironmentRepo",
        # Dashboard-only machine routes.
        "dashboardRouteMachine",
        "dashboardRunMachine",
        "dashboardPauseMachine",
        "dashboardResumeMachine",
        "dashboardExtendMachine",
        # CI installations, jobs, caches, conformance and webhooks.
        "listCIInstallations",
        "createCIInstallation",
        "updateCIInstallation",
        "deleteCIInstallation",
        "listCIJobs",
        "runCIConformance",
        "purgeCICaches",
        "receiveGitHubCIWebhook",
        "consumeCIOAuthNonce",
        # BYOC pairings, nodes and node agent protocol.
        "createBYOCPairing",
        "approveBYOCPairing",
        "pollBYOCPairing",
        "cancelBYOCPairing",
        "listBYOCNodes",
        "revokeBYOCNode",
        "byocAgentHeartbeat",
        "byocAgentPoll",
        "byocAgentPrepareAck",
        "byocAgentStartAck",
        "byocAgentComplete",
    }
)
METHODS = ("get", "put", "post", "delete", "options", "head", "patch", "trace")
SOURCE = "# Source: api/openapi.yaml of the Meadow API at commit {commit}.\n"
HEADER = (
    "# The part of the Meadow API's OpenAPI spec that this SDK covers: every\n"
    "# operation it has a method for, and the components they use. Model\n"
    "# calls use the official OpenAI and Anthropic SDKs with Meadow's base URL.\n"
    "# The examples are illustrative: their ids, tokens and secrets are not\n"
    "# real. This file is generated from Meadow's spec: do not edit it.\n"
)
# Sections of info.description about how the examples were captured. They are
# notes for Meadow's own docs, not for an SDK user, and are left out.
DROPPED_SECTIONS = ("About the examples",)


def load_yaml(text: str):
    # OpenAPI 3.1 follows YAML 1.2 where only true/false are booleans, not
    # YAML 1.1's on/off/yes/no (e.g. AlertDeliveryState includes "off").
    class YAML12Loader(yaml.SafeLoader):
        yaml_implicit_resolvers = {
            ch: [(tag, regexp) for tag, regexp in resolvers if tag != "tag:yaml.org,2002:bool"]
            for ch, resolvers in yaml.SafeLoader.yaml_implicit_resolvers.items()
        }

    YAML12Loader.add_implicit_resolver(
        "tag:yaml.org,2002:bool",
        re.compile(r"^(?:true|True|TRUE|false|False|FALSE)$"),
        list("tTfF"),
    )
    return yaml.load(text, Loader=YAML12Loader)


def dump_yaml(doc) -> str:
    class Dumper(yaml.SafeDumper):
        pass

    def str_presenter(dumper, data):
        style = "|" if "\n" in data else None
        return dumper.represent_scalar("tag:yaml.org,2002:str", data, style=style)

    Dumper.add_representer(str, str_presenter)
    return yaml.dump(doc, Dumper=Dumper, sort_keys=False, allow_unicode=True, width=1000)


def _refs(node, found: set[tuple[str, str]]) -> None:
    if isinstance(node, dict):
        ref = node.get("$ref")
        if isinstance(ref, str) and ref.startswith("#/components/"):
            kind, _, name = ref[len("#/components/"):].partition("/")
            found.add((kind, name))
        for value in node.values():
            _refs(value, found)
    elif isinstance(node, list):
        for value in node:
            _refs(value, found)


def filter_spec(spec: dict) -> dict:
    """The operations outside EXCLUDED_TAGS, EXCLUDED_PATH_PREFIXES and
    EXCLUDED_OPERATIONS, and the components they reach."""
    out = {k: v for k, v in spec.items() if k not in ("paths", "components", "tags", "webhooks")}
    paths = {}
    seen: set[str] = set()
    for path, item in spec.get("paths", {}).items():
        kept = {}
        for key, value in item.items():
            if key in METHODS:
                seen.add(value.get("operationId", ""))
            if key in METHODS and (
                EXCLUDED_TAGS & set(value.get("tags", []))
                or path.startswith(EXCLUDED_PATH_PREFIXES)
                or value.get("operationId") in EXCLUDED_OPERATIONS
            ):
                continue
            kept[key] = value
        if any(key in METHODS for key in kept):
            paths[path] = kept
    stale = sorted(EXCLUDED_OPERATIONS - seen)
    if stale:
        raise SystemExit(f"prepare_spec.py: EXCLUDED_OPERATIONS names operations the spec lacks: {', '.join(stale)}")
    out["paths"] = paths
    if spec.get("webhooks"):
        out["webhooks"] = spec["webhooks"]
    if spec.get("tags"):
        out["tags"] = [t for t in spec["tags"] if t.get("name") not in EXCLUDED_TAGS]

    components = spec.get("components", {})
    reached: set[tuple[str, str]] = set()
    _refs(paths, reached)
    _refs(out.get("webhooks", {}), reached)
    while True:
        more = set(reached)
        for kind, name in reached:
            _refs(components.get(kind, {}).get(name), more)
        if more == reached:
            break
        reached = more
    kept_components = {}
    for kind, items in components.items():
        if kind == "securitySchemes":
            kept_components[kind] = items
            continue
        kept = {name: value for name, value in items.items() if (kind, name) in reached}
        if kept:
            kept_components[kind] = kept
    missing = sorted(f"{k}/{n}" for k, n in reached if n not in components.get(k, {}))
    if missing:
        raise SystemExit(f"prepare_spec.py: the spec refers to components it does not define: {', '.join(missing)}")
    out["components"] = kept_components
    return out


CAPTURE_NOTE = re.compile(
    r"\s*\((?:[^()]*\b(?:captured live|by hand|replaced|shortened)\b[^()]*)\)"
    r"|,\s*(?:shortened|cut|trimmed)\b"
    r"|(?:(?<=[.!?])|^)\s*[^.!?()]*\b(?:added by hand|captured live|written by hand|is replaced here|captured)\b"
    r"[^.!?()]*[.!?]?",
    re.I,
)
# Descriptions that say an example was captured. The SDK copy states the
# behaviour without the capture.
CAPTURE_PROSE = (
    (re.compile(r"\bA captured stream of\b"), "A stream of"),
    (re.compile(r"\s*The examples below were\s+captured before `request_id` was added and do not show it\."), ""),
    # A pointer to a file of the API's own repository means nothing here.
    (re.compile(r"\s*\(`docs/[^`]*`\)"), ""),
    # How one Meadow deployment is set up today is not a fact about the API.
    (
        re.compile(
            r"On the hosted beta both\s+are unset today, so person sign-in is off there\.\s+"
            r"That is a setting of the beta:\s+the People operations"
        ),
        "The People operations",
    ),
)
# Placeholders that say a captured value was removed, such as mdw_REPLACED.
PLACEHOLDER = re.compile(r"REPLACED")
FRACTIONAL_TIME = re.compile(r"^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)\.\d+(Z|[+-]\d\d:\d\d)$")


def neutralize(node):
    """Walk the spec: strip capture notes from descriptions, rename
    REPLACED placeholders to EXAMPLE, and drop fractional seconds from
    example timestamps. Returns the new node."""
    if isinstance(node, dict):
        out = {}
        for key, value in node.items():
            if key == "description" and isinstance(value, str):
                for pattern, new in CAPTURE_PROSE:
                    value = pattern.sub(new, value)
            out[key] = neutralize(value)
        return out
    if isinstance(node, list):
        return [neutralize(value) for value in node]
    if isinstance(node, str):
        node = PLACEHOLDER.sub("EXAMPLE", node)
        return FRACTIONAL_TIME.sub(r"\1\2", node)
    return node


# Every example value in an SDK's spec copy is built from these synthetic
# patterns, so none reads as captured. synthesize() applies them and
# synthetic_violations() checks them.
DATETIME = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)")
SYNTHETIC_DATETIME = re.compile(r"^2026-01-(0[1-9]|1\d|2[0-8])T\d\d:\d\d:00Z$")
# Integers kept as written: protocol values, not measurements.
KEEP_INT_KEYS = frozenset(
    {"status", "exit_code", "port", "sequence_number", "output_index", "content_index", "index", "version"}
)
SMALL_INT = 20
# A run of 8 or more letters and digits that mixes both reads as a token or a
# captured id, unless it is a made-up id (zeros, then up to four hex digits).
MIXED_RUN = re.compile(r"[A-Za-z0-9]{8,}")
MADE_UP_RUN = re.compile(r"^0{4,}[0-9a-f]{0,4}$|^0{4,}[0-9A-F]{0,4}$")


def round_one_digit(value: float) -> float:
    """``value`` rounded to one significant digit: 1930 -> 2000, 0.00205 -> 0.002."""
    if value == 0:
        return value
    exponent = math.floor(math.log10(abs(value)))
    return round(value, -exponent)


def one_digit(value: float) -> bool:
    return value == round_one_digit(value)


def synthetic_datetime(index: int) -> str:
    """The index-th synthetic timestamp: one minute apart from 2026-01-01T00:00:00Z."""
    day, minute = divmod(index, 24 * 60)
    return f"2026-01-{day + 1:02d}T{minute // 60:02d}:{minute % 60:02d}:00Z"


def _synth_value(node, key: str | None = None):
    if isinstance(node, dict):
        return {k: _synth_value(v, k) for k, v in node.items()}
    if isinstance(node, list):
        return [_synth_value(v, key) for v in node]
    if isinstance(node, bool) or node is None:
        return node
    if isinstance(node, int):
        if key in KEEP_INT_KEYS or abs(node) <= SMALL_INT:
            return node
        return int(round_one_digit(node))
    if isinstance(node, float):
        return round_one_digit(node)
    if isinstance(node, str) and key == "last4":
        return "0000"
    if isinstance(node, str):
        return MIXED_RUN.sub(_made_up_run, node)
    return node


def _made_up_run(match: re.Match[str]) -> str:
    """A run of letters and digits that reads as a token or an unprefixed id
    becomes a made-up one of the same length."""
    run = match.group(0)
    mixed = any(c.isdigit() for c in run) and any(c.isalpha() for c in run)
    return made_up(run) if mixed and not MADE_UP_RUN.match(run) else run


def synthesize(node):
    """Rebuild the numbers and key suffixes of every example (``example``
    and ``examples`` values) from the synthetic patterns. Timestamps are
    rebuilt over the whole text by synthesize_datetimes."""
    if isinstance(node, dict):
        return {
            k: _synth_value(v) if k in ("example", "examples") else synthesize(v) for k, v in node.items()
        }
    if isinstance(node, list):
        return [synthesize(v) for v in node]
    return node


def synthesize_datetimes(text: str) -> str:
    """Replace every full timestamp with a synthetic one, keeping their order:
    the earliest becomes 2026-01-01T00:00:00Z, the next one minute later."""
    found = sorted({m.group(0) for m in DATETIME.finditer(text)}, key=lambda s: (s[:19], s))
    mapping = {value: synthetic_datetime(i) for i, value in enumerate(found)}
    return DATETIME.sub(lambda m: mapping[m.group(0)], text)


def synthetic_violations(spec) -> list[str]:
    """Every example value in ``spec`` that is not built from the synthetic
    patterns, as ``path: value``."""
    out: list[str] = []

    def check(node, path: str, key: str | None) -> None:
        if isinstance(node, dict):
            for k, v in node.items():
                check(v, f"{path}.{k}", k)
        elif isinstance(node, list):
            for i, v in enumerate(node):
                check(v, f"{path}[{i}]", key)
        elif isinstance(node, bool) or node is None:
            return
        elif isinstance(node, int):
            if key not in KEEP_INT_KEYS and abs(node) > SMALL_INT and not one_digit(node):
                out.append(f"{path}: {node}")
        elif isinstance(node, float):
            if not one_digit(node):
                out.append(f"{path}: {node}")
        elif isinstance(node, str):
            if key == "last4" and node != "0000":
                out.append(f"{path}: {node}")
            for m in DATETIME.finditer(node):
                if not SYNTHETIC_DATETIME.match(m.group(0)):
                    out.append(f"{path}: {m.group(0)}")
            for m in MIXED_RUN.finditer(node):
                run = m.group(0)
                mixed = any(c.isdigit() for c in run) and any(c.isalpha() for c in run)
                if mixed and not MADE_UP_RUN.match(run):
                    out.append(f"{path}: {run}")

    def walk(node, path: str) -> None:
        if isinstance(node, dict):
            for k, v in node.items():
                if k in ("example", "examples"):
                    check(v, f"{path}.{k}", None)
                else:
                    walk(v, f"{path}.{k}")
        elif isinstance(node, list):
            for i, v in enumerate(node):
                walk(v, f"{path}[{i}]")

    walk(spec, "$")
    return out


def clean_summary(text: str) -> str:
    """An example summary without notes on how it was captured, such as
    "(not captured live)" or "The status field was added by hand."."""
    cleaned = CAPTURE_NOTE.sub("", text).strip()
    return cleaned or "Example"


def clean_examples(node) -> None:
    if isinstance(node, dict):
        examples = node.get("examples")
        if isinstance(examples, dict):
            for example in examples.values():
                if isinstance(example, dict) and isinstance(example.get("summary"), str):
                    example["summary"] = clean_summary(example["summary"])
        for value in node.values():
            clean_examples(value)
    elif isinstance(node, list):
        for value in node:
            clean_examples(value)


def drop_sections(description: str) -> str:
    """info.description without the `## ` sections named in DROPPED_SECTIONS."""
    out: list[str] = []
    skipping = False
    for line in description.split("\n"):
        if line.startswith("## "):
            skipping = line[3:].strip() in DROPPED_SECTIONS
        if not skipping:
            out.append(line)
    return "\n".join(out)


def spec_text(full: str) -> str:
    """The SDK's spec copy, made from the text of the full spec."""
    spec = filter_spec(load_yaml(full))
    info = spec.get("info", {})
    if isinstance(info.get("description"), str):
        info["description"] = drop_sections(info["description"])
    clean_examples(spec)
    spec = synthesize(neutralize(spec))
    return HEADER + synthesize_datetimes(scrub_ids(dump_yaml(spec)))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("spec", type=Path, help="the full openapi.yaml of the Meadow API")
    parser.add_argument("--source-commit", help="the API commit the file comes from, recorded in the header")
    parser.add_argument("--out", type=Path, default=Path(__file__).resolve().parent.parent / "openapi.yaml")
    args = parser.parse_args(argv)
    text = spec_text(args.spec.read_text(encoding="utf-8"))
    if args.source_commit:
        if not re.fullmatch(r"[0-9a-f]{7,40}", args.source_commit):
            print("prepare_spec.py: --source-commit must be a git commit id", file=sys.stderr)
            return 2
        text = SOURCE.format(commit=args.source_commit) + text
    problems = synthetic_violations(load_yaml(text))
    if problems:
        for line in problems[:20]:
            print(f"prepare_spec.py: not synthetic: {line}", file=sys.stderr)
        return 1
    args.out.write_text(text, encoding="utf-8")
    print(f"prepare_spec.py: wrote {args.out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())

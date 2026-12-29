"""Compare KuBuddy observation rows with a historical review snapshot, never a live binding."""
import argparse
from dataclasses import replace
import hashlib
import json
from pathlib import Path

from source import Access, Attempt, LIMIT, SECOND, selector

HERE = Path(__file__).resolve().parent
UPSTREAM = "0694c69a83ac4f808800117e246048a320480ad33a374c58fd6eea4db68f5646"


def extract(path):
    raw = path.read_bytes()
    if hashlib.sha256(raw).hexdigest() != UPSTREAM:
        raise ValueError("requires the pinned, independently scored B08 sample")
    data = json.loads(raw)
    snapshots = {}
    for row in data["cases"]:
        site = data["sites"][row["site"]]
        observed = row["sdk"]
        snapshots[row["case"]] = {
            "source": data["source"], "registration": observed["registration"],
            "anchor": site["anchor"], "revision": "fixture-" + row["site"],
            "namespace": observed["namespace"], "root_uid": observed["root_uid"],
            "replica_set_uid": observed["replica_set_uid"], "pod_uid": observed["pod_uid"],
            "container": "app", "from_ns": row["start_ns"], "at_ns": row["node"]["at_ns"],
            "until_ns": row["end_ns"],
        }
    return snapshots


def run(rows):
    access = Access()
    report = {"b08_sha256": UPSTREAM, "positive": [], "denied": []}
    for name, snap in rows.items():
        trace = "case-" + name
        trial = Attempt(snap, access, trace)
        out = trial.consume(snap, access, SECOND)
        if out != selector(snap):
            raise ValueError("missing authorized result " + name)
        report["positive"].append(dict(case=name, selector=out, audit=trial.audit))
    snap = rows["pulse"]
    for name, changes, fields, when in [
        ("wrong-audience", {"audience": "other"}, {}, SECOND),
        ("wrong-reader", {"service": "general-reader"}, {}, SECOND),
        ("wrong-use", {"purpose": "approval"}, {}, SECOND),
        ("revoked", {"grant": False}, {}, SECOND),
        ("no-policy", {"policy": False}, {}, SECOND),
        ("history-revoked", {"historical_read": False}, {}, SECOND),
        ("rebound", {"binding_active": False}, {}, SECOND),
        ("disabled", {"enabled": False}, {}, SECOND),
        ("unknown-account", {"mapping_proved": False}, {}, SECOND),
        ("login-changed", {"session": "later"}, {}, SECOND),
        ("actor-changed", {"subject": "person-2"}, {}, SECOND),
        ("tenant-changed", {"directory": "org-2"}, {}, SECOND),
        ("incomplete", {"complete": False}, {}, SECOND),
        ("expired", {}, {}, LIMIT),
        ("reimported", {}, {"registration": "new"}, SECOND),
        ("new-source", {}, {"source": "new"}, SECOND),
        ("other-cluster", {}, {"anchor": rows["control"]["anchor"]}, SECOND),
        ("new-revision", {}, {"revision": "fixture-new"}, SECOND),
        ("recreated", {}, {"pod_uid": rows["rebuilt"]["pod_uid"]}, SECOND),
        ("parent-replaced", {}, {"root_uid": rows["new-root"]["root_uid"]}, SECOND),
        ("window-moved", {}, {"from_ns": snap["from_ns"]-1}, SECOND),
        ("retry-after-loss", {}, {}, SECOND),
        ("already-consumed", {}, {}, SECOND),
        ("stopped", {}, {}, SECOND),
    ]:
        trial = Attempt(snap, access, "case-" + name)
        if name == "stopped":
            trial.stop(1)
        if name in ("already-consumed", "retry-after-loss"):
            lost = name == "retry-after-loss"
            first = trial.consume(snap, access, 1, return_lost=lost)
            if (first is None) != lost:
                raise ValueError("first consumption")
        out = trial.consume({**snap, **fields}, replace(access, **changes), when)
        if out is not None:
            raise ValueError("unexpected disclosure " + name)
        report["denied"].append(dict(case=name, display="unavailable", audit=trial.audit))
    return report


def check(path, data, write):
    if write:
        path.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    if json.loads(path.read_bytes()) != data:
        raise ValueError("drift in " + path.name)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--b08", type=Path, help="path to deploy/scripts/ci/b08/sample.json")
    cli.add_argument("--write", action="store_true")
    args = cli.parse_args()
    src = HERE/"observations.json"
    if args.write and not args.b08:
        cli.error("materialize only from the original B08 input")
    if args.b08:
        check(src, extract(args.b08), args.write)
    out = run(json.loads(src.read_bytes()))
    check(HERE/"handoffs.json", out, args.write)
    print("offline source", len(out["positive"]), "authorized,", len(out["denied"]), "unavailable")

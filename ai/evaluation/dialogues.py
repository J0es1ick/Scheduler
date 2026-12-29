import argparse
import json
from pathlib import Path

from ai.evaluation.compare import summary
from ai.evaluation.metrics.memory import (
    audit_score,
    origin_score,
    reference_accuracy,
    state_score,
)
from ai.evaluation.metrics.quality import (
    clarification_score,
    compare,
    decision_score,
    first_turns,
    historical_losses,
    score,
    streaks,
)
from ai.evaluation.metrics.recovery import (
    after_mistakes,
    compare_recovery,
    recovery_score,
    recovery_steps,
)
from ai.runtime import Model
from ai.training.corpus import TEST_FILES


def evaluate(model, baseline, candidate, singles):
    versions = {"baseline": baseline["version"], "candidate": candidate["version"]}
    if model.version != candidate["version"] or versions != singles["versions"]:
        raise ValueError("model versions differ")
    single_rows = [r for s in TEST_FILES for r in singles[s]["examples"]]
    report = dict(versions=versions, singles=summary(single_rows, singles["confidence_threshold"]))
    if candidate.get("replayed_version", baseline["version"]) != baseline["version"]:
        raise ValueError("unexpected replay model")
    names = ["legacy", "unseen", "recheck", "long", "extended"]
    if "recovery" in baseline or "recovery" in candidate:
        names.append("recovery")
    tagged = (
        "conflicts",
        "blind",
        "judgement",
        "field16",
        "field17",
        "field18",
        "field19",
        "field20",
        "field21",
        "field21b",
        "field22",
        "field22fault",
        "field23",
        "field23b",
        "field23c",
        "field23d",
        "field24",
        "field24b",
        "field24fault",
        "field25",
        "field25b",
        "field25audit",
        "field25clean",
        "field25barrier",
        "field26",
        "field26b",
        "field27",
    )
    for suite in tagged:
        if suite in baseline or suite in candidate:
            names.append(suite)
    for name in names:
        old, new = baseline[name]["Turns"], candidate[name]["Turns"]
        details = compare(old, new)
        details["opening"] = compare(list(first_turns(old)), list(first_turns(new)))
        if name in ("field25audit", "field25clean", "field25barrier"):
            if any(a["Before"] != b["Before"] for a, b in zip(old, new, strict=True)):
                raise ValueError("unmatched automatic correction states")
            details["automatic"] = audit_score(new, name == "field25audit")
        if name in ("field22fault", "field24fault"):
            details["by_step"] = recovery_steps(old, new)
        if name == "field24fault":
            details["origins"] = origin_score(new)
        details["state"] = dict(baseline=state_score(old), candidate=state_score(new))
        details["error_streaks"] = dict(baseline=streaks(old), candidate=streaks(new))
        details["without_history"] = score(candidate[name + "_without_history"]["Turns"])
        details["after_own_mistakes"] = dict(
            baseline=recovery_score(after_mistakes(old)), candidate=recovery_score(after_mistakes(new))
        )
        if "replayed_version" in candidate:
            details["same_failed_context"] = compare_recovery(old, candidate[name + "_replayed"])
        tags = sorted({r["Tag"] for r in new if r["Tag"]})
        if tags:
            details["by_tag"] = {
                tag: compare([r for r in old if r["Tag"] == tag], [r for r in new if r["Tag"] == tag])
                for tag in tags
            }
            details["reference_with_gold_history"] = reference_accuracy(model, new)
        if name in tagged:
            details["clarifications"] = dict(
                baseline=clarification_score(old), candidate=clarification_score(new)
            )
        if name + "_decisions" in candidate and model.judge:
            details["confidence"] = decision_score(old, candidate[name + "_decisions"]["Turns"] or [])
        report[name] = details
    for experiment in ("controlled", "retries", "mistakes"):
        if experiment not in baseline and experiment not in candidate:
            continue
        old, new = baseline[experiment]["Turns"], candidate[experiment]["Turns"]
        for b, a in zip(old, new, strict=True):
            if any(b[key] != a[key] for key in ("Before", "Case", "Text", "Want", "Tag")):
                raise ValueError(f"{experiment} states differ")
        report[experiment] = dict(baseline=recovery_score(old), candidate=recovery_score(new))
        report[experiment]["by_tag"] = {
            tag: dict(
                baseline=recovery_score(r for r in old if r["Tag"] == tag),
                candidate=recovery_score(r for r in new if r["Tag"] == tag),
            )
            for tag in sorted({r["Tag"] for r in new})
        }
    return report


def main():
    parser = argparse.ArgumentParser()
    for arg in ("model", "baseline", "candidate", "singles", "out"):
        parser.add_argument("--" + arg, type=Path, required=True)
    parser.add_argument("--earlier", type=Path)
    args = parser.parse_args()
    reports = [
        json.loads(path.read_text(encoding="utf-8")) for path in (args.baseline, args.candidate, args.singles)
    ]
    report = evaluate(Model.load(args.model), *reports)
    if args.earlier:
        earlier = json.loads(args.earlier.read_text(encoding="utf-8"))
        report["historical_losses"] = historical_losses(earlier, reports[0], reports[1])
    with args.out.open("x", encoding="utf-8") as file:
        json.dump(report, file, indent=2)
        file.write("\n")


if __name__ == "__main__":
    main()

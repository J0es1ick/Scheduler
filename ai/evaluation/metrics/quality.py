def score(rows):
    failed = {r["Case"] for r in rows if not r["Match"]}
    chains = len({r["Case"] for r in rows})
    return dict(
        correct=sum(r["Match"] for r in rows), turns=len(rows), complete=chains - len(failed), chains=chains
    )


def compare(before, after):
    fixed = lost = 0
    for b, a in zip(before, after, strict=True):
        if any(b[key] != a[key] for key in ("Case", "Text", "Want")):
            raise ValueError("dialogue fixtures differ")
        fixed += a["Match"] and not b["Match"]
        lost += b["Match"] and not a["Match"]
    return dict(baseline=score(before), candidate=score(after), fixed=fixed, regressed=lost)


def first_turns(rows):
    seen = set()
    for row in rows:
        if row["Case"] not in seen:
            yield row
            seen.add(row["Case"])


def streaks(rows):
    previous = None
    length = max_length = repeated = total = 0
    for row in rows:
        if row["Case"] != previous:
            length = 0
            previous = row["Case"]
        if row["Match"]:
            length = 0
            continue
        total += length == 0
        repeated += length > 0
        length += 1
        max_length = max(max_length, length)
    return dict(streaks=total, repeated=repeated, longest=max_length)


def historical_losses(earlier, baseline, candidate):
    result = {}
    for name in sorted(earlier.keys() & baseline.keys() & candidate.keys()):
        if name not in (
            "legacy",
            "unseen",
            "recheck",
            "long",
            "extended",
            "recovery",
            "conflicts",
            "blind",
            "judgement",
        ) and not name.startswith("field"):
            continue
        if "_" in name:
            continue
        before, prior, now = (data[name]["Turns"] for data in (earlier, baseline, candidate))
        compare(before, prior)
        compare(prior, now)
        losses = [i for i, t in enumerate(before) if t["Match"] and not prior[i]["Match"]]
        result[name] = dict(
            lost=len(losses),
            restored=sum(now[i]["Match"] for i in losses),
            remaining=[i for i in losses if not now[i]["Match"]],
        )
    return result


def decision_score(old, replay):
    from ai.training.dialogue.confidence.train import calibration

    rows = (r for r in old if r["Network"] and r["Resolved"] and r["Before"]["Date"])
    before, after, correct = [], [], []
    withheld = wrong = unavailable = 0
    for b, a in zip(rows, replay, strict=True):
        if any(a[k] != b[k] for k in ("Case", "Text", "Before", "Want", "Tag")):
            raise ValueError("calibration requires matched states")
        base = b["Network"]
        p = (a["Network"] or {}).get("reliability")
        if p is None:
            unavailable += 1
            continue
        before.append(min(base["confidence"], base.get("question_confidence", 0)))
        after.append(p)
        correct.append(b["Match"])
        if not a["Resolved"]:
            withheld += 1
            wrong += not b["Match"]
    if not correct:
        return dict(unavailable=unavailable)
    return dict(
        raw=calibration(before, correct),
        calibrated=calibration(after, correct),
        withheld=withheld,
        wrong_withheld=wrong,
        unavailable=unavailable,
        high_errors_before=sum(not hit and p >= 0.9 for hit, p in zip(correct, before)),
        high_errors_after=sum(not hit and p >= 0.9 for hit, p in zip(correct, after)),
    )


def clarification_score(rows):
    prompts = [(i, r) for i, r in enumerate(rows) if r["Want"].get("Pending")]
    solved = 0
    for i, r in prompts:
        replies = {"reply", "switch", "keep", "clear"} if r.get("Tag") == "unsure" else {"reply"}
        if i + 1 == len(rows) or rows[i + 1]["Tag"] not in replies or rows[i + 1]["Case"] != r["Case"]:
            raise ValueError("missing reply to clarification")
        solved += r["Match"] and rows[i + 1]["Match"]
    negatives = [r for r in rows if not r["Want"].get("Pending")]
    return dict(
        expected=len(prompts),
        targeted=sum(r["Match"] for _, r in prompts),
        guessed=sum(r["Resolved"] for _, r in prompts),
        solved=solved,
        negatives=len(negatives),
        unsolicited=sum(bool(r["Got"]["Pending"]) for r in negatives),
    )

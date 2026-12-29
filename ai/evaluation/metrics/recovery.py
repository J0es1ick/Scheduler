from ai.evaluation.metrics.quality import compare


def after_mistakes(rows):
    for prev, row in zip(rows, rows[1:]):
        if (
            row["Case"] == prev["Case"]
            and not prev["Match"]
            and prev["Want"]["Question"]["Kind"] != "skip"
            and row["Want"]["Question"]["Kind"] != "skip"
        ):
            yield row


def recovery_score(rows):
    rows = list(rows)
    return dict(correct=sum(r["Match"] for r in rows), turns=len(rows))


def compare_recovery(gold, replay):
    before = list(after_mistakes(gold))
    after = replay["Turns"] or []
    paired = list(zip(before, after, strict=True))
    for b, a in paired:
        if any(b[key] != a[key] for key in ("Before", "Case", "Text", "Want", "Tag")):
            raise ValueError("replay does not use the baseline state")
    return dict(
        baseline=recovery_score(before),
        candidate=recovery_score(after),
        fixed=sum(not b["Match"] and a["Match"] for b, a in paired),
        regressed=sum(b["Match"] and not a["Match"] for b, a in paired),
    )


def recovery_steps(old, new):
    if len(old) % 3 or len(old) != len(new):
        raise ValueError("expected three turns per injected error")
    for i in range(0, len(old), 3):
        if old[i]["Before"] != new[i]["Before"]:
            raise ValueError("different initial corruption")
        for rows in (old, new):
            block = rows[i : i + 3]
            if (
                len({t["Case"] for t in block}) != 1
                or block[0]["Tag"].split(".")[0] not in ("group", "date", "subject", "topic")
                or any(t["Tag"] != "follow" for t in block[1:])
            ):
                raise ValueError("expected a correction followed by two turns")
    return [compare(old[k::3], new[k::3]) for k in range(3)]

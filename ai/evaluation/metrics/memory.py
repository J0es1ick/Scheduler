from ai.dialogue import LIMIT
from ai.schema import tokenize
from ai.training.dialogue.history.sequences import Frame, state


def audit_score(rows, damaged):
    located = applied = corrected = 0
    for row in rows:
        field, delay = row["Tag"].split(".")
        audit = (row["Network"] or {}).get("audit")
        applied += audit is not None
        if damaged and audit == dict(field=field, source="hint", step=int(delay) + 1):
            located += 1
            corrected += row["Match"]
    return dict(
        total=len(rows),
        applied=applied,
        located=located,
        corrected=corrected,
        false_interventions=applied - located,
    )


def state_score(rows):
    queries = [r for r in rows if not r["Want"].get("Pending") and r["Want"]["Question"]["Kind"] != "skip"]
    fields = {
        "group": lambda q: q["Group"],
        "date": lambda q: q["Offset"],
        "subject": lambda q: q["Question"].get("Subject", ""),
        "intent": lambda q: q["Question"]["Kind"],
    }
    results = {}
    for key, value in fields.items():

        def metric(sample):
            return dict(
                correct=sum(r["Resolved"] and value(r["Got"]) == value(r["Want"]) for r in sample),
                turns=len(sample),
            )

        results[key] = metric(queries)
        if key == "subject":
            results["subject_present"] = metric([r for r in queries if value(r["Want"])])
    return results


def reference_accuracy(model, rows):
    cases = []
    previous = None
    frames = []
    for row in rows:
        if row["Case"] != previous:
            previous = row["Case"]
            frames = []
        want = row["Want"]
        q = want["Question"]
        if q["Kind"] == "skip" or want.get("Pending"):
            continue
        topic = q["Kind"] or "day"
        if row["Tag"] == "return":
            h = state(frames)
            index = h.topics.index(topic) + 1
            turn = model.recall.predict(tokenize(row["Text"]), h)
            hit = turn.get("reference") == index and turn["question"] == topic
            cases.append((index, hit))
        frames.insert(0, Frame(topic, want["Group"], str(want["Offset"]), str(q["Minutes"] or "")))
        del frames[LIMIT:]
    return {
        f"at_least_{n}_turns_back": dict(
            correct=sum(hit for i, hit in cases if i >= n), count=sum(i >= n for i, _ in cases)
        )
        for n in (1, 4, 8)
    }


def origin_score(rows):
    located = fixed = 0
    for turn in rows[::3]:
        field, source, delay = turn["Tag"].split(".")
        expected = dict(field=field, source=source, step=int(delay) + 1)
        if (turn.get("Network") or {}).get("origin") == expected:
            located += 1
            fixed += turn["Match"]
    return dict(total=len(rows[::3]), located=located, corrected=fixed)

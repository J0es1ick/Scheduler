import math

import numpy as np

from .schema import WRITE_INTENTS, decode


def validate(weights):
    if weights is not None and (weights.shape != (2,) or weights.dtype != np.float32
                                or not np.isfinite(weights).all() or (weights < .2).any()
                                or (weights > 2).any()):
        raise ValueError("invalid calibration weights")
    return weights


def probability(score, weights):
    if score in (0., .7, 1.):
        return score
    slope = float(weights[int(score > .7)])
    pivot = math.log(.7 / .3)
    logit = math.log(score / (1 - score))
    return 1 / (1 + math.exp(-pivot - slope * (logit - pivot)))


def reconcile(current, previous, tokens):
    actions = current["actions"]
    prior = previous["actions"]
    score = current["confidence"]
    old = previous["confidence"]
    if current.get("conflict") or any(a["intent"] in WRITE_INTENTS for a in prior):
        return current
    if len(prior) == 1 and prior[0]["intent"] == "unknown" and old >= .7:
        negated = any(t.key in {"не", "нет", "никогда"} for t in tokens)
        if negated or (len(actions) == 1 and actions[0]["intent"] == "unknown" and old > score):
            return previous
        if old >= .9 and len(actions) == 1 and actions[0]["intent"] in {"schedule", "next_lesson"}:
            if not any(s["name"] in {"group", "date"} for s in actions[0]["slots"]):
                return previous
    if any(a["intent"] in WRITE_INTENTS for a in actions):
        return current
    if actions == prior and current.get("question") == previous.get("question"):
        if score and old:
            return {**current, "confidence": (score + old) / 2}
        return current
    if len(actions) == len(prior) == 1 and actions[0]["intent"] == prior[0]["intent"] and old > score + .1:
        if prior[0]["intent"] in {"teacher", "export"}:
            return previous
    if score > .7 and old > .7:
        return {**current, "confidence": .7 + .5 * (score - .7)}
    return current


def apply(result, weights):
    current = result["confidence"]
    predicted = probability(current, weights)
    if any(a["intent"] in WRITE_INTENTS for a in result["actions"]):
        predicted = min(predicted, current)
    return {**result, "confidence": predicted}


def fit(model, rows):
    if model.calibration_weights is not None:
        raise ValueError("calibration must use raw predictions")
    observations = []
    for row in rows:
        result = model.parse(row.text, row.context)
        correct = result["actions"] == decode(row.tokens, row.intents, row.tags)
        if row.question:
            correct &= result.get("question") == row.question
        limit = result.get("question_confidence", 0.) if row.question else 1.
        write = any(a["intent"] in WRITE_INTENTS for a in result["actions"])
        observations.append((result["confidence"], limit, float(correct), write))
    if not observations:
        raise ValueError("empty calibration dataset")
    raw, cap, target, writes = np.array(observations).T
    pivot = math.log(.7 / .3)
    weights = np.ones(2, dtype=np.float32)
    adjusted = raw.copy()
    for i, mask in enumerate(((raw > 0) & (raw < .7), (raw > .7) & (raw < 1))):
        values = raw[mask]
        if not len(values):
            continue
        odds = np.log(values / (1-values)) - pivot
        best = None
        for slope in np.linspace(.25, 1.75, 61):
            predicted = 1 / (1 + np.exp(-pivot - slope * odds))
            predicted = np.where(writes[mask], np.minimum(values, predicted), predicted)
            loss = np.mean((np.minimum(predicted, cap[mask]) - target[mask])**2)
            objective = loss + .08 * (slope - 1)**2
            if best is None or objective < best[0]:
                best = objective, slope, predicted
        weights[i] = best[1]
        adjusted[mask] = best[2]
    return weights, dict(count=len(rows), exact=int(target.sum()),
                         raw_brier=float(np.mean((np.minimum(raw, cap)-target)**2)),
                         fitted_brier=float(np.mean((np.minimum(adjusted, cap)-target)**2)))

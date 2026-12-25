import math

import numpy as np

from .schema import WRITE_INTENTS, decode


def log_odds(p):
    p = max(.001, min(.999, p))
    return math.log(p/(1-p))


def features(result, previous, tokens, vocab):
    actions = result["actions"]
    slots = [slot for a in actions for slot in a["slots"]]
    words = [t for t in tokens if t.value.isalpha() and
             not any(s["start"] <= t.start < s["end"] for s in slots)]
    unseen = sum("w:" + t.key not in vocab for t in words)
    confidence = result["confidence"]
    agrees = actions == previous["actions"]
    return np.array([1., log_odds(confidence), log_odds(previous["confidence"]) if agrees else 0.,
                     not agrees, result.get("question") != previous.get("question"),
                     min(3, unseen), unseen/max(1, len(words)), len(actions) > 1, len(slots) > 1,
                     actions[0]["intent"] == "unknown", confidence == 0.,
                     any(a["intent"] in WRITE_INTENTS for a in actions)], dtype=np.float64)


PRIOR = np.array([0., .65, .05, -.6, -.2, -.15, -.3, -.15, 0., 0., 0., 0.])


class Estimator:
    def __init__(self, weights):
        if (weights.shape != PRIOR.shape or weights.dtype != np.float32
                or not np.isfinite(weights).all() or abs(weights).max() > 10 or weights[1] < 0):
            raise ValueError("invalid reliability estimator")
        self.weights = weights

    def apply(self, result, previous, tokens, vocab):
        raw = result["confidence"]
        logit = float(features(result, previous, tokens, vocab) @ self.weights)
        probability = 1 / (1 + math.exp(-logit))
        confidence = raw + abs(raw - .7) * (probability - raw)
        if not raw or any(a["intent"] in WRITE_INTENTS for a in result["actions"]):
            confidence = min(raw, confidence)
        return {**result, "reliability": probability, "confidence": confidence}


def optimize(x, labels, strength=12.):
    weights = PRIOR.copy()
    for _ in range(32):
        p = 1 / (1 + np.exp(-x @ weights))
        gradient = x.T @ (p - labels) + strength * (weights - PRIOR)
        hessian = (x.T * (p * (1-p))) @ x + strength * np.eye(x.shape[1])
        step = np.linalg.solve(hessian, gradient)
        weights -= step
        weights[1] = max(.05, weights[1])
        if max(abs(step)) < 1e-7:
            break
    return weights.astype(np.float32)


def fit(model, rows):
    if model.calibration_weights is not None or model.estimator is not None or not model.anchor:
        raise ValueError("fit on an uncalibrated model with an anchor")
    observations = []
    for row in rows:
        result, prior, tokens = model.standalone(row.text, row.context)
        expected = decode(row.tokens, row.intents, row.tags)
        correct = result["actions"] == expected and (not row.question or result.get("question") == row.question)
        observations.append((features(result, prior, tokens, model.vocab), int(correct), result["confidence"]))
    x, y, raw = map(np.array, zip(*observations))
    weights = optimize(x, y)
    predicted = 1 / (1 + np.exp(-x @ weights))
    return Estimator(weights), dict(count=len(y), exact=int(y.sum()), raw_brier=float(np.mean((raw-y)**2)),
                                    fitted_brier=float(np.mean((predicted-y)**2)))

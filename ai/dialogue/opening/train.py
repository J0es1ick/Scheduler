import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
import random

import numpy as np

from ... import network
from ...runtime import Model
from ...schema import INTENTS, TAGS, QUESTIONS
from ...train import minibatches
from . import Opening, encode, initialize, vocabulary
from .data import build


def prepare(rows, vocab, rng=None):
    data = []
    for row in rows:
        mask = []
        if rng is not None:
            for i, token in enumerate(row.tokens):
                if len(token.value) > 2 and token.value.isalpha():
                    chance = .68 if row.tags[i].endswith("-subject") else .16
                    if rng.random() < chance:
                        mask.append(i)
        data.append((encode(vocab, row.tokens, mask), [INTENTS.index(i) for i in row.intents],
                     [TAGS.index(t) for t in row.tags], QUESTIONS.index(row.question) if row.question else -1))
    return data


def measure(params, validation):
    stats = Counter()
    for x, y in minibatches(validation, random.Random(0), size=128):
        (action, slot, kind, request), _ = network.forward(params, x)
        active = x[:, :, 0] != 0
        pos = y[2] >= 0
        mean = (active * action[:, :, INTENTS.index("schedule")]).sum(axis=0) / active.sum(axis=0)
        score = np.minimum(mean, request[:, 1])
        tag_score = np.where(active, slot.max(axis=2), 1).min(axis=0)
        confident = (score >= .8) & (kind.max(axis=1) >= .8) & (tag_score >= .8)
        tags = ((slot.argmax(axis=2) == y[1]) | ~active).all(axis=0)
        intent = kind.argmax(axis=1) == y[2]
        stats.update(positives=int(pos.sum()), negatives=int((~pos).sum()),
                     slots=int((pos & tags).sum()), intent=int((pos & intent).sum()),
                     correct=int((pos & intent & tags & confident).sum()),
                     false_schedule=int((~pos & confident).sum()))
    return dict(stats)


def train(rows, dev, seed, epochs):
    rng, shuffle = np.random.default_rng(seed), random.Random(seed)
    vocab = vocabulary(rows)
    params = initialize(len(vocab), rng)
    opt = network.Adam(params, rate=.006)
    samples = [prepare(rows, vocab, shuffle) for _ in range(2)]
    valid = prepare(dev, vocab)
    best = None
    for epoch in range(epochs):
        if epoch == epochs * 2 // 3:
            opt.rate *= .4
        for x, y in minibatches(samples[epoch % len(samples)], shuffle, size=128):
            y.append((y[2] >= 0).astype(np.int32))
            opt.update(params, network.gradients(params, x, y, rng))
        stats = measure(params, valid)
        score = stats["correct"] - 4 * stats["false_schedule"]
        print(epoch+1, stats, flush=True)
        if best is None or score > best[0]:
            best = score, epoch+1, {k: v.copy() for k, v in params.items()}, stats
    return Opening(best[2], vocab), best[1], best[3]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--base", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--seed", type=int, default=2917)
    parser.add_argument("--size", type=int, default=24000)
    parser.add_argument("--validation", type=int, default=1800)
    parser.add_argument("--epochs", type=int, default=9)
    args = parser.parse_args()
    if min(args.size, args.validation, args.epochs) <= 0:
        parser.error("positive dataset sizes and epochs required")
    base = Model.load(args.base)
    rows, dev = build(args.seed, args.size, args.validation)
    branch, epoch, validation = train(rows, dev, args.seed, args.epochs)
    model = Model(**{k: v for k, v in vars(base).items() if k not in ("version", "opening")}, opening=branch)
    args.out.mkdir(parents=True, exist_ok=True)
    model.save(args.out / "model.npz")
    digest = hashlib.sha256()
    for row in rows:
        digest.update(json.dumps([row.text, row.tags, row.question, row.intents]).encode())
    report = dict(base=base.version, version=model.version, seed=args.seed,
                  generated=args.size+args.size//4+args.size//6, standalone=args.size//6, contrasts=args.size//4,
                  train=len(rows), validation=validation, epoch=epoch, epochs=args.epochs,
                  digest=digest.hexdigest(), kinds=Counter(r.question or "pass" for r in rows),
                  params=sum(v.size for v in branch.params.values()))
    (args.out / "opening.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    print(report)


if __name__ == "__main__":
    main()

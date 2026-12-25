import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path

from ...catalog.train import candidates
from ...corpus import normalized
from ...runtime import Model
from ..planning.train import fit
from . import Shorthand, matrix
from .data import dataset, lexicon


def encode(cases, bridge):
    rows, kinds = [], Counter()
    digest = hashlib.sha256()
    for case, items in zip(cases, candidates([c.request() for c in cases], bridge), strict=True):
        names = [c["Name"] for c in items or []]
        if not names or case.target and case.target not in names:
            kinds["no_candidates"] += 1
            continue
        target = names.index(case.target) if case.target else len(names)
        rows.append((matrix([c["X"] for c in items]), target))
        kinds[case.kind] += 1
        digest.update(json.dumps([case.request(), case.target, items], sort_keys=True).encode())
    return rows, dict(total=len(cases), encoded=len(rows), kinds=kinds, digest=digest.hexdigest(),
                      unique=len({normalized(c.text) for c in cases}), forms=len({c.hint.lower() for c in cases}),
                      alternatives=sum(len(x) for x, _ in rows))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--base", required=True, type=Path)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--bridge", type=Path)
    parser.add_argument("--seed", type=int, default=3301)
    parser.add_argument("--size", type=int, default=24000)
    parser.add_argument("--validation", type=int, default=2600)
    parser.add_argument("--epochs", type=int, default=12)
    args = parser.parse_args()
    base = Model.load(args.base)
    if base.grounder is None or min(args.size, args.validation, args.epochs) <= 0:
        parser.error("requires schedule grounding and positive sizes")
    vocab = lexicon(args.bridge)
    dev = dataset(vocab, args.seed+1, args.validation, True)
    train = dataset(vocab, args.seed, args.size, exclude={normalized(c.hint) for c in dev})
    training, train_stats = encode(train, args.bridge)
    validation, dev_stats = encode(dev, args.bridge)
    branch, scores = fit(training, validation, args.seed, args.epochs, Shorthand)
    model = Model(**{k: v for k, v in vars(base).items() if k not in ("version", "shorthand")}, shorthand=branch)
    report = dict(base=base.version, version=model.version, seed=args.seed, train=train_stats, validation=dev_stats,
                  scores=scores, epoch=scores.index(max(scores))+1, parameters=sum(v.size for v in branch.params.values()),
                  titles=len({e["Title"] for e in vocab}), forms=sum(len(e["Forms"].split()) for e in vocab))
    args.out.mkdir(parents=True, exist_ok=True)
    model.save(args.out / "model.npz")
    with (args.out / "training.json").open("x", encoding="utf-8") as file:
        json.dump(report, file, indent=2)
    print(report)


if __name__ == "__main__":
    main()

import argparse
import json
from pathlib import Path

from .corpus import annotate, lines
from .retrain import assemble, validate
from .runtime import Model


MIXTURES = ((0., 0.), (.25, 0.), (.5, 0.), (.25, .25), (.5, .25), (0., .5))


def mix(anchor, base, companion, base_share, companion_share):
    if min(base_share, companion_share) < 0 or not base_share + companion_share <= 1:
        raise ValueError("invalid mixture")
    params = {name: p.copy() for name, p in anchor.params.items()}
    for key, p in params.items():
        if key in {"transitions", "slot_support", "slot_edges"}:
            continue
        if key != "embedding":
            p[:] = ((1-base_share-companion_share) * p + base_share * base.params[key]
                    + companion_share * companion.params[key])
            continue
        for term, index in anchor.vocab.items():
            original = anchor.params[key][index]
            for share, source in ((base_share, base), (companion_share, companion)):
                if share and term in source.vocab:
                    p[index] += share * (source.params[key][source.vocab[term]] - original)
    return assemble(anchor, params, anchor.vocab)


def select(anchor, base, companion, dev):
    best = None
    for left, right in MIXTURES:
        candidate = mix(anchor, base, companion, left, right)
        score = validate(candidate, dev)
        rank = score["correct"], score["exact"], -score["brier"]
        if best is None or rank > best[0]:
            best = rank, candidate, score, [left, right, 1-left-right]
    return best[1:]


def main():
    parser = argparse.ArgumentParser()
    for name in ("base", "anchor", "companion", "out"):
        parser.add_argument("--"+name, type=Path, required=True)
    parser.add_argument("--reader", type=Path)
    args = parser.parse_args()
    base = Model.load(args.base)
    anchor = Model.load(args.anchor / "model.npz")
    companion = Model.load(args.companion / "model.npz")
    reports = []
    for model, folder in ((anchor, args.anchor), (companion, args.companion)):
        report = json.loads((folder / "training.json").read_text(encoding="utf-8"))
        if report["base"] != base.version or report["version"] != model.version:
            parser.error("checkpoints must be trained from the specified base")
        reports.append(report)
    dev = [annotate(line) for line in lines("dev.txt")]
    model, score, shares = select(anchor, base, companion, dev)
    if args.reader:
        source = Model.load(args.reader)
        if "track_clause" in source.params or "transitions" not in source.params or "question" not in source.params:
            parser.error("reader requires a sequence model with a question head and no auxiliary heads")
        model.reader = Model(source.params, source.vocab)
        model = assemble(model, model.params, model.vocab)
        score = validate(model, dev)
    report = dict(reports[0], version=model.version, averaging=shares, structured_validation=score,
                  sources=[base.version, companion.version, anchor.version],
                  training_runs=reports)
    if args.reader:
        report["reader"] = source.version
    args.out.mkdir(parents=True)
    model.save(args.out / "model.npz")
    (args.out / "training.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    print(model.version)


if __name__ == "__main__":
    main()

import argparse
import json
from pathlib import Path
import random

import numpy as np

from . import estimation
from .corpus import DATA, annotate, augment, check_splits, evaluation_sets, held_dialogues, lines, normalized, training_lines
from .dialogue import memory
from .dialogue.implicit.train import learn
from .runtime import Model
from .train import digest


def calibration_data(seed):
    rng = random.Random(seed)
    values = json.loads((DATA / "values.json").read_text(encoding="utf-8"))
    templates = lines("novel_calibration.txt")
    check_splits(dict(training=training_lines(), validation=lines("dev.txt"), calibration=templates,
                      tests=[line for rows in evaluation_sets().values() for _, line in rows]))
    blocked = held_dialogues()
    samples = {}
    for line in templates:
        for i in range(7):
            row = annotate(line, {k: rng.choice(v) for k, v in values.items()})
            row = augment(row, rng, i)
            key = normalized(row.text)
            if key not in blocked:
                samples[key] = row
    return list(samples.values())


def attach(core, branch, estimator=None):
    skip = ("version", "implicit", "calibration_weights", "estimator")
    return Model(**{k: v for k, v in vars(core).items() if k not in skip}, implicit=branch, estimator=estimator)


def finalize(folder, seed):
    report = json.loads((folder / "core/training.json").read_text(encoding="utf-8"))
    core = Model.load(folder / "core/model.npz")
    if report["version"] != core.version:
        raise ValueError("unexpected checkpoint version")
    with np.load(folder / "links/implicit.npz", allow_pickle=False) as data:
        branch = memory.Memory({k: data[k] for k in data.files if k != "vocab"}, json.loads(str(data["vocab"])))
    links = json.loads((folder / "links/implicit.json").read_text(encoding="utf-8"))
    if links["seed"] != seed:
        raise ValueError("unexpected history seed")
    estimator, metrics = estimation.fit(attach(core, branch), calibration_data(seed))
    model = attach(core, branch, estimator)
    model.save(folder / "model.npz")
    if Model.load(folder / "model.npz").version != model.version:
        raise ValueError("model did not round-trip")
    report.update(core_version=core.version, version=model.version, implicit=links, calibration=metrics,
                  calibration_hash=digest([DATA / "novel_calibration.txt"]), weights=estimator.weights.tolist())
    (folder / "training.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    print(model.version, metrics, estimator.weights)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--directory", type=Path, required=True)
    parser.add_argument("--seed", type=int, default=3701)
    parser.add_argument("--epochs", type=int, default=7)
    parser.add_argument("--reuse-links", action="store_true")
    args = parser.parse_args()
    if args.epochs < 1 or (args.directory / "model.npz").exists():
        parser.error("require positive epochs and an unused model path")
    if not args.reuse_links:
        folder = args.directory / "links"
        folder.mkdir()
        learn(folder, args.seed, args.epochs)
    finalize(args.directory, args.seed)


if __name__ == "__main__":
    main()

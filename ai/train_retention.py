import argparse
import json
from pathlib import Path
import random

import numpy as np

from . import reliability
from .corpus import DATA, annotate, augment, check_splits, evaluation_sets, held_dialogues, lines, normalized, training_lines
from .dialogue import resume_data
from .dialogue.opening import Opening
from .dialogue.opening.train import train
from .runtime import Model


def calibration_data(seed):
    rng = random.Random(seed)
    values = json.loads((DATA / "values.json").read_text(encoding="utf-8"))
    templates = lines("calibration.txt")
    check_splits(dict(training=training_lines(), validation=lines("dev.txt"), calibration=templates,
                      tests=[line for rows in evaluation_sets().values() for _, line in rows]))
    blocked = held_dialogues()
    samples = {}
    for line in templates:
        for i in range(8):
            row = annotate(line, {k: rng.choice(v) for k, v in values.items()})
            row = augment(row, rng, i)
            key = normalized(row.text)
            if key not in blocked:
                samples[key] = row
    return list(samples.values())


def learn_resume(seed, epochs, output):
    rows, dev = resume_data.build(seed)
    branch, epoch, validation = train(rows, dev, seed, epochs)
    np.savez(output / "resume.npz", vocab=json.dumps(branch.vocab), **branch.params)
    stats = dict(epoch=epoch, validation=validation, train=len(rows), dev=len(dev))
    (output / "resume.json").write_text(json.dumps(stats, indent=2), encoding="utf-8")


def finalize(directory, seed, previous):
    core = directory / "core"
    report = json.loads((core / "training.json").read_text(encoding="utf-8"))
    checkpoint = Model.load(core / "model.npz")
    original = Model.load(previous)
    if original.version != report["base"] or checkpoint.version != report["version"]:
        raise ValueError("unexpected checkpoint version")
    base = Model(**{k: v for k, v in vars(checkpoint).items() if k not in ("version", "anchor", "calibration_weights")},
                 anchor=Model(original.params, original.vocab))
    with np.load(directory / "resume.npz", allow_pickle=False) as data:
        resumer = Opening({k: data[k] for k in data.files if k != "vocab"}, json.loads(str(data["vocab"])))
    weights, metrics = reliability.fit(base, calibration_data(seed))
    model = Model(**{k: v for k, v in vars(base).items() if k not in ("version", "resumer", "calibration_weights")},
                  resumer=resumer, calibration_weights=weights)
    model.save(directory / "model.npz")
    if Model.load(directory / "model.npz").version != model.version:
        raise ValueError("model did not round-trip")
    report.update(core_version=checkpoint.version, anchor=original.version, version=model.version,
                  calibration=metrics, weights=weights.tolist(),
                  resume=json.loads((directory / "resume.json").read_text(encoding="utf-8")), retention_seed=seed)
    (directory / "training.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    print(model.version, metrics, weights)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--directory", type=Path, required=True)
    parser.add_argument("--previous", type=Path, required=True)
    parser.add_argument("--seed", type=int, default=3613)
    parser.add_argument("--epochs", type=int, default=9)
    parser.add_argument("--reuse-resume", action="store_true")
    args = parser.parse_args()
    if args.epochs < 1 or (args.directory / "model.npz").exists():
        parser.error("require positive epochs and an unused model path")
    if not args.reuse_resume:
        learn_resume(args.seed, args.epochs, args.directory)
    finalize(args.directory, args.seed, args.previous)


if __name__ == "__main__":
    main()

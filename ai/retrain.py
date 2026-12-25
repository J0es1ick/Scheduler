import argparse
import json
from pathlib import Path
from time import perf_counter

import numpy as np

from . import features, network, sequence, slot_chains
from .corpus import DATA, dataset, training_files, training_lines
from .runtime import Model
from .schema import decode
from .train import clause_targets, digest, encode_training, minibatches


def transfer(base, vocab, rng):
    params = network.initialize(len(vocab), rng, questions=True)
    for name in params:
        if name != "embedding":
            params[name][:] = base.params[name]
    for key, index in vocab.items():
        if key in base.vocab:
            params["embedding"][index] = base.params["embedding"][base.vocab[key]]
    if "track_clause" in base.params:
        params["track_clause"] = base.params["track_clause"].copy()
        params["track_clause.bias"] = base.params["track_clause.bias"].copy()
    else:
        params["track_clause"] = np.pad(params["action"], ((0, 0), (0, 1)))
        params["track_clause.bias"] = np.pad(params["action.bias"], (0, 1))
    return params


def assemble(base, params, vocab):
    branches = {k: v for k, v in vars(base).items() if k not in ("params", "vocab", "version")}
    return Model(params, vocab, **branches)


def validate(model, examples):
    exact = confident = 0
    loss = 0.
    for example in examples:
        result = model.parse(example.text, example.context)
        matches = result["actions"] == decode(example.tokens, example.intents, example.tags)
        confidence = result["confidence"]
        if example.question:
            matches &= result.get("question") == example.question
            confidence = min(confidence, result.get("question_confidence", 0))
        exact += matches
        confident += matches and confidence >= .7
        loss += (int(matches) - confidence) ** 2
    return dict(correct=confident, exact=exact, brier=loss/len(examples))


def mask_words(inputs, lexical, rng, probability):
    if not probability:
        return inputs
    result = inputs.copy()
    drop = rng.random(inputs.shape[:2]) < probability
    result[drop[:, :, None] & lexical[inputs]] = 0
    return result


def fit(base, train, dev, seed, epochs, batch_size, rate, word_dropout=0., retention=0.):
    rng = np.random.default_rng(seed)
    vocab = features.vocabulary(train)
    params = transfer(base, vocab, rng)
    optimizer = network.Adam(params, rate=rate)
    labels = sequence.estimate(train)
    encoded = encode_training(vocab, train)
    lexical = np.zeros(len(vocab)+1, dtype=bool)
    previous = np.zeros(len(vocab)+1, dtype=np.int32)
    for key, index in vocab.items():
        lexical[index] = key.startswith("w:")
        previous[index] = base.vocab.get(key, 0)
    scores = []
    best = None
    mean = {}
    for epoch in range(1, epochs+1):
        optimizer.rate = rate * (.25 + .75 * (epochs-epoch) / max(1, epochs-1))
        for inputs, targets in minibatches(encoded, rng, batch_size):
            targets.append(clause_targets(inputs, targets[0]))
            teacher = network.forward(base.params, previous[inputs])[0] if retention else None
            inputs = mask_words(inputs, lexical, rng, word_dropout)
            optimizer.update(params, network.gradients(params, inputs, targets, rng,
                                                       teacher=teacher, retention=retention))
        for name, value in params.items():
            if epoch == 1:
                mean[name] = value.copy()
            else:
                mean[name] += (value - mean[name]) / epoch
        candidate = assemble(base, {**mean, **labels}, vocab)
        score = validate(candidate, dev)
        scores.append(score)
        print(f"epoch {epoch}: {score}", flush=True)
        rank = (score["correct"], score["exact"], -score["brier"])
        if best is None or rank > best[0]:
            best = rank, epoch, {name: value.copy() for name, value in candidate.params.items()}
    return assemble(base, best[2], vocab), best[1], scores


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--base", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--epochs", type=int, default=5)
    parser.add_argument("--batch", type=int, default=192)
    parser.add_argument("--rate", type=float, default=.002)
    parser.add_argument("--variants", type=int, default=12)
    parser.add_argument("--word-dropout", type=float, default=0.)
    parser.add_argument("--retention", type=float, default=0.)
    args = parser.parse_args()
    if not 0 <= args.retention < 1:
        parser.error("--retention must be in [0,1)")
    if not 0 <= args.word_dropout <= 1:
        parser.error("--word-dropout must be in [0,1]")
    if args.out.exists() or min(args.epochs, args.batch, args.variants) < 1 or not 0 < args.rate <= 1:
        parser.error("require an unused output path, positive sizes and rate in (0,1]")
    start = perf_counter()
    base = Model.load(args.base)
    train, dev = dataset(args.seed, args.variants)
    print(f"train={len(train)}, dev={len(dev)}", flush=True)
    model, epoch, scores = fit(base, train, dev, args.seed, args.epochs, args.batch, args.rate,
                               args.word_dropout, args.retention)
    model = assemble(model, {**model.params, "slot_edges": slot_chains.estimate(train)}, model.vocab)
    report = dict(base=base.version, version=model.version, seed=args.seed, batch=args.batch, rate=args.rate,
                  epochs=args.epochs, selected_epoch=epoch, variants=args.variants, scores=scores,
                  train=len(train), validation=len(dev), templates=len(training_lines()), word_dropout=args.word_dropout,
                  retention=args.retention,
                  corpus_hash=digest([*training_files(), DATA / "values.json", DATA / "dev.txt"]),
                  structured_validation=validate(model, dev), core_parameters=sum(v.size for v in model.params.values()),
                  seconds=round(perf_counter()-start, 2))
    args.out.mkdir(parents=True)
    model.save(args.out / "model.npz")
    (args.out / "training.json").write_text(json.dumps(report, indent=2), encoding="utf-8")
    print(model.version)


if __name__ == "__main__":
    main()

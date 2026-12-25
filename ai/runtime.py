import hashlib
from copy import copy
import json
from pathlib import Path

import numpy as np

from . import dialogue, features, network, sequence, slot_chains
from .dialogue import confidence as calibration, doubts, focus, memory, trajectory, tracking, ranking, transition, selective, review
from .dialogue.review.resolve import recheck_date, resolve as review_memory
from .catalog import Ranker as CatalogRanker, SHAPES as CATALOG_SHAPES
from .dialogue import origin, audit, replay, opening as opening_model, subjects as subject_model
from .dialogue.origin.resolve import resolve as resolve_origin
from .dialogue.audit.resolve import resolve as audit_request
from .dialogue.replay.resolve import resolve as replay_request
from .dialogue.subjects.resolve import resolve as subject_request
from .dialogue.opening.resolve import resolve as opening_request
from .dialogue import resume
from . import reliability, estimation, teacher_spans
from .dialogue.implicit.resolve import resolve as resolve_implicit
from .dialogue import switching as switch_model
from .dialogue.switching.resolve import preserve_question, resolve as switch_request
from .dialogue.planning import Planner
from .dialogue.grounding import Grounder
from .dialogue.shorthand import Shorthand, compact_initials, subject_slots
from .dialogue.planning.resolve import resolve as plan_request
from .schema import CONTEXTS, INTENTS, QUESTIONS, TAGS, decode, tokenize

PROTOCOL = 1


def signature(params, vocab, conversation=None, recall=None, recovery=None, clarifier=None, judge=None, specialist=None, policy=None, tracker=None, ranker=None, transitions=None, selection=None, reviewer=None, locator=None, auditor=None, reviser=None, subjects=None, catalog=None, opening=None, switching=None, planner=None, grounder=None, shorthand=None, reader=None, resumer=None, calibration_weights=None, anchor=None, implicit=None, estimator=None):
    digest = hashlib.sha256(json.dumps([PROTOCOL, vocab, INTENTS, TAGS], sort_keys=True).encode())
    if "question" in params:
        digest.update(json.dumps(QUESTIONS).encode())
    for name in sorted(params):
        digest.update(name.encode())
        digest.update(params[name].tobytes())
    if conversation:
        digest.update(json.dumps(dialogue.MODES).encode())
        digest.update(signature(conversation.params, conversation.vocab).encode())
    if recall:
        digest.update(json.dumps([memory.RELATIONS, dialogue.LIMIT]).encode())
        digest.update(signature(recall.params, recall.vocab).encode())
    if recovery:
        digest.update(b"recovery")
        digest.update(signature(recovery.params, recovery.vocab).encode())
    if clarifier:
        digest.update(json.dumps([doubts.MODES, dialogue.EVIDENCE]).encode())
        digest.update(signature(clarifier.params, clarifier.vocab).encode())
    if judge:
        digest.update(json.dumps(calibration.LABELS).encode())
        digest.update(signature(judge.params, judge.vocab).encode())
    if specialist:
        digest.update(json.dumps(focus.MODES).encode())
        digest.update(signature(specialist.params, specialist.vocab).encode())
    if policy:
        digest.update(b"trajectory-v1")
        digest.update(signature(policy.params, policy.vocab).encode())
    if tracker:
        digest.update(json.dumps([tracking.HEADS, tracking.MODES, tracking.FLAGS], sort_keys=True).encode())
        digest.update(signature(tracker.params, tracker.vocab).encode())
    if ranker:
        digest.update(json.dumps(["ranking-v1", ranking.MODES, tracking.FIELDS, QUESTIONS]).encode())
        digest.update(signature(ranker.params, ranker.vocab).encode())
    if transitions:
        digest.update(json.dumps(["transition-v1", transition.MODES, transition.HEADS], sort_keys=True).encode())
        digest.update(signature(transitions.params, transitions.vocab).encode())
    if selection:
        digest.update(json.dumps(["selective-v1", selective.MODES, selective.HEADS], sort_keys=True).encode())
        digest.update(signature(selection.params, selection.vocab).encode())
    if reviewer:
        digest.update(json.dumps(["review-v1", review.MODES, review.KEYS, review.OPS, review.VERDICTS]).encode())
        digest.update(signature(reviewer.params, reviewer.vocab).encode())
    if locator:
        digest.update(json.dumps(["origin-v1", origin.MODES, origin.FIELDS, origin.SOURCES]).encode())
        digest.update(signature(locator.params, locator.vocab).encode())
    if auditor:
        digest.update(json.dumps(["audit-v1", tracking.FIELDS, tracking.MODES, tracking.HEADS], sort_keys=True).encode())
        digest.update(signature(auditor.params, auditor.vocab).encode())
    if reviser:
        digest.update(json.dumps(["replay-v1", replay.MODES, tracking.HEADS], sort_keys=True).encode())
        digest.update(signature(reviser.params, reviser.vocab).encode())
    if subjects:
        digest.update(json.dumps(["subjects-v1", replay.MODES, tracking.HEADS], sort_keys=True).encode())
        digest.update(signature(subjects.params, subjects.vocab).encode())
    if catalog:
        digest.update(b"catalog-v1")
        digest.update(signature(catalog.params, {}).encode())
    if opening:
        digest.update(b"opening-v1")
        digest.update(signature(opening.params, opening.vocab).encode())
    if switching:
        digest.update(json.dumps(["switch-v1", replay.MODES, switch_model.HEADS], sort_keys=True).encode())
        digest.update(signature(switching.params, switching.vocab).encode())
    if planner:
        digest.update(b"planner-v1")
        digest.update(signature(planner.params, {}).encode())
    if grounder:
        digest.update(b"grounding-v1")
        digest.update(signature(grounder.params, {}).encode())
    if shorthand:
        digest.update(b"shorthand-v1")
        digest.update(signature(shorthand.params, {}).encode())
    if reader:
        digest.update(b"dialogue-reader-v2")
        digest.update(signature(reader.params, reader.vocab).encode())
    if resumer:
        digest.update(b"topic-resume-v1")
        digest.update(signature(resumer.params, resumer.vocab).encode())
    if calibration_weights is not None:
        digest.update(b"parse-reliability-v1")
        digest.update(calibration_weights.tobytes())
    if anchor:
        digest.update(b"retention-anchor-v1")
        digest.update(signature(anchor.params, anchor.vocab).encode())
    if implicit:
        digest.update(b"implicit-reference-v1")
        digest.update(signature(implicit.params, implicit.vocab).encode())
    if estimator is not None:
        digest.update(b"standalone-estimator-v2")
        digest.update(estimator.weights.tobytes())
    return digest.hexdigest()


def read_weights(data, prefix=""):
    vocab = json.loads(str(data[prefix + "vocab"]))
    if (not isinstance(vocab, dict)
            or not all(type(v) is int for v in vocab.values())
            or set(vocab.values()) != set(range(1, len(vocab) + 1))
            or prefix != "judge." and not all("context:" + c in vocab for c in CONTEXTS)):
        raise ValueError("invalid vocabulary")
    rng = np.random.default_rng(0)
    if prefix == "reader.":
        expected = network.initialize(len(vocab), rng, questions=True)
        expected.update(sequence.estimate([]))
    elif prefix == "switching.":
        if not switch_model.vocabulary([]).keys() <= vocab.keys():
            raise ValueError("invalid switching vocabulary")
        expected = switch_model.initialize(len(vocab), rng)
    elif prefix in ("opening.", "resume."):
        if not opening_model.vocabulary([]).keys() <= vocab.keys():
            raise ValueError("invalid opening vocabulary")
        expected = opening_model.initialize(len(vocab), rng)
    elif prefix == "subjects.":
        if not subject_model.terms([]).keys() <= vocab.keys():
            raise ValueError("invalid subjects vocabulary")
        expected = replay.initialize(len(vocab), rng)
    elif prefix == "judge.":
        expected = calibration.initialize(len(vocab), rng)
    elif prefix in ("tracker.", "ranker.", "transition.", "selective.", "review.", "origin.", "audit.", "replay."):
        if not tracking.terms([]).keys() <= vocab.keys():
            raise ValueError("invalid tracker vocabulary")
        branch = {"ranker.": ranking, "tracker.": tracking, "transition.": transition,
                  "selective.": selective, "review.": review, "origin.": origin, "audit.": audit, "replay.": replay}[prefix]
        expected = branch.initialize(len(vocab), rng)
    elif prefix in ("focus.", "trajectory."):
        if prefix == "trajectory.":
            required = dialogue.vocabulary([])
            trajectory.extend_vocabulary(required)
            if not required.keys() <= vocab.keys():
                raise ValueError("invalid trajectory vocabulary")
        expected = focus.initialize(len(vocab), rng)
    elif prefix == "clarifier.":
        if not all("fact:" + code in vocab for code in dialogue.EVIDENCE):
            raise ValueError("invalid evidence vocabulary")
        expected = doubts.initialize(len(vocab), rng)
    elif prefix == "anchor.":
        expected = network.initialize(len(vocab), rng, questions=True, extra_heads={"track_clause": (*INTENTS, "combined")})
        expected.update(sequence.estimate([]))
        expected["slot_edges"] = np.empty(slot_chains.SHAPE, dtype=np.float32)
    elif prefix:
        init = memory.initialize if prefix in ("memory.", "recovery.", "implicit.") else dialogue.initialize
        expected = init(len(vocab), rng)
    else:
        heads = {"track_clause": (*INTENTS, "combined")} if "track_clause" in data else None
        expected = network.initialize(len(vocab), rng, questions="question" in data, extra_heads=heads)
        if "transitions" in data or "slot_support" in data:
            if "transitions" not in data or "slot_support" not in data:
                raise ValueError("incomplete sequence parameters")
            expected.update(sequence.estimate([]))
            if "slot_edges" in data:
                expected["slot_edges"] = np.empty(slot_chains.SHAPE, dtype=np.float32)
    params = {name: data[prefix + name] for name in expected}
    for name, value in params.items():
        if value.shape != expected[name].shape or value.dtype != np.float32 or not np.isfinite(value).all():
            raise ValueError(f"invalid model parameter: {name}")
    if "transitions" in params:
        p, allowed = params["transitions"], params["slot_support"]
        if (np.any(p <= 0) or not np.allclose(p.sum(axis=1), 1)
                or not np.isin(allowed, [0, 1]).all() or not allowed[:, 0].all()):
            raise ValueError("invalid sequence parameters")
    if "slot_edges" in params:
        edges = params["slot_edges"]
        allowed = slot_chains.legal()
        if np.any(edges[:, ~allowed] != 0) or np.any(edges[:, allowed] < .1) or np.any(edges > 4):
            raise ValueError("invalid slot edges")
    return params, vocab


class Model:
    def __init__(self, params, vocab, conversation=None, recall=None, recovery=None, clarifier=None, judge=None, specialist=None, policy=None, tracker=None, ranker=None, transitions=None, selection=None, reviewer=None, locator=None, auditor=None, reviser=None, subjects=None, catalog=None, opening=None, switching=None, planner=None, grounder=None, shorthand=None, reader=None, resumer=None, calibration_weights=None, anchor=None, implicit=None, estimator=None):
        self.params = params
        self.vocab = vocab
        self.conversation = conversation
        if recall and not conversation:
            raise ValueError("memory requires a dialogue model")
        self.recall = recall
        if recovery and not recall:
            raise ValueError("recovery requires a memory model")
        self.recovery = recovery
        if clarifier and not recovery:
            raise ValueError("clarifier requires a recovery model")
        self.clarifier = clarifier
        if judge and not clarifier:
            raise ValueError("confidence model requires a clarifier")
        self.judge = judge
        if specialist and not judge:
            raise ValueError("focus model requires a calibrated dialogue model")
        self.specialist = specialist
        if policy and not specialist:
            raise ValueError("trajectory model requires a focus model")
        self.policy = policy
        if tracker and not policy:
            raise ValueError("tracking requires a dialogue policy")
        self.tracker = tracker
        if ranker and not tracker:
            raise ValueError("ranking requires a dialogue tracker")
        self.ranker = ranker
        if transitions and not ranker:
            raise ValueError("transitions require a dialogue ranker")
        self.transitions = transitions
        if selection and not transitions:
            raise ValueError("selective memory requires transitions")
        self.selection = selection
        if reviewer and not selection:
            raise ValueError("review requires selective memory")
        self.reviewer = reviewer
        if locator and not reviewer:
            raise ValueError("origin tracking requires review")
        self.locator = locator
        if auditor and not locator:
            raise ValueError("automatic checks require origin tracking")
        self.auditor = auditor
        if reviser and not auditor:
            raise ValueError("dialogue replay requires an auditor")
        self.reviser = reviser
        if subjects and not reviser:
            raise ValueError("subject recognition requires dialogue replay")
        self.subjects = subjects
        self.catalog = catalog
        self.opening = opening
        self.switching = switching
        self.planner = planner
        if grounder and (not planner or not catalog):
            raise ValueError("schedule grounding requires a planner and a catalog ranker")
        self.grounder = grounder
        if shorthand and not grounder:
            raise ValueError("shorthand requires schedule grounding")
        self.shorthand = shorthand
        self.reader = reader
        self.resumer = resumer
        self.calibration_weights = reliability.validate(calibration_weights)
        self.anchor = anchor
        self.implicit = implicit
        if estimator is not None and (not anchor or calibration_weights is not None):
            raise ValueError("estimator requires an anchor and raw scores")
        self.estimator = estimator
        self.version = signature(params, vocab, conversation, recall, recovery, clarifier, judge, specialist, policy, tracker, ranker, transitions, selection, reviewer, locator, auditor, reviser, subjects, catalog, opening, switching, planner, grounder, shorthand, reader, resumer, calibration_weights, anchor, implicit, estimator)

    def save(self, path):
        weights = dict(self.params)
        if self.estimator is not None:
            weights["estimator"] = self.estimator.weights
        if self.calibration_weights is not None:
            weights["calibration_weights"] = self.calibration_weights
        if self.reader:
            weights["reader.vocab"] = json.dumps(self.reader.vocab)
            weights.update({"reader." + k: v for k, v in self.reader.params.items()})
        if self.shorthand:
            weights.update({"shorthand." + k: v for k, v in self.shorthand.params.items()})
        if self.grounder:
            weights.update({"grounder." + k: v for k, v in self.grounder.params.items()})
        if self.planner:
            weights.update({"planner." + k: v for k, v in self.planner.params.items()})
        if self.catalog:
            weights.update({"catalog." + k: v for k, v in self.catalog.params.items()})
        for prefix, branch in (("dialogue.", self.conversation), ("memory.", self.recall),
                               ("recovery.", self.recovery), ("clarifier.", self.clarifier), ("judge.", self.judge),
                               ("focus.", self.specialist), ("trajectory.", self.policy), ("tracker.", self.tracker),
                               ("ranker.", self.ranker), ("transition.", self.transitions), ("selective.", self.selection),
                               ("review.", self.reviewer), ("origin.", self.locator), ("audit.", self.auditor), ("replay.", self.reviser),
                               ("subjects.", self.subjects), ("opening.", self.opening), ("switching.", self.switching),
                               ("resume.", self.resumer), ("anchor.", self.anchor), ("implicit.", self.implicit)):
            if branch:
                weights[prefix + "vocab"] = json.dumps(branch.vocab)
                for key, value in branch.params.items():
                    weights[prefix + key] = value
        with Path(path).open("xb") as f:
            np.savez_compressed(f, **weights, vocab=json.dumps(self.vocab), version=self.version)

    @classmethod
    def load(cls, path):
        with np.load(path, allow_pickle=False) as data:
            conversation = None
            if "dialogue.vocab" in data:
                conversation = dialogue.Dialogue(*read_weights(data, "dialogue."))
            recall = memory.Memory(*read_weights(data, "memory.")) if "memory.vocab" in data else None
            recovery = memory.Memory(*read_weights(data, "recovery.")) if "recovery.vocab" in data else None
            clarifier = doubts.Clarifier(*read_weights(data, "clarifier.")) if "clarifier.vocab" in data else None
            judge = calibration.Judge(*read_weights(data, "judge.")) if "judge.vocab" in data else None
            specialist = focus.Focus(*read_weights(data, "focus.")) if "focus.vocab" in data else None
            policy = trajectory.Trajectory(*read_weights(data, "trajectory.")) if "trajectory.vocab" in data else None
            tracker = tracking.Tracker(*read_weights(data, "tracker.")) if "tracker.vocab" in data else None
            ranker = ranking.Ranker(*read_weights(data, "ranker.")) if "ranker.vocab" in data else None
            transitions = transition.Transition(*read_weights(data, "transition.")) if "transition.vocab" in data else None
            selection = selective.Selective(*read_weights(data, "selective.")) if "selective.vocab" in data else None
            reviewer = review.Review(*read_weights(data, "review.")) if "review.vocab" in data else None
            locator = origin.Origin(*read_weights(data, "origin.")) if "origin.vocab" in data else None
            auditor = audit.Audit(*read_weights(data, "audit.")) if "audit.vocab" in data else None
            reviser = replay.Replay(*read_weights(data, "replay.")) if "replay.vocab" in data else None
            subjects = subject_model.Subjects(*read_weights(data, "subjects.")) if "subjects.vocab" in data else None
            catalog = None
            if any(k.startswith("catalog.") for k in data.files):
                catalog = CatalogRanker({k: data["catalog." + k] for k in CATALOG_SHAPES if "catalog." + k in data})
            opening = opening_model.Opening(*read_weights(data, "opening.")) if "opening.vocab" in data else None
            switching = switch_model.Switching(*read_weights(data, "switching.")) if "switching.vocab" in data else None
            parameters = {k.removeprefix("planner."): data[k] for k in data.files if k.startswith("planner.")}
            planner = Planner(parameters) if parameters else None
            parameters = {k.removeprefix("grounder."): data[k] for k in data.files if k.startswith("grounder.")}
            grounder = Grounder(parameters) if parameters else None
            parameters = {k.removeprefix("shorthand."): data[k] for k in data.files if k.startswith("shorthand.")}
            shorthand = Shorthand(parameters) if parameters else None
            reader = cls(*read_weights(data, "reader.")) if "reader.vocab" in data else None
            resumer = opening_model.Opening(*read_weights(data, "resume.")) if "resume.vocab" in data else None
            calibration_weights = data.get("calibration_weights")
            anchor = cls(*read_weights(data, "anchor.")) if "anchor.vocab" in data else None
            implicit = memory.Memory(*read_weights(data, "implicit.")) if "implicit.vocab" in data else None
            estimator = estimation.Estimator(data["estimator"]) if "estimator" in data else None
            model = cls(*read_weights(data), conversation, recall, recovery, clarifier, judge, specialist, policy, tracker, ranker, transitions, selection, reviewer, locator, auditor, reviser, subjects, catalog, opening, switching, planner, grounder, shorthand, reader, resumer, calibration_weights, anchor, implicit, estimator)
            if model.version != str(data["version"]):
                raise ValueError("model version mismatch")
            return model

    def _read(self, text, context, history):
        if context not in CONTEXTS:
            raise ValueError("invalid context")
        tokens = tokenize(text)
        if self.shorthand and context == "free":
            tokens = compact_initials(tokens)
        primary = self._parse(tokens, context, history)
        if self.reader and context == "free" and dialogue.needs_support(tokens, history, primary):
            assistant = copy(self)
            assistant.params, assistant.vocab, assistant.reader = self.reader.params, self.reader.vocab, None
            alternative = assistant._parse(tokens, context, history)
            if dialogue.prefer_reader(tokens, history, primary, alternative):
                primary = alternative
        return primary, tokens

    def standalone(self, text, context, history=None):
        primary, tokens = self._read(text, context, history)
        if self.implicit:
            primary = teacher_spans.refine(primary, tokens)
        previous = primary
        if self.anchor:
            assistant = copy(self)
            assistant.params, assistant.vocab = self.anchor.params, self.anchor.vocab
            previous = assistant._parse(tokens, context, history)
            if self.implicit:
                previous = teacher_spans.refine(previous, tokens)
            primary = reliability.reconcile(primary, previous, tokens)
        return primary, previous, tokens

    def parse(self, text, context="free", history=None):
        if history and history.last:
            primary, tokens = self._read(text, context, history)
            if self.resumer and context == "free":
                primary = resume.resolve(primary, self.resumer, tokens, history)
            if self.implicit and context == "free":
                return resolve_implicit(primary, self.implicit, tokens, history)
            return primary
        primary, previous, tokens = self.standalone(text, context, history)
        if self.estimator is not None:
            return self.estimator.apply(primary, previous, tokens, self.vocab)
        if self.calibration_weights is not None:
            return reliability.apply(primary, self.calibration_weights)
        return primary

    def _parse(self, tokens, context, history):
        result = self._propose(tokens, context, history)
        if self.locator and context == "free":
            correction = resolve_origin(result, self.locator, tokens, history)
            if correction is not None:
                return correction
        if self.reviewer and context == "free":
            if result.get("conflict") == "ask_date":
                checked = recheck_date(result, tokens, history, self._propose)
                return plan_request(checked, self.planner, tokens, history) if self.planner else checked
            result = review_memory(result, self.reviewer, tokens, history)
        if self.auditor and context == "free":
            result = audit_request(result, self.auditor, tokens, history, self.tracker)
        if self.reviser and context == "free":
            result = replay_request(result, self.reviser, tokens, history)
        if self.subjects and context == "free":
            result = subject_request(result, self.subjects, tokens, history, self.tracker)
        if self.opening and context == "free":
            result = opening_request(result, self.opening, tokens, history)
        if self.switching and context == "free" and history and history.last:
            result = switch_request(result, self.switching, tokens, history, self.opening)
        if self.planner and context == "free":
            result = plan_request(result, self.planner, tokens, history)
        if self.shorthand and context == "free":
            result = subject_slots(result, tokens)
        if "slot_edges" in self.params and context == "free" and self.switching:
            result = preserve_question(result, tokens, history, lambda: self.interpret(tokens, context, None)[0])
        return result

    def _propose(self, tokens, context, history):
        result, trace = self.interpret(tokens, context, history)
        if self.judge and trace:
            result = self.judge.resolve(result, tokens, history, trace)
            if self.specialist:
                focused = self.specialist.predict(tokens, history)
                result = focus.resolve(result, focused, tokens, history)
                if self.policy:
                    turn = self.policy.predict(tokens, history)
                    result = trajectory.resolve(result, turn, tokens, history, focused)
        if self.specialist:
            sequence.align_clauses(tokens, result["actions"])
        if self.tracker and context == "free":
            result = tracking.resolve(result, self.tracker, tokens, history)
            if self.ranker:
                result = ranking.resolve(result, self.ranker, tokens, history)
            if self.transitions:
                result = transition.resolve(result, self.transitions, tokens, history)
            if self.selection:
                result = selective.resolve(result, self.selection, tokens, history)
        return result

    def interpret(self, tokens, context, history):
        inputs = features.batch([features.encode(self.vocab, context, tokens)])
        predictions, _ = network.forward(self.params, inputs)
        action, slot = predictions[:2]
        if "transitions" in self.params:
            choices, tags, confidence = sequence.resolve(
                action[:, 0], slot[:, 0], self.params["transitions"], self.params["slot_support"],
                clause=predictions[3][0] if "track_clause" in self.params else None,
                slot_edges=self.params.get("slot_edges"))
        else:
            choices = action[:, 0].argmax(axis=1)
            tags = slot[:, 0].argmax(axis=1)
            confidence = min(action.max(axis=-1).min(), slot.max(axis=-1).min())
        actions = decode(tokens, [INTENTS[i] for i in choices], [TAGS[i] for i in tags])
        result = {"schema": PROTOCOL, "version": self.version, "confidence": float(confidence),
                  "actions": actions}
        if len(predictions) >= 3 and len(actions) == 1 and actions[0]["intent"] in ("schedule", "next_lesson"):
            scores = predictions[2][0]
            result["question"] = QUESTIONS[int(scores.argmax())]
            result["question_confidence"] = float(scores.max())
        if "transitions" in self.params:
            sequence.reconcile(tokens, result)
        if not self.conversation or context != "free":
            return result, ()
        if not history:
            if any(a["intent"] not in ("schedule", "next_lesson") for a in actions):
                return result, ()
            if len(actions) == 1 and confidence >= .7 and result["question_confidence"] >= .9:
                return result, ()
        turn = self.conversation.predict(tokens, history or dialogue.History())
        original = result
        result = dialogue.combine(result, turn, history)
        if self.recall and history and history.topics:
            recall = self.recall.predict(tokens, history)
            result = memory.resolve(result, recall, history)
            if self.recovery:
                recovery = self.recovery.predict(tokens, history)
                result = memory.recover(result, recovery, history)
            if self.clarifier:
                doubt = self.clarifier.predict(tokens, history)
                result = self.clarifier.resolve(result, tokens, history, doubt)
                return result, (original, turn, recall, recovery, doubt)
        return result, ()

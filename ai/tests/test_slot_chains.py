from pathlib import Path
import tempfile
import unittest

import numpy as np

from ai import features, network, sequence, slot_chains
from ai.corpus import annotate
from ai.runtime import Model
from ai.schema import INTENTS, TAGS


class SlotChainTest(unittest.TestCase):
    def setUp(self):
        self.rows = [annotate("free schedule {date:в четверг} | export {format:в файл}"),
                     annotate("lesson note {note:прочитать конспект}")]
        self.edges = slot_chains.estimate(self.rows * 5)

    def test_decoding_resets_at_action_boundaries(self):
        probabilities = np.zeros((4, len(TAGS)))
        for i, name in enumerate(("date", "date", "format", "format")):
            probabilities[i, TAGS.index("I-"+name)] = .8
            probabilities[i, TAGS.index("B-"+name)] = .2
        actions = np.array([INTENTS.index("schedule")] * 2 + [INTENTS.index("export")] * 2)
        tags, confidence = slot_chains.resolve(actions, probabilities, self.edges)
        self.assertEqual([TAGS[i] for i in tags], ["B-date", "I-date", "B-format", "I-format"])
        self.assertTrue(.7 < confidence <= 1)

    def test_constraints_cannot_authorize_uncertain_write(self):
        slots = np.zeros((1, len(TAGS)))
        slots[0, TAGS.index("I-note")] = .75
        slots[0, TAGS.index("B-note")] = .25
        actions = np.eye(len(INTENTS))[[INTENTS.index("note")]]
        _, tags, confidence = sequence.resolve(actions, slots, **sequence.estimate(self.rows), slot_edges=self.edges)
        self.assertEqual(TAGS[tags[0]], "B-note")
        self.assertLessEqual(confidence, .25)

    def test_roundtrip_and_validation(self):
        vocab = features.vocabulary(self.rows)
        base = network.initialize(len(vocab), np.random.default_rng(42), questions=True)
        params = dict(**base, **sequence.estimate(self.rows), slot_edges=self.edges)
        with tempfile.TemporaryDirectory() as root:
            model = Model(params, vocab)
            path = Path(root) / "model.npz"
            model.save(path)
            loaded = Model.load(path)
            self.assertEqual(loaded.parse("пары в четверг"), model.parse("пары в четверг"))
            self.edges[0, -1, TAGS.index("I-note")] = 1.
            invalid = Path(root) / "invalid.npz"
            Model(params, vocab).save(invalid)
            with self.assertRaisesRegex(ValueError, "slot edges"):
                Model.load(invalid)

from pathlib import Path

from ..dialogue.replay.data import State, Turn
from .switching_dialogues import Message, main


def unseen():
    text = Path(__file__).with_suffix(".txt").read_text(encoding="utf-8")
    for block in text.strip().split("\n\n"):
        state = State()
        chain = []
        for line in block.splitlines():
            labels, message = line.split(" | ")
            group, date, kind, subject = labels.split(" ", 3)
            if kind == "ask":
                mode = "ask"
            else:
                mode = {"-": "retain", "*": "clear"}.get(subject, "change")
                state = State(state.group if group == "-" else group, state.date if date == "-" else int(date),
                              {"-": state.subject, "*": ""}.get(subject, subject),
                              state.topic if kind == "-" else kind)
            chain.append(Turn(Message(message), mode, {}, state))
        yield chain


if __name__ == "__main__":
    main(unseen)

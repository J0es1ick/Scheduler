from ai.dialogue import History
from ai.dialogue.grounding import EVIDENCE
from ai.dialogue.shorthand import WIDTH as SHORTHAND_WIDTH
from ai.model.catalog import WIDTH


def valid_rows(rows, width):
    return (
        isinstance(rows, list)
        and 1 <= len(rows) <= 32
        and all(
            isinstance(row, list)
            and len(row) == width
            and all(type(x) in (int, float) and 0 <= x <= 1 for x in row)
            for row in rows
        )
    )


def parse_request(model, payload):
    if (
        isinstance(payload, dict)
        and "catalog" in payload
        and set(payload) <= {"catalog", "evidence", "shorthand"}
    ):
        rows = payload["catalog"]
        if not valid_rows(rows, WIDTH) and not (rows == [] and "shorthand" in payload):
            raise ValueError("invalid catalog features")
        result = {
            "version": model.version,
            "scores": model.catalog.scores(rows).tolist() if rows and model.catalog else [],
        }
        if "shorthand" in payload:
            forms = payload["shorthand"]
            if not valid_rows(forms, SHORTHAND_WIDTH) or len(forms) > 12:
                raise ValueError("invalid shorthand features")
            if model.shorthand:
                result["nicknames"] = model.shorthand.scores(forms)
        if "evidence" in payload:
            evidence = payload["evidence"]
            if not valid_rows(evidence, EVIDENCE) or len(evidence) != len(rows):
                raise ValueError("invalid schedule evidence")
            if model.grounder:
                result["plans"] = model.grounder.scores(rows, evidence)
        return result
    if not isinstance(payload, dict) or set(payload) - {"text", "context", "history"}:
        raise ValueError("invalid fields")
    history = None
    if "history" in payload:
        state = payload["history"]
        if (
            payload.get("context", "free") != "free"
            or not isinstance(state, dict)
            or not state.get("last")
            or set(state) - History.__dataclass_fields__.keys()
        ):
            raise ValueError("invalid history")
        for field in ("topics", "changes", "path"):
            if field in state:
                if not isinstance(state[field], list):
                    raise ValueError("invalid history")
                state = {**state, field: tuple(state[field])}
        history = History(**state)
    return model.parse(payload.get("text"), payload.get("context", "free"), history)

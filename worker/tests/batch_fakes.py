"""Test helpers for the batch gates of plans/worker-scale.md: a fake Message Batches client.

No import of `anthropic` (Review LR13 of plans/llm-planner.md). Shapes follow the
installed SDK: `messages.batches.create(requests=[{"custom_id", "params"}])` gives
an object with `id` and `processing_status`; `results(id)` yields items with
`custom_id` and `result` (`type` succeeded, errored, canceled or expired).
"""

from types import SimpleNamespace

import llm_fakes as lf


def succeeded(text):
    return SimpleNamespace(type="succeeded", message=lf.response(blocks=(("text", text),)))


def errored():
    return SimpleNamespace(type="errored", error=SimpleNamespace(
        type="error", error=SimpleNamespace(type="api_error", message="SENTINEL-ERROR")))


class FakeBatchClient(lf.FakeClient):
    """FakeClient plus `.messages.batches`. A batch stays in_progress until `end` is called."""

    def __init__(self, *replies):
        super().__init__(*replies)
        self.created = []  # the requests of each create, in order
        self.cancelled = []
        self.retrieve_error = None
        self._batches = {}
        self.messages.batches = SimpleNamespace(create=self._b_create, retrieve=self._b_retrieve,
                                                results=self._b_results, cancel=self._b_cancel)

    def _b_create(self, *, requests):
        requests = [dict(r) for r in requests]
        self.created.append(requests)
        bid = f"msgbatch_fake{len(self.created)}"
        self._batches[bid] = {"requests": requests, "status": "in_progress", "results": {}}
        return SimpleNamespace(id=bid, processing_status="in_progress")

    def _b_retrieve(self, bid):
        if self.retrieve_error is not None:
            raise self.retrieve_error
        return SimpleNamespace(id=bid, processing_status=self._batches[bid]["status"])

    def _b_results(self, bid):
        b = self._batches[bid]
        assert b["status"] == "ended", "results of a batch that has not ended"
        return iter([SimpleNamespace(custom_id=r["custom_id"], result=b["results"].get(r["custom_id"], errored()))
                     for r in b["requests"]])

    def _b_cancel(self, bid):
        self.cancelled.append(bid)
        if self._batches[bid]["status"] == "in_progress":
            self._batches[bid]["status"] = "canceling"
        return SimpleNamespace(id=bid, processing_status=self._batches[bid]["status"])

    def batch_ids(self):
        return list(self._batches)

    def end(self, bid, results):
        """End a batch: results maps custom_id to succeeded(...) or errored(); the rest are errored."""
        self._batches[bid]["status"] = "ended"
        self._batches[bid]["results"] = dict(results)

import json
from concurrent.futures import ThreadPoolExecutor
from dataclasses import replace
import unittest

from source import Access, Attempt, FIELDS, WINDOW, LIMIT, SECOND
from replay import HERE, run


class SourceReview(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.data = json.loads((HERE/"observations.json").read_bytes())
        cls.snap = cls.data["pulse"]
        cls.actor = Access()

    def test_inputs_and_frozen_output(self):
        result = run(self.data)
        self.assertEqual(result, json.loads((HERE/"handoffs.json").read_bytes()))
        self.assertEqual((len(result["positive"]), len(result["denied"])), (9, 24))
        for row in result["positive"]:
            self.assertEqual(set(row["selector"]), set(FIELDS + WINDOW))
            self.assertEqual(row["selector"], self.data[row["case"]])
        for row in result["denied"]:
            self.assertEqual(set(row), {"case", "display", "audit"})
            self.assertEqual(row["display"], "unavailable")
            self.assertNotEqual(row["audit"][-1]["reason"], "matched")
        for row in result["positive"] + result["denied"]:
            for log in row["audit"]:
                self.assertEqual(set(log), {"trace", "step", "reason", "elapsed_ns"})
                self.assertEqual(log["trace"], "case-" + row["case"])

    def test_each_required_field_is_mandatory_on_both_reads(self):
        for key in (*FIELDS, *WINDOW):
            partial = dict(self.snap)
            del partial[key]
            for initial, current in [(partial, self.snap), (self.snap, partial)]:
                attempt = Attempt(initial, self.actor, "missing")
                self.assertIsNone(attempt.consume(current, self.actor, SECOND), key)

    def test_no_unapproved_source_or_disabled_issue(self):
        for field in ("enabled", "source_approved", "complete", "controller_chain", "binding_active",
                      "grant", "policy", "mapping_proved", "historical_read"):
            for invalid in (False, None, 1, "true"):
                access = replace(self.actor, **{field: invalid})
                choice = Attempt(self.snap, access, "deny")
                self.assertIsNone(choice.consume(self.snap, self.actor, SECOND), field)
                choice = Attempt(self.snap, self.actor, "withdraw")
                self.assertIsNone(choice.consume(self.snap, access, SECOND), field)

    def test_old_rights_bound_latest_possible_time(self):
        for key in ("session_end", "binding_end", "grant_end"):
            short = replace(self.actor, **{key: 2*SECOND})
            old = Attempt(self.snap, short, "initial")
            self.assertIsNone(old.consume(self.snap, self.actor, 2*SECOND))
            new = Attempt(self.snap, self.actor, "new")
            self.assertIsNone(new.consume(self.snap, short, 2*SECOND))

    def test_window_and_lifetime_are_half_open(self):
        for delta, ok in ((-1, False), (0, True), (LIMIT-1, True), (LIMIT, False)):
            a = Attempt(self.snap, self.actor, "boundary")
            self.assertEqual(a.consume(self.snap, self.actor, delta) is not None, ok)
        for k, ok in (("from_ns", True), ("until_ns", False)):
            s = dict(self.snap, at_ns=self.snap[k])
            self.assertEqual(Attempt(s, self.actor, "time").consume(s, self.actor, 1) is not None, ok)

    def test_concurrent_use_at_most_once(self):
        attempt = Attempt(self.snap, self.actor, "double")
        with ThreadPoolExecutor(max_workers=12) as pool:
            out = list(pool.map(lambda _: attempt.consume(self.snap, self.actor, SECOND), range(40)))
        self.assertEqual(sum(o is not None for o in out), 1)
        self.assertEqual(sum(e["reason"] == "consumed" for e in attempt.audit), 39)

    def test_reenable_cannot_reactivate_previous_choice(self):
        attempt = Attempt(self.snap, self.actor, "before")
        attempt.stop(1)
        self.assertIsNone(attempt.consume(self.snap, self.actor, SECOND))
        after = Attempt(self.snap, self.actor, "after")
        self.assertEqual(after.consume(self.snap, self.actor, SECOND), self.snap)

    def test_restoring_a_grant_does_not_restore_the_attempt(self):
        attempt = Attempt(self.snap, self.actor, "before")
        self.assertIsNone(attempt.consume(self.snap, replace(self.actor, grant=False), 1))
        self.assertIsNone(attempt.consume(self.snap, self.actor, 2))


if __name__ == "__main__":
    unittest.main()

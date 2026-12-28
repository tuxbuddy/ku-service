"""RFC-0004 review fixture only. No reference string, transport, identity lookup or API."""
from dataclasses import dataclass
from threading import Lock

SECOND = 1_000_000_000
LIMIT = 60 * SECOND
FIELDS = ("source", "registration", "anchor", "revision", "namespace",
          "root_uid", "replica_set_uid", "pod_uid", "container")
WINDOW = ("from_ns", "at_ns", "until_ns")


@dataclass(frozen=True)
class Access:
    # All of these are local test facts, not assertions accepted from a caller.
    enabled: bool = True
    source_approved: bool = True
    binding_active: bool = True
    complete: bool = True
    controller_chain: bool = True
    historical_read: bool = True
    grant: bool = True
    policy: bool = True
    purpose: str = "workload-evidence"
    audience: str = "manage-lab"
    service: str = "dedicated-reader"
    subject: str = "person-1"
    session: str = "original"
    directory: str = "org-1"
    mapping_proved: bool = True
    session_end: int = 100 * SECOND
    grant_end: int = 90 * SECOND
    binding_end: int = 95 * SECOND


def admission(snapshot, rights, now):
    if rights.enabled is not True:
        return "disabled"
    if not all(x is True for x in (rights.source_approved, rights.binding_active,
                                   rights.complete, rights.controller_chain)):
        return "unproved"
    if not all(x is True for x in (rights.historical_read, rights.grant, rights.policy,
                                   rights.mapping_proved)):
        return "unauthorized"
    if (rights.service, rights.audience, rights.purpose) != ("dedicated-reader", "manage-lab", "workload-evidence"):
        return "recipient"
    if not all(type(x) is str and x.strip() for x in (rights.subject, rights.session, rights.directory)):
        return "unauthorized"
    if any(type(x) is not int or x <= now for x in (rights.session_end, rights.grant_end, rights.binding_end)):
        return "expired"
    if not all(type(snapshot.get(k)) is str and snapshot[k].strip() for k in FIELDS):
        return "unproved"
    if not all(type(snapshot.get(k)) is int and snapshot[k] > 0 for k in WINDOW) or not (
            snapshot["from_ns"] <= snapshot["at_ns"] < snapshot["until_ns"]):
        return "unproved"
    return None


def selector(snapshot):
    # Do not forward the source labels, user details, host, values or independent truth.
    return {k: snapshot[k] for k in FIELDS + WINDOW}


class Attempt:
    """One in-memory state transition, on a relative clock (ns). Never leaves the test."""
    def __init__(self, snapshot, rights, trace, now=0):
        self._lock = Lock()
        self._before = rights
        self._issued = now
        self._used = False
        self._stopped = False
        self._selection = None
        self._trace = trace
        self.audit = []
        reason = ("invalid_clock" if type(now) is not int or now < 0
                  else admission(snapshot, rights, now))
        if reason is None:
            self._selection = selector(snapshot)
            self._end = min(now + LIMIT, rights.session_end, rights.grant_end, rights.binding_end)
        self._log("select", reason or "eligible", now)

    def _log(self, step, reason, now):
        self.audit.append(dict(trace=self._trace, step=step, reason=reason, elapsed_ns=now-self._issued))

    def stop(self, now):
        with self._lock:
            self._stopped = True
            self._log("stop", "disabled", now)

    def consume(self, snapshot, rights, now, *, return_lost=False):
        with self._lock:
            cause = self._check(snapshot, rights, now)
            if cause is not None:
                # A failed handoff must be re-selected. Re-enabling a gate or
                # restoring a permission must not revive the pending choice.
                if not self._used:
                    self._stopped = True
                self._log("consume", cause, now)
                return None
            self._used = True
            self._log("consume", "response_lost" if return_lost else "matched", now)
            return None if return_lost else dict(self._selection)

    def _check(self, snapshot, rights, now):
        if self._stopped or self._selection is None:
            return "unavailable"
        if self._used:
            return "consumed"
        if type(now) is not int or now < self._issued or now >= self._end:
            return "expired"
        reason = admission(snapshot, rights, now)
        if reason:
            return reason
        if any(getattr(rights, k) != getattr(self._before, k) for k in ("subject", "session", "directory")):
            return "identity_changed"
        if self._selection != selector(snapshot):
            return "selection_changed"
        return None

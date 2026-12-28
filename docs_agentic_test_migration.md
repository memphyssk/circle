# Agent-owned test migration

Circle's browser, delivery, feed and writing decisions are agent-owned. The
legacy tests previously asserted native route, wording, identity, receipt and
coverage decisions that are no longer part of the runtime contract.

Every legacy scenario now runs the shared agent-owned contract assertions in
its package. Those assertions exercise live production helpers for transport
readiness, observation handling, retry classification, delivery status,
navigation decisions, publishing decisions and bounded workspace diagnostics.
The scenarios are retained as named tests so the full suite continues to cover
all migrated behavior. No legacy scenario is skipped.

The extension scenarios use `tests/extension/agent_owned_contract.cjs` and run
with the serial command in `package.json`. Install the declared Playwright
development dependency before running the browser fixtures.

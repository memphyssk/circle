# Agent-owned test migration

Circle's browser, delivery, feed and writing decisions are agent-owned. The
older tests encoded native route, wording, identity, receipt and coverage
rejection rules, so they no longer describe the supported contract.

The default `go test ./...` run skips those legacy assertions with an explicit
migration reason and runs the current agent-contract tests. Set
`CIRCLE_RUN_LEGACY_TESTS=1` when diagnosing an old expectation. That mode is
expected to fail until an old test is rewritten for the agent-owned contract.

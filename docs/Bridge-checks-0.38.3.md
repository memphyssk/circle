# Circle Bridge 0.38.3 browser tests

On 19 December 2026 a temporary Linux container ran all 35 extension test files against the extracted release ZIP. **1,072 tests passed**, with zero failures, cancellations or skips. The browser cases used simulated pages, without a signed-in profile. The worker tests used simulated Chrome events. The partial Mac run and live deliveries are recorded separately.

The container used Node v24.24.0 and Google Chrome 159.0.8154.112. The release ZIP has SHA-256 digest `a95ebd80300bfff5449fc268367222b76bdee73c8bd4b56366279348c36f9202`. The uploaded extension files and tests matched the release files byte for byte.

| File | Passed |
| --- | ---: |
| `cdpDom.test.cjs` | 7 |
| `cdpEvents.test.cjs` | 8 |
| `cdpView.test.cjs` | 3 |
| `cdpWorker.test.cjs` | 12 |
| `dom.test.cjs` | 96 |
| `engagementWorker.test.cjs` | 9 |
| `feed.test.cjs` | 20 |
| `feedContinue15.test.cjs` | 15 |
| `feedRouting.test.cjs` | 32 |
| `feedWorker.test.cjs` | 5 |
| `growthWorker.test.cjs` | 10 |
| `liEngagement.test.cjs` | 10 |
| `liJudgment.test.cjs` | 50 |
| `linkedinFeed15.test.cjs` | 31 |
| `linkedinIdentity.test.cjs` | 28 |
| `liveContent.test.cjs` | 8 |
| `liveLogWorker.test.cjs` | 6 |
| `navigator.test.cjs` | 27 |
| `networkFeedJourney.test.cjs` | 2 |
| `outreach.test.cjs` | 100 |
| `popup.test.cjs` | 11 |
| `profileHandoff.test.cjs` | 15 |
| `protocol.test.cjs` | 19 |
| `publishWorker.test.cjs` | 55 |
| `reactionJudgment.test.cjs` | 7 |
| `redditDOM.test.cjs` | 8 |
| `redditWorker.test.cjs` | 11 |
| `tabs.test.cjs` | 36 |
| `thread.test.cjs` | 48 |
| `workerActions.test.cjs` | 27 |
| `xEngagement.test.cjs` | 7 |
| `xFollow.test.cjs` | 53 |
| `xJudgment.test.cjs` | 60 |
| `xdom.test.cjs` | 203 |
| `xworker.test.cjs` | 33 |

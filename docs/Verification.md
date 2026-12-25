# Verification record • Circle 0.38.44, Mac build 98

## 25 December 2026

**Agent-level feed and analysis repair.** LinkedIn lane selection now belongs to the navigation worker. Before reading, the worker selects the requested lane and checks the resulting label. Feed analysis retries now use bounded independent repair requests with the existing agent-side content validation. No browser-side semantic equality assertion decides acceptance.

**Live feed verification.** After a Chrome restart, Circle recovered to **LinkedIn + X ready**. LinkedIn showed **Most recent 24/24** and **Most relevant 25/24** verified links. X showed **Following 120/80** and **For you 80/80**. The previously stuck X analysis completed through the repair path. Circle showed **7,877 collected, 7,877 analyzed and 0 pending**.

**Regression and hosting.** The targeted extension suite passed 154 tests and the full Go suite passed. Railway deployment `c0dfc077-5c84-4973-954f-125595d6505b` is successful. `/healthz` reports version `0.38.44`.

**Historical caveat.** The monitoring report still retains its earlier **needs review** state because unresolved historical lane counters remain for LinkedIn relevant (8), X Following (9) and X For you (8). Older delivery cards that lack a confirmed receipt remain unchanged. No historical post was resent or given an invented receipt.

## 23 December 2026

**Agent-owned delivery verification.** Active publishing and delivery paths now give the agent bounded observations from the composer and destination page. The agent checks the paired account, exact destination or parent, approved wording, mentions, attachments and receipt details. A second independent agent pass is required before a delivery is confirmed. Browser-side controls keep the session, tab, lease and one-use transport binding intact.

**Regression checks.** All 1,167 extension tests passed. Go tests, `go vet`, JavaScript syntax checks, release checks, the desktop smoke test, managed-browser scenarios, the active offline UI suite, feed, account, backup, source, draft, media, GIPHY, Threads, Telegram, voice and recovery fixtures passed. Public research and subscription checks also passed. The news check handled one HTTP 429 by marking VentureBeat paused, then verified the remaining feeds and the GIPHY-only draft contract. The former tests that expected browser-owned semantic rejection now assert that the agent receives the mismatch as evidence and can stop. A picker without a canonical profile link remains unavailable to the agent. Ordinary X GIPHY posts now fetch the inspected still PNG so X does not add an asynchronous MP4-processing step. The new X still-image regression covers the automatic worker path and the old screen-story fixture was replaced with a GIPHY-only assertion so the test suite matches the retired video-generation contract.

**Installed runtime.** The signed ad hoc Mac build and Bridge were rebuilt and installed at `/Applications/Circle.app` and `~/Library/Application Support/Circle/Extension-0.38.44/`. Chrome restarted and Circle recovered to “LinkedIn + X ready.” The build emits existing Swift deprecation warnings for `GenerationOptions(sampling:)`. The X daily-post setting was left at its existing value of two after the exhausted-slot check. No quota increase was used for the new still-image regression.

**Hosted service.** Railway deployment `162474a1-711f-4e9e-992a-ac25d6ac3bfc` is online at [circle-workspace-production.up.railway.app](https://circle-workspace-production.up.railway.app). `/healthz` reports version `0.38.44`.

**Live publication check.** One approved X draft reached media upload, exact-text entry and the submit control. The agent-level verifier received the post page and stopped with an Uncertain result because it could not find a fresh receipt candidate. No second submission was issued. A separate inspection of an older unknown card also stopped without resending. This proves the timeout fix and duplicate-safe stop path. It does not establish a confirmed live X permalink for that attempt.

# Verification record • Circle 0.38.18, Mac build 73

## 22 December 2026

**Evening results.** Both X views finished before the overnight pause. LinkedIn Relevant had one failed navigation decision at 22:45 Pacific on 21 December. It returned no batches or posts. Both accounts stayed paired with 4,955 analyzed posts and no delivery backlog. The daily board reset after midnight, and the previous day’s four confirmed publication records remained in the Impact history.

**Recovery.** A scheduled failure to obtain a navigation choice before reading now qualifies for one retry three minutes later, within scanning hours. The retry requires a ready tab, the same owner, the current Bridge and no plan block. It includes a companion view skipped because the first view failed. A deliberate stop remains final for this cycle. An interrupted scan with saved evidence follows its existing continuation rules.

**Checks.** An initial change blocked a continuation with saved links. The fix separates that case from a failure before reading. An unrelated test of a relative date was racing its own simulated send. Its approval is now scheduled for after both rescans. Both cases and the new retry checks passed 100 repetitions under the race detector. The Go suite, race checks on eight packages, vet, and all 1,154 extension tests passed.

---

# Verification record • Circle 0.38.17, Mac build 72

## 21 December 2026

**Activity counters.** A live owner read exposed 48 posts with a reaction count inside a labelled control. A visible number can be repeated in an accessibility description. The new reader checks both inside the same activity, including when a screen reader label and the painted number occupy different spans. Tests reject a cross-row label, an inconsistent number and a hidden count on its own. All 1,154 extension tests passed.

**Connectivity.** One desktop observer disconnected while checking the active board. Its read finished on Railway and was saved. A separate health request timed out. The following connection succeeded, and the scheduler retained the original observation times.

---

# Verification record • Circle 0.38.16, Mac build 71

## 21 December 2026

**LinkedIn activity.** The owner reader checks nested accessible labels on rendered links. Tests cover display-only wrappers, conflicting reaction counts and hidden numbers beside a visible count. All 1,153 extension tests passed. The two 72-hour observation windows continue across this update. The original scan failures remain in both records.

---

# Verification record • Circle 0.38.15, Mac build 70

## 21 December 2026

**Restart behavior.** With 5,068 live feed records, including scan records, build 69 waited for the first desktop state request before starting the background restore. The desktop request recovered all 4,760 posts. Build 70 starts this work on the first scheduler tick. Both startup paths passed the race detector with an isolated 5,001-post archive.

**Live recovery.** Build 70 reopened 4,833 posts independently on Railway after a restart. No desktop was connected. Both social accounts became ready. The owner read completed with 49 original LinkedIn posts and 97 impressions for the test post. Older posts with visible reaction links still lacked reaction counts. The source archive built identical client, relay and server binaries. In a clean build 1,440 Go tests passed and seven opt-in cases were skipped.

**Activity reads.** Circle saved 11, 6, 6 and 5 views from the four verified X posts on its first live check. These are early observations. Two LinkedIn owner reads stopped during the final page check. The new reader can wait for a reload on the same allowed route and establish identity again. All 1,153 extension tests passed, including identity changes and redirects during the reload.

---

# Verification record • Circle 0.38.14, Mac build 69

## 21 December 2026

**Recovery.** Before the update two X reads encountered a visible dialog in the same tab. Subsequent deep reads completed with 116 verified Following posts and 101 For You posts. Both LinkedIn views recovered their outstanding partial reads. The update waits for a temporary dialog to clear, leaves persistent dialogs untouched and skips the second view on the same blocked page. It permits one bounded retry with a ready paired account.

**Impact.** The signed-in LinkedIn activity page displayed 90 impressions alongside a separate analytics link. It showed only a relative post age. The X profile exposed likes and replies while the individual post displayed nine views. The new readers check the owner and destination before returning those counters. Neither reader opens analytics pages. Unavailable metrics remain unknown, and an undated activity stays out of time-based comparison.

**Regression checks.** All 1,150 extension cases passed. Go tests, vet and race checks passed for the service and its integration packages. The Impact screen distinguished missing counts from zero in WebKit and Chromium. The installed Mac app matches the signed disk image. Both observation windows span software updates.

---

# Verification record • Circle 0.38.13, Mac build 68

## 21 December 2026

**Unattended behavior before this update.** A scheduled LinkedIn Recent scan stopped short after 14 verified posts. Circle resumed it automatically. Both X lanes also recovered after one navigation failure and three pre-read stops. The later deep scans found 101 verified Following posts and 111 For You posts. The monitoring history keeps those failures. The old diagnostics cannot identify the precise cause of each stop.

**What changed.** A navigation miss on X can trigger one bounded retry with a ready paired tab. An explicit planner stop waits for a new scheduled run. After an eligible failure the next scheduled read can navigate to a fresh Home document only after verifying the account, checking for a safe page twice and binding the new document. The agent still selects the view. Errors distinguish missing page scripts, account changes, privacy controls, and a planner stop.

**Regression checks.** All 56 routing cases passed. Tests include user intervention, changed identity, unsafe content, unchanged documents and explicit agent stops. The 72-hour observations are continuing across the update.

---

# Verification record • Circle 0.38.12, Mac build 67

## 21 December 2026

**Live service.** The Railway engine retained the original monitoring start across updates. With the Mac window closed, Chrome reconnected independently, read both X feeds and completed two scheduled LinkedIn relevant scans. A manual deep read also reached the LinkedIn recent lane. The original 72-hour observation includes publishing failures encountered during the repair. A separate 72-hour validation started on 21 December at 12:49 Pacific with both accounts verified and no unresolved deliveries. Neither window had finished at release.

**Publishing.** Automatic GIPHY picks initially failed MP4 upload checks before submission. The same selections returned as PNG images for fresh approval. Both live image posts were verified. LinkedIn first showed an uncertain receipt, then an inspection-only retry verified the same activity that was observed independently at its public permalink. No second submission was needed. X verified a one-day poll after a duration control fix, plus a two-part thread with distinct receipts. Animated uploads, deliberately interrupted live sends, and a fresh live invitation remain unverified.

**Local tests.** All 1,131 extension tests passed, including identity changes, upload safety and nested poll durations. Go tests cover two bounded read-only verification attempts, GIPHY recovery, isolated owner credentials, schedule persistence and independent monitoring windows. The WebKit checks for workspace startup, accounts, Telegram and Threads used fixtures. Live Google, Telegram and Threads authorization, physical phone review and a signed-in Linux browser remain separate checks.

**Recovery.** An isolated consistent SQLite copy verified the latest of 58 journaled boards against live state, 3,896 live feed records, 224 earlier versions and 61 health samples. Daily and weekly Railway volume backups were verified in the service, and a manual snapshot was created. The manual snapshot was restored to a new Railway volume without starting Circle. A purpose-built verifier recovered board 57, 3,896 live feed records, 224 earlier versions and 61 samples. The test service was deleted and the test volume marked for deletion. The live volume and its backups remained in place.

**Additional checks.** All three opt-in GIPHY tests passed. The native X approval test used synthetic browser pages. A real on-device rewrite of a synthetic post preserved the manually chosen reaction through restart. RSS checks retrieved 15 YouTube items, 20 Substack items and 20 podcast episodes. Three review drafts kept their original links and GIPHY media across restart. The retired video generator was excluded.

---

# Verification record • Circle 0.38.8, Mac build 59

## 21 December 2026

Three live public briefs produced 15 ideas and three independent critic selections. Two chats and one checkout were recorded as silent MP4 files through Circle’s local WebKit renderer. A shortlisted calendar idea was also rendered. The three stored reviews were checked against the originals after redeployment. The live GIPHY search returned six results. No paid jobs, approvals, publication or live preference changes were part of this test.

The offline WebKit test in tests/concepts.py covers preference changes, editable feedback, clearing a rating, invalidation on a changed audience, draft handoff, recording and chunked transfer, and a critic pass. Go tests cover the independent review, creator veto, pricing constraints, taste retention and transfer of a screen story on both destinations with simulated delivery. See [Media](Media.md#comparing-five-ideas).

---

# Verification record • Circle 0.38.8, Mac build 58

## 20 December 2026

Writer tests check that the second request receives only the three actions, that a flagged script gets at most one rewrite and that an unconvincing scene leaves the public copy intact. The estimate and submission tests check the same phone framing and one-second hold for the final image.

---

# Verification record • Circle 0.38.8, Mac build 57

## 20 December 2026

Fresh drafts, revisions and joke previews use separate setup, turn and payoff fields. Tests checked rejection of missing or repeated actions and several reaction endings, plus a bounded retry for an invalid preview. A WebKit fixture exercised trying an alternative, keeping an attached video in place, previewing a new topic, invalidating a stale preview and carrying a selected script into draft creation. Only a simulated client submitted media in this test. [Media instructions](Media.md#choosing-a-reaction-or-generating-a-video) cover the preview controls.

The installed client also requested three script previews from the live ChatGPT writer. Topics included automation, calendar overload and delivery fees. These tests left the existing review video in place and used no Higgsfield credits.

---

# Verification record • Circle 0.38.8, Mac build 56

## 20 December 2026

The writer, editor, workspace and creator client now support longer visual directions. Tests checked distinct three-beat shot plans for every reference, original cast and set instructions on fresh and revised drafts, and identical prompts on the price check, price recheck and simulated submission. The local creator test covered a 1,200-character scene and rejected one beyond the limit. No new video was commissioned for this change.

---

# Verification record • Circle 0.38.8, Mac build 55

## 20 December 2026

Muse requires one named meme reference. Tests exercised an automatic match and a specific override, rejected unknown and mismatched references, and checked reference instructions on both the estimate and creation calls. A WebKit fixture matched an older draft, switched the reference, required a new price, recovered a saved job and transferred a real MP4 with a fresh description. [Media instructions](Media.md#choosing-a-reaction-or-generating-a-video) cover the picker and regeneration.

The private workspace chose *The Office · Look to camera* for a second approval on an already approved form. The writer proposed a tiny conveyor between desks. One live six-credit Muse job returned a 6-second, 1280 × 720 MP4 at 24 fps with audio. Two independent desktop connections confirmed identical video bytes, the reference and its reason, unchanged post text, and revision 3 still in review without a schedule. The former MP4 remains available separately. The source rebuild matched all three executables and passed 1,385 Go tests with five opt-in cases skipped. Targeted race checks passed.

---

# Verification record • Circle 0.38.8, Mac build 54

## 20 December 2026

The writer now requests a sarcastic live-action meme for each Higgsfield scene. Request tests checked first drafts and revisions for all seven supported formats and confirmed other formats omit these instructions. A local substitute for the creator CLI recorded identical directions for the quote, the price recheck and submission. It exercised an ordinary meeting and a legacy toy premise. The WebKit test exercised the fallback scene, editing, job recovery and playback with the earlier MP4. No new clip was generated for this change. The tests verify the instructions sent to Muse, leaving the appearance of each output for review.

---

# Verification record • Circle and Circle Bridge 0.38.8, Mac build 53

## 20 December 2026

### Feed reading

The X reader uses an 80-link base sample and optional blocks of 20. Both views use the same starting queue check. A new backoff can still prevent an extension. Recovery checks, quick reads and resumed reads keep their original budgets. Tests covered a block with ten new links, one with nine new links, duplicated posts, a late item limit, a backlogged owner, a different owner, and both views in the same scan. They exercised stops at 80, 100 and 120. An initial regression closed a regular read too soon after an early overlap decision. Restricting the new decision to adaptive scans restored the original behavior. The final extension archive passed all 1,120 cases.

An initial live X scan reached 80 distinct links on Following with 39 new posts and 80 on For you with 71 new posts. The initial implementation treated new arrivals in Following as a backlog when the next view started. The release checks for earlier work at the start of the scan instead. [Adaptive depth](Feed.md#adaptive-depth-on-x) describes the limits.

LinkedIn now checks update URNs and mixed encodings on real activity URLs. A public preview with no reactions can qualify if the two social controls independently identify one activity, the author matches and the complete text agrees. Browser tests rejected conflicting destinations, embedded links, foreign hosts, ambiguous menus, changed accounts, missing proof and recycled cards. The reader keeps unresolved excerpts separate.

During the final live LinkedIn check, Most relevant reached 24 links in 147 batches with 18 new posts and eight unlinked excerpts. Most recent reached 24 links in 128 batches with 14 new posts and 18 unlinked excerpts. The respective reading times were 167.8 and 158.3 seconds. Each view completed in a single pass. These are changing samples. The counts cannot establish a percentage improvement or the number of unique posts in the entire feed.

After deployment, the paired Mac completed a second ordinary deep X scan. Coverage recorded adaptive depth on both views. Following read 106 distinct links in 96 batches over 41.9 seconds, adding 80 posts. For you read 106 in 192 batches over 96.4 seconds, adding 87 posts. Each passed both extension thresholds and the navigation agent selected Finish before the 120-link ceiling. The two LinkedIn views and these two X views added 199 new posts. Including the earlier X test, the archive rose from 1,668 to 1,977. Analysis runs independently of intake.

### Drafts and video

The paired ChatGPT writer produced an X draft, a GIPHY reaction and a scene direction. The Mac used the phrase “buried under paperwork” from the writer and returned six results. The first result yielded a playable file. An earlier search found a permanent redirect from a bare GIF ID to a titled page. The desktop now permits a single HTTPS redirect to a GIPHY title ending in the selected ID. Tests reject a changed ID and a change of host.

The [Higgsfield creator tools](https://github.com/higgsfield-ai/cli) reported Muse Video 2.0 in the selected workspace. The developer credential passed the authentication check for request status, but the public API catalog did not list this model. Circle uses the official CLI and the Mac's creator login. The developer credential is absent from the source, app and service configuration. The CLI is installed separately on this Mac.

One real Muse Video 2 job generated a six-second brass robot scene. The estimate was six creator credits. The output measured 1,280 × 720, 24 frames per second, one audio track and 5,629,152 bytes. The paired Mac retrieved the original MP4 by job ID after deployment. The prompt and ID persisted in the private workspace. A WebKit fixture played this actual MP4 and verified chunk boundaries and the total transfer size. No additional generation was requested during playback or recovery.

[Media instructions](Media.md#choosing-a-reaction-or-generating-a-video) cover selection, approval, restoring original artwork and replacing a clip. Four dispatch tests used the real approval and publication code with a simulated Chrome receiver. They covered both providers on both networks, edits, stale approval rejection, clip retention and the digest sent to the browser. No posts, comments or messages were published in this verification. Acceptance by each live platform remains unverified for the new clips.

The sample X draft about duplicate approvals was shortened and saved with the generated robot video in Today. It remained in review without a schedule or an approval. A second connection reopened the review card, retrieved the stored video and confirmed a byte-for-byte match against the original MP4.

After saving the clip, background analysis could replace the active video player and request the same file repeatedly. Today and Formats now preserve the player for an unchanged review. A paired desktop can negotiate compression of large dashboard snapshots independently. The Mac still fetches the exact video separately. Tests checked a dashboard update during playback, JSON round trips and truncated input.

### Build and distribution

The release passed Go vet, 1,382 ordinary Go tests, all five opt-in tests, targeted race checks and four release tests. The opt-in cases covered live GIPHY search and MP4 retrieval, an existing Muse job, hosted public subscriptions, on-device adjustment and six isolated X browser scenarios. The desktop smoke test, Feed, native media, revision and X delivery checks passed. The Mac app and extension matched the tested copies. The mounted image, local ad hoc signature and native handshake passed verification. The Mac app is not notarized. The hosted service reported healthy and rejected unauthenticated workspace access. This is a private single-owner deployment.

---

# Verification record • Circle and Circle Bridge 0.38.7, Mac build 52

## 20 December 2026

### Unattended feed recovery

The live check used the paired LinkedIn and X accounts, the installed Mac helper, the regular Chrome Bridge and the owner’s private Railway service. It ran before the normal 7 AM Pacific schedule. Each cycle began with one explicit diagnostic request. Both full link targets stayed in place. The first Most relevant and Following reads used buffers of 12 and 40 entries to create genuine item-limit interruptions. The other views and every scheduled retry used the normal 500-entry limit. [How recovery works](Feed.md#verifying-unattended-recovery) describes the scope and timing. A diagnostic does not establish that the morning brief or every hour of the day has run.

### First cycle and defect

The first cycle began at 05:06:42. All times below are Pacific. Most relevant reached its item limit at 05:08:36, Following at 05:09:04. For you reached 80 distinct links at 05:10:43. Most recent reached 24 at 05:13:52. Circle also made three normal discovery visits, adding 15 posts. The initial job finished at 05:15:19.

At 05:16:43 the scheduler resumed Most relevant. It saved 11 new posts but returned a partial result with 23 links seen when the next navigation decision was unavailable. The live log did not record another model decision at that checkpoint. The precise cause of that missed decision is unknown. The scheduler had exhausted its single early retry. It started Following at 05:20:13, as soon as the browser was free. That view reached 80 links with 72 new at 05:21:01.

I updated the service while the browser was idle and reconnected the Mac helper after deployment. The fix lets an incomplete scheduled read contribute its saved evidence to one final retry if it made progress, with the original 30-minute limit. At 05:23:29 the scheduler picked up the remaining LinkedIn view from encrypted history. It chose Home and finished at 05:23:43 with one new link plus 23 verified links carried forward. The archive rose from 1,278 to 1,515 posts. The first cycle included that deployment, so the next run provides the unattended result.


### Unattended repeat

At 05:24:42 I started one recovery check and observed it through completion at 05:43:19. No manual retry, browser input, deployment or restart occurred during those 18 minutes and 37 seconds. The scheduler ran three more jobs on its own. The first two partial reads were induced. The 200-second timeout in the first LinkedIn retry occurred under normal limits.

| End time | Timeline and attempt | Outcome | Scrolls | Links seen | Known | New in archive | Unlinked excerpts | Reading time |
| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 05:27:17 | LinkedIn Most relevant | Item limit | 134 | 16 | 2 | 10 | 16 | 149.0 s |
| 05:27:40 | X Following | Item limit | 36 | 40 | 40 | 0 | 0 | 17.3 s |
| 05:28:59 | X For you | 80/80 | 116 | 80 | 9 | 71 | 0 | 61.6 s |
| 05:31:35 | LinkedIn Most recent | 24/24 | 107 | 24 | 19 | 5 | 13 | 129.1 s |
| 05:38:56 | Most relevant, first retry | Time limit | 154 | 20 | 1 | 12 | 10 | 200.0 s |
| 05:39:54 | Following, retry | 81/80 | 82 | 81 | 28 | 53 | 0 | 33.0 s |
| 05:43:19 | Most relevant, final retry | 24/24 across passes | 63 | 7 | 0 | 2 | 6 | 65.5 s |

The first scheduled retry began 8 minutes and 3 seconds after the partial result. X Following waited for that job to release Chrome. The last LinkedIn retry began 3 minutes and 5 seconds after the timeout. The reader chose Home and the service confirmed 22 distinct saved links plus two additions. No completed view ran again. Counts in the table are per pass. The service checks eligibility, removes overlap and excludes unlinked excerpts. Adding the links seen across attempts would overstate coverage.

The archive grew by 153 posts, 29 from LinkedIn and 124 from X. The analysis queue cleared within 30 seconds of the last scan. After reopening the Mac app, both accounts reconnected and Coverage still showed all four results. All 181 LinkedIn and 1,487 X posts were analyzed, with zero pending. No social messages, approvals or publications were made during these checks.

### Recommended reading depths

Keep the current targets for now. Use verified links as the goal, with time limits to keep one view from occupying the browser indefinitely. A quick check runs every 30 minutes during active hours and a deep check runs roughly every four hours.

| View | Quick target | Deep target | Total scrolls across attempts | Approximate screen heights traveled |
| --- | ---: | ---: | ---: | ---: |
| LinkedIn Most relevant | 12 | 24 | 351 | 267 |
| LinkedIn Most recent | Deep only | 24 | 107 | 81 |
| X Following | 40 | 80 | 118 | 90 |
| X For you | 40 | 80 | 116 | 88 |

Scroll counts measure forward movements between consecutive reading batches. The typical step was 599 CSS pixels on LinkedIn and 639 on X, about 76% of the visible height. The totals include revisited content. Home navigation and jumps back to the top are excluded. The initial limits made two views start over, so these numbers measure effort in the recovery test. They do not predict the number of unique screens in a normal pass.

- **LinkedIn** had a stretch of 35 batches without a new link before links appeared again. Keep the 120-second quick and 200-second deep reading limits per attempt. A low fixed scroll cap could stop the reader while the feed was still moving. Prioritize extracting reliable post links before raising the target.
- **X** returned 71 new posts from 80 on For you. Following initially showed 40 known links and then yielded 53 new posts after the reader chose Home on retry. Try a single refresh for an entirely familiar first 40 before concluding the view is exhausted. Timelines reorder, so new posts after a refresh do not establish that the older page had more below it.
- **Proposed experiment** for X deep reads only. After 80 verified links, continue in blocks of 20 up to 120 while at least 10 of the last 20 are unseen, the analysis queue is clear and the 200-second budget allows it. Keep the original target once reached. Compare additional useful posts per minute, analysis backlog and timeouts with ordinary 80-link scans over several days. This experiment is off. The regular schedule and depth targets are unchanged.

### Release checks

Go vet and 1,372 Go tests passed. Three opt-in checks were run separately. Race checks covered workspace, storage, bridge, sign-in and the affected scheduler paths. The release suite passed four tests, the extension suite passed 1,112 cases and the offline interface suite passed 26. Additional checks covered the managed browser fixture, WebKit recovery, the native handshake and the mounted Mac image. The Mac build has a local ad hoc signature and has not been notarized.

This verifies a full feed cycle with the Mac awake, Bridge connected and the scheduler handling the partial reads. A full day of scheduled activity, every possible interruption and exhaustive coverage of the available feeds remain unverified. Earlier reports below describe the versions tested at the time.

---

# Verification record • Circle and Circle Bridge 0.38.6, Mac build 51

## 20 December 2026

### Standalone LinkedIn comment and X reply

The paired accounts published one comment and one reply through the normal hosted review and delivery flow. Each card used the original public observation, the edited revision and an individual approval. The previous day's source comments, posts and private message were left alone. No production data was edited by hand.

- [X reply](https://x.com/memphyssk/status/2134608544154395101) on [Scott Tolinski’s benchmark question](https://x.com/stolinski/status/2134348069395427401). The log showed a wait, one insertion, one click and confirmation on the first verification step. Chrome showed the approved text under the paired account with the same status ID.
- [LinkedIn comment](https://www.linkedin.com/feed/update/urn:li:activity:7540347904041979904/?commentUrn=urn%3Ali%3Acomment%3A%28activity%3A7540347904041979904%2C7540376050594152448%29) on [Aviad Gindi’s school digest question](https://www.linkedin.com/feed/update/urn:li:activity:7540347904041979904/). Earlier attempts stopped before a click. The public member page lacked personal analytics, the account portrait was below a large post image and a page load interrupted the final account check. The new reader checks the public byline, complete text, signed-in member and commenting picture. Bridge waits through a transient load only while the original tab and document remain bound. Each retry searched for an existing delivery. The successful attempt clicked once. The agent reopened the original conversation and verified the new comment on step three. Chrome showed one matching author comment and an empty editor.

These were standalone top-level responses. The X test used the unchanged X publisher. The LinkedIn fixes ran in the paired Bridge before the version bump. Both records persisted through deployment. The tests did not publish an additional nested response to a LinkedIn comment.

### Feed sampling

The previous quick passes hit 45 seconds. The prior LinkedIn Most recent pass hit 110 seconds. A single unresolved excerpt could also mark an otherwise successful read partial. Build 51 measures a distinct link target per view, reports unlinked excerpts separately and preserves the previous lookback boundary when a sample finishes. Older history remains intact. The totals describe samples of a changing feed. A view mismatch, time limit, lost account or incomplete read can still interrupt a scan.

| Pass | Visible view | Verified links | Target | New in archive | Unlinked excerpts | Reading time |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Quick | LinkedIn Most relevant | 12 | 12 | 9 | 7 | 76.7 s |
| Quick | X Following | 41 | 40 | 40 | 0 | 37.8 s |
| Quick | X For you | 41 | 40 | 37 | 0 | 81.2 s |
| Deep | LinkedIn Most relevant, first pass | 24 | 24 | 16 | 15 | 190.5 s |
| Deep | X Following | 94 | 80 | 81 | 0 | 64.3 s |
| Deep | X For you | 80 | 80 | 70 | 0 | 89.2 s |
| Deep | LinkedIn Most relevant, repeat | 24 | 24 | 19 | 16 | 147.7 s |
| Deep | LinkedIn Most recent, short pass | 21 | 24 | 13 | 30 | 189.0 s |
| Deep | LinkedIn Most recent, retry | 22 | 24 | 10 | 31 | 200.0 s |
| Deep | LinkedIn Most recent, retry | 18 | 24 | 7 | 26 | 200.3 s |
| Deep | LinkedIn Most recent, repeats | 15 | 24 | 0 | 18 | 200.0 s |
| Deep | LinkedIn Most recent, final retry | 1 | 24 | 1 | 0 | 2.7 s |

The table shows verified links seen during each pass. The last row completed the target with **23 distinct saved links plus one new link**. At 04:09 Pacific, Scan details showed 24/24, 23 carried forward, one distinct addition, a ready tab, the expected view, and 22.1 seconds including navigation. The preceding 15 links were all known. Earlier attempts retain their original status.

The first attempt to switch to LinkedIn Most recent stopped before reading when Chrome reported loading during a model choice. Bridge now discards the choice, checks the same document, tab, URL and account, and observes the controls again. A subsequent read ended at 21 links when the agent chose to finish after 20 screens without a new verified link. Coverage retained that partial result. The network retry now reuses a current successful deep check on the other view for 30 minutes. Each progress decision receives the target.

LinkedIn excerpts never qualify as action or analysis evidence. The first 40 unique unlinked excerpts per view can be saved for reading. A verified link can still belong to an older item, a reshare, the owner's activity or a post already in the archive. Quick scans ran before the final deep continuation and loading refinements. X finished before the final adjustment to scrolling delays on buffered pages. The live retry used the final reader and server checks for the combined count.

Model validation failures keep the rejected post's individual retry schedule. Provider errors still pause the queue. Three consecutive content validation failures also trigger a shared pause. Previously one rejected answer delayed new analysis on both networks for a minute.

I refreshed the stale managed LinkedIn tab before the successful retry. The subsequent update asks the navigation agent to choose Home once on a suitable verified page when resuming a saved short sample. It also lets a deep read that ended early with unlinked excerpts and eligible posts use the eight-minute automatic retry. Those two recovery changes passed simulated navigation and scheduler tests, including a change of account, a takeover, a declined refresh and the limit of one early continuation. They have not yet been observed in a scheduled live cycle.

After the final restart, **Feed → Coverage** showed LinkedIn Most relevant 24/24 and Most recent 24/24, X Following 94/80 and For you 80/80. Both accounts were ready. The service had analyzed **1,278 of 1,278** linked posts, including 119 on LinkedIn and 1,159 on X. There were 407 new that day and zero pending. The 307 LinkedIn excerpts in the reading list stayed separate. Both test cards in Done showed Verified and Open result. One additional LinkedIn suggestion remained in Review without approval.

### Deployment and checks

The private Railway service reported version 0.38.6 and rejected an unauthenticated desktop connection with HTTP 401. The installed Mac, mounted Apple Silicon disk image, ZIP, Chrome folder and Bridge inside the app matched their release artifacts. Chrome showed the paired accounts, a live Mac connection and screenshot permission enabled. The app is ad hoc signed and has no Apple notarization.

- All 1,112 extension tests passed in 35 files. Coverage included virtualized timelines, early overlap, loads during decisions and verification, member changes and an already-published comment.
- Go vet, 1,368 Go tests, four release tests and race checks for the service, storage, native connection and ChatGPT sign-in passed. The three opt-in tests passed separately. Public subscriptions returned 55 items. The X approval fixture covered duplicate text, remounting, existing and uncertain replies, missing follow-ups and a post package. An isolated hosted run saved one real on-device rewrite without approval.
- All 26 interface scripts passed, including mixed view results, the totals after a resumed scan and unlinked counts. The unpacked extension, native handshake and WebKit recovery checks passed.

See [Feed](Feed.md) for the sampling rules and [remaining live checks](#coverage-still-open) for other integrations. Keep the paired Mac and Chrome running for browser actions.

---

# Verification record • Circle and Circle Bridge 0.38.5, Mac build 50

## 20 December 2026

### Installed and online

The private Railway service reported a successful deployment, returned version 0.38.5 on its health endpoint and rejected an unauthenticated desktop connection with HTTP 401. On the Mac, Chrome showed 0.38.5, the two paired accounts, **Connected to Mac app** and **Allow AI screenshots** on. Circle reported **LinkedIn + X ready**. The app retained the proposal created on build 49. It showed one LinkedIn comment in Review with an original-post link and no approval. The previous day's deliveries remain in the history. No test post, message or follow was repeated during this upgrade.

### Live reading and analysis

The quick scan just before this deployment read the following views through the installed build 49. The Bridge scripts are identical in builds 49 and 50. Only the manifest version changed. Each pass stopped at the normal reading time limit. LinkedIn also showed unlinked excerpts. These are sample counts, not full coverage.

| Observed timeline | Batches | Seen | New | Known |
| --- | ---: | ---: | ---: | ---: |
| LinkedIn Most relevant | 45 | 6 | 6 | 0 |
| X Following | 65 | 41 | 40 | 1 |
| X For you | 62 | 22 | 22 | 0 |

An earlier pass had also verified LinkedIn Most recent. The workspace reached 975 collected posts, with 104 new on the local date. Of the original four deferred X analyses, one automatic retry succeeded at 02:32 Pacific. At 02:39 the live log identified a response that failed validation. It did not retain the rejected content, so the exact offending field is unknown. The other failures had only a generic warning.

Build 50 gives the model more explicit instructions on a retry and distinguishes evidence, topic and prose checks. All original validation still applies. **Retry analysis** can move the next three deferred posts forward on a single network. The server verifies the owner, installation, post keys and retry times, restores pending media from storage and updates the queue. A changed or already-used batch is rejected. This action preserves the shared cooldown, attempt history and concurrency limit.

With the installed build, the X panel showed 928 of 931 analyzed and three deferred. A single click on **Retry analysis for 3 posts** produced one batch in the log, three starts and three successful completions without another scan. The app then showed **931 of 931 X posts and 44 of 44 LinkedIn posts analyzed, 975 total, zero pending**. The success count only covers posts with a verified link. Read-only excerpts remain separate. No validation was bypassed.

### Checks on build 50

- The extracted Bridge ZIP passed all 1,080 tests in 35 files. There were no skips, cancellations or failures. The 26 files matched the installed Bridge, the copy inside the Mac app and the source directory byte for byte.

- The standard Go run passed 1,358 tests. Vet, race checks for the service, storage, native connection and ChatGPT sign-in, and four release tests passed. The added queue test used encrypted storage, preserved image and frame references, and checked a paused agent, wrong network, disabled analysis, running tasks, replay, owner isolation and cooldown.
- The three opt-in Go tests then passed separately. Public subscriptions returned 55 items. Six simulated X approval journeys covered duplicate drafts, replaced editors, previous replies, uncertain delivery, missing follow-ups and complete packages. An isolated hosted adjustment used a real on-device rewrite and saved once without approving.
- All 26 offline interface scripts, the native relay handshake, empty and reopened desktop startup, WebKit recovery and the unpacked managed-tab test passed. The app, mounted image, standalone extension and installed files matched their release artifacts. The app is ad hoc signed and unnotarized.

See the [X publishing investigation](#x-delivery-on-the-paired-account), [LinkedIn publishing investigation](#linkedin-delivery-on-the-paired-account), [remaining live coverage](#coverage-still-open), [hosting details](Online-workspace.md) and [public Mesh comparison](Mesh-analysis.md). The connected Mac and Chrome remain necessary for browser execution.

---

# Verification record • Circle and Circle Bridge 0.38.4, Mac build 49

## 20 December 2026

### Installed release and online workspace

Railway reported a successful production deployment. The public health endpoint returned version 0.38.4 and an unauthenticated desktop connection returned HTTP 401. The workspace retained 897 feed records, 893 analyses, 214 read-only LinkedIn excerpts and 867 contacts across the deployment. These totals continued to grow as the agent worked. The installed Mac, the mounted Apple Silicon disk image and the build output matched. All 26 files in the extension ZIP matched the source, the bundled extension and the installed Chrome directory.

Chrome loaded 0.38.4 after an explicit extension reload. The popup reported a connection to the Mac, the expected LinkedIn and X profiles and **Allow AI screenshots** on. The live log recorded decisions using controls and a screenshot. Reopening the graphical Mac app showed **Waiting for Chrome** briefly, then **LinkedIn + X ready** without re-pairing. Only one managed window was retained. Turning the extension off and back on during development can leave a stale version label. Verify the loaded version after reloading the manifest.

### LinkedIn and Review

The old reader could see an author and text but often had no verified activity link. LinkedIn temporarily disabled the menu button, used a different local preview route and displayed the dialog inside an open shadow root. The preview contained a direct activity link on a count and two matching action destinations inside sign-up links. The new reader waits for the button, validates the post and share reference, matches the author and full text, and compares all three destinations without activating them. It dismisses the matching dialog. A share identifier is never substituted for an activity identifier. Conflicting or incomplete evidence stays read-only.

The feed-order button was also inside a list row. The navigator now recognizes the dedicated header, excludes content rows, and can return to the top with one untargeted scroll. The installed release made the following signed-in observations. The counts are for one run and do not estimate the size of the network.

| Requested and observed view | Batches | Seen | New | Reason the scan was partial |
| --- | ---: | ---: | ---: | --- |
| Most relevant | 68 | 4 | 2 | Some excerpts lacked links. A progress checkpoint returned no usable decision. |
| Most recent | 89 | 11 | 8 | Some excerpts lacked links. The reading time limit was reached. |

Earlier short diagnostic passes used a reduced batch limit to isolate the controls. The installed build has the ordinary reading limits and contains no temporary probes. After the two release passes the workspace had 907 feed records, 876 contacts and 243 separate read-only excerpts. All 38 verified LinkedIn records had analyses. There had been two at the beginning of the investigation.

While Chrome was reconnecting, hosted analysis automatically generated a 236-character LinkedIn comment in **Review**. Its evidence ID, destination and source text matched a single public feed observation. After relaunch the same draft had **Open original post**, **Adjust**, **Deny** and **Approve** available. The card had no approval or delivery receipt. **Today** rolled over to a new date. Activity retained the preceding day's X post and source reply. No new public submission, follow, invitation or private message was initiated for these checks.

### X and analysis retries

The four older X posts awaiting analysis were outside the newest 400 X records displayed in Feed. The network summary now includes the retry count and the earliest retry time across the entire archive. The app showed 865 analyzed out of 869 X records and four retries due from 02:32 Pacific. Failures are classified without logging provider messages. Retries reuse the scheduled attempt and explicitly rule out commentary on missing images and articles. The response still has to pass the same validation.

### Release checks

- The extracted ZIP passed **1,080 tests in 35 files** on the Mac with zero failures, cancellations or skips. This included 37 LinkedIn reader cases and 29 navigation cases. The negative fixtures covered conflicting redirects, ambiguous destinations, links in authored text, mismatched text and recycled rows. The unpacked Chrome test confirmed two identities, managed-window recovery, visibility repair and isolation of a personal tab.
- The regular Go run passed **1,357 tests**, with three opt-in tests skipped in that run. Vet, race checks for the service, storage, native connection and ChatGPT sign-in, and four release tests passed. All three opt-in tests then passed separately. They checked 55 public subscription items, six simulated X approval journeys and a real on-device rewrite against a temporary service. The rewrite saved once with no approval.
- All 26 desktop interface scripts passed. Additional tests checked empty and reopened helper sessions, startup in both WebKit and Chromium, and six media packages in the Mac interface simulation. The startup tests covered delayed responses, rejection, cached recovery and timeout.
- In an isolated workspace the installed helper ingested 37 public news stories and prepared illustrated review cards with separate source links. VentureBeat returned HTTP 429. Public research saved eight cited leads while GDELT was unavailable. The subscription test recovered 15 YouTube items, 20 Substack issues and 20 podcast episodes after a helper restart. These checks used no personal browser sessions or publishing permissions.

The app remains ad hoc signed and unnotarized. See [coverage still open](#coverage-still-open) and the earlier [public X](#x-delivery-on-the-paired-account) and [public LinkedIn](#linkedin-delivery-on-the-paired-account) delivery records. The workspace is a private single-owner deployment. Browser tasks require the connected desktop and Chrome. [Online workspace](Online-workspace.md) describes the storage and retention boundaries.

---

# Verification record • Circle and Circle Bridge 0.38.3, Mac build 48

## 19 December 2026

### Installed and hosted

The Railway deployment of the private single-owner service succeeded. Its public health check returned 0.38.3. An unauthenticated desktop connection returned HTTP 401. The installed Mac helper connected to the existing workspace after deployment. The same 846 contacts, 871 feed records, 866 completed analyses and 143 separate LinkedIn excerpts appeared after the restart. The 871 feed records comprised 869 X entries and two LinkedIn entries. These are counts from a point in time, not evidence that the whole LinkedIn feed was read.

The relaunched Mac showed **Review (5)**, **Done (4)** and **Waiting for Chrome**. Done retained the original verified message, one X post with its source reply, one LinkedIn post with its source comment, and one X follow. Each public card still offered the corresponding source link. No additional social delivery was requested for this release. The earlier build’s section on [X delivery](#x-delivery-on-the-paired-account) and the [LinkedIn delivery record](#linkedin-delivery-on-the-paired-account) describe the live submissions.

### LinkedIn reads and browser availability

The real LinkedIn menu described the selected feed as “Most relevant first.” The former navigator missed this control and reported a fallback to Home. Multiple read-only scans with the updated navigator reported the requested relevant feed. The same menu showed “Most recent first.” The recent selection was exercised in a fixture and still needs a signed-in check.

Many visible feed cards supplied no activity identifier. On one public post the manual embed preview showed a share identifier and its reactions link led to a different activity identifier. Circle’s new reader checks the share reference on the preview and requires a matching profile, body, public audience and consistent action links for the activity. It leaves unsupported posts in the reading list. The automated preview resolution has passed only in fixtures. Recheck it before assuming new LinkedIn posts can support actions. A separate fix keeps time-limited deep scans resumable when the same scan also contains excerpts. Coverage explains both conditions.

Chrome stopped responding during repeated development reloads. Old dedicated windows accumulated because an extension reload clears session ownership. Circle deliberately leaves unowned windows untouched. During the freeze the old desktop still showed a ready connection even after a browser check timed out. The new build closes an unresponsive native relay after 100 seconds of silence. A test simulates regular frames followed by a freeze and checks that subsequent commands fail. The new Bridge files are installed on disk. The signed-in browser had not yet reloaded them at the time of this check. Live screenshot capture was confirmed before the freeze on the preceding build. No Chrome session was force quit.

### Checks on build 48

The [complete packaged Bridge check](Bridge-checks-0.38.3.md) passed all 1,072 tests in 35 files with zero failures, skips or cancellations. I moved the run to a temporary Railway project when the Mac became overloaded after 680 checks. The new run used the same extracted ZIP and synthetic fixtures. It included the LinkedIn preview safeguards, both feed labels, native heartbeat, X editor, thread handling and duplicate-delivery checks. Live browser recovery still needs confirmation.

- The Apple Silicon app and extension share version 0.38.3. The mounted image, built app and installed app matched. The ZIP and unpacked files matched the source. Checks included the disk image checksum, ad hoc signature and native relay handshake. The app remains unnotarized.
- The regular Go run passed 1,356 tests, with three opt-in tests skipped. Vet, four release checks and race checks for the hosted service, encrypted storage, sign-in and native relay passed. The separate public subscription test read 15 YouTube items, 20 Substack issues and 20 podcast episodes. All six isolated X approval scenarios passed with simulated pages and deterministic decisions. The on-device rewrite was last checked in build 47.
- All 26 offline interface scripts passed. Chrome for Testing loaded the unpacked extension, identified both simulated accounts, repaired visibility and restored a managed tab without changing the personal tab. The public preview cases include mismatched text, authors and identifiers, account changes, conflicting links, false controls, inaccessible audiences, reused rows and competing menus.

---


# Verification record • Circle and Circle Bridge 0.38.2, Mac build 47

## 19 December 2026

### Hosted writing and storage

The installed Mac connected to a private, single-owner Railway deployment. The owner selected the ChatGPT plan for writing. The Mac completed sign-in, and the service stored the encrypted grant and verified model access. The live state reported a plan and no API key. After a production redeployment the same account, paired social identities, original cards and pending delivery state were still available. The public health endpoint responded successfully and the application endpoint rejected a request without credentials. A production recovery from a volume backup remains untested.

The hosted writer used 48 LinkedIn originals and two X examples to prepare separate writing profiles. A live LinkedIn post request returned research with ten sources, six findings, an illustrated draft and a proposed source comment. The feed worker analyzed hundreds of records. Some individual requests returned errors and remained eligible for retry. The feed is incremental. A scan that hits its time limit or has only text previews cannot establish full coverage.

### X delivery on the paired account

The [public original](https://x.com/memphyssk/status/2134345450308161552) and [source reply](https://x.com/memphyssk/status/2134346361864953965) were created by Circle through the installed Mac helper, hosted service and Chrome Bridge. Both are on the same confirmed card. The reply’s own page displayed the exact parent above it. Its shortened link resolved to [RFC 9110, section 9.2.2](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.2.2).

| Observation | Result |
| --- | --- |
| Earlier “extra text” report | The historical report did not retain the exact editor state. On the new live test, revision 3 recorded a single insertion followed by a real repetition of the closing sentence after the first-line emoji. A second reading also overstated the empty lines. The stop occurred before submission. |
| Text entry | A single plain-text paste event replaced multiline browser editing in Draft.js. The reader counts explicit empty lines once. Circle stops on a rejected paste. The system clipboard is untouched. |
| Media | X used a painted preview, a link to the image description editor and a named media container. The worker now admits the specific same-document editor trip after the attachment choice. The saved description is part of the next observation. |
| Revision 7 | The agent chose type, attach and submit. Both pre-submit text readings matched the approval with one insertion. The public post displayed the intended emoji, line breaks, image and description. The subsequent observation changed before confirmation and the card remained unverified. |
| Revision 8 | The hosted read-only search recovered the existing original. The service persisted the permalink, then issued the approved reply on that exact parent. The browser submitted the reply once, visited its permalink and verified it. The original was never submitted again. |
| Later safeguards | The worker checks for stable evidence before offering a newly painted X post for confirmation. The fixture changes both initial and final observations. This last timing guard has no additional live submission test. |

The earlier LinkedIn message to the designated test recipient was already verified. It was never resent during public testing.


### LinkedIn delivery on the paired account

The [public post](https://www.linkedin.com/feed/update/urn:li:activity:7540119209725321219/) and its [first comment](https://www.linkedin.com/feed/update/urn:li:activity:7540119209725321219/?commentUrn=urn%3Ali%3Acomment%3A%28activity%3A7540119209725321219%2C7540122410323361792%29) are one confirmed package. The post visibly displayed the approved wording and artwork with global visibility. The author’s activity and the original page both showed the source comment with the [W3C destination](https://www.w3.org/WAI/tutorials/images/informative/). The saved image description was checked in the publishing flow.

| Step | Evidence |
| --- | --- |
| Compose and attach | The live sharing sheet used a separate media panel, then an alternative text editor. Circle followed those transitions, saved the 126-character description and reopened it for comparison. The personal account and public audience were rechecked. |
| Original, revision 12 | The browser submitted the approved post once. The initial result had no verified activity link. A share identifier alone could not establish the public activity. |
| Recovery, revision 13 | Circle examined the paired member’s own activity, used the visible personal analytics link and repeated member byline to identify the public post, then persisted the original before starting the comment. |
| Comment, revisions 13–17 | LinkedIn used a classless permalink layout. The author, analytics link and account switcher picture identify the personal editor. LinkedIn inserts a preview with a Dismiss button before the separate Comment control. Earlier attempts stopped before a click. Revision 17 clicked Comment once. The legacy reader could not find a receipt. |
| Read-only verification, revisions 18–20 | The comment identifier was present in the rendered row metadata. The new reader checks the enclosing identifiers, parent activity, member links, visible text and the destination of LinkedIn’s outbound link. Revision 20 offered the exact comment on its first observation. The model chose it, the browser checked the row again, and the service saved both links. These checks had no permission to resubmit. |

The author’s activity can change layout while loading. The extension now checks identity again if loading restarts before dispatch and gives LinkedIn up to 20 seconds to finish navigating during verification. The comment reader is scoped to the paired member’s own source comment. Other people's posts, nested replies and different locales may require other layouts.

### Network growth and daily review

On the live service, Discover considered four people and queued one X follow. Chrome displayed the correct button, but X placed it inside the same tracking wrapper it uses for promotional content. The reader now accepts a toggle in that wrapper only above the confirmed member header, with an exact handle and a member-specific ID. An approved retry of the original automatic card followed [Anant Bhardwaj](https://x.com/anantpb) once. Both the page and the verification agent showed Following. The daily counter read 1/5. LinkedIn invitations were 0/20. The configured limits allow automatic actions without a separate prompt for each.

A snapshot at about 10:46 Pacific contained 834 contacts and 824 feed records, with 819 analyzed and five pending. These totals change as work continues. On the relaunched Mac, **Today** showed five proposals and four verified deliveries. Both original cards exposed their own separate source links. **Settings** displayed matching versions, live LinkedIn and X identities and plan writing. The one-minute Chrome maintenance cycle restored the connection automatically.

### Checks on build 47

| Check | Result and scope |
| --- | --- |
| Release | The packaged Bridge ZIP matched the source, unpacked installation and Mac bundle. The disk image mounted read-only and its app matched the build. Its ad hoc signature and checksum verified. This is an unnotarized developer build for Apple Silicon. |
| Chromium extension | 1,057 tests passed on the extracted ZIP. The publishing worker and browser fixtures include negative cases for conflicting identity, nested rows, misleading links, duplicate controls and read-only delivery recovery. |
| Go | Vet passed. The default run passed 1,354 tests and subtests. Three opt-in checks skipped in the default run and passed separately. The workspace, storage, bridge and ChatGPT sign-in packages passed focused race checks. |
| Opt-in checks | Six simulated X scenarios passed through the real on-device model, bridge and application. The hosted edit test verified a single saved rewrite with no approval. Apple Intelligence temporarily failed an earlier run despite reporting availability. A subsequent run passed. The live public tests used the ChatGPT plan. |
| Data and interface | The hosted public feed test recovered 55 entries after restart. Separate isolated UI checks passed for network growth, reviews, retries, adjustments, automatic profiles and draft inspection. The native relay test and four release tests also passed. |

The final source archive passed 26 additional desktop and interface test scripts in a clean extraction. They covered automatic profiles, planning, weekly goals, multi-file import, reimport, voice input, campaigns, referrals, source subscriptions, feed and activity views, discussions, the live log, media packaging, review, growth settings, backup and the Telegram and Threads interfaces. The installed helper also passed framing and startup checks with a temporary account. A simulated WebKit bridge loaded the installed assets in Chromium and recovered from rejected and timed-out initial state requests.

While test windows were being checked, a scheduled X pass recorded 47 new observations and the next navigation was interrupted. The agent paused. After the final restart, the existing contacts and deliveries were still present. Both paired accounts reconnected, the extension showed **Allow AI screenshots** on, and resuming in Circle restored **LinkedIn + X ready**. Repeated developer reloads can leave extra Chrome windows. A normal Mac restart reuses the loaded extension.

### Coverage still open

- Full network coverage remains unproven. Some LinkedIn home rows expose only excerpts. Circle keeps those for reading and excludes them from delivery evidence and automatic outreach. Some X passes hit time limits. Neither a partial scan nor a count of X items establishes full LinkedIn coverage.
- LinkedIn invitation delivery, advanced media formats, multi-part threads, nested conversations and a complete overnight cycle have no live acceptance result in this release. The simulated tests below are separate from live results.
- Google, Threads, a live Telegram bot and physical iPhone review were not connected for these checks. The account grant covers writing and selected browser observations. Circle generated the test illustrations with its local renderer. No separately billed image key was used.
- Durable work is described in [Online workspace](Online-workspace.md). Temporary previews, browser screenshots and session diagnostics are not a permanent archive. Public Mesh features and suggested experiments are documented in the [comparison](Mesh-analysis.md).

---

The following entries describe earlier builds. Their account requirements and counts reflect those tests.

# Verification record • Circle and Circle Bridge 0.38.1, Mac build 45

## 19 December 2026

### Mac build 45

This Mac update keeps the 0.38.1 service and browser protocol. Every unpacked Bridge file is identical to build 44. The installed Mac matched the disk image. The hosted app showed four proposals in Review, one verified delivery in Done, and both LinkedIn and X ready.

**Live previews.** On this Mac, **Adjust → Rewrite on Mac** produced separate LinkedIn and X previews from the two existing illustrated posts. The X “Shorten it” direction reduced the visible copy from 126 characters to 104. An earlier LinkedIn suggestion sounded overly formal. A revised prompt stayed closer to the source language. These were editorial spot checks. Both previews were canceled. No saved post or delivery was changed. The hosted Sources dialog explained that a file would be uploaded before any selection. Cloud settings distinguished volume backups from optional exports.

**Isolated saves.** The [hosted adjustment test](../internal/workspace/rewrite_test.go) passed twice with the installed Apple model and Go race detector. A Chromium fixture loaded Circle’s UI, used the desktop transport and a loopback WebSocket service, previewed one revision and saved it. After restarting the test service, the original and revised wording, card ID, image, alt text, schedule, source reply and Activity were present. The card still required approval. Additional UI fixtures covered cancellation, late results, stale revisions, ineligible cards and network-specific writing samples.

**Imported data and mobile review.** A [hosted workflow test](../internal/workspace/records_test.go) uploaded and extracted a document without immediately saving the text. It saved the note, imported the same Telegram JSON twice, added an ICS meeting and note, and prepared an unsent follow-up for a synthetic contact. After service restart, the file records, single chat message, event and draft were present. The paired review protocol returned the draft without unrelated notes or chat contents. Removing the event invalidated the pending card. The server rejected a stale approval and ended the review session. A separate mobile Chromium fixture exercised pairing and revision requests. No physical phone, live Telegram bot or Google account was involved.

**Public subscriptions.** The [installed helper check](../tests/live_subscriptions.py) read 15 YouTube videos from Google Developers, 20 Substack issues from The Pragmatic Engineer and 20 podcast episodes from NPR. The public feed metadata matched exactly after a restart. A separate [hosted service test](../internal/workspace/subscriptions_test.go) fetched all 55 items and prepared two X drafts and one LinkedIn draft without an AI account. After restarting the service, the test compared the stored items, Review cards, image bytes, alt text and separate source links. Two runs passed with the Go race detector. Both used fresh local encrypted service volumes and no personal account. They did not exercise Railway egress or publish any drafts.

The [Syntax podcast feed](https://feed.syntax.fm/) returned 10,053,782 bytes, over Circle’s 5 MiB limit. Circle reported an error and retained the subscription. The NPR feed was within the limit. The limit still applies to long archives.

### Mac build 44 and unchanged browser workflows

### Live on the installed Mac

The private Railway service and both installed components reported 0.38.1. The health endpoint answered successfully and a request without credentials to the desktop endpoint returned 401. Chrome showed Developer mode, the active Bridge and the screenshot switch enabled. The installed files matched the built copy. The Mac showed both paired profiles and live actions enabled.

A controlled service restart interrupted the active connection. The app returned to the online workspace automatically, retaining one verified one-to-one message in Done at revision 13. Chrome rejoined on its next maintenance cycle and checked both accounts. No new messages, public submissions, invitations or follows were part of the release tests.

The live daily brief left four cards in Review, with two new local-template drafts and illustrations. The X timeline read added 25 observations before its time limit. The following and follower checks added 149 and 119 observations respectively. X notifications and the author's X posts added none. The LinkedIn feed scan found no verifiable post links. Unlinked excerpts remained available for reading only. A screenshot was captured on each site. Interpretation by a cloud vision model remains untested.

The LinkedIn notification check initially stopped after navigation. A second page capture could race with the destination loading, and the new layout lacked the expected row classes. The read-only path now hands off at the exact managed destination, checks the account and finds rows with one visible profile and destination. The first successful scan saved 270 observations. All 270 lacked an absolute date. Activity retained the count after relaunch. The final build limits scrolling on long lists and returns partial results before the job expires.

After the final install, the next LinkedIn sample returned 40 undated observations with one recorded as new. A repeat returned 45 undated observations with zero additions. Both runs reported partial coverage. Settings showed “Circle 0.38.1 · Bridge 0.38.1” and “LinkedIn · Step 1 · Text and screenshot.” Today showed both profiles ready, four in Review, one in Done, zero of 20 invitations and zero of five follows.

### Isolated X delivery with the installed Apple model

Each case passed twice using the Go approval engine, the installed Apple Intelligence helper, Bridge's worker and content scripts, Chromium editing and a persisted test board. The sites and Chrome native messaging transport were fixtures. These tests make no claim of a live X publication. No original failed X card or contemporaneous snapshot was included in the archive.

| Scenario | Observed outcome |
| --- | --- |
| Circle entered a reply once and the site doubled it | First observation triggered a wait. The model chose to remove the second copy, then submit and confirm after fresh readings. One approved body reached the page. |
| Replaced rich editor with an empty line, double spaces, emoji and clipped labels | The initial empty field had a solitary placeholder break. The second reading had reported a newline and blocked typing. Both now report empty. After one insertion, both the delivered text and intended parent matched. |
| Same reply already visible | Stopped on the first observation. No input or submission occurred. |
| Earlier attempt with uncertain outcome, after restart | Recovered the signed-in author's existing reply with its correct parent, timestamp and wording. No further submission occurred. |
| Verified original with a held source link, after restart | Inspected the original, sent only the missing link and kept both receipts on one card across another restart. |
| Original image post and source reply | Approved one card. The worker attached a test image, checked the alt text, confirmed the original and added a separate response to the verified original. Both links survived restart. |

#### Trace of the synthetic X reply

The [approval test](../internal/app/device_delivery_test.go) binds the saved card ID, revision and evidence to the parent at `/reader_b/status/12345`. The [browser fixture](../tests/managed_browser/device_delivery.py) signs in as the synthetic account `circle_reader`. It counts submitted bodies and checks the simulated receipt. These identifiers belong only to the fixture.

| What the page did | Observed decisions, in order | Result |
| --- | --- | --- |
| Doubled the single input event containing “What does that mean for small teams?” | Type, wait, remove the extra copy, submit, confirm | One body, one submission, parent 12345, reply 28700 |
| Replaced the field on input and added a clipped “Send reply” label and a hidden first line | Type, submit, confirm | The original double space, blank line and emoji in `First  line.\n\nWhat about CPU 🤓?` survived the remount. Parent 12345, reply 28700 |

Two defects could change the reading without a second insertion. The generic text reading included clipped controls and a hidden clone. A lone placeholder break in an empty editor could also become a newline on a second reading. The corrected readers exclude those controls, preserve the actual editable text and report a genuine duplicate separately. The [on-device decision code](../internal/editor/device_x.go) checks the fresh readings and insertion history before allowing the bounded repair. The original live failure cannot be attributed to either defect without its observation.

### Checks and limits

- All 998 extension tests passed against files extracted from the standalone Bridge ZIP. The Go suite passed 1,349 tests and subtests on build 45. The two optional Apple integrations ran separately. Go vet, race tests for workspace, storage, native messaging, companion, Gmail and Calendar, four release tests and the native relay smoke test passed.
- An isolated Chrome for Testing session verified window isolation, dual identity, visibility repair and tab recovery. The managed notification fixture verified one navigation choice, skipped a row with two profiles and recorded a private observation. A separate X retry fixture rejected a matching reply under the wrong parent, then found the right reply without posting.
- A recovery test imported a synthetic LinkedIn CSV through the desktop protocol, saved an owner note and star, closed the service and copied the encrypted volume. Another service opened that copy and imported the same CSV again. The record kept its ID, source fields, owner edits and import history. The test did not use a Railway backup.
- The Apple Silicon DMG passed checksum verification, read-only mounting, signature checks and comparison with the installed build. This developer preview has a local ad hoc signature and no Apple notarization.
- The supported on-device publishing path requires a connected Mac. The hosted app still needs an OpenAI project key for automatic personalized drafting, full ranking, vision and formats outside that path. Google, Telegram, Threads and physical iPhone pairing remain unverified live. News and social providers may throttle or change their pages. The original X incident remains unconfirmed.

# Verification record • Circle and Circle Bridge 0.38.0, Mac build 43

## 19 December 2026

### What ran live

- The private single-owner service ran in Railway production. The address, health and one-replica settings were checked. An unauthenticated desktop connection returned HTTP 401. Railway listed one manual volume backup and an active daily schedule. A disaster recovery restore has not been exercised. The optional Circle Cloud export toggle does not reflect this schedule.
- After restarting the service and the signed Apple Silicon app, the Mac showed the same completed message, 207 archived X posts and a separate list of 16 read-only LinkedIn excerpts. The connected desktop reported 115 contacts. Both paired accounts showed live actions enabled. The installed extension matched the bundled files. Managed screenshot permission was on. Live browser steps logged screenshot capture for both sites. The Apple model used text. No external vision model was exercised.
- Circle saved 48 original LinkedIn posts, two X posts and two visible LinkedIn profile sections. The LinkedIn dates were unavailable. The last X pass observed 51 Following posts and 31 For You posts. Both stops were time limits. X notifications completed with no new items. LinkedIn showed Home instead of the requested sort and gave opaque feed rows without usable post links. These excerpts are searchable in Feed and excluded from drafting, post evidence, recommendations and automatic outreach. They are counted separately from verified post links. Circle keeps up to 400 recent excerpts for display, scoped to the paired account and a 30-day window.
- A single one-to-one LinkedIn test message was delivered to the designated test recipient. The visible conversation showed the signed-in sender, correct recipient, exact text, one sent item, timestamp and cleared composer. An initial receipt check failed because LinkedIn switched to opaque member links. The subsequent read-only reconciliation matched the profile’s Message target, two-person header, signed-in sender, event identifier, time, sent label and exact body, then reread the same candidate. Done showed one verified card at revision 13 after restart. No other messages, emails, public posts, invitations or follows were sent during testing.
- A synthetic LinkedIn CSV preview went through the installed client and hosted service. Cancel left the contact list unchanged. A separate clean test workspace fetched 41 public stories from TechCrunch and Hacker News and generated review cards, artwork, alt text and a source comment or follow-up. VentureBeat responded with HTTP 429 and Circle backed off. Public research saved eight cited leads across restart while GDELT was unavailable.

### What the X reproduction established

The original failed card and its short-lived draft snapshot were absent from the imported source. The historical cause remains unconfirmed. In offline Chromium, one insertion followed by an editor remount exposed clipped interface text and a hidden copy in the observation. The approved text had consecutive spaces, an empty line and an emoji. The erroneous observation also contained a send label and a repeated first line. The visible-text readers now exclude clipped and non-rendering content in X, LinkedIn and the diagnostic reader. Real editable duplicates stay visible to the decision layer. A changed parent, a lost permission or conflicting content still prevents a verified result.

The tests cover real browser editing on fixture pages, delayed rendering, replacement fields, duplicate text, existing replies, parent binding and missing follow-ups. The hosted app has no copy of the specific failed X reply and no configured OpenAI writer. No live X publish, public comment or live source-link follow-up was attempted. Capture Review → Inspect draft and Agent → Log while a new failing card is current. The draft snapshots expire after 30 minutes and are not restored after an engine restart.

### Automated and isolated checks

- 989 extension tests passed. A standalone Chrome for Testing session also verified native extension loading, dual identity, managed window isolation, hidden-account repair, tab recovery and keeping personal tabs untouched.
- Go vet and 1,343 Go tests and subtests passed. The focused race run covered workspace, storage and native messaging. Workspace tests include encrypted contact, draft, history and feed recovery, wrong-key rejection, exclusive access, Google callback correlation, archive staging, expiry and phone revocation.
- Isolated UI and managed-browser checks covered profile setup, queues, sources, archive import, editor actions, feed display, publishing, Telegram, Threads, backup, account switching, repair and startup. Fixtures stood in for providers and social accounts in those checks. Four release tests passed. The DMG checksum, read-only mount, deep signature check and file comparison passed. The standalone ZIP matched the bundled extension. Local ad hoc signing was used without Apple notarization.
- Live generation, model-driven daily ranking and public delivery require a project API key. Live Google, Threads, Telegram and physical iPhone pairing remain unverified. No growth campaigns were run. Browser jobs require Chrome and the paired Mac to remain available. See [online workspace operations](Online-workspace.md) and [Mesh product comparison](Mesh-analysis.md).

# Verification record • Circle and Circle Bridge 0.37.0, Mac build 42

## 18 December 2026

- Real Chrome DevTools Protocol sessions in offline Chromium exercised network status, failures and timings, console categories, an uncaught TypeError, metrics and isolated document readings. Simulated Chrome extension messaging and an actual CDP transport carried a tab from selection through the new dashboard to a downloaded JSON report. All 29 focused tests passed against files extracted from the standalone Bridge ZIP.
- Checks covered replay of a panel grant, mismatched origins, window and tab changes, an attachment completing after cancellation, Chrome detaching, the session timer, closing the panel, switching origins, clearing results, filtering and the 300-event bound. A simulated HTTP 403, console warning and editor update appeared without exposing test secrets or private URLs. Separate tests checked authentication and payment field exclusion, hidden labels, duplicate decorative emoji and preserved whitespace.
- Mac tests covered aggregate log events in an active delivery, installation and version checks, message validation, rate limiting and separation from backup and persisted state. Go vet, 1,333 Go tests and subtests, targeted race tests and four release tests passed. The environment restricts Unix domain sockets, so TestRelayProcess skipped.
- The standalone extension and the bundled copy match. The unpacked extension retains its Chrome ID and previous host permissions, adding activeTab and debugger. The Apple Silicon image passed independent readback, verification of 105 app file hashes, ad hoc signature and dependency checks and startup pipe tests. Chromium and Linux WebKit checked the packaged Mac interface. A synthetic encrypted workspace retained its contact and growth limits across the 0.36.1 upgrade.
- A full Chrome for Testing launch with a persistent extension profile was blocked by the local socket restriction. Chrome's actual permission prompt and extension attachment on a Mac still need live confirmation. No physical Mac, real account, live posts or paid AI calls were used. This build has no Apple notarization.

# Verification record • Circle and Circle Bridge 0.36.1, Mac build 41

## 18 December 2026

- In offline Chromium, a single insertion in a simulated X editor could make the 0.36.0 reader include a clipped label or count an emoji twice. The revised reader passed tests for those cases, repeated intentional emoji, visible edits outside marked text, multiline drafts, pasted and restored content. All 922 extension tests passed. The 50 focused X tests also passed directly against the unzipped 0.36.1 standalone Bridge.
- The model request tests checked that the approval and editor readings appear once per field. A simulated step 3 concern triggered a new step 4 reading. The agent stopped before submission. The desktop inspector showed one insertion and retained both readings and the stop reason without sending another browser action. Other tests covered permission changes, clearing, expiry, limits and isolation from ordinary state and log rows.
- Go vet, 1,328 Go tests and subtests, targeted race tests and four release tests passed. TestRelayProcess skipped because the environment restricts Unix sockets.
- Chromium and Linux WebKit exercised the packaged comparison panel, refresh, copying, late responses, app startup and navigation. The encrypted 0.36.0 test workspace retained its starred contact and custom growth limits after upgrade. The Chrome identity and permissions stayed the same.
- Independent readback checked the Apple Silicon disk image, 98 app file hashes, ad hoc signatures, macOS dependencies, matching extension and native pipe startup. This build has no Apple notarization.
- Tests used simulated accounts, editors and model responses. No physical Mac, live X submission or paid model call was used. Older builds cannot reconstruct an earlier editor reading. These reproductions cannot identify the cause of an individual failure without a snapshot from that session.

# Verification record • Circle and Circle Bridge 0.36.0, Mac build 40

## 18 December 2026

- All 913 extension tests passed on the final source. Seventeen focused offline Chromium scenarios also ran directly against the unzipped standalone Bridge. Checks covered rich editors, emoji, paragraph breaks, source links, a partial paste that finished rendering, an unavailable field, site-modified copy, and linked recommendations.
- Go vet and 1,309 Go tests and subtests passed. The environment prohibits local Unix sockets, so TestRelayProcess skipped. Focused race checks and all four release tests passed.
- A simulated X reply stopped at step three with a suspected mismatch. The only initial response was a read-only wait. A new model decision on fresh text allowed a display-only difference and rejected changed or unreadable wording. Revoking approval while the model was reviewing prevented submission. Media tests checked separate approved and displayed text for image descriptions, poll choices and document titles.
- Mock feed and writer tests covered implicit requests, public evidence, exclusions, limited review capacity, a changed source, a muted contact and the 30-day mention cooldown. Simulated approvals covered a LinkedIn comment, a nested reply and an X reply. Removing the recommendation kept the chosen time and returned the untagged draft for review.
- Chromium and Linux WebKit checked the packaged recommendation preview, removal control, filtered log and startup. An encrypted 0.35.2 test workspace retained its starred contact and custom growth limits after upgrade. The Chrome identity and permissions stayed the same.
- The Apple Silicon image passed independent readback, verification of 98 app file hashes, ad hoc signature and dependency checks and startup pipe tests. The standalone ZIP matches the bundled extension. This preview has no Apple notarization.
- Tests used simulated accounts, browser pages and model responses. No physical Mac, live publishing or paid AI calls were used. A live model may still misread a field, and a site can change its layout. These tests cannot establish the exact text that appeared during an earlier attempt.

# Verification record • Circle and Circle Bridge 0.35.2, Mac build 39

## 18 December 2026

- The extension suite passed 868 tests. After refining the wording for an unexplained stop, 55 focused tests passed. Four additional offline scenarios used the worker and content scripts from the packaged ZIP in a simulated Chrome session. The three stop cases made zero submission clicks. A new inspection followed by an explicit submit decision produced one insertion, one click and an unconfirmed submission awaiting verification.
- Go vet and 1,249 Go tests and subtests passed. TestRelayProcess skipped because the environment blocks local Unix sockets. Focused race checks passed. Tests covered a withdrawn approval, a model trying to submit during a read-only check, repeated uncertainty, a confirmed reply with the correct parent, invalid reason codes, and immediate stops on conflicting evidence.
- Chromium and Linux WebKit rendered the explanation and included it when copying the filtered log from the extracted app. An encrypted 0.35.1 test workspace retained its starred contact and custom growth limits after upgrade and restart.
- Four release checks passed. The disk image passed filesystem readback, 98 app file hash checks, ad hoc signature checks, SDK dependency checks and startup pipe tests. The standalone ZIP matched the bundled extension. The Chrome ID and permissions are unchanged.
- The model responses and X pages were fixtures. No live posting, paid model call or physical Mac test was performed. These checks cover how Circle handles the model's choices. They cannot establish why an older model chose to stop or guarantee future choices on X. The app is a developer preview without Apple notarization.

# Verification record • Circle and Circle Bridge 0.35.1, Mac build 38

## 18 December 2026

- All 862 extension tests passed. The extension retains its Chrome ID, permissions and site access. Go vet passed and 1,233 Go tests and subtests passed. TestRelayProcess skipped because the environment blocks local Unix sockets.
- Four release tests passed. A temporary next release advanced both versions and the Mac build number. The checks rejected invalid versions, downgrades, mismatched metadata, stale helpers, changed bundled files and an unexpected ZIP entry.
- Chromium and Linux WebKit checked Settings with a matching pair, older Bridge and newer Bridge, plus startup, profile and feed screens. Upgrading an encrypted test workspace from 0.35.0 preserved the starred contact and custom growth limits across restart.
- The Apple Silicon image passed filesystem recovery, 98 app file hash checks, ad hoc signature checks, SDK dependency checks and startup pipe tests. The standalone extension matches the copy inside the recovered app byte for byte.
- This developer preview has no Apple notarization. Testing used an offline environment without a physical Mac or live accounts.

# Verification record • Circle 0.35.0 build 37 and Bridge 0.24.0

## 18 December 2026

- All 862 extension tests passed. Offline Chromium fixtures covered public LinkedIn comments on other people’s posts, reactions and attributed reposts, public X replies and exact parent links, hidden and protected content, mixed bylines and changes of account or route. The extension keeps the previous ID and permissions.
- Go vet passed. The full suite passed 1,232 tests and subtests. The local environment prohibits Unix sockets, so TestRelayProcess skipped. The in-memory tests and focused race checks passed.
- Simulated end-to-end tests followed a public reply through the feed reader, author research, writing and the Review card. Another test used replies from unrelated conversations to tailor a proposed LinkedIn post, illustration and question. Checks covered linked profiles, muting, visibility, expiry, separate topical findings and the absence of publishing during research.
- Chromium and Linux WebKit verified the activity display, conversation sources, weak signals, draft links and bundled startup. A test upgrade from 0.34.0 kept an encrypted local profile, starred contact and custom growth limits after restart.
- The disk image passed independent filesystem recovery, 98 app file hashes, ad hoc signature checks, startup pipe and dependency checks. The standalone Bridge matches the bundled copy. This developer preview has no Apple notarization.
- No physical Mac, live accounts or paid AI calls were used. Live coverage depends on public visibility, language, layout and what the managed tab can load. The tests check attribution and source references with fixtures. They cannot measure the accuracy of the model’s interpretations on real accounts.

# Verification record • Circle 0.34.0 build 36 and Bridge 0.23.0

## 18 December 2026

- Go vet passed. The Go suite passed 1,200 tests and subtests. TestRelayProcess skipped because this environment prohibits local Unix sockets. Focused race tests passed in the app, editor and public reader.
- Simulated public sites and model responses covered a new starting domain, cross-site references, follow-up searches, a source visited twice, an inaccessible original, cancellation, bounds, and invalid or unsupported citations. A public X reply used topical evidence and professional background. Only the topical findings and the report key were retained on the proposed card. Tests also checked muted and ambiguous profiles and excluded private contact notes.
- Chromium and Linux WebKit loaded the bundled interface and passed startup and navigation checks. Additional synthetic reports exercised People, queries, starting pages, citation links, search details, untrusted markup and navigation between Review and Research. An encrypted 0.33.1 test workspace kept a starred contact and custom growth limits through upgrade and restart.
- The Apple Silicon disk image passed filesystem readback, 98 app file hash checks, ad hoc signature and dependency checks, and startup pipe tests. The extension matches the standalone Bridge 0.23.0 archive.
- No physical Mac, live social account, real web search or paid model was used for these tests. They do not measure the accuracy of live identity matches or claims. This developer preview has no Apple notarization.

# Verification record • Circle 0.33.1 build 35 and Bridge 0.23.0

## 18 December 2026

- Go vet passed. The full suite passed 1,170 tests and subtests. The environment prohibits local Unix sockets, so TestRelayProcess skipped.
- The optional writing instruction appeared for 473 of 10,000 synthetic X topics. Retrying the same brief produced the same eligibility. This measures the frequency of the prompt. Actual spelling and punctuation remain the writer’s choice.
- Tests with a mock writer covered lowercase openings, doubled spaces, a space before a question mark, a minor misspelling and a missing final period. Revisions, private messages, email and starred contacts did not receive the optional instruction.
- Simulated LinkedIn comments, nested replies and X replies retained the double space in the approved text through the publishing request. The test did not contact any live platform. A social network can still render multiple spaces differently.

# Verification record • Circle 0.33.0 build 34 and Bridge 0.23.0

## 18 December 2026

- Go vet passed. The full Go suite passed 1,158 tests and subtests. The environment blocks local Unix sockets, so TestRelayProcess skipped. Targeted race checks passed for editorial selection, reply staging, voice preferences and research.
- Mock writers and public source fixtures checked the instructions, evidence and excerpts supplied to the model. Tests covered a skipped angle, network separation, a changed Tier 1 relationship, inaccessible sources, a canceled draft, retry after writer failure, and preserving an X source as a separate reply. These checks do not measure writing quality or engagement on a live account.
- Chromium and Linux WebKit loaded the bundled web interface, saved and retrieved writing preferences and verified that public research starts enabled and paid search starts off on a new profile. A simulated encrypted 0.32.1 upgrade retained a starred contact and custom growth limits after restart.
- The Apple Silicon disk image passed filesystem readback, 98 app file hash checks, ad hoc signature and dependency checks, and startup pipe tests. The standalone Bridge 0.23.0 files match the embedded extension.
- No physical Mac, live social account, external research service or paid model was used in the editorial tests. This developer preview has no Apple notarization.

# Verification record • Circle 0.32.1 build 33 and Bridge 0.23.0

## 18 December 2026

- In a simulated day, 20 regular messages filled the general budget before matching ran. Discover then added 20 LinkedIn invitations and 5 X follows. The Mac accepted all 45 approvals in one transaction with dispatch held. It refused additional cards in each category.
- Tests covered both orders of filling the growth limits, invitations with and without notes, independent review time, denied cards, same-day and next-day retries, and local day rollover. The targeted race tests and Go vet passed. The full Go suite passed 1,133 tests and subtests. TestRelayProcess skipped because this environment prohibits local Unix sockets.
- Chromium and Linux WebKit checked the three counters, limit selectors, full mixed selection, navigation and review. An encrypted 0.32.0 test workspace upgraded to the 20/5 limits while keeping its starred contact, network modes and invitation note preference. Lower limits selected after upgrade persisted across restart.
- The disk image passed 98 app file checks, arm64 load checks, ad hoc signature checks, startup pipe tests and interface checks. The bundled extension matches the existing standalone 0.23.0 archive byte for byte.
- No physical Mac, live social account or paid model connection was used. This developer build has no Apple notarization.

# Verification record • Circle 0.32.0 build 32 and Bridge 0.23.0

## 18 December 2026

- The final full extension run passed 836 tests. An earlier below-the-fold fixture exposed the need to scroll again inside the LinkedIn invitation dialog. The agent can now choose that step. Offline Chromium tests covered Connect on the member card and in the More menu, direct and dialog sends, pending state, X Follow, late bios and existing or protected relationships. Worker tests exercised single-use clicks and verification after interrupted responses.
- Go vet passed. The full Go run passed 1,127 tests and subtests. The targeted race run passed for matching and profile actions. TestRelayProcess skipped because the workspace prohibits local Unix sockets. Pipe, in-memory and simulated transport tests passed.
- A simulated two-network run matched authors to dated posts, read both profiles, stored automatic approvals, dispatched the correct action to each paired account and recorded the results. Another run after midnight issued no duplicate. Tests also checked missing evidence, changing account, permission changes, cancellation, limits, optional notes, ranking with zero matches, disabled networks and failed storage.
- The previous delivery paths passed 34 simulated browser scenarios and six native transport checks. An X retry fixture reached the correct reply through Search, Back, Replies and a permalink, without a second send.
- Chromium and Linux WebKit exercised the bundled interface. The WebKit test changed Discover preferences through the extracted app’s bridge and read them back from the engine. A separate encrypted fixture upgraded from 0.31.0, retained its starred contact and saved new growth choices through a restart.
- The disk image passed 98 file checks, Apple Silicon load checks and ad hoc signature checks. Its extension matches the standalone archive. The Chrome identity and permissions are unchanged.
- These checks used local browser fixtures, simulated model responses and test accounts. No physical Mac or signed-in social account was used, and no live invitations or follows were sent. Platform layouts and real model decisions may differ. The app is a developer preview without Apple notarization.

# Verification record • Circle 0.31.0 build 31 and Bridge 0.22.0

## 18 December 2026

- In two model-led runs using local X pages and Circle’s verification guidance, the model chose to open the signed-in profile’s Replies view without a visible link to that page. In the first it opened the right status and confirmed the existing reply without submitting anything. The second showed unrelated posts. The model chose to scroll and continue the retry, and Chrome returned to the original parent. These runs used independent test models in place of the user’s OpenAI connection. Model decisions can vary.
- A separate offline Chromium test used simulated model choices to visit Search, go back, open Replies and compare two identical replies. Opening the reply to a different parent offered no confirmation. The verifier went back and confirmed the correct reply without a submission. Profile navigation and both feed scans passed with and without images.
- Read-only navigation and delivery verification tests passed beyond 16 decisions with rolling context. The 755 extension cases passed across the full run and a targeted rerun. One redirect test initially advanced its simulated clock by only 45 seconds. After advancing through the existing 95-second navigation deadline it passed, with no read on the wrong page. The 34 simulated browser delivery scenarios and six native transport checks passed.
- Go vet passed. The main Go run passed 1,062 tests and subtests. A further test verified rolling history and stale request rejection in the Mac engine. TestRelayProcess skipped because this workspace prohibits local Unix sockets. In-memory, pipe and simulated transport checks passed.
- An encrypted 0.30.1 test workspace kept its starred contact and settings. Chromium and Linux WebKit exercised the bundled interface and connection controls. The disk image passed 98 file hash checks, Apple Silicon load checks and ad hoc signature checks. The standalone and bundled extensions match. The manifest kept the existing identity and permissions.
- No live X or LinkedIn account, connected user model or physical Mac was used. This build has no Apple notarization.

# Verification record • Circle 0.30.1 build 30 and Bridge 0.21.0

## 17 December 2026

- Two independent model sessions used the previous and revised instructions on the same eight synthetic X observations. After the parent conversation had been revisited, given time to load and scrolled without a match, the previous prompt led to another wait. The revised prompt led to continuing the approved retry. It also picked the existing matching reply, chose the author’s profile for a missing original and stopped for a truncated near-match. These are sample decisions. A live model can make different choices.
- The extension and local engine passed 34 simulated browser scenarios and six native transport checks. An existing X reply could finish with no new click. A missing one could continue to the approved composer and be verified after one click. An explicit stop in the earlier delivery check reproduced the reported error before any retry click. These checks used simulated sites and model responses.
- Go vet passed. 1,055 tests and subtests passed. The environment prohibits local Unix sockets, so TestRelayProcess skipped. The encrypted 0.30.0 upgrade fixture retained its starred contact and settings. The extracted disk image passed 98 file checks, ad hoc signature and Apple Silicon load checks. The bundled extension matches Bridge 0.21.0 byte for byte.
- No live X account, connected user model or physical Mac was used. This build has no Apple notarization.

# Verification record • Circle 0.30.0 build 29 and Bridge 0.21.0

## 17 December 2026

- The packaged Chrome extension and Mac engine passed 34 browser delivery scenarios in offline Chromium with simulated sites, native transport and model replies. The cases included LinkedIn and X originals, approved source replies, an existing X response, a delayed result, a page replacement after clicking, a changed account and a draft changed during review. A verifier could locate a delivery on the author’s page or follow a visible link. When the verifier chose an existing response during retry, the send count stayed at zero. Six additional transport checks covered successful verification and substitution of a different reference.
- Tests exercised LinkedIn one-to-one messages, invitations and reactions. Separate proposal tests covered platform and angle selection, a fresh image concept, contextual tagging, a reaction or no reaction, public searches and choosing a person and story. The feed tests included an unfamiliar LinkedIn sort label in Spanish and scans with screenshot input enabled and disabled.
- All 734 extension tests passed. Go vet, 1,048 Go tests and subtests and targeted race tests passed. TestRelayProcess skipped because the workspace prohibits local Unix sockets. Pipe, in-memory and simulated transport checks passed.
- Nine interface workflows passed in both Chromium and Linux WebKit. An encrypted 0.23.0 test profile kept its starred contact and settings on upgrade. The extracted disk image passed 98 file hash checks, signature checks and Apple Silicon load checks. The bundled extension matched the standalone ZIP.
- The model responses in these checks were fixtures. They test the observations, available actions, decisions and resulting behavior. A live model can still misjudge a repeat, a draft or an earlier delivery. No live model, public account, message delivery or physical Mac was used. This build has an ad hoc signature and no Apple notarization.

# Verification record • Circle 0.23.0 build 28 and Bridge 0.20.0

## 17 December 2026

- The previous bridge could stop before leaving a LinkedIn personal activity page when it could not see the member menu. Its feed request already pointed to LinkedIn Home. The activity page was also a valid destination for the separate task of reading the member’s posts. The observed URL by itself does not identify which task was running.
- In an offline Chromium test the packaged extension started on personal activity without a visible member menu. A simulated model chose Home, opened the feed sort menu, selected Recent and requested a scan. The result contained the other member’s network post. A separate browser test exercised LinkedIn and X with screenshots enabled and disabled, including selecting Following on X and making a decision from scan progress. With the model disconnected, the managed read stopped before navigation.
- All 680 extension tests passed. Go vet, 996 Go tests and subtests and targeted race tests passed. TestRelayProcess skipped because this environment prohibits local Unix sockets. In-memory transport and framed pipe tests passed. Offline publishing tests covered originals and replies.
- Nine interface workflows passed in both Chromium and Linux WebKit. An encrypted 0.22.0 test profile kept its starred contact and settings on upgrade. The extracted disk image passed 98 file hash checks, signature checks and Apple Silicon load checks. The bundled extension matched the standalone ZIP.
- Testing used simulated sites, accounts and model responses. No live account, live model or physical Mac was used. This developer preview has an ad hoc signature and no Apple notarization.

# Verification record • Circle 0.22.0 build 27 and Bridge 0.19.0

## 17 December 2026

- In an offline Chromium page the correct X status had a reply field and an incomplete “Replying to” heading. Circle 0.21.0 with Bridge 0.18.0 reproduced the reported error before typing or clicking. We saved that test card and opened it with Circle 0.22.0. Review offered a direct retry. With a simulated model and the packaged extension the retry produced one click, a new reply URL and the correct parent receipt. In a separate run with the approved draft already present, the agent skipped typing and sent once.
- Tests exercised missing and split headings, a changed display name, post mentions, and an agent declining or proceeding on the same form details. A changed link while focusing or typing returned the updated page to the model. A stale send decision could not click a changed target. An unconfirmed click did not trigger a second submission. A separate integrated test exercised an original post with an approved link reply.
- All 636 extension tests passed. Go vet, 992 Go tests and subtests and targeted race tests passed. TestRelayProcess skipped because this environment prohibits local Unix sockets. In-memory transport and framed pipe tests passed.
- Nine interface workflows passed in both Chromium and Linux WebKit. An encrypted 0.21.0 test profile retained its starred contact and settings on upgrade. The extracted disk image passed 98 file hash checks, signature checks, application link, mode and Apple Silicon load checks. The bundled extension matched the standalone ZIP.
- Verification used simulated accounts, pages and model responses. No public post, live account, live model or physical Mac was used. This developer preview has an ad hoc signature and no Apple notarization.

# Verification record • Circle 0.21.0 build 26 and Bridge 0.18.0

## 17 December 2026

- A simulated LinkedIn session reached the profile from the feed, then lost the second navigation snapshot. This failed with Bridge 0.17.0. Bridge 0.18.0 reached the reader in the same fixture. Fifteen worker cases covered the profile and authored posts with missing snapshots, delayed scripts, absent member menus, changed accounts, sign-in, document replacement, empty results and redacted diagnostics. The original screenshot does not establish which condition occurred on the live account.
- The Chrome worker tests verified that Circle creates its own unfocused window, keeps both managed tabs together, and leaves personal tabs and shared windows intact. The standalone Mac launcher and the Swift source launch Chrome without supplying a feed URL.
- The previous Mac engine generated a failed X reply with the editor replacement error. The new engine exposed it in Review after a simulated day change, without a send. In an end-to-end fixture the packaged extension executed a single authorized click while the entire form was replaced after typing. A second run resumed an identical unsent draft with zero extra text insertions. Both runs verified the exact parent and new reply link. A separate post with an approved source reply recorded two distinct receipts.
- All 629 extension tests passed. Go vet passed and 991 Go tests and subtests passed. The environment prohibits local Unix sockets, so TestRelayProcess skipped. In-memory transport checks, framed pipe tests and targeted race tests passed. An encrypted 0.20.0 test profile kept its starred contact and discussion setting on upgrade.
- Nine interface workflows passed in both Chromium and Linux WebKit. Review cases exercised retry, dismissal, uncertain attempts and incomplete follow-ups. Only confirmed deliveries appeared in Done.
- Disk image readback verified 98 files, modes, the Applications link, resource and binary signatures, Apple Silicon load commands and the standalone extension against the bundle. This is an ad hoc signed developer preview without Apple notarization. The tests used synthetic pages, simulated Chrome APIs and model responses. No physical Mac launch or live post was tested.

# Verification record • Circle 0.20.0 build 25 and Bridge 0.17.0

## 17 December 2026

- The packaged Chrome extension ran with the Go approval engine, a simulated native channel and a synthetic X status page in offline Chromium. A single approved package produced a text and image post and a source link. The reply editor had no recipient heading. The model fixture selected focus, inspect, type and submit. Both actions had distinct verified permalinks. The session log captured two clicks, the confirmed original and the confirmed delivery. A separate audience change stopped the click. An image post on a synthetic LinkedIn page also succeeded.
- All 554 extension tests passed, including 39 tests of guided X replies. The suite exercised missing and split recipient labels, accessible names, conflicting participants, stale destinations, duplicate submits and lost receipts. LinkedIn tests included top-level comments, source links and replies to individual comments.
- Go vet passed and 945 Go tests and subtests passed. The environment prohibits local Unix sockets, so TestRelayProcess skipped. In-memory transport checks, framed pipe tests and selected race tests passed. An encrypted 0.19.0 test profile kept its starred contact and discussion setting after the upgrade.
- Nine interface workflows passed in both Chromium and Linux WebKit. Log checks included new events, filters, copying, pause and resume, scroll position, clearing, the 800-row bound and isolation from the demo. Bundled startup and navigation ran using simulated Mac messages.
- Disk image readback verified 98 files, modes, the Applications link, resource and binary signatures, Apple Silicon load commands and the standalone extension against the bundle. This is an ad hoc signed developer preview without Apple notarization. No physical Mac launch, live OpenAI decision or live social posting was tested. Real sites may render different controls.

# Verification record • Circle 0.19.0 build 24 and Bridge 0.16.0

## 17 December 2026

- Go vet passed. 916 Go tests and subtests passed. The environment blocks local Unix sockets, so TestRelayProcess skipped. In-memory transport checks ran, along with targeted race tests for publishing and the editor.
- All 470 bridge tests passed. X and LinkedIn original posts ran with different action orders. Changed account, audience or content, stale decisions, duplicated permits, model stops and incomplete receipts were exercised. Tests covered X images, galleries, videos and polls, and LinkedIn images, documents, videos and polls.
- The previous X release rejected a synthetic Home composer with a public destination next to a community button. The new bridge passed this case. It read an ambiguous menu without selecting an audience and rejected a marked private audience and a conflicting community ID.
- The packaged extension ran against synthetic provider pages in headless Chromium. The Go engine approved and dispatched fixture cards through the worker and isolated content scripts. Each successful X and LinkedIn case produced one synthetic click and a matched receipt. Native transport, Chrome extension APIs, signed-in accounts and model responses were simulated. Full Chrome for Testing could not start because of the socket restriction.
- Eight Mac interface workflows passed in Chromium and Linux WebKit, including the 16-step publishing status. An encrypted 0.18.0 test profile kept its starred contact and disabled discussion preference. A separate 0.18.0 failed post migrated without any new send.
- Disk image readback checked all 96 app files, modes, Applications link, resource and binary signatures, Apple Silicon load commands and the standalone extension against the bundle. This is an ad hoc signed developer preview. Actual Apple Silicon launch, live account posting and live model responses remain unverified. No real post or message was sent.

# Verification record • Circle 0.18.0 build 22

## 17 December 2026

- Go vet passed. 867 Go tests and subtests passed. The environment blocked Unix sockets, so TestRelayProcess skipped. The in-memory integration and framed-pipe checks ran. Targeted tests passed under the race detector in the app, editor, companion and sources packages.
- All 408 tests passed for the unchanged Circle Bridge 0.15.0. Fourteen workflows ran in both Chromium and Linux WebKit with fixtures. The Adjust workflow exercised a simulated recording, submission of the direction alone, a locked approval while rewriting, and a fresh review after revision.
- A local encrypted profile from 0.17.1 kept its starred contact and disabled discussion setting. The new review plan defaulted to five minutes at 09:00. Backup restore tests ran against test data.
- The extracted disk image passed 96 app file comparisons, mode, Applications link, signature, resource and dependency checks. First launch and navigation ran against bundled assets using a simulated Mac bridge and a Linux engine.
- This is an ad hoc signed developer preview. Actual Apple Silicon launch, Gatekeeper, microphone and speech permissions, native Chrome relay and live provider deliveries were outside these tests. No live posts, messages or cloud data were used.

# Verification record • Circle 0.17.1 build 21

## 17 December 2026

- Go vet passed. 759 Go tests and subtests passed. TestRelayProcess skipped because the build environment blocks local Unix sockets. Targeted discussion, Threads and editor tests passed under the race detector. All 408 extension tests passed on Circle Bridge 0.15.0.
- In-memory provider tests confirmed automatic public topic searches with a connected Threads account and daily Threads publishing off. A simulated 403 response paused Threads searches for a day while Reddit kept returning results. Tests covered automatic recovery, reconnection, an empty successful response, old setup text, scheduling with a single source and the absence of new approval cards.
- Eleven interface workflows passed in both Chromium and Linux WebKit using fixtures. The Discussions workflow checked automatic source selection, the recent search list, one source offline, muted communities, edits and external handoff. Both engines exercised extracted app resources through a simulated Mac bridge and a Linux engine.
- A profile created with 0.17.0 kept its starred test contact and disabled automatic discussion setting after upgrading to 0.17.1. The test used encrypted local storage and no cloud account.
- Verified the DMG checksums, partition map, HFS+ contents, ad hoc signatures, 91 resources, launcher dependencies and both Apple Silicon helpers. The separate Chrome extension remains at 0.15.0.
- No live provider account or physical Mac was used. Native Chrome relay operation, actual public search access, Gatekeeper and launch on Apple Silicon still need a device test. This preview is ad hoc signed without Apple notarization.

# Verification record • Circle 0.17.0 build 20

## 17 December 2026

- 755 Go tests and subtests passed. The build environment prevented binding the local Unix socket in TestRelayProcess, which skipped. In-memory bridge tests passed. Go vet and targeted race tests covered the new readers, discussion scheduler, ranking, writer and editing.
- All 408 Chrome Bridge tests passed. The 18 new Reddit checks include a command sent to a simulated native connection and a Chromium-rendered discussion fixture, plus temporary tab ownership, route and permission checks, closed discussions, reply samples and cleanup.
- Discovery started with an empty subscription list in a test workspace. Tests covered structured writer responses, writer abstention, topic privacy, a different browser installation, four-hour scheduling, pausing, saved edits, community exclusions, feedback and expiry. A saved community refreshed through an in-memory Chrome reader.
- Chromium and Linux WebKit passed the new Discussions workflow with sample data, including editing, filtering and handoff. The extracted application resources passed startup and navigation checks using a simulated native host and the Linux engine. An encrypted profile from 0.16.0 retained its starred test contact on upgrade.
- The disk image passed partition, HFS+ readback, ad hoc signature, SDK and resource checks. Both native launcher file lists include the Reddit scripts. All 19 packaged extension files matched the separate 0.15.0 release.
- No live Reddit, Threads or OpenAI account was used. Actual page layouts, click-through and permission prompts, installed Chrome messaging, physical macOS startup and Gatekeeper remain untested. This preview is ad hoc signed without Apple notarization.

# Verification record • Circle 0.16.0 build 19

## 17 December 2026

- 729 Go tests and subtests passed. TestRelayProcess skipped because the build environment prohibits binding a local Unix socket. In-memory bridge tests and all 390 extension tests passed. Go vet passed for the Mac engine and Cloud.
- All 18 server tests passed with race detection. Targeted race checks covered Telegram, Threads, planning, backups, cloud reading and the newsletter. A separate in-process backup and restore test exercised the real server handler, two encrypted SQLite profiles and service credential rotation.
- An encrypted test profile created using the previous engine retained its starred contact on upgrade. The new client preserved the existing offline setting.
- The disk image passed readback, partition and HFS+ checks. The signed envelope, two helper signatures and 87 resource files passed verification. Checked SDK dependencies and compared the embedded extension with the standalone 0.14.1 release.
- Chromium and Linux WebKit exercised the extracted interface with a simulated native bridge to the real Linux engine. Both passed startup, native navigation, profile and planning checks. Targeted simulated tests covered account controls, Telegram pairing and review, Threads drafting, the five screens, subscriptions, overnight reading, newsletter editing and weekly planning. The campaign and identity tests used local fixtures.
- The updated server was deployed to the existing US Railway service. Its health, authenticated backup list and reading endpoint responded. The first overnight check reached TechCrunch and Hacker News. VentureBeat was unavailable. No user workspace was transferred during these checks.
- This developer preview is ad hoc signed. Physical Apple Silicon startup, Gatekeeper, Keychain and installed Chrome messaging still require verification on macOS. The new account flows used simulated providers. No live Telegram message, social post, comment, newsletter or email was sent.

# Verification record • Circle 0.15.0 build 18

## 16 December 2026

- 686 Go tests and subtests passed. The sandbox prevented the Unix socket listener used by TestRelayProcess. The in-memory relay tests, go vet and targeted race runs passed. All 390 extension tests passed on the unchanged Bridge 0.14.1.
- The previous helper created an encrypted profile and starred a test contact. The new helper opened the same profile, retained the contact and started with no cloud connection.
- An in-process round trip used two independently keyed SQLite profiles and the actual server handler with a temporary storage directory. It exercised upload, listing, server restart, restoring two versions, recovery key failure, token rotation, conflict protection and no replay of approvals. Sixteen server tests passed. A mocked Railway CLI checked the setup script, file permissions, build context and credential separation.
- Chromium and Linux WebKit exercised the bundled interface and simulated user controls. Voice tests used a simulated speech recognizer. The cloud setup dialog was tested with mock responses and an isolated save operation. Tests covered cancelling, creating a recovery file and choosing a prior version. Topic tests covered specific events, author counts, growing share, broad categories and attribution. Calendar tests covered explicit travel, invitation preparation and cancellation.
- The disk image passed extraction, partition, signature, entitlement, helper, SDK dependency and resource checks. The embedded Chrome extension matches the existing separate 0.14.1 ZIP.
- No live accounts, physical microphone, macOS permissions, Keychain, Gatekeeper, installed Chrome Native Messaging, Railway project, mounted Railway volume or live deployment were tested. The developer build is ad hoc signed.

# Verification record • Circle 0.14.1 build 17

## 16 December 2026

- 654 Go tests and subtests passed. The sandbox prevented the Unix socket used by TestRelayProcess. In-memory relay tests, go vet and feed race tests passed.
- 390 extension tests passed. Managed Chromium fixtures checked both networks with screenshots enabled and disabled, a four-view pass without a model round trip, identity changes, stale script repair, alternate LinkedIn layouts and recovery through 391 known X posts. The count was a synthetic regression case. It does not identify the stop reason on a particular Mac.
- Chromium and Linux WebKit exercised the Feed interface and optional reporting controls. Synthetic reports passed from the app projection to the receiver in memory. Receiver unit tests, race tests, vet and static Go compilation passed. The service has not been deployed or tested on live Railway.
- The Apple Silicon disk image passed checksum, partition, HFS+, ad hoc signature and SDK import checks. The extracted app resources and separate extension were compared. Packaged startup and recovery passed with a simulated native bridge.
- Native macOS launch, Keychain, Gatekeeper, installed Chrome Native Messaging and live social account behavior remain unverified here.

# Verification record • Circle 0.14.0 build 16

## 16 December 2026

- The Go suite recorded 648 passing tests and subtests. The sandbox prevented the Unix socket listener used by TestRelayProcess. In-memory relay tests passed. Go vet and focused feed race checks passed.
- All 360 extension tests passed. The managed Chrome simulation used the actual worker and isolated scripts on local LinkedIn and X fixtures. Both screenshot modes exercised lane changes, scrolling, known links, new posts, counters and partial coverage. Authentication changes, closed tabs and stale script recovery were tested separately.
- The app tests used synthetic posts and simulated provider responses. They covered two networks, deduplication, edits, timing, a fresh X alert, a single unapproved draft, cancellation, restart, expiry and account removal. The large archive test restored 5,001 encrypted posts after the initial snapshot.
- Chromium and Linux WebKit exercised the Feed controls and packaged app startup. Disk image checks covered the partition map, HFS+ recovery, ad hoc code signatures, SDK dependencies, two helper hashes and 79 signed resources. The 17 extension files matched the separate ZIP.
- Native launch, Gatekeeper, Keychain, Mac banners, an installed Chrome Native Messaging relay, signed-in accounts, live AI requests and live publishing remain unverified in this environment.

# Verification record • Circle 0.13.0

## 16 December 2026

- The Go suite recorded 598 passing tests and subtests. The sandbox blocked the Unix socket listener for TestRelayProcess. The in-memory relay tests passed. Go vet and focused race checks on navigation, profiles, pairing and the Chrome bridge passed.
- All 343 extension tests passed. These include recognizing account controls, rendering a bounded view of a page, selecting control IDs, screening private inputs, withholding images during tab changes or permission revocation, pausing tasks and verifying one-time publishing permits.
- The previous bridge reproduced both reported failure states using local fixtures. The 0.13.0 integration test used Chromium isolated worlds, the actual extension scripts and a simulated browser transport, site pages and model responses. The observed task included an incorrect profile choice, an unfamiliar menu, a newly rendered account link and successful reads on both networks. It passed with and without JPEG images. Separate tests exercised missing scripts, asynchronous menus, working-window restoration and rejection of profile evidence after an account switch.
- Model transport tests used simulated HTTP and streaming responses on both credential routes. No live OpenAI requests, account actions or posts were made.
- The disk image passed UDIF, HFS+, signature structure and Apple Silicon dependency checks against the macOS SDK. Independent extraction checked 81 application files and the Applications shortcut. All 16 files in the standalone extension matched the embedded copy. The extracted web interface passed startup and navigation checks in Chromium and Linux WebKit with a simulated native window and a Linux build of the Go engine.
- Native launch on Apple Silicon, Keychain and Gatekeeper behavior, Chrome’s permission prompt, actual Chrome Native Messaging, signed-in site behavior and live model decisions remain unverified. The disk image contains an ad hoc signed developer preview without Apple notarization.

---

# Verification record • Circle 0.12.0

## 16 December 2026

- Go vet passed. The full suite recorded 576 passing tests and subtests. The sandbox disallowed the Unix socket listener used by TestRelayProcess. The in-memory relay tests passed. Focused race checks on the profile pipeline, browser handling and model synthesis passed.
- The extension passed 291 offline tests. Fixtures exercised late-loading LinkedIn controls, profile verification from another tab, incomplete profiles, nested scrolling, original-post filtering, changed accounts, missing scripts and tab restoration. No new Chrome permissions were added.
- The Go integration suite simulated initial pairing, a restored session, X-only use, connecting both networks while a scan was active, a failed AI call and a later successful retry, late writer configuration, missing profile sections and editorial guidance. All external responses were supplied by fixtures.
- Chromium and Linux WebKit exercised automatic profile progress, account states, settings and the optional interview. The unpacked disk image passed signature and SDK import checks, 79 file hash checks and verification of the Applications shortcut. The 14 extension files matched the standalone archive.
- Native launch and Keychain behavior on Apple Silicon, Apple trust verification, signed-in LinkedIn and X layouts, real Chrome native messaging and live AI calls remain unverified. The app is ad hoc signed and has no Apple notarization. No posts or messages were sent.

---

# Verification record • Circle 0.11.0

## 16 December 2026

- Go vet passed. The full Go suite reported 550 passing tests and subtests. The sandbox prevented a Unix socket listener for TestRelayProcess. The authenticated in-memory bridge and the initial welcome and command exchange passed. The focused tab and bridge tests passed the race detector.
- All 275 extension checks passed using offline fixtures, Chromium and simulated Chrome APIs. The tests cover the toolbar popup, separate per-site preferences, profile detection, conflicting identities, reconnection, background tab restoration, a regular window check and preservation of the active tab. The extension retains its existing ID and permissions.
- The Accounts control tests passed in Chromium and Linux WebKit with simulated reports. Desktop, agent, roadmap, frame handling and workspace startup checks passed. A standalone Chrome for Testing launch could not acquire its process socket. Run tests/unpacked.py with an extension-capable browser to check actual extension loading.
- After extracting the disk image, the verifier checked the ARM64 binaries, their macOS SDK imports, ad hoc signatures, app resources, file hashes, folder modes, Finder metadata and Applications shortcut. All 14 standalone extension files matched the embedded copy. The extracted web interface passed startup and navigation checks in Chromium and Linux WebKit with a simulated native window and a Linux build of the Go engine.
- Native macOS launch, Keychain access, real Chrome native messaging, signed-in site behavior and Apple trust checks remain unverified for this build. No live messages or posts were sent.

---

# Verification record • Circle 0.10.0

## 16 December 2026

Go vet passed. The final Go suite recorded 546 passing tests and subtests. A full race-detector run covered the initial integrated suite, followed by focused race checks for owner capture, interview, planning, research, account changes and scheduling. One additional test, TestRelayProcess, was skipped because the environment prohibited local Unix sockets. The in-memory relay passed.

| Package | Passes |
| --- | ---: |
| Mac agent and application logic | 403 |
| Gmail | 40 |
| Editorial, news and idea planning | 47 |
| Phone companion | 17 |
| Encrypted storage | 9 |
| Artwork | 7 |
| Calendar | 6 |
| Travel | 3 |
| Chrome bridge | 5 |
| LinkedIn export reader | 4 |
| Other imported sources | 3 |
| ChatGPT sign-in client | 2 |

## Profile, planning and discovery

The new walkthrough began in an empty personal workspace, confirmed there were no interview questions, supplied a synthetic LinkedIn profile and original writing, checked the report and answered the first questions. It edited a writing preference and changed the prompt schedule. It then explored the separate fictional workspace, paused and redirected an initiative, opened a linked research result and a draft critique, and moved from Business Radar to an editable public search. It checked the new screens at two window sizes.

Go and browser fixtures exercise profile identity, evidence quality, clearing and changing owners, private and public interview fields, unsupported planner references, edited drafts, search rotation, stale results, strategy targets, account-specific discovery, outreach cooldowns and lead evidence. Four scheduler checks cover pending deliveries, delayed profile access, disabled stages, restart and failed storage. A simulated provider exercised annotated search responses, planning, hypotheses and criticism. Published content and live service quality require separate checks.

## Publishing formats

The dispatch matrix covers 12 formats on each of two networks. Eighteen image-based combinations exercise the real Go approval and send code with a synthetic Chrome receiver, including credit, consent and separate source links. Six native combinations exercise poll, video and carousel commands. The Go tests check saved revisions, manifest validation, per-file and aggregate hashes, rejection of stale or malformed uploads, source comments, transaction failure and ambiguous receipts. A permission withdrawal during attachment transfer stopped execution.

The desktop test rendered and reopened a poll, a carousel and a video for each network. It decoded the PDF pages, loaded the ordered PNGs, checked MP4 playback duration and simulated approval using the Go pipe. An independent media check encoded a 1024 × 1024 H.264 clip and inspected 190 frames. Controlled Chrome pages and simulated extension APIs exercised the publication controls, attachments, account and visibility checks, fresh permalinks and stopping conditions. These results cannot establish compatibility with every live page layout.

## Approval and service checks

The fixtures exercise explicit approvals, stale revisions, transaction rollback, account changes, pauses, delivery expiry, managed retries and ambiguous outcomes. An approved X thread records the verified parent of each continuation. A lost or mismatched receipt stops the sequence. New email tests cover one recipient, unchanged subject and body, identity and grant checks, additional Google confirmations and an unknown result. A simulated X-to-Gmail match exercised source selection, the sender and recipient, exact link retention, cooldown, subject revision and removal of public visibility.

The ChatGPT route used simulated registration, signed identity tokens, streaming responses and catalog checks. Tests covered quota handling, no automatic change of billing route and rejection of proposals referring to an unoffered identity or channel. Calendar tests covered a real loopback callback with a simulated Google service, event refresh, pagination, the ICS reader and meeting follow-up. No live OpenAI, Google or social account was used.

## Interface checks

The Chrome connector passed 261 tests with controlled Chromium pages, protocol fixtures and a simulated service worker. They include X reply chains, stale parents, source links, visibility, direct replies, image checks, browser identity changes, uncertain receipts and LinkedIn actor badges in nested comments. Live sites may change their page structure.

The bundled desktop interface and actual Go service ran in headless Chromium using a test pipe. Four walkthroughs reported no page errors. The checks include first launch, pairing forms, writing samples, editing, approval and denial, X posts and replies, contact reminders, source navigation, private workspace isolation, a synthetic ZIP import twice, search, new tabs, alternative drafts, replacement artwork, platform adaptation, X thread edits, batch decisions and Ideas. The native picker was replaced with a local fixture path. The tests used synthetic records. Test with a real export to confirm its available columns and coverage.

A mobile-sized Chromium fixture checked adjustment, approval and rendering of an X thread. The pairing and revocation tests exercised in-memory TLS. They do not establish how Safari will present a self-signed certificate on your iPhone.

## Live public input

The [public news check](Live-news.md) returned 20 TechCrunch stories and 20 Hacker News stories. VentureBeat responded with HTTP 429. Both illustrated posts and their separate source links survived a restart. No content was published.

The optional public search check used the fixed query “artificial intelligence” in an empty workspace. It saved eight numbered Hacker News results and recovered the sources after restart. GDELT was unavailable during this run. No approval card was created. Reproduce with the following command after building the Mac app.

~~~sh
python3 tests/live_research.py
~~~

## Checks that require a Mac or your accounts

The Go helpers were cross-compiled for Darwin arm64 and checksummed. The Linux environment cannot build the SwiftUI shell or verify local signing, Keychain, Dictation, login items, the native file picker, Safari pairing or the full Chrome Native Messaging path. The unpacked-extension trial timed out waiting for the service worker in the available headless browser. The native relay process test needs Unix sockets, which this environment blocked. Run the Mac check described in the README. Account eligibility, real model quality, consent, reading signed-in pages and actual delivery still need a live trial. No posts, invitations, emails, messages, reactions or replies were sent.

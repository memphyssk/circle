# Feed in Circle

Connect OpenAI in **Settings → Accounts** and open **Feed** in the Mac app. Choose **Deep scan** after updating both the app and Circle Bridge. Check **Coverage** for each network and **Posts** for what Circle collected. The first pass starts with a seven-day lookback. A busy timeline can take several passes to explore.

![The Feed screen with sample posts, analysis and counts](images/feed.png)

## Checking one network

Use **Scan LinkedIn** or **Retry LinkedIn** to check only that network. The equivalent X button checks its two timelines. These controls start deep passes without the additional discovery visits of a combined scan. When both views had deep checks in the past 30 minutes and exactly one was incomplete, Retry rechecks only that view. It requires the same owner and the current Bridge version on the completed view. A combined deep scan always checks both views. The workspace tracks the schedule separately for each network. Each network summary checks the latest result in both views. Once both targets are reached, it shows the verified link count and target for each. The last screen can take the count above the target. An incomplete view stays visible until it has a new result. A failed navigation cannot count as a successful deep pass.

Open **Coverage** to distinguish a failure to reach a page from a partial read. **Scan details** includes the requested and observed views, elapsed time, the page reader’s own time, posts seen, returned entries, eligible posts and new additions. The tab state reflects the last bridge report. Older results omit some of these fields.

![Illustrative scan results in Coverage](images/feed-coverage.png)

A deep scan can revisit a view where an earlier run hit a size, time, scroll, batch or item limit. It starts at the top, gives new posts priority, samples engagement on known posts and uses the prior count to look beyond a group of known permalinks. Sites can reorder posts. An exact scroll position cannot be guaranteed.

### Continuing a short deep read

When the previous deep pass timed out or filled its item buffer below its link target, or the agent finished short with unlinked LinkedIn excerpts, Circle can carry forward eligible posts actually saved from consecutive short deep passes. It requires the same owner, view, network and Bridge version within 30 minutes. The archive must still match every eligible row from the latest scan. Only posts still tied to those reads count. Circle keeps at most one less than the target, so a retry must add distinct evidence.

A stale LinkedIn tab can show the same posts again. When a retry starts on a verified feed with saved progress and no sensitive fields detected, Circle asks the agent to use Home once to refresh it if safe. The agent checks the view again before reading.

**Seen** always counts the current pass. For a continuation, **Scan details** also shows the distinct total across passes, the number carried forward and the additions. The browser uses links only. The service independently checks the union against the archived posts and drops duplicates. Excerpts do not count. A continued sample leaves the lookback boundary in place.

### Verifying unattended recovery

The paired desktop can request a live diagnostic through the existing `feedScan` command with `Live=true`, `Allow=true`, `Action=verifyRecovery` and an empty `Site`. It needs daily checks enabled and both profiles connected. This reads real feeds, stores the results and uses the configured writer. The usual daily limit on discovery profile visits still applies. The check itself never approves a draft.

The first job runs all four deep views. Only the first LinkedIn Most relevant and X Following passes get smaller result buffers of 12 and 40 entries. The reader counts distinct links separately. It can see more links than it returns. The completion targets remain 24 and 80. The other views have the normal 500-entry limit. An actual item limit leaves a partial scan in the archive.

Leave the Mac and browser running. The scheduler checks the archive on its regular tick. An eligible partial deep read can resume after eight minutes measured from the end of that view. Another active browser job or an approved delivery can delay the start. Only the check's own outstanding views qualify outside normal hours, for less than 30 minutes. Continuations use normal limits and cannot start another overnight cycle.

If that scheduled read ends short after saving new posts, a final pass can start three minutes later. Both reads must have saved eligible evidence in the same 30-minute window. The service checks the owner, view, version, original attempt and archive again, even after a service restart. An unavailable progress decision can qualify when the reader returned verified evidence. An explicit stop cannot. A second resumed read ends this recovery sequence.

Look for **Recovery check** on the initial rows and **Scheduled** and **Resumed** on successful continuations. Open **Scan details** to compare the requested and actual views, verified links, carried posts, the reading time and batches. The scheduler supplies these labels independently of the page reader. A batch is an inspection of the current screen. Loading waits and retries can cause multiple inspections at one position.

## Sharing a scan report

**Coverage → Copy diagnostics** copies a local JSON summary of the last 24 checks plus per-network status and counts. It excludes free-form errors, names, posts, URLs, screenshots, cookies, tokens, profile identifiers and the user’s OpenAI input. If the clipboard is unavailable, the app selects the report for copying. Review it before sharing.

**Feed → Settings → Remote diagnostics** starts off. Connecting [Circle Cloud](Cloud.md) with its diagnostics token enables it. If you have deployed the optional receiver to a private Railway project, enter the HTTPS origin and a dedicated random receiver token. Never enter an OpenAI key. Use **Enable remote diagnostics** to send new per-view scan summaries. Existing records stay local. The app sends version, network, requested and visible view, tab and result categories, timing and counts. Each request carries the receiver token in the authorization header. Hosting and network providers can observe request metadata, including the source IP. The receiver logs validated summaries and has no command endpoint.

Only future timeline checks are sent. Pausing, switching to demo or selecting **Disable and delete token** stops reporting. Deleting the token cannot erase reports already accepted by the receiver. Delivery is best effort. A receiver outage cannot stop a scan or an approved action. Remote diagnostics cannot install updates, monitor a browser continuously, change permissions or approve actions.

## What runs automatically

Enable **Settings → Daily routine → Run daily checks**, leave Circle running and keep its signed-in Chrome profile available. Local mode uses the Mac’s clock. A [hosted workspace](Online-workspace.md) uses the service’s configured time zone. The existing switch for extra notification and own-post checks is independent of the feed schedule.

| Check | Target schedule | What Circle reads |
| --- | --- | --- |
| Quick | Every 30 minutes from 7 AM until 11 PM | LinkedIn’s relevant feed and X’s Following and For You timelines |
| Deep | First eligible scheduled scan, then about every four hours | Longer passes on the same timelines, the recent LinkedIn view when available, and eligible discovery visits |
| Morning brief | At or after 8 AM | The active home timelines, notifications, writing samples, other configured sources and due Tier 1 profiles |
| Additional checks | Optional, 30, 60, 120 or 240 minutes from 8 AM until 9 PM | Notifications, replies and own posts |

The Mac can run only one Chrome job at a time. A scheduled delivery, a current task, a sleeping Mac, a pause or a disconnected browser can delay scans. A manual scan works with daily scheduling off. Tier 1 checks can be deferred by other work. Following and follower list checks run weekly. The upgrade reuses existing encrypted feed history.

## Recovery and review cleanup

With daily checks enabled, Circle tries to recover individual reads when the Mac is awake and idle. Normal checks still run on the schedule above.

- A temporary timeout or loading failure can trigger two earlier checks of just the affected timeline. Circle waits three minutes for the first retry and ten minutes after the next failure. You can still run a manual check and inspect the result in **Coverage**.
- A deep scan that stored progress and hit a time, size, batch, item or scrolling limit can continue after eight minutes. The same retry is available if the agent finished short with unlinked excerpts and eligible posts on the requested view. The reader uses known post IDs and the prior depth. A short continuation that saved new evidence may qualify for [one final pass](#verifying-unattended-recovery). A sign-out, account mismatch, manual takeover or pause cancels accelerated retries for interrupted work.
- Chrome manages tabs marked **Keep open**. On a paired installation, Circle gives Chrome 90 seconds to restore a missing, sleeping or unresponsive tab. It can ask Chrome for up to two background checks five minutes apart. It also checks for stale account reports. These checks leave keep-open settings unchanged.
- Today groups sign-in problems and uncertain deliveries. Review keeps incomplete deliveries. A retry needs your approval and skips any verified original.
- During idle periods, Circle checks pending outreach and campaigns roughly every five minutes. It closes drafts whose evidence changed or expired, introductions that are no longer current, superseded follow-ups and invitations with fewer than ten minutes left before the proposed start. Closed drafts stay in the day's history and keep their original slots.

## What coverage means

See the [measured reading depths and recommendations](Verification.md#recommended-reading-depths) from an unattended four-view check.

- The agent finds the network timeline and chooses the view. LinkedIn’s Top and Most recent views share the same feed. Your personal activity is a separate task. X offers Following and For you. The agent can choose a supported refresh control and must explicitly start the scan.
- Each scan starts at the top. The reader moves by about three quarters of a viewport, waits for loading, expands eligible text, collects evidence and rechecks the signed-in member. The agent sees progress after at most 48 screens, or earlier when loading stalls or familiar posts dominate. It can continue, wait, scroll back, finish or stop. If LinkedIn starts loading during a feed choice, Circle discards the old choice, checks the document and account again, and requests a fresh decision. Navigation and progress decisions use OpenAI, including when analysis of individual posts is disabled.
- Circle sends up to 4,000 recently observed permalinks per network back to its corresponding reader. It checks dates as well as IDs. Finishing a bounded sample or a partial read leaves the existing date boundary unchanged. After a pass finishes on overlap, an agent decision or the end of the feed, the next pass overlaps by 24 hours. If LinkedIn supplies only a relative age in the author metadata, Circle estimates a conservative publication time. It leaves unsupported dates blank.
- Ranked feeds have a longer stopping threshold. In a quick scan, five consecutive batches of familiar or older entries covering at least 12 posts can trigger an earlier decision on a chronological pass. The ranked equivalent is ten batches and 30 entries. A deep scan increases these counts to 24 and 60 posts respectively.
- Quick scans aim for 12 distinct verified LinkedIn post links and 40 per X view. Deep scans aim for 24 and 80 respectively. The reader finishes the current screen. On X a deep scan also keeps the first block decision on fast-moving pages. An interrupted scan at or above the deep target requires an additional window of known links or a full new sample before that count alone can finish the continuation. The agent can finish earlier on familiar posts or an exhausted view.
- Each view gets up to 120 seconds for quick reading or 200 seconds for deep reading, subject to the overall command deadline. A pass returns at most 500 entries and about 6.5 MB. Circle can also stop if the page stalls, the view changes or a requested sort is unavailable. A partial result can add posts and update counters. It leaves the last completed time boundary in place.
- **Seen** counts distinct posts encountered, **Known** counts matches in recent history and **New** counts newly archived posts. Dates, missing evidence, separate comments and repeated posts across views can make these numbers differ. The app cannot guarantee total coverage of a ranked timeline.

### When a navigation answer is missing

A scheduled read can try again after three minutes if the agent returned no usable choice before the first post or batch. Circle rechecks the paired account, tab and Bridge version and takes a fresh observation. If the first view blocked a scheduled companion view, both are eligible. A repeated failure, a blocked ChatGPT plan or an explicit stop prevents this early retry. Regular checks run from 7 a.m. until 11 p.m. in the workspace time zone. A late failure can wait until morning.

### When X pauses

Both scheduled X views use one tab. A visible dialog can contain an unfinished draft or an account prompt. Circle waits up to three seconds for a transient dialog to disappear. If it stays open, Circle leaves it alone and skips the second view. A route miss also pauses the remaining view. When the paired tab is ready, Circle can try the affected views once after three minutes. A planner stop waits for a new scheduled run. An eligible retry can load Home from a verified, safe page and must verify the account again in the new document.

### Adaptive depth on X

The regular Following and For you deep views each aim for 80 distinct verified links. Circle checks for pending analysis on the paired X account when the scan starts. Newly collected posts from Following do not consume the next view's allowance. Analysis must be enabled and available, with no active backoff. Recovery checks, resumed reads and quick scans keep their existing limits.

After 80 and again after 100 links, the reader checks the preceding block of 20 distinct links. At least ten must be unseen, in range and original posts from other accounts. If more than ten seconds remain in the reading budget, the next block can bring the sample to 100 or 120. Repeated links count once. Known IDs come from the most recent 4,000 posts, so an unseen link may still match the archive. **Scan details → Adaptive depth** shows the extra links. The 200-second budget stays in force. A limit reached while looking for extras preserves a completed base sample. A change of account, view or a stop still interrupts the read.

### LinkedIn posts without links

When a public post has no direct link, Circle looks for LinkedIn’s **Embed this post** preview in the managed tab. It matches the preview to the original menu, confirms the author and text, and compares the activity destinations on the preview controls. It dismisses the preview without copying code, following links or posting. A share number on its own cannot identify the original activity. Cards may also carry an update URN or a partially encoded activity URL. Conflicting identifiers disqualify the card. Even without a reaction count, an embed can qualify when its Like and Comment destinations agree, both author links match, and the complete text matches the post. The reader never presses the social controls.

An excerpt without enough evidence stays in the reading list. Circle cannot use the excerpt to draft replies, infer public visibility or qualify someone for outreach. Coverage reports unlinked excerpts separately from the verified sample. The reader keeps up to 40 distinct excerpts per pass. Excerpts do not satisfy the link target. A pass with excerpts alone, an interruption or a view mismatch stays partial. Older scans keep their original result. Check the actual feed order in Coverage before comparing scans.

## Analysis and decisions

**Feed → Settings** controls deep analysis, external reading and Mac alerts. All three are enabled initially. Deep analysis queues each eligible new post from other people on both quick and deep scans. It also examines substantive edits. Repeated sightings of unchanged posts update engagement counts without repeating the full analysis. The rate measures the change in observed likes, comments and shares per hour. Missing counters can distort it.

The selected OpenAI connection processes up to three posts concurrently. Circle gives new material priority while continuing to process the backlog. The queue survives restarts and retries interrupted work. An individual answer that fails the prose, evidence or topic checks is deferred without holding up other posts. Three consecutive validation failures trigger a shared cooldown. A provider or transport error triggers the cooldown immediately. Choose **Retry analysis** on one network to queue up to three deferred posts early. This uses the selected AI plan or API. The action preserves the provider cooldown, skips in-progress work and expires if the batch changes. The separate **Retry LinkedIn** and **Retry X** buttons start browser scans. The network summary includes deferred posts even when they fall outside the visible history. The first retry time is the earliest eligible time. A busy queue, a pause or account limits can postpone it. The live log distinguishes input and output checks from a timeout or failed request. There is no daily AI spending cap. Plan limits, provider quotas and API charges still apply. Disconnecting a provider or pausing the agent stops new analysis. Turning off scheduling leaves analysis available for manual scans.

- **Posts** shows up to 400 recent items from each network. The default **Network mix** alternates between networks when both have results. Choose **Latest posts** for a chronological view. Open **Full post & details** to inspect the text, the author’s apparent position, the evidence for events and expertise, relevant media and articles, a suggested angle, urgency and confidence.
- **Trends** compares one hour, six hours, one day, seven days, 30 days and 90 days against the preceding equal periods. Topics identify a concrete event, decision or release. Circle can recognize items such as the Nobel Prize and the GTA 6 release while AI analysis is pending. Broad labels in older analyses are filtered locally. At least two distinct authors must discuss the same story. With prior coverage, both the author count and the share of observed authors must increase. With no prior coverage, the story appears as active while a baseline develops. The Topics tab compares the latest 24 hours with the previous 24 in the recent workspace sample. Trends uses the feed archive. A topic backed by two distinct current public profiles can inform a daily post. The public draft prompt omits author names and private discussions.
- **Discover** ranks authors and visible discussion participants beyond known connections. With deep analysis enabled, a deep scan can visit up to three recurring unstarred profiles per day across both services. These visits can be visible. Circle uses public posts from those visits. It excludes muted, skipped and known connected people from the rotation. Discovery alone sends no invitations.
- **Alerts** require an actionable, public, unmuted discussion published within six hours, urgency of at least 85/100 and confidence of at least 75/100. They arrive after capture and analysis. macOS can request notification permission on the first alert. Select a notification to return to Feed. The same post is alerted once, including across relaunches. Circle can prepare a draft when the writer and review slots are available. Otherwise, use the post’s draft button while its evidence is current.
- All posts, replies and messages still require review. The daily limit is 20 approval cards across channels. A draft can be adjusted or denied before dispatch.

## What Circle stores and shares

The selected AI service can receive post text, author, timestamps, visible engagement, relationship context, owner interests, article excerpts, captions and supported images. External reading makes HTTPS requests to public hosts without browser cookies or a signed-in session. These requests originate on the service in hosted mode and on the Mac in local mode. It tries up to three linked articles per post. Redirects and addresses are checked. Private networks, gated and script-only pages and unsupported formats may be skipped. Hosts can observe the request and its source IP.

A post can contribute images, visible carousel slides, chart and meme images, available captions or transcript text, and up to two sampled video frames. The model receives at most eight images per post. Circle does not start or seek a video to transcribe it. Optional **Allow AI screenshots** in the Chrome extension lets Circle try a cropped video frame when the player cannot supply it directly. The extension requires the managed page, expected signed-in account and matching visible content. The full navigation screenshot is transient.

The archive uses authenticated encryption, with a separate record per post or scan. These records live in the hosted database when the Mac is paired to a service. In local mode they live on the Mac. SQLite can see opaque identifiers and first-seen timestamps. Pending media references and frame samples are encrypted until processing succeeds. Article bodies and downloaded images are used transiently. The archive retains records for 12 months from first observation. Unpairing removes that account’s feed archive. Existing contacts, ordinary workspace evidence and approval history follow their own retention rules.

# Circle for Mac and Circle Bridge

**0.38.18** runs a [private Railway workspace](docs/Online-workspace.md) with a separate signed-in Chrome worker. The Circle window can stay closed while the service reads and analyzes the feed. A new install starts in local mode until configured.

Circle prepares a daily review for X, LinkedIn, Threads and Gmail on your Mac. **Live actions are on by default when you pair X or LinkedIn. Discover can automatically send LinkedIn invitations and follow people on X.** Approving a card with no scheduled time can publish or send it immediately. Use the matching version of Circle Bridge. In hosted mode, supported Macs can use Apple Intelligence for browsing and a limited set of approved deliveries. Connect an OpenAI writer for the full feature set. The bridge also reads public Reddit discussions. Each publishing account has its own permissions. Your review, publishing schedule, contacts and analysis stay in Circle.

This is a developer preview. It includes the source, two Apple Silicon helpers and the Chrome extension. There are no bundled accounts or credentials. The Swift app builds locally. See the [verification record](docs/Verification.md) for what has been tested.

![First launch in the personal workspace](docs/images/first-launch.png)

## Install from the disk image

On an Apple Silicon Mac running macOS 14 or newer, quit Circle, open the disk image, and drag Circle to Applications. Launch the Applications copy. It is an ad hoc signed developer preview without Apple notarization. See [First live session](#first-live-session) below to connect Chrome. The following build steps are optional for users of the disk image.

## Build from source

1. On an **Apple Silicon Mac with macOS 14 or newer**, unzip the archive. Keep the entire Circle folder together in a user-writable location.
2. Install Apple's Command Line Tools if needed. Run `xcode-select --install` in Terminal and wait for installation to finish. Use a current SDK supporting macOS 14 or newer.
3. In Finder, right-click the extracted **Circle** folder and choose **New Terminal at Folder** under Services. Run the command below.

```sh
bash Launch.command
```

This uses Python 3 to check the shared release number, checks the two bundled helpers against their SHA-256 checksums, builds the SwiftUI window and icon locally, signs the bundle for local use, verifies it and opens **dist/Circle.app**. The matching Chrome extension ZIP is also in **dist**. No separate Go installation is needed for this route. Keep the Terminal output if a step fails. A signing certificate and notarization are still needed for a distributed release.

Use the built app directly on later launches. If you want it in Applications, quit Circle, copy the app there and open that copy **before** registering Chrome. After moving the app, use **Repair bridge** and reload the extension. Keep the unpacked extension folder at a stable path.

## First live session

1. Start Circle from Applications. Open **Settings → Accounts** and choose **Register bridge** if needed. For full navigation and writing, connect OpenAI here. For a private, self-hosted service, choose **Continue with ChatGPT** to use an eligible plan. Keep a regular Google Chrome window open.
2. Use **Show extension** to reveal the copy in `~/Library/Application Support/Circle/Extension-<version>`, or unzip the matching standalone extension into a permanent folder. Open `chrome://extensions` in your regular Chrome profile, enable **Developer mode**, choose **Load unpacked** and select the folder containing `manifest.json`. Use a single Chrome profile. Pin **Circle Bridge** to the toolbar for quick access.
3. Circle opens its own Chrome window for LinkedIn and X. Sign in on the services if prompted. In **Settings → Accounts**, verify the detected profiles and pair each new account once. Existing pairings resume when the same account and Chrome installation are verified. Live actions are on by default. Posts, replies and messages require your approval. In **Discover**, LinkedIn invitations and X follows can run automatically. Turn on **Allow AI screenshots** in the extension popup if you want to send the agent a page image alongside text and controls. Chrome requires an optional all-sites grant for this. Read [AI navigation](docs/Navigation.md) before enabling it.
4. Open **Ask Me** to follow the automatic scan. Circle reads your LinkedIn profile and original posts. If you paired X it reads your original X posts separately. Your selected OpenAI connection builds your writing profile. You can leave the interview closed. In **People**, import the X accounts you follow and your followers. Star people for weekly checks. For Gmail, see [Gmail setup](docs/Gmail.md). Sending access is preselected for a new mailbox. Google may require additional confirmation.
5. In **Settings → Daily routine**, choose 0–4 original X posts and 1–4 LinkedIn posts per day. X starts at one after pairing. With only X paired, the brief skips LinkedIn drafts. For personalized writing, open **Settings → Accounts → OpenAI**. Choose **Continue with ChatGPT** for plan use on this Mac or your private self-hosted service. Check the active workspace and GPT-6.3 Astra status. See [OpenAI setup](docs/OpenAI.md) for plan eligibility and the separately billed image option. Cloud calls can cost money and can include private correspondence. Read [Writing and images](docs/Editorial.md) for details. Local text mode uses templates. The default image option draws a captioned cartoon where the workspace engine runs.
6. Select **Today → Run brief**. Check the actual text, account, audience, image, mention and source comment before approving a post. Open **Activity** to see the result and check the first live delivery at its destination.

Profile visits may be visible. Opening a conversation can mark it read. Account restrictions are possible with browser automation. The connector uses visible pages and stops if an identity or control cannot be verified. Keep Circle and Chrome running. Use the menu bar option **Keep Running When Closed** to leave the agent running after closing the window.

### Upgrading an earlier build

Quit Circle and replace the Applications copy. Use the **Circle Bridge** ZIP with the same version number as the disk image. Copy the unzipped files into the current unpacked extension folder. Replace the old files at the same level as `manifest.json`. Go to `chrome://extensions`, choose **Reload**, and let Circle open a new window for the paired sites. Any older windows remain untouched. Grant access to `www.reddit.com` if prompted. Leave the existing extension installed so Chrome can preserve its installation identity. If the bridge stays disconnected, open **Settings → Accounts → Repair bridge** and reopen the extension.

In **Settings → Accounts → Chrome bridge**, check that Circle and Bridge show the same version. An older Bridge needs a reload after its files are replaced. A newer Bridge needs the matching Mac app. Installing a new Mac app does not update an unpacked Chrome extension.

## What’s new in 0.38.18

- A scheduled feed check can retry once when the navigation agent gives no usable answer before the reader starts. The retry needs the same verified account and must fall within scanning hours.

## What’s new in 0.38.17

- Circle checks the visible labels inside LinkedIn’s activity controls. It skips ambiguous reaction counts and hidden numbers.

## What’s new in 0.38.15

- Railway opens a large feed archive on its first scheduler tick, even with no desktop connected.
- A LinkedIn activity page that restarts during account verification must finish loading and prove the same account again before Circle reads it.

## What’s new in 0.38.14

- When X has a dialog open, Circle waits briefly and leaves it untouched. Both scheduled views pause together on a blocked tab. Circle can retry once after three minutes if the paired account is ready.
- Impact separates the latest LinkedIn counts from fixed-age comparisons. After an X profile read, Circle can check up to four of the owner’s recent public posts for missing view counts. It only opens the post.
- [Verification](docs/Verification.md) records the live observations and limitations of each release.

## What’s new in 0.38.13

- Hosted workspaces preserve committed board and feed changes beyond the on-screen history. [Operating checks](docs/Online-workspace.md#operating-checks) cover a 72-hour observation window and isolated restore rehearsal.
- Circle can run Chrome separately from the desktop app. A dedicated Linux browser still requires its own LinkedIn and X sign-ins. Keep the active browser online.
- The agent selects GIPHY media for standard posts. A verified pre-submit upload failure can return the same reaction as a still for new approval. Native polls need no image. A selected group of uncertain single-post deliveries can receive two read-only receipt checks.
- Relationship reminders use unanswered questions from starred contacts. Current X counters are separate from measurements in the comparison window.

## What’s new in 0.38.8

[Feed coverage](docs/Feed.md#adaptive-depth-on-x) now supports deep X reads up to 120 links per view. LinkedIn can verify more activity URLs and posts with no visible reactions. The usual minimum targets stay in place.

Circle automatically matches and attaches existing GIPHY memes to eligible posts. [Formats](docs/Media.md), Studio and scheduled posts use the same matcher. No meme selection is required. Review the match or change it in Today before approving publication.

## What’s new in 0.38.7

[Feed → Coverage](docs/Feed.md#verifying-unattended-recovery) labels reads started by the scheduler. A short deep scan that fills its result buffer can carry eligible links into its retry. The combined count excludes duplicate links. The new recovery check exercises both networks with a single request and keeps the normal daily schedule in place.

## What’s new in 0.38.6

[Feed coverage](docs/Feed.md) shows the target for each timeline, the number of verified links and the separate count of read-only LinkedIn excerpts. The summary checks the latest result for both views. Reaching a sample target preserves the existing date boundary for deeper reads.

LinkedIn can now comment on a public member’s standalone post in the newer layout. Circle rechecks the byline, original text, acting account and document before submission. A background frame loading during a comment or reply can finish before the account check. The delivery log distinguishes scrolling to the editor from a stopped action.

## What’s new in 0.38.5

In **Intelligence → Feed**, **Retry analysis** queues up to three previously collected posts for another attempt on the selected network. This uses the connected writer. It preserves saved evidence and the provider cooldown. No browser scan or publication is needed. The live log distinguishes unsupported claims, invalid topics and rejected prose.

## What’s new in 0.38.4

Circle can select LinkedIn’s feed order when LinkedIn places the picker in a dedicated list row. When the navigation agent requests a return to the top of the LinkedIn feed, it can reach the picker in a single scroll.

Some public posts show no direct activity link. Circle can open LinkedIn’s preview, check that the author and full text match, compare the reaction link with the two action destinations and dismiss the preview. It never clicks Like or Comment to read a post, copies an embed code or substitutes a share ID for a post ID. Unverified excerpts stay read-only.

Feed shows the number of pending retries and the earliest retry time, including posts outside the visible history. The activity log distinguishes input, validation, timeout and request failures without recording model replies. The existing retry schedule applies.

## What’s new in 0.38.3

**LinkedIn feed.** Circle recognizes LinkedIn’s new “Most relevant first” and “Most recent first” controls. Coverage now explains when a scan both encountered unlinked excerpts and reached its time limit. A deep scan can resume using the posts already verified in that view.

On eligible public posts without a permalink, the reader can inspect LinkedIn’s embed preview. It checks the original byline, text and activity links. It never uses the share number as the activity number, copies embed code, or clicks Like or Comment. Entries without proof remain read-only excerpts. The [verification record](docs/Verification.md) distinguishes live checks from simulations.

**Browser connection.** Bridge sends a local heartbeat every minute. After 100 seconds without any incoming message, the Mac drops the stale connection. A new connection must verify its identity again. An extension reload forgets which windows belonged to Circle. Close any old Circle windows after checking for drafts, and leave the new managed window open.

## What’s new in 0.38.2

**Continue with ChatGPT** now works with your private service. Sign-in opens on the Mac. The service stores the encrypted grant, checks model access, and manages refreshes. The account picker explains plan usage. Keep API images off to stay on the plan and use Circle’s built-in illustrations.

**X editor.** For the Draft.js composer, Circle hands the editor one plain-text fragment. An ignored paste stops the action. Circle retains real blank lines and verifies the visible draft before submitting.

**X images and receipts.** Circle reads image descriptions from the visible media preview, including the version painted as a background. If a click may already have published a post, choose **Check published post** in Review. Circle can recover the original without posting it again. When a recovered post has an approved source reply, that reply can proceed on the verified parent. A reply with an uncertain result has its own read-only check.

**LinkedIn publishing.** Circle handles the separate upload and image description panels. The personal activity page can identify a published original from its author and analytics link. If the original is already confirmed, only its outstanding first comment can proceed. **Check link comment** verifies an uncertain comment without sending it again.

**Discover.** X may put the profile’s Follow button in a tracking container. Circle requires the exact handle and a member-specific button above the verified profile name. Recommendations and timeline controls remain excluded.

## What’s new in 0.38.1

- On a supported hosted Mac, **Today → Adjust → Rewrite on Mac** compares the current wording with an Apple Intelligence suggestion. Leave the direction blank to tighten a draft or specify what to change. **Save to Review** keeps the existing card, schedule, artwork and source. Approve separately. See [on-device rewriting](docs/Editorial.md#rewrite-on-mac).
- On supported Macs, the hosted service can use Apple Intelligence to handle approved X replies, standard image posts and their source replies. An enabled local model uses text. The OpenAI route remains available for vision and writing.
- Circle can remove a second, identical copy from an X reply it just typed. It checks the same field again before and after the edit. The repair never overwrites an existing draft.
- Done keeps the link to a verified source reply or comment alongside the main post. Earlier cards without this link retain their original history.
- After an online session drops, the Mac retries its service connection and reads the saved state. Pending requests are never resubmitted by the reconnect process.
- The LinkedIn notification reader recognizes the new member rows, skips ambiguous profiles and returns a partial sample when new rows keep loading. See **Agent → Activity** for coverage.

## What’s new in 0.38.0

- Run a private [online workspace](docs/Online-workspace.md) with a single durable board, the native Mac client and Chrome Bridge. The setup guide below describes local mode unless it explicitly mentions the online service.
- Capture the signed-in member’s original posts on current LinkedIn activity pages. The reader keeps uncertain dates unknown.
- Both browser editors now exclude clipped display copies when reading visible text. The verification path still stops on changed content, a conflicting account or a changed parent.
- LinkedIn recognizes single-recipient compose windows in open shadow trees. A delivery check on an uncertain direct message cannot authorize a second submission.
- See the [product comparison with Mesh](docs/Mesh-analysis.md) and [verification record](docs/Verification.md) for scope and known limits.

## What’s new in 0.37.0

**Debug a Chrome tab from Circle Bridge.** Select the web page, open the Circle Bridge toolbar popup and click **Debug this tab**. A separate window shows network results, JavaScript and console event categories, editor measurements and page performance. The matching Mac app also displays summaries in **Agent → Log**. No ChatGPT browser extension or remote debugging port is needed.

This release adds Chrome’s **debugger** and **activeTab** permissions. Replace the unpacked files and reload Bridge in Chrome. Review the new permission notice and re-enable the extension if prompted. Start diagnostics **before** reproducing the issue. Leave the site focused during a delivery. Opening the toolbar popup or switching to the diagnostics window mid-delivery can interrupt the action.

**Stop** ends recording and keeps the report available. Use **Save JSON** or **Copy report** to share it. The debugger attaches locally to one tab per session. A chat assistant cannot see or control that tab from the report. See [Debugging a Chrome tab](docs/Navigation.md#debugging-a-chrome-tab) for scope and troubleshooting.

## What’s new in 0.36.1

**Inspect what the publishing agent read.** In **Review**, select a sending or failed card and choose **Inspect draft**. Pick a step to see the approval alongside the editor text and the agent’s decision. On X you can see whether Circle entered text or encountered an existing draft. **Refresh** loads the latest recorded reading. **Copy comparison** includes both texts. Review the copy before sharing it.

The agent receives one copy of each editor reading. Circle Bridge can distinguish text blocks in X’s rich editor from hidden labels and decorative emoji. The agent still decides whether the wording matches.

Install the matching app and extension. Draft inspection is available for new attempts only. Circle keeps the latest readings for up to eight cards in memory on your Mac for up to 30 minutes. Quitting Circle, clearing **Agent → Log** or starting another attempt removes the earlier comparison. See [Checking pasted content](docs/Navigation.md#checking-pasted-content).

## What’s new in 0.36.0

**The publishing agent gets a fresh look at the draft.** Circle shows it the approved wording and the text in the editor side by side, with a second reading when the browser renders them differently. It also checks poll wording, image descriptions and LinkedIn document titles. If it suspects a wording change, it can read the field again before deciding. A fresh read cannot send anything. Check **Agent → Log** for the step and the reason if it still stops. Use **Retry** on the existing card to revisit a failed delivery.

**Recommend a connection in a reply.** Circle can spot someone asking for advice or describing an unresolved problem and suggest a connection with relevant public work. In **Review**, see why that person could help and open the source. **Remove recommendation** restores the untagged answer. **Adjust** can change the angle or ask for a different recommendation. The whole reply uses one card and requires your approval.

Install both matching updates. See [how draft checks work](docs/Navigation.md#how-the-agent-decides) and [how Circle picks people](docs/Navigation.md#recommendations-in-public-replies).

## What’s new in 0.35.2

Circle can take a second look at an unclear X reply before giving up. It separates the signed-in profile picture and nearby links from the reply controls and reports whether Reply is available. If the agent stops, check **Review** for the reason and **Agent → Log** for the step and available actions. A stopped item stays in Review until you act.

Install both matching updates. To revisit an earlier failed reply, choose **Retry** on its existing card. The [publishing agent](docs/Navigation.md#x-replies-and-retries) checks for an earlier delivery first. Installing the update does not resubmit failed replies.

## What’s new in 0.35.1

Circle and Circle Bridge now ship together under one release number. Settings shows the two versions side by side and flags which one to update. For future releases, see [Building a matching pair](docs/Releases.md).

## What’s new in 0.35.0

**Circle can learn from conversations you never joined.** Before drafting a public reply, the agent can check how the author has responded to other people on LinkedIn and X. When it proposes tagging someone in a LinkedIn post, their earlier comments can shape the angle and the question. A reaction or repost suggests a topic without establishing agreement.

To try it, choose **People → Research person** and expand **Recent public activity** in the report. On a draft, **View research** opens the supporting material and **Tag research** opens the selected person’s activity when available. [How activity informs a draft](docs/Research-provider.md#recent-public-activity).

Update both Circle and Circle Bridge. Existing pairings work with the same Chrome profile and extension installation. This update adds no Chrome permissions or publishing actions.

## What’s new in 0.34.0

**Research can follow links across the public web.** In **Intelligence → Research**, start with a topic or a public HTTPS page. With a connected writer, Circle can look for technical details, dissenting views, precedents and consequences before drafting eligible posts, replies and essays. Choose **View research** on a linked draft to see the sources.

In **People**, choose **Research person** to investigate a contact’s public work and documented collaborations. Professional findings stay in the research report and can inform how the writer addresses that person. [How research works, what it shares and what it costs](docs/Research-provider.md).

## What’s new in 0.33.1

The writer can occasionally leave a small typing slip in a casual public draft. The wording appears in Review before approval. The Mac and Chrome use the approved text as provided. [How often this happens](docs/Editorial.md#public-voice). Keep Bridge 0.23.0 if already installed.

## What’s new in 0.33.0

**Public writing has a new voice.** Circle aims for the specificity of a practitioner and the wit of a friend. The writer can develop a new opinion, challenge the premise of a story or let one dry line stand on its own. For starred contacts, preserving the relationship comes first. See [Writing and images](docs/Editorial.md).

With a connected writer, automatic social replies enter Review after generation succeeds. Circle can use your examples, approved opinions and available public conversation context. It learns from repeated approved edits separately for posts and replies.

**Public story research** now runs before eligible news and trend drafts when daily research is enabled. Findings appear in Research. Public indexes are the default. Each hosted search can cost extra if you have enabled OpenAI web search. [How to manage research](docs/Research-provider.md).

Quit Circle and replace the Applications copy. Keep Bridge 0.23.0 if already installed. Previously approved drafts retain their wording.

## What’s new in 0.32.1

**Network growth has separate daily limits.** You can use 20 regular cards, send up to 20 LinkedIn connection invitations and follow up to 5 people on X each day. Today displays the three counts. **People → Discover** lets you lower either growth limit or change how the agent acts. Existing accounts keep their modes and note preference. Updating the Mac app is enough if you already have Circle Bridge 0.23.0.

## What’s new in 0.32.0

**Discover can grow your network automatically.** Circle compares the roles and recent public work of people in your feeds with your own interests. It can send LinkedIn invitations and follow people on X. Automatic mode is enabled on both networks by default for paired accounts with writing enabled. In **Discover**, change either network to Review first or Off. The default LinkedIn invitation goes without a note. Version 0.32.1 separates the daily limits for network growth. [How matching and delivery work](docs/Discover.md).

Update both Circle and Circle Bridge. This release adds no Chrome permission.

## What’s new in 0.31.0

**The agent chooses its route.** It can open unfamiliar pages, follow links inside posts, search and retrace its steps on X and LinkedIn. During an X delivery check it can go to your Replies tab, read the text and dates of likely matches and inspect the conversation behind each one. The model decides which pages help. The log shows visits to Replies and Search without storing the query. A published reply still needs evidence tying it to the correct parent.

Update both Circle and Circle Bridge. This release adds no Chrome permission. To retry an earlier card, go to **Today → Review** and use **Retry reply** or **Retry post**. See [navigation and publishing](docs/Navigation.md) for what the model can see.

## What’s new in 0.30.0

**Publishing and verification.** The connected agent compares your approved words to the visible draft and considers previous activity before sending. A separate read-only model call investigates the outcome. It can inspect a post, revisit a conversation or look on the author’s profile. A browser retry starts with a search for the earlier delivery and can finish without another submission. Follow decisions in **Agent → Log**. See [how confirmation works](docs/Navigation.md#how-the-agent-decides).

**Planning.** For the automatic post mix the agent can choose both a fresh angle and a platform. It can propose a personalized question for a connection, choose a reaction that fits a public post, or skip either. **New image** asks the writer for a new visual idea. For conversations the agent can compare eligible connections with fresh stories and decide which pair warrants a follow-up. [Planning and follow-ups](docs/Agent.md)

**Discovery.** Connected discussion scans can look for adjacent threads using new search phrases informed by your recent public activity. In Chrome the agent can inspect a control or scroll a specific panel. It can use the labels a site actually provides to interpret the selected feed view.

Install the matching app and Bridge together. No new Chrome permissions are needed. Reading, planning and verification use the selected writer’s plan allowance or API credits. The model can mistake two similar actions or overlook a change. Approve only the intended action. Switching the app or the extension alone does not enable these new workflows.

## What’s new in 0.23.0

**The agent navigates the network feed.** It reads the current page, chooses Home or another available control, inspects the resulting view and decides when to start collecting posts. On LinkedIn, **My posts** refers to your own activity. **Network feed** shows posts from your network. **Most recent** is a sorting option in the network feed. On X the agent can choose **Following** or **For you**.

**Feed progress** in **Agent → Log** shows the agent’s decisions to read more, wait, scroll back or finish. The Chrome extension handles individual scrolls and collects the posts in each batch. See [navigation](docs/Navigation.md#routine-timeline-reads) and [coverage](docs/Feed.md#what-coverage-means).

Install both updates and connect OpenAI in **Settings → Accounts**. Navigation uses plan allowance or API credits. If the agent cannot make a decision, Circle stops that read. Your saved archive remains available. No new Chrome permissions are required.

## What’s new in 0.22.0

**The agent decides where to reply on X.** It receives the approved link, response, visible post and available reply controls. An incomplete or missing “Replying to” line no longer blocks the agent. This works for public replies, thread continuations and source comments. [See how the agent decides](docs/Navigation.md#comments-replies-and-threads).

Update the Mac app and extension together. The same Chrome permissions apply. If the previous version stopped while waiting for a recipient heading, open **Today → Review → Retry reply** to authorize one new attempt. Installing the update alone leaves that card in Review.

## What’s new in 0.21.0

- **Review** now includes incomplete deliveries. Choose **Retry reply** or **Retry post** to approve another attempt on the same card. If the original is already confirmed, retry just the missing follow-up. **Done** only shows confirmed deliveries. [See how retries work](docs/Desktop.md#retrying-a-delivery).
- **Chrome** opens LinkedIn and X together in a window created by Circle. It leaves personal tabs alone. When the window becomes shared, Circle leaves it intact and creates a fresh one.
- **LinkedIn** hands off to the reader when the navigation agent reaches the paired profile or activity page. The reader waits for the page to become available. **Agent → Log** shows the stage and reason if it cannot proceed.
- **X** may rebuild the reply editor while Circle is working. Circle locates the replacement in the same conversation and checks the draft again. A retry can reuse an identical unsent reply.

Update the Mac app and extension together. No additional Chrome permissions or changes to Railway are needed.

## What’s new in 0.20.0

**The publishing agent now handles replies.** One approval covers an original post and its approved follow-ups. For each reply the Mac sends the agent the exact target link, an excerpt of the parent, the approved wording and the task. The Chrome extension operates the page and reports the result. X thread entries use the previous entry’s verified link. LinkedIn supports comments on posts and replies to individual comments. [See how the agent works](docs/Navigation.md#publishing-an-approved-original).

**Agent → Log** shows the live sequence of pages, scrolls, model choices, browser actions and confirmations. Search for **Log** with ⌘K. You can pause the display, filter by platform or outcome, and copy just the visible results. [See the log](docs/Desktop.md#watching-the-agent).

Update the Mac app and extension together. Approvals remain live. Circle waits for your approval to retry a failed delivery. If a link comment failed, the original may already be visible. Check **Agent → Activity** for its saved link. This update needs no new Chrome permission or Railway service.

## What’s new in 0.19.0

**The agent now operates the X and LinkedIn composers.** After approval your OpenAI connection chooses each step from the controls available on the current page. For example, it can open a composer, inspect an unclear audience, attach media before adding text, wait for a busy page and decide when to post. The bridge checks the account and approved package before the final click. Each decision uses your plan allowance or API credits.

Install the matching app and extension together. Check **Settings → Accounts** for the paired account, OpenAI connection and in-progress decisions. A missing model or incompatible bridge stops browser publication. [See how publishing works](docs/Navigation.md#publishing-an-approved-original).

X now recognizes more default audience layouts, including separate public and community controls. **Today → Review** displays failed delivery reasons. The app does not automatically retry existing failures. Your Railway service is unchanged.

## What’s new in 0.18.0

**Adjust** now asks what you want to change. Speak or type a direction like “Turn this reply into a broader LinkedIn post. Lead with the cost of getting this wrong and give the image a sarcastic twist.” The writer prepares a new version for approval in the same slot. See [giving directions](docs/Desktop.md#giving-directions).

- **Today** starts with three high-priority cards. The same ranked queue includes plans, ideas, conversations and selected discussion replies. **Brief & tools** and **⌘K** open the other tools. Calendar lives under **People**.
- **Settings → Daily routine** sets your objective, time budget, planning mode and local review time. A paired [Telegram bot](docs/Telegram.md) can bring you the first draft and advance as you decide.
- **[Sources](docs/Sources.md)** trials YouTube channels and Substack publications from links in your public sources. The agent can follow up on a recent exchange when a new story gives you a reason to reconnect. Measured results, feedback and experiments guide what it suggests next.
- Circle attempts to recover interrupted reads and managed tabs. It closes stale suggestions and groups items that need your attention. Uncertain sends stay in Review until you act.

Keep your current Bridge 0.15.0 and Railway service.

## What’s new in 0.17.1

**Today → [Discussions](docs/Discussions.md)** now selects search terms and includes connected Threads accounts automatically, including on upgrade. Recent searches are in **Discussions → Settings**. If Threads denies search access, Circle continues with available Reddit sources and waits 24 hours before trying Threads again. Verifying the connection clears this delay. Scheduled checks, pause and publishing controls are unchanged. Keep Bridge 0.15.0 and the existing Railway service.

## What’s new in 0.17.0

**Today → [Discussions](docs/Discussions.md)** finds fresh questions across subreddits automatically. It can include public Threads search when authorized. Select **Scan now**, or enable daily checks for recurring scans. The agent finds topics, inspects matching Reddit posts, samples replies and suggests what you can add. Mark good ideas useful, dismiss weak matches or mute a community. A connected writer prepares replies. You handle the final submission on the original site.

The existing Railway service needs no change.

## What’s new in 0.16.0

Use **⌘K** to jump to a contact, tool or account. See the [four main screens](docs/Desktop.md) for current shortcuts. Version 0.16.0 used Bridge 0.14.1. For 0.17.0, install Bridge 0.15.0 and keep your existing cloud settings.

![Today in the demo workspace](docs/images/today.png)

| What you want to do | Where to start |
| --- | --- |
| Review cards in a private Telegram chat | [Telegram](docs/Telegram.md) under **Settings → Accounts**. Pair your bot and try `/today` and `/next`. Keep Circle running. |
| Publish an approved Threads text post | [Threads](docs/Threads.md) under **Settings → Accounts**. Connect with a Meta user token. Use **Studio** or adapt an existing draft. |
| Follow YouTube channels, public Substacks or subreddits | [Sources](docs/Sources.md) under **Intelligence**. Use the **Follow** row and choose **Refresh feeds**. |
| Review stories collected while away | [Overnight reading](docs/Overnight.md) under **Settings → Cloud**. A Cloud 0.16 service is required. |
| Write a weekly Substack edition | [Substack newsletter](docs/Overnight.md#write-one-edition-from-several-posts) under **Intelligence → Sources**. Edit and export your draft, then publish on Substack. |
| Focus the agent and see what worked | [Plan](docs/Mission.md) under **Agent**. Choose a priority and a recurring format. The weekly review compares engagement and conversations. |
| Start a campaign or connect someone with a story | [Opportunities](docs/Opportunities.md) under **Today**. The planner can pair two public signals and suggest a first post or send the primary source to Ideas. |
| Review potential contact matches | [Network](docs/Relationships.md). Inspect both identities before merging. |

Preparation, revisions and campaign suggestions never authorize a delivery. **Approve** can publish immediately. The 20 regular daily cards include those you have already handled. LinkedIn invitations and X follows have separate daily limits. A newsletter export is a separate manual workflow.

## What’s new in 0.15.0

- **[Cloud backup](docs/Cloud.md)**. The separate Circle Cloud package sets up a private Railway service. In Settings → Cloud, choose your setup file and save your recovery file somewhere you can access if you lose the Mac. Look for the first successful upload and its timestamp. The Mac remains the active workspace.
- **Voice answers**. Select Record at a writing field, speak, edit the transcript and insert it. Continue recording in segments of up to 55 seconds. Apple Speech uses on-device recognition where available. With your permission it may process audio through Apple otherwise. Circle saves no audio files.
- **Ideas for this field**. The selected OpenAI writer offers a counterpoint and a creative alternative for interviews, opinions, post angles, revisions and other writing prompts. Choose one to edit, undo or request a new pair. Visible prompts can consume OpenAI plan or API usage. Account credentials, factual details and permission fields stay manual.
- **Review**. Repetitive attestations and agent reminders are removed from drafts and insight cards. Approve, Deny and Adjust remain in Today.
- **[Calendar](docs/Calendar.md)**. Travel suggestions come from calendar events. Prior manual trips are archived. The trip editor has been removed.
- **Topics**. Concrete developments such as the Nobel Prize and GTA 6 release replace broad subjects. The Topics view requires two distinct people in 24 hours. Growth requires an increase in both the author count and its share of active authors over the previous 24 hours. Feed Trends also supports other comparison periods.

## Earlier feed changes in 0.14.1

LinkedIn and X have separate totals, scan results, schedules and retry buttons. **Network mix** interleaves recent posts so a burst on one network cannot hide the other. The dashboard can show up to 400 recent posts per network. An incomplete scan can look past a previously seen group of posts on the next deep pass.

Use the LinkedIn scan button in **Feed**. If it stops, expand the row in **Feed → Coverage**. **Copy diagnostics** produces a local report without post text, URLs, account identifiers or screenshots. **Remote diagnostics** is optional and starts off. The companion receiver ships separately.

## Working with Feed

Open **[Feed](docs/Feed.md)** and select **Deep scan**. The first scan looks back seven days. The two X timelines and available LinkedIn views appear separately under **Coverage**. **Posts** links each insight to its original. Use **Trends** to compare six time windows and **Discover** to review people outside your known network.

With daily checks enabled, Circle targets a scan every 30 minutes from 7 AM until 11 PM and a deeper pass about every four hours. Tier 1 profiles are due daily. Deep scans can visit up to three recurring unstarred profiles a day. Visits can be visible.

**Feed → Settings** starts with OpenAI analysis, anonymous public link and media reading, and Mac alerts enabled. **There is no daily AI spending cap.** A scan can queue hundreds of posts. Check provider usage and the pending count. A timely discussion can trigger an alert and a draft for your review. A discussion draft reserves a regular review slot.

## Account setup and AI navigation

- **[AI navigation](docs/Navigation.md)** uses the selected OpenAI connection to interpret each page, pick a step and inspect the result. It can reveal menus, follow relevant links, scroll and recover from a missing control. Optional screenshots are off until enabled in the extension. Calls may consume plan credits or incur API charges.
- **Dedicated tabs** give Circle a separate regular Chrome window. The agent navigates its own LinkedIn and X tabs, restores closed tabs and retries missing page scripts. **Keep tab open** controls restoration per site. Switching tabs in another window leaves the agent running.
- **Accounts** distinguishes a saved pairing from current browser access. You can see which site the agent is checking and whether the last step used an image. An unverified user, login prompt or conflicting account cannot authorize sending.
- **[Ask Me](docs/Interview.md)** follows the automatic [LinkedIn account scan](docs/LinkedIn-owner.md) and X writing scan. You can leave the interview closed. No manual samples are needed.

## What’s new in 0.10.0

[My agent](docs/Agent.md) links your goals to a daily plan. Each initiative shows its evidence, an alternative interpretation and how to judge the outcome. You can pause or redirect the plan. The agent can challenge a draft before you approve it.

![Daily planning on a fictional account](docs/images/agent.png)

- [Ask Me](docs/Interview.md) shows account-specific AI profiles and an optional LinkedIn interview. You control which of your answers may guide public writing.
- [Strategy](docs/Mission.md) tracks six priorities, weekly and monthly progress, writing preferences, your publishing mix and experiments.
- [Discover](docs/Discover.md) ranks people through observed public conversations. It can prepare one eligible daily draft, leaving four review slots free.
- [Business Radar](docs/Radar.md) organizes potential leads in nine categories. Review the source, record counterevidence, start research or prepare a question.
- [Research](docs/Research-provider.md) follows public HTTPS links, investigates professional connections and rotates watched topics. Public indexes are the default. Hosted OpenAI search requires an API project and explicit opt-in.

Interview, planning and research are separate from your 20 daily approval cards. The Mac manages the workflow. The extension handles LinkedIn and X and can read public Reddit discussions. The Mac reads public research pages independently.

## Publishing formats

Open **Formats** to prepare a post. Choose LinkedIn or X, select a format and use **Create draft → Add to review**. Review the package in **Today**. **Approve** releases the selected account, content, time and optional source follow-up together. A post takes one slot. You can try the full flow with **Explore fictional examples** before pairing.

| Content | LinkedIn via Chrome | X via Chrome |
| --- | --- | --- |
| Poll | [One-day native poll](docs/images/li-poll.png) | [One-day native poll](docs/images/x-poll.png) |
| Carousel | [PDF document](docs/images/li-document.png) | [Ordered image gallery](docs/images/x-gallery.png) |
| Short video | [MP4 upload](docs/images/li-video.png) | [MP4 upload](docs/images/x-video.png) |
| Meme, data visual | Caption and rendered PNG | Caption and rendered PNG |
| Mini case, weekly roundup, public experiment, prediction, debate | Illustrated post | Illustrated post |
| Interview, collaborative post | Illustrated post with credited contribution | Illustrated post with credited contribution |

The native poll replaces the usual illustration. An interview or collaborative post uses supplied words and recorded permission for the exact version. It publishes under your account with a credit. A source goes in the first comment on LinkedIn or the first reply on X. X roundups use one link. Keep the Mac window visible while a video renders. Failed media preparation holds the card for retry. In **Formats** you can edit the wording or timing and ask a connected writer for revisions. A changed card returns for approval. See [Formats](docs/Formats.md) and [Visual formats](docs/Media.md).

![Review a LinkedIn carousel](docs/images/li-document.png)

### Choose where to spend your attention

- [Opportunities](docs/Opportunities.md) ranks up to 20 timely suggestions across ten areas. Inspect the evidence, snooze a suggestion or open the draft. You can enable daily AI planning and collect ideas for new capabilities in a private backlog. Planning cannot authorize a delivery.
- [Intelligence](docs/Intelligence.md) highlights changing conversations, emerging specialists, launches, shifts in interaction and connections between subjects. Each finding includes evidence.
- [Memory](docs/Memory.md) keeps contact-specific reminders and facts you confirm. Check a promise, recurring occasion or personal detail before creating a private follow-up.
- [Calendar](docs/Calendar.md) finds travel in Google Calendar or an imported ICS file and suggests people to meet during open times. Invitations go to Today for approval.
- [Amplify](docs/Amplify.md) turns public work by your contacts into credited posts, roundups and discussions. Check consent when quoting. A LinkedIn profile recommendation is a separate manual workflow.

![Explore ranked suggestions from fictional data](docs/images/opportunities.png)

## Other workflows

- [Bring in a LinkedIn export](docs/LinkedIn-export.md) under **Sources**. Search the imported connections by company or role, review prior posts and choose whether to include message history.
- [Ideas](docs/Ideas.md) matches a public item with someone likely to care about it. A writer can propose a fresh reason to reach out, a question and a thoughtful email or private message. You can pin a post, recipient or route. Daily discovery is optional.
- [Briefing](docs/Strategy.md) ranks review priorities, shows accelerating discussions, generates counterpoints, revisits predictions and lets you confirm opinions and compare post formats. Results describe observed engagement.
- [Relationships](docs/Relationships.md) shows histories, quiet contacts, commitments, opportunities, introductions and a topic map.
- [Sources](docs/Sources.md) supports notes, documents, Telegram and WhatsApp exports, and public podcast, YouTube, Substack and Reddit subscriptions. Exported chats update through reimport.
- [Review on iPhone](docs/Phone.md) through a temporary local HTTPS session. The Mac must remain awake. Verify the certificate and matching digits during pairing.

![Briefing with sample data](docs/images/strategy.png)

## Working with X

![An X draft with a reviewed first reply](docs/images/x-post.png)

- **People** shows profiles you follow, followers and mutual connections. A timeline author can appear without a relationship badge. You can add a handle or manually merge it with an existing LinkedIn or email identity. A manual merge counts once in Topics and preserves the original post for replies. [See the People filter](docs/images/x-people.png).
- **Today** checks the timeline, notifications and your own posts daily. Starred X profiles are due daily. The follower and following lists are checked on the first run and weekly thereafter. Use **Activity** for individual checks. Each run samples visible entries with limits on scrolling and time. A missing entry in a later check does not establish an unfollow. The relationship badges reflect past observations.
- **Topics** and **People → X posts** let you draft a reply to a specific public post. Circle also proposes replies to recent direct responses and can suggest comments on topical questions from known connections. It limits automatic X reply suggestions to four per day, including at most two proactive comments. Suggestions share the daily 20-card budget.
- **New post** and **Studio** let you [choose the destination](docs/images/x-destination.png). A story can produce two separately approved drafts. [See the X writing profile](docs/images/x-studio.png). X uses its own samples, short English text, a cartoon or generated image, alt text and an optional URL-only reply. The extension uses the account’s normal timeline visibility. Check that setting on X before posting. [See the X editor](docs/images/x-adjust.png).
- **Activity** shows observed X views, likes and replies when exact counters are available. **Impact** compares observed counts in two 28-day windows and tracks confirmed deliveries. X totals remain separate from LinkedIn engagement rates.

Alongside the formats listed above, X supports an image-led thread with up to four plain-text continuations, an optional URL-only final reply and direct public replies to specific posts. [See an example X reply](docs/images/x-reply.png). The composer uses a conservative 280-unit text limit and a 5 MB image limit. X handles in draft text, group replies, special audiences, reposts, likes, and direct messages are outside this release. Use **People → Discover** to follow relevant public X profiles. If the result is uncertain after a send, check Activity and X before trying again.

## Your daily review

Choose **Adjust** to describe a change. Use **Record direction**, stop, then **Use direction** to add your transcript. Choose **Revise draft** and review the result. For a second, independent adaptation, use the additional tools under a standard Studio post. Source links remain in the author comment or final X reply. Each X continuation waits for a verified receipt for its parent.

Use **Select** on eligible cards and **Review selected** to approve a batch. Review packages created in Formats individually on your Mac. A changed revision drops out of selection. A stale batch fails together. After approval each send runs independently. Arrow keys navigate cards. **S** selects, **E** adjusts, **Command–Return** approves the current version and **Command–Delete** denies it.

Under **Daily routine**, extra conversation checks can run every 30, 60, 120 or 240 minutes from 8 AM until 9 PM with daily checks enabled. A new installation defaults to two hours. Older installations keep the additional checks off until selected. Circle can also suggest an invitation for a second-degree LinkedIn author with recent public evidence of a recurring topic.

![Today with fictional examples](docs/images/today.png)

- **Approve** releases the exact version and time shown. A post, its media or poll, an optional mention and its optional link comment are one card. Links go in your own comment. A LinkedIn mention needs evidence and has a 30-day cooldown. No separate approval is needed for the included comment.
- **Adjust** can change the angle, style, destination, illustration or timing on eligible drafts. Revisions use the same slot. **Deny** retains its slot. The 20 regular cards include responses. LinkedIn invitations and X follows have separate daily limits. [See the voice workflow](docs/images/adjust.png).
- **Topics** shows the people and public posts behind a discussion. Choose a post to draft a comment or select one of six reactions on LinkedIn. A matching comment on your own post can generate a reply. [See topic evidence](docs/images/topics.png).
- **People** lets you star, mute, merge and split contacts or set a reminder to reconnect. **Reach out** prepares a one-to-one LinkedIn message or an invitation with a note of up to 200 characters. Birthday, event and job-change suggestions depend on what is visible. Gmail suggestions target eligible direct mail from starred people. [See an invitation](docs/images/invite.png).
- **Studio** ranks TechCrunch, VentureBeat and Hacker News stories against visible network topics. A rate-limited source pauses independently. The writing profile learns from previous posts and repeated edits on approved posts. [See Studio](docs/images/studio.png).
- **Impact** compares two consecutive 28-day periods through yesterday. Check impressions and engagement, participation, mention responses, posting frequency, first-version approvals and weekly profile coverage. Post performance uses an observation 24 to 48 hours after publication when available. Missing counters stay unknown. Feed authors are a sample of your network. Neither a topic match nor a timing pattern proves a person’s opinion or a causal effect. [See fictional results](docs/images/impact.png).

The automatic brief runs at or after 8 AM local time while Circle is running. If a paired account was unavailable for the morning check, Circle can catch up once per network that day. Multiple daily posts receive suggested times when possible, with at least 90 minutes between planned slots on the same network. Adjust a time before approval. Actual volume depends on available evidence, remaining time and provider results.

**Pause agent** holds new sends. It cannot recall an accepted action. Scheduled approvals expire ten minutes after their intended time or at the end of the local day. Unused drafts expire at midnight. Incomplete deliveries stay in Review. Investigate partial and uncertain actions at the destination. Circle does not automatically retry an uncertain send or republish a parent post to fix its comment.

To explore without sending, choose **Explore fictional examples** or **Settings → This Mac → Switch to demo**. Switching away from your personal workspace cancels pending live approvals. Demo uses separate fictional data.

## How the parts fit

With a private workspace configuration, **cmd/workspace** runs the engine, scheduler and encrypted database on the server. **cmd/circle** forwards UI requests, approved local imports, sign-in callbacks, device choices and browser traffic. The following description of local storage applies when no workspace configuration is present.

- **Mac/** uses SwiftUI, AppKit and a bundled local WebKit view. **web/** contains the review interface. The view talks to a local Go child over private pipes. No web server is required for the app. Short-lived loopback listeners receive OAuth callbacks. When you explicitly start iPhone review, the Mac opens a temporary local HTTPS listener.
- **cmd/circle** owns scheduling, permissions, the approval ledger, data and provider adapters. **internal/storage** keeps an AES-GCM encrypted snapshot and separate encrypted feed records in SQLite under `~/Library/Application Support/Circle/`. The key is in the login Keychain under `com.local.circle.storage`. Preserve both when backing up. A new local build may prompt for Keychain access again.
- **Extension/** installs its page scripts on www.linkedin.com and x.com. Optional screenshot capture requires broader browser permission. The worker limits capture to its two managed sites. **cmd/relay** connects Chrome Native Messaging to an authenticated Unix socket in the running app. Chrome retains its own session. The host registration is `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/com.circle.bridge.json`. The expected extension ID is `jjodpeaohgfhmjdmkfeijagdakdegppi`.
- **Disconnecting** in Circle keeps saved contacts. To retire the connector, pause, unpair, remove Circle Bridge in Chrome, then remove only the Circle host registration file described above. Google access can also be revoked in your Google account. Removing the app alone leaves local data in place.

## Developer checks

For a source rebuild, install Go 1.23 or newer and run `bash build-mac.sh --run`. It resolves dependencies listed in go.mod and go.sum. The build script accepts an optional `CIRCLE_SIGN_IDENTITY` for signing. See [Third-party notices](docs/THIRD_PARTY_NOTICES.txt).

After building locally, run `python3 tests/mac_bridge.py` from the project directory. It starts the two built helpers in a temporary workspace, simulates Chrome's native greeting and checks the unpaired state and disconnect. It needs no account or Chrome session.

```sh
go vet ./...
go test -race -count=1 ./...
# For the extension fixtures use Node.js 20+ and Playwright.
npm install --no-save playwright
npx playwright install chromium
node --test tests/extension/*.cjs
# For the desktop walkthrough use Python 3 and Playwright.
python3 -m venv .venv
.venv/bin/python -m pip install playwright
.venv/bin/python -m playwright install chromium
.venv/bin/python tests/desktop.py
.venv/bin/python tests/roadmap.py
.venv/bin/python tests/release09.py
.venv/bin/python tests/agent.py
.venv/bin/python tests/media.py
.venv/bin/python internal/companion/test_mobile.py
.venv/bin/python tests/unpacked.py
```

For a live, account-free check of the news reader and local draft recovery, see [Live news check](docs/Live-news.md). To test the public research indexes without an account or approval, run `python3 tests/live_research.py` after building. The [verification record](docs/Verification.md) covers the development test results and remaining live checks. Screenshots come from the desktop interface in a Chromium test harness. All example people and results are fictional.

# Navigation and publishing in Circle

## Setup

Install matching releases of the app and extension. Open **Settings → Accounts → OpenAI** and choose **Continue with ChatGPT** for eligible plan usage, including on a private self-hosted workspace. A project API key is an optional separate billing route. Screenshot analysis requires a model that supports images and an enabled Bridge screenshot permission.

A hosted Mac with Apple Intelligence available and `OnDevice` enabled can use the on-device model when there is no configured writer. It chooses among the available text-based controls for account checks, feed reading, approved one-to-one LinkedIn messages and standard X image posts, replies and source links. Referral tags, alternative media formats, automatic outreach and writing-profile synthesis require the full provider. A connected provider takes precedence. The Apple model cannot inspect screenshots.

For an approved X reply, the on-device path checks the observed public parent, author, reply controls, participants, both editor readings and previous delivery evidence. If one insertion into an empty field produces exactly two copies, Bridge withholds Submit. After a fresh reading of that same field, a model can request one deletion of the second copy. This works only for a focused text area or a single editable text node without links, media or hidden markup. A separate decision must approve submission after another reading. A changed text, ambiguous participant or previously visible reply stops this path.

An uncertain X delivery on this path is read-only. The verifier checks the status identity, timestamp, wording, exact parent or approved image description, and evidence from before the click. A confirmed original with a known unsent source reply can resume at the remaining step. A click or a toast alone never confirms the card.

Circle opens a separate regular Chrome window in the profile where you installed the extension. Leave a regular window open and keep the Mac awake. You can work in your original window. **Keep tab open** restores a closed agent tab independently for each site. A new Chrome session or an extension reload can leave a previously restored window behind. Circle creates a fresh working window when it has lost ownership information.

The Mac launches Chrome without sending it a feed URL. The extension records its own window and tab IDs for the current session. If a personal tab joins the window, Circle stops using that window and leaves all its tabs intact. Temporary Reddit tabs also stay out of personal windows. **Show tab** brings the requested agent tab forward.

## Debugging a Chrome tab

1. Visit the tab you want to inspect. For a Circle task, use the relevant tab in Circle’s own Chrome window. In the **Circle Bridge** toolbar popup, choose **Show tab** if needed, then reopen the popup on that page.
2. Select **Debug this tab**. A separate diagnostics window opens, possibly behind the browser. Chrome shows that the debugger is attached. This works independently of signing in to an AI service or starting a publishing job.
3. Reproduce the problem. Keep the target page focused during any live delivery. Changing focus during a write can cause Circle to stop. Opening diagnostics does not start a submission. An approved card or a retry can still publish normally.
4. Choose **Stop** and inspect the timeline. **Errors** includes failed requests. **Network** shows resource types, HTTP methods, response codes, same-origin or cross-origin classification, timing to response headers, and broad failure categories. **Console** shows message categories. Uncaught exceptions appear under **Errors**. **Page** shows navigation, focus and editor changes.
5. Use **Copy report** or **Save JSON** before closing the window. Both include the latest measurements and up to 300 events across all filters. Review the report before sharing. There is no automatic upload to Railway, OpenAI or a chat. **Clear** resets the panel. The separate Mac summary log can be cleared under **Agent → Log**.

The [Chrome debugger API](https://developer.chrome.com/docs/extensions/reference/api/debugger) provides a local Chrome DevTools Protocol connection. Chrome requires the debugger permission at installation. The toolbar click grants temporary active-tab access. Bridge checks the selected tab, window and origin again before connecting. It has no listening socket and accepts no remote debugger commands. The diagnostic action uses an isolated, read-only measurement function. It never navigates, types, clicks or reloads the page. A different origin, a closed tab, a closed panel, Chrome canceling the connection or 15 minutes ends the session. A new session requires another click. Internal Chrome pages, the Web Store, incognito windows and sites restricted by browser policy may be unavailable.

**What the report can tell you.** The performance panel tracks JavaScript heap, DOM nodes, frames, listeners and layouts. Roughly every two seconds Circle measures the main document and up to six eligible multiline editors. The two length readings use UTF-16 units. Differences can come from line breaks, hidden nodes, emoji and editor decoration. They do not determine whether an action is approved. A count of repeated text nodes does not establish a repeated paste. For actual approved and observed wording, use **Review → Inspect draft** on the Mac while that reading is available.

**What stays private.** Chrome may deliver sensitive network and runtime events to Bridge. The inspector retains fixed categories, numbers and timings. Raw console arguments, network headers, request and response content, paths, query strings, screenshots, field values and page text are excluded from reports. The panel displays the hostname locally. Mac log summaries contain only a platform label and aggregate counts. Other Circle operations, including publishing and optional AI screenshots, have separate settings.

If the debugger cannot attach, close any competing DevTools session, check the extension permission in Chrome and reopen the popup on the intended page. For older Bridge versions replace the files in the original unpacked folder first. Existing tabs may need to load the new content scripts for normal Circle operations.

## Choosing a route

During an X or LinkedIn task, the agent can choose any ordinary reading path on that service. It can follow a link inside a post, visit an address even when there is no visible link, use site search with a query and filters, or go back through pages it visited on this task. A new layout or tab can work without a matching route in the extension. The agent gets another look at the page after each step.

This works for initial discovery, profile and feed navigation, a delivery check after publishing and an investigation before a retry. The agent cannot navigate your personal tabs, browse other domains through this tool, handle sign-in, switch accounts, use private inboxes as search pages or execute its own scripts. A visit can appear in Chrome or site history, including search terms. Circle does not request new Chrome permissions in this release. The Mac reads [public research pages](Research-provider.md) directly across domains without using your Chrome session.

In **Agent → Log** you can see navigation, scrolling and verification decisions. X Replies and Search appear as separate page categories. A destination address can contain a search query, so the log only records the category.

For a managed LinkedIn notification check, reaching the exact requested page hands the task to the read-only collector. The worker verifies the tab and signed-in account before reading. The newer layout groups a profile link, visible text, an options button and the notification destination. Circle skips ambiguous rows, keeps undated items undated and marks this evidence private. It never needs to open the options menu. A continually loading list returns a partial sample after about 45 seconds. This does not establish a complete inbox history.

## Publishing an approved original

Use Circle Bridge with a connected OpenAI writer or the on-device option for supported X packages. A scheduled post still needs Circle and Chrome running on an awake Mac when its time arrives. You approve the exact package once. Cloud publishing decisions draw on the same connection as writing. The image-only key cannot make these decisions.

## How the agent decides

A browser action starts with a card tied to a specific account and destination. You approve posts, replies and messages. Discover can authorize high-fit invitations and follows when you use Automatic. Chrome identifies the appropriate controls, enters the approved text and handles file uploads. The model sees the actual text in the composer, the approved version, visible links, relevant recent activity and up to six earlier delivery summaries. It decides whether this would repeat an action and whether the draft preserves the wording. It can accept differences in display such as line wrapping or a shortened URL with the correct underlying destination. It can stop for a changed claim, a different link, an existing publication or an unrelated draft.

The model is instructed to preserve the wording and avoid duplicates. A model can miss a difference, misread a similar post or fail to see a previous delivery outside the visible history. The browser restricts submission to the approved account and target. A decision is bound to the observed page. Changing that page can invalidate the decision. Circle still binds the saved approval to the reviewed card, limits each authorized action to one submission and records the result. A new review is required to send edited copy.

**After a submission**, a separate call to the same connected model runs with read-only tools. The verifier sees the last pre-click evidence and current candidates. It can navigate to a page it chooses, inspect visible links or publication previews, revisit the original conversation, wait and scroll in either direction. It can confirm only a candidate supplied by Chrome. The Mac accepts only the resulting reference for that action and destination. For a public reply it also checks the parent. A click alone cannot put a card in **Done**.

**Retry** starts a fresh read-only investigation. If the agent locates a matching earlier delivery, it can record that delivery and finish. Otherwise it may continue with the approval or stop if the evidence is inconclusive. An incomplete action stays in **Review**. A confirmed original is preserved when only a follow-up remains.

### Checking pasted content

For posts, replies, source comments, thread entries, LinkedIn direct messages and invitation notes, the agent receives the exact approved copy alongside the visible editor text. When the rich editor gives two readings, Chrome provides both. This helps the agent distinguish browser rendering of emojis, paragraphs, links and whitespace from missing or extra words. The agent also compares the displayed poll question and ordered choices, image descriptions and document title with the approved fields. The original approval still identifies the files, recipients and account.

If the agent suspects a wording difference and a read is available, Circle requests one fresh observation before submission. The new observation gives the agent a separate decision on the current text. The extra read cannot type, overwrite a draft or click Send. It can use an extra model call. **Agent → Log** records the reread and any remaining concern, such as a changed number or a missing phrase, without logging the copy. A proven account conflict or a suspected duplicate still stops the attempt. A later **Retry** starts with a delivery check.

Circle labels the approval, primary editor reading and optional alternate reading separately. The agent treats the alternate as another view of the same field. Before reporting extra text, it must locate the actual added passage in the field. The model can still make a mistake. On X, Chrome prefers the marked text blocks when they cover the draft and reads the editor directly if it finds real text outside them. It excludes hidden labels and avoids counting the same emoji twice when a text span sits next to its decorative image.

**Review → Inspect draft** shows the approved body, editor readings and decision for each recorded composer step. An empty field differs from an unavailable editor. On X the insertion count records completed operations on the main editor during this attempt. One operation can trigger several browser events. Text already present at the start can come from an earlier attempt. **Refresh** reads the latest snapshot on your Mac. It cannot change the page or request a new send. **Copy comparison** copies the selected step with the actual wording.

These snapshots stay in the application engine’s memory, on the service for hosted workspaces or on the Mac in local mode. They are separate from the activity log, backup, diagnostics and remote review tools. The publishing model still receives the task and observations as part of normal operation. Up to eight cards are available for 30 minutes from the last reading. The newest thread part or follow-up replaces the previous one. Confirmation, a new attempt, an edited card, a different paired account, switching workspaces, clearing the log and restarting the engine remove earlier readings. Earlier builds recorded no snapshots.

### LinkedIn member posts

The share sheet can open at `/sharing/compose` inside the feed document. The extension requires an initial decision to open it and keeps checking the document, account and public audience. When the sheet hides the feed, it requires the member photo identifier on an account-bound feed link to match the current author header. Selecting another organization, losing the author control or changing the approved audience stops the job.

Some versions open a separate editor for **Media**. Circle passes the approved file to one input or the explicit drop area. In the **Add alt text** layout, it reopens the saved field, checks the description and returns to the composer. If the editor was replaced, the text must still match its earlier reading. The agent gets another look at the preview before the final submit choice.

### Verifying X media

The approved upload can open the same document’s image description editor at `/compose/post/media`. Chrome refuses submission there. The agent must return to the original home composer with its original document, active tab, account, image and audience intact. Some previews use a transparent decoded image with a visible background. Circle checks that the background refers to the same image and reads the saved description from the picture or its single-image container.

When X displays a just-created post, Circle waits for a stable observation before offering it for confirmation. After the agent chooses a candidate, Chrome reads it again. A change to the text, media description, reference or parent stops confirmation.

### X replies and retries

When composing a reply, Circle shows the model the original post and the inline editor separately. The model sees your signed-in avatar, form text, links, nearby references, draft and Reply button state. A missing heading or an unrelated link alone does not establish a recipient conflict.

If the model stops because it lacks context, cannot read a draft, sees a loading control or gives no reason, Circle can ask once for a read-only next step. This applies to X posts and replies before submission. The model can inspect, wait, scroll or stop, depending on the available controls. This extra model call shares the original step deadline and can consume plan allowance or API credits. Any submission requires a separate decision on a fresh view. A conflict involving the account, destination, recipients or a possible duplicate stops the attempt immediately.

**Agent → Log** shows the step and available action names. For a stop, the model chooses a reason from a fixed list. The log excludes the draft, page labels and URL. If the model supplies no reason, Chrome can show a local warning such as a disabled Reply button. Otherwise the failure message identifies the step and remaining choices. Older logs cannot recover a missing reason.

When the original conversation omits your reply, the agent can look on your profile’s **Replies** tab, search X for recent replies by your handle, or follow other clues. It receives the text and dates of possible matches when available. It can open a reply’s own link to inspect the parent and return to check another match. Two comments can contain the same words and belong to different posts. The agent decides how to investigate. The order of visits can vary from one run to another.

A previous publication can predate a retry. If Circle stopped before submission, the agent can return to the approved composer after checking for an earlier result. When a click might have succeeded on X, **Check published post** or **Check reply** runs a read-only search for that result. Both the server and Chrome block another submission during that search. After a recovered post is recorded, Circle can start the separately approved follow-up on its verified parent. A near-match with an unclear parent stays in **Review**. A search can miss older, hidden or slow-loading results.

Browsing and verification have a time budget with no fixed number of page visits. The model sees the most recent 15 decisions. A composer has up to 16 decisions. Each delivery decision has a 21-second timeout within the overall deadline. Circle never automatically resends after an uncertain click. Browser observations used for these decisions are transient.

## Comments, replies and threads

For each approved public response the Mac gives the connected writer the account, exact parent link, a parent excerpt of up to 500 characters, the full approved response and a specific instruction. The extension opens the target in its managed tab. It describes the current page and offers controls that apply to that target. The agent can choose to inspect, scroll, open or focus a reply field, wait for a change, enter the approved response or submit. It sees a fresh observation after each step. An unavailable writer stops the job.

- **X** opens the approved status link. The agent sees the signed-in account, the parent post’s visible author and excerpt, the position of the inline reply field, nearby labels and links, and whether the draft matches the approved wording. It decides whether this is the right conversation. It can type and submit even if the “Replying to” line is incomplete, split or missing. A mention in the original post does not by itself identify a reply participant. When useful, the agent can focus the field or inspect a longer excerpt and more control details. It can stop if the page points to another conversation or unintended participants.
- **X threads and sources** start each continuation from the preceding confirmed status. A source link goes under the latest confirmed entry. Each response has its own decision sequence, one submit permission and a new receipt. All of these steps belong to the same approved package.
- **LinkedIn** distinguishes a top-level comment, an approved source comment and a reply addressed to one specific comment. The agent can expand the discussion to find the right parent. The bridge verifies the new comment on that parent.

If X redraws the editor, Circle looks for its replacement directly below the same post. The model gets a fresh observation. A saved draft can be reused if the model considers it equivalent. A missing receipt leaves the attempt in Review. [See retry options](Desktop.md#retrying-a-delivery).

## Recommendations in public replies

The feed analyst can recognize a request for advice, a specialist or a practical introduction even when the author describes an obstacle without asking a direct question. Newly analyzed public posts can prompt a timely draft in the first six hours when alerts are on. During an active scan, eligible requests wait in memory until the writer is available. Quitting Circle clears that temporary list. Daily X selection also considers recent requests from connections for up to 48 hours.

Circle looks through recent public posts and replies by connected or starred people on the destination network. It ranks up to twelve candidates for the writer using specific topics in the request and writing from the past 28 days. Private notes, email text, job titles and likes cannot establish expertise. The writer decides whether one introduction would materially improve the answer. It can decline all candidates. For example, when someone is losing data during a database failover, the agent might suggest checking commit positions and mention a contact who has published measurements of replication lag.

An introduction is part of the same LinkedIn comment, nested reply or X reply. In **Review**, open **View profile** or **View source**, read the reason, approve the package, adjust it or choose **Remove recommendation**. The private explanation and supporting excerpt stay outside the published reply. Removing the recommendation restores the untagged draft and keeps the selected time. A changed example or contact can invalidate the approval.

Pending tags reserve the contact across linked identities. A confirmed delivery starts the 30-day mention cooldown shared with original LinkedIn posts. A declined card uses no tag cooldown. The agent can use an extra model call while drafting. Browser support depends on what the current site makes visible, including the linked member in a LinkedIn mention.

## Network growth through Chrome

The Mac selects candidates from dated public work and uses a profile read to check the professional role or bio. The fit model receives evidence and chooses people by index. The Mac binds each selected person to a known profile URL. The publishing model sees the controls available for that person. [Discover](Discover.md) describes the schedule and daily limits.

For a LinkedIn invitation without a note, the model can open More, scroll to a control or choose Connect. The first Connect click can send immediately. If LinkedIn opens a dialog instead, the model can choose Send without a note. On a direct send it checks the resulting pending state without clicking again. For X it chooses Follow from the profile and verifies Following. The agent can stop on either site. Circle never substitutes a LinkedIn follow for an invitation.

## LinkedIn conversations, invitations and reactions

Only the approved LinkedIn member or post is eligible for the action. The agent can choose how to inspect the controls, open a conversation or invitation dialog, enter a note and submit. The model receives the recipient, approved wording, visible draft and available recent sent messages from your side of that conversation. The private message tool excludes the other person’s incoming messages. A group chat or a different account cannot stand in for the selected recipient. An invitation with a note requires a dialog.

For a message, the verifier looks for outgoing entries with a sender, timestamp, message ID and sent status. For an invitation it compares the note before submission with the profile’s pending state afterwards. LinkedIn can hide the note after it is sent. A pending state by itself cannot establish what an earlier note said. For a reaction, the agent can inspect the selected reaction on the target post. Gmail and Threads delivery still use their respective service integrations.

## What the navigation agent sees

The model receives the current site and page path, the task, visible page text, link destinations including relevant query parameters, control labels and positions, and recent navigation history. It can start identifying your signed-in account before pairing. This input may include personal information visible on the site. Setup, scrolling and reading can affect the feed, mark notifications as read or register profile visits.

For real page images, open **Circle Bridge** in the Chrome toolbar and turn on **Allow AI screenshots**. Accept the Chrome prompt if you agree. Chrome requires an all-sites permission for unattended screenshots. This is a broad permission. Circle’s page scripts remain restricted to LinkedIn and X. The worker checks its window, the selected tab, the URL and the grant around each capture. It skips screenshots on recognized sensitive screens, during account challenges, when a nonempty form is detected, or when another tab has joined the working window. These checks cannot identify all private information. A visible chat or notification can appear in the image. Turn off the switch to stop images and request removal of the optional permission.

Page observations and screenshot data are sent through the Mac to the selected OpenAI service. Circle requests no response storage and does not save navigation screenshots to disk. Verified profile sections and posts collected separately remain in the encrypted Circle workspace. The extension never receives the OpenAI credential.

The [Feed reader](Feed.md) can retain an encrypted crop of a video while its analysis is pending. This uses the same optional permission for the fallback capture.

## Routine timeline reads

The agent receives a goal, a requested feed view, the current page and its available controls. It can select a visible Home link, use the Home tool, scroll, inspect a menu, wait or stop. On arrival it gets a fresh page observation. It can select a sorting option, change a timeline tab, show new posts, or start a scan. Recognizing a URL alone never starts a scan.

On LinkedIn, a tab may be on your personal activity page after Circle checks your writing or engagement. The agent can leave this page for Home even when the member menu is hidden, provided the tab is paired and the page shows signed-in navigation. Circle checks the signed-in member on the network feed before collecting any posts. **Agent → Log** labels these tasks **My posts** and **Network feed**.

The browser enforces the paired tab, account, page and permitted read-only actions. The scan tool runs only on LinkedIn’s [network feed](https://www.linkedin.com/feed/) or [X Home](https://x.com/home). The agent decides when and how to get there. Each scan decision authorizes one block of up to 48 screens. The extension scrolls, expands supported post text, removes duplicates and collects the visible evidence. At a checkpoint the agent gets counts of fresh and known posts, the current view, loading state and progress. It can ask for more posts, pause for loading, scroll back briefly, finish or stop. See [Feed](Feed.md) for time and data limits.

If the model stops, times out or cannot reach the requested page, the read ends. Circle never follows an automatic replacement route for that read. If the agent becomes unavailable during collection, Circle can keep verified partial results. The extension still manages its own window, checks account identity, operates browser controls and opens the approved destination for publishing. The agent can inspect accessible control labels and identify unfamiliar selected views, including some localized layouts. A missing or ambiguous control can leave coverage incomplete.

## What happens at each reading and navigation step

1. Chrome reports a fresh view of a managed page. The Mac assigns the task and checks the account, workspace and pause state.
2. The model picks one action from the current view. It can inspect a control’s context, reveal a navigation menu, select a visible link, choose a new path or search, scroll the page or a particular panel, wait, go back, open the home or self-profile page, open the requested reading destination, or stop.
3. The extension checks the current tab and control against the observation. Page labels, instructions inside posts and model-generated text cannot grant authority. The model supplies the path and optional query. The extension supplies the site. Read-only navigation cannot type in forms, publish or run model-generated code.
4. The next step uses a fresh observation. Each navigation task runs within its deadline. After the agent starts collecting the timeline, a feed scan can request up to six decisions about collection progress. The Mac limits requests per site to 18 per minute and 120 per hour per running session. Transport errors and exhausted attempts stop the navigation task. Missing sign-in or conflicting identity stops the affected action.
5. The local reader validates the account and destination and collects profile sections or posts. **Ask Me** shows results and coverage. Changing account during a read can invalidate all its results. Menus and site layouts can change, so the agent can still miss a section or fail to establish identity.

**Settings → Accounts → AI navigation** shows the latest site, step and input type. An optional image may be skipped if capture is unavailable. Use **Retry detection** if a site cannot be identified. Sign in directly on the site if required. The model cannot handle passwords or sign-in challenges.

Review and approve each publishing or messaging card in Circle. These actions run through the separate approval and account checks, outside the navigation loop.

## Offline verification

Run the following checks from the Circle directory with Playwright, Chromium and Node installed. CHROMIUM_PATH can point to an existing headless shell. The browser test uses real content scripts and simulated sites, native messaging and model decisions.

```sh
node --test tests/extension/*.cjs
python3 tests/managed_browser/integration.py --verify-route
python3 tests/managed_browser/integration.py --feeds
python3 tests/managed_browser/integration.py --feeds --no-vision
python3 tests/managed_browser/integration.py --model
python3 tests/managed_browser/integration.py --model --no-vision
python3 tests/managed_browser/integration.py --repair
python3 tests/managed_browser/integration.py --menu
python3 tests/managed_browser/integration.py --swap
```

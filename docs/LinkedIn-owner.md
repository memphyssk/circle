# LinkedIn profile capture

## Setup and recovery

1. Open Circle from Applications. Keep the existing unpacked extension folder when upgrading, replace its contents and choose **Reload** for Circle Bridge in `chrome://extensions`.
2. Leave a regular Chrome window open. The extension creates its own working window. Your personal tabs can stay on any page. **Settings → Accounts** reports sign-in, site access, account detection and the latest AI step. See [AI navigation](Navigation.md) for what the model can do and how to enable screenshots.
3. Confirm the detected account once if it has never been paired. The agent looks for account controls, menu links or a signed-in self-profile redirect with corroborating evidence. A profile URL alone is insufficient.
4. **Ask Me** shows scan progress. Direct interaction with a working tab can interrupt a job. If it pauses, choose **Resume agent**. Chrome can slow down background pages, particularly while minimized.

## From the profile link to the reader

The navigation agent chooses how to reach your paired profile. When the correct profile or activity page opens, the extension waits for its scripts to respond. It checks the active member and the identity of the page before and after the read. The page can discard tracking parameters or redraw its top card without forcing a fresh navigation decision.

**Agent → Log** distinguishes the navigation choice, the page becoming ready and the reader result. A problem with sign-in, a changed account, an unexpected redirect, a reader that did not respond or an empty result has its own diagnostic. No raw profile text is copied into the log.

## Coverage

The reader looks for the headline, About, experience, education and skills sections. It checks visible headings and can scroll nested page areas. It keeps a labelled snapshot of at most 5,000 characters. It does not expand every collapsed detail or retrieve private messages for this analysis.

The initial and full refresh scans follow the original-post timeline without a date cutoff. The reader stops at the end of visible activity or a time, size or 500-item limit. A pinned post or a reply cannot establish authorship. Reshares and comments are excluded from the generated writing profile. When a profile or activity page omits the member link, the worker verifies the account before the read and returns to a verified account view in that same tab afterward. Failed verification discards the evidence. Publishing still requires the acting account on the destination page.

Circle checks for new evidence during the daily routine. The agent schedules a full profile refresh after seven days while Circle and Chrome are available. An empty scan can retry after 30 minutes. A partial result with a missing section or no verified posts can retry after one day. You can also refresh from Ask Me. Unchanged evidence normally reuses the saved analysis.

The selected AI connection receives verified profile details and writing for [automatic synthesis](Interview.md). The visible material varies with account settings, LinkedIn layout and load time. A completed scan cannot certify an exhaustive archive.

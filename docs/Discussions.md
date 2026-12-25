# Find conversations worth joining

Open **Today → Brief & tools → Discussions**, or press **⌘K** and type **Reddit**. You can start with no subscriptions. Circle searches across communities and shows where a useful contribution might fit. The community name opens its subreddit.

![Example results from a simulated scan](images/discussions.png)

## Start a scan

Circle chooses terms on every scan. See **Discussions → Settings → Recent searches** for the last queries. A single available source is enough to start.

- **Reddit** uses the matching version of Circle Bridge or a configured Reddit API connection. If your extension is older, replace its files in the existing unpacked folder and choose **Reload** on Chrome’s Extensions page. Allow site access for `www.reddit.com`. Keep a normal Chrome window open. Circle opens temporary tabs for public searches and shortlisted discussions. Switching to a temporary tab stops that read and leaves the tab with you. Circle closes the others. Chrome and Reddit may retain search history.
- **Threads** joins scans automatically when connected, even if daily Threads posting is off or the previous search switch was off. It works without Chrome. [Meta](https://developers.facebook.com/documentation/threads/keyword-search) controls access to public results through `threads_basic` and `threads_keyword_search`. Circle filters out your own posts. If Meta restricts results to your own posts, the list can be empty. On an explicit access denial, Circle continues reading Reddit when available and skips Threads until the first scan after 24 hours or until you verify the account again.
- **Timing** follows **Run daily checks** in **Settings → Daily routine** and **Scan automatically** in **Discussions → Settings**. With Circle running on an awake Mac, scheduled scans look for an idle period every four hours between 8 AM and 10 PM local time. A daily brief can also trigger the first scan. **Scan now** works with scheduled scanning off.

## How Circle chooses a discussion

With a connected writer, Circle provides up to 24 public interest phrases and recent search feedback. The agent proposes an ordered set of public searches. The first targets a current subject and the next explores a related question. Reddit can use four queries per pass and Threads can use two. If the writer has insufficient evidence, declines or cannot make a decision, the connected scan skips searching. Without a connected writer, Circle can still run local topic selection. Searches exclude Gmail, private interview answers and contact notes. Discussion candidates stay eligible for up to 48 hours.

The first pass favors relevant questions, specific problems and decisions where an answer could help. It filters duplicates, muted communities, prior dismissals, promotional posts and unavailable discussions. The shortlist limits repeat appearances from the same community. Circle opens up to six promising Reddit posts to confirm a match and sample visible top-level replies. Comment samples can be incomplete. A connected Threads account checks up to two terms using public post text.

With a connected writer, Circle can shortlist up to four contributions, or none if the discussion appears covered. With [daily research](Research-provider.md) enabled, Circle investigates each selected public discussion before writing the final reply. If research or writing fails, the discussion can still appear without a suggested reply. A finished suggestion includes **Why it fits**, **What to add** and an editable English reply.

## Review and feedback

- Choose **Useful** to favor similar matches. Choose it again to undo that vote.
- **Dismiss** hides a thread and reduces the weight of similar suggestions. Circle keeps feedback for up to 28 days. **Mute** excludes a subreddit until you unmute it in Discussions settings.
- **Save edits** keeps your revised reply through later scans while the discussion is current. The discussion leaves the list 48 hours after publication. Save a copy elsewhere if you need it longer.
- Up to four eligible drafts can appear in **Today** within the same 20-card daily limit. Use **Adjust** to describe a change. An approved handoff leaves the pending list.
- **Approve & open** prepares your reply for the original site. **Copy & open thread** lets you reopen an accepted reply. You submit it on the site. Circle records a handoff and never joins a subreddit or claims that you posted the comment.

Public pages, discussions and posting permissions can change after a scan. No private Reddit login details are transferred to Circle. If Chrome cannot open Reddit, check the extension’s site access or use an already approved [Reddit installed app](Sources.md#reddit-access-on-the-mac). Existing saved subreddits also use this reader. Discovery requires no saved communities or additional Railway deployment.

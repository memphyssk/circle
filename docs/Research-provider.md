# Public research in Circle

## Start with a question or a source

In your personal workspace, open **Intelligence → Research**. Enter a public topic, paste a public HTTPS page, or supply both. Choose **Search**. For example, paste a benchmark announcement into the starting page field and ask “Does the speedup hold at batch size one?” in the topic field.

Circle reads the starting page first. A connected writer can then choose follow-up searches, visit other public sites directly and follow references across domains. It looks for the measurement conditions, independent tests, objections, earlier examples and possible consequences. Without a writer, a topic search returns index results. A starting page can still supply an excerpt.

A report can include up to 12 findings. Expand **Search details** to see which queries ran and how many public pages Circle attempted to read. Open a numbered reference to compare the interpretation with the original. In **Today**, choose **View research** on a linked draft. Use **Back to draft** to return.

## Look up a person

In **People**, choose **Research person** on an unmuted contact with a LinkedIn or X profile. This requires a connected writer. Circle can start with both linked profiles, captured public profile text and up to three matching public posts, then look at the person’s wider public activity. A profile shared by multiple contact records needs to be resolved first.

The writer looks for a matching role, project or employer and dated evidence. A professional connection needs a readable source that explicitly documents work together, such as a paper coauthored by both people. A follow, shared employer or appearance at the same conference is insufficient. Ambiguous matches can yield no findings.

**Private research** means the writer uses professional findings and activity as background. Circle keeps them separate from the evidence for public copy and hides **Draft from source** on these reports. Research does not add contacts or send messages.

## Recent public activity

The person does not need to have interacted with you. Open **Recent public activity** in a report to see available excerpts, dates and links to the original conversations. **Replying to** shows the surrounding post when Circle can identify it separately. The writer gives the most weight to the person’s own replies and posts. Reactions and reposts can suggest a topic of interest. They cannot establish authorship, expertise or agreement.

When enough public writing is available, **Research person** also looks for **Conversation patterns**. Each observation links to the specific replies or posts behind it. This extra writer pass uses only the person’s own text and requires at least two distinct authored items including a reply. Circle can leave this section empty when the evidence is thin.

With Circle Bridge running in your paired Chrome profile, Circle uses its managed tabs to check the selected person’s public activity.

- On LinkedIn, Circle checks **Comments** and **Reactions**. If it finds no usable reactions there, it also tries **All activity**.
- On X, Circle checks **Replies**, including responses to other accounts. It does not access private likes.
- Circle combines the two networks only when both profiles belong to a single, unambiguous record in **People**. A matching name alone is insufficient.

Each view can contribute up to 20 items. Circle keeps up to 40 distinct items across the views, prioritizing the person’s own words. It skips dated items older than six months. Some items have no visible date. The result is a sample of what the sites displayed.

Automatic checks can reuse a profile’s recent browser results for 12 hours. **Research person** requests a fresh check when the browser is available. If Chrome is offline or busy, the writer can still use previously observed public activity and web research. If web research yields no usable findings, the report can still show activity. A connected writer is required for personalized drafting.

## What runs automatically

**Research → Search preferences** has daily research on by default. With a connected writer, Circle can investigate public stories for posts, campaigns and newsletter essays. This includes the public topic and optional source URL you enter in **New post**. It also checks eligible LinkedIn and X conversations and selected Reddit and Threads discussions. For LinkedIn and X, the captured public conversation must match the reply target before Circle researches the author. For a proposed LinkedIn tag, Circle can check the selected person’s recent activity and tailor the draft before it reaches Review.

Circle can reuse a matching draft report for six hours and a matching contact’s professional background for seven days. A reply can still address the original statement when no outside evidence is available.

Choose **Watch** on up to 12 text searches. After profile analysis, Circle can revisit one per day, oldest attempt first. With no watches, it can choose an active topic. Draft checks run separately. To keep only manual searches, turn off daily research and choose **Save preferences**.

History holds up to 60 reports. Circle drops unwatched entries after 90 days without a check. If a refresh fails, the earlier result keeps its original date.

## Coverage and costs

Circle starts with [Hacker News Search by Algolia](https://hn.algolia.com/api) and [GDELT](https://blog.gdeltproject.org/gdelt-doc-2-0-api-debuts/) by default. These indexes return up to eight combined leads per query from the last 30 days. Direct visits and references can reach older sources.

To enable **OpenAI web search**, connect an API project under **Settings → Accounts → OpenAI**, then opt in under **Search preferences**. Each investigation can incur multiple [search charges](https://developers.openai.com/api/docs/pricing/). Even with public indexes, planning, comparing sources and drafting use your connected writer’s allowance. A ChatGPT sign-in or an image-only key does not enable hosted search.

| Investigation | Planning rounds | Queries | Page attempts | Time limit |
| --- | ---: | ---: | ---: | ---: |
| Reply or comment | 2 | 2 | 8 | 90 seconds |
| Topic, person or post | 3 | 4 | 16 | 3 minutes |
| Long read | 5 | 6 | 30 | 5 minutes |

These limits cover the open web. Managed Chrome activity checks are separate. The calling task can end sooner. Redirects do not count as additional page attempts.

## What leaves the Mac

The writer can receive the public topic, names, profile links, excerpts of public conversations, activity labels and sources. Search providers receive queries, which can include professional names. Circle excludes mail, private contact notes and unpublished drafts from automatic searches. Use public information in manual searches.

Profile activity checks use your signed-in, paired Chrome tabs. Sites may show a profile visit. This update requires no extra Chrome permissions.

The separate open-web reader accesses public HTTPS pages without a domain allowlist or Chrome cookies. Sites see requests from your Mac. Circle checks destinations and redirects, blocks local and private addresses and filters sensitive URLs. It reads HTML and text up to 2 MiB per page. It cannot sign in, render JavaScript or extract PDF content. Results can be partial.

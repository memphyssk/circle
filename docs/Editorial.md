# How Circle prepares a draft

A draft can include text, an image concept, alt text and a separate source comment. The editor cannot post, send email, select a recipient or approve a card.

## Public voice

The writer can propose a new angle or a controversial position for review. The default intensity is 10 out of 10. The voice is conversational, technically curious and quick to challenge a shaky assumption. Humor depends on the subject and audience. The writer should show its reasoning through a concrete observation, such as a missing control in a benchmark. It should never invent a personal anecdote. Public drafts use ` -- ` for an aside. Technical identifiers and negative numbers retain their spelling.

A question is optional. For replies the writer should answer the actual point first, add something the conversation needs and pass if it has nothing useful to say. With a starred contact, the relationship takes priority over reach. Circle identifies these contacts through their linked profiles. Edit **Settings → Daily routine → Writing and images** to add your own preferences.

Roughly one in 20 eligible drafting requests lets the writer leave a single small imperfection if it suits the conversation. Examples include a lowercase opening, an extra space, a minor typo or an omitted final period. Several suggestions returned together share one opportunity. The writer may skip it. The choice stays consistent on retries of the same brief.

This applies to fresh AI drafts of public posts and replies. The option stays out of revisions, replies to known starred contacts, email, private messages, newsletters, artwork and guest contributions. Names, numbers, links and technical terms should stay exact. Review shows the draft with the proposed wording. Circle adds nothing during publishing. A social network may display spacing differently. You can ask for a correction in Adjust or request clean spelling and spacing in Writing preferences.

## Choose your audience

Use the destination selector in Studio or New post. LinkedIn and X have separate writing samples and histories of approved edits. Each version has its own approval. The X writer aims for one compact point that can stand on its own. The X composer counts some Unicode characters twice and may overcount emoji sequences. External sources go in a URL-only reply to your own confirmed post. The post card covers the image and that reply. Comments on someone else’s post each have their own review card.

## Check the evidence

Circle reads the [TechCrunch RSS feed](https://techcrunch.com/feed/), [VentureBeat RSS feed](https://venturebeat.com/feed/) and the [official Hacker News API](https://github.com/HackerNews/API). Each refresh samples the first 12 entries from each of the top and new lists. It retrieves each distinct submission once and skips jobs, deleted items and dead stories. These requests carry no personal search terms or account credentials.

The reader keeps the past 48 hours, using the publisher’s timestamp or the Hacker News submission time. An old article can resurface in a new discussion. Check the original date before describing it as new. When a publisher and Hacker News reference the same URL, Circle keeps the publisher’s text and records the discussion separately. It ignores common tracking parameters when comparing links. Different articles covering the same event can still appear separately.

A failed feed leaves the others usable. The editor selects candidates from headlines and feed summaries. With a connected writer and [daily research](Research-provider.md) enabled, Circle investigates eligible public stories before it writes. For a performance claim, for example, it can look up the hardware, workload and baseline, then compare the result with an independent test. Evidence may come from a single source. Circle can skip an unsupported story.

In **New post**, enter a **Public topic or headline** and optionally a **Source URL**. When automatic research is on and a writer is connected, **Prepare draft** uses those public inputs to start a search. The **Public context** field goes to the writer as guidance. Circle also investigates the public topic you select in Formats and eligible daily formats based on public stories and trends. Charts use their supplied data. Guest contributions are excluded from web searches.

On a linked card, choose **View research** to inspect the evidence. **Adjust** uses the findings saved with the draft. For public replies, the writer can also consider the author’s documented work and professional connections as private background. A reply can focus on the original statement if there is no usable outside evidence.

Research references are for your review. Circle builds the audience’s source comment from the story’s HTTPS link. If a submission has no usable HTTPS destination, Circle links to its Hacker News discussion.

## How a person’s previous activity shapes a draft

With daily research on, the writer can look beyond exchanges with you. It looks for questions, objections and examples in the person’s public replies to other people. The current conversation still comes first. A recent comment in their own words carries more weight than a reaction or repost. The writer should leave irrelevant activity out and avoid suggesting that you know someone personally.

Suppose an engineer has challenged several benchmark posts because the tests all used warm caches. A reply to their latest post might address the cost of the first read. If Circle proposes tagging them in a new LinkedIn post, it could lead with the difference between a first request and a repeat request, then ask “Which startup cost would you include in the clock?” The post should make sense to readers who have never seen those earlier discussions.

A tag needs a specific reason grounded in the person’s own public work. Passive engagement alone is insufficient. Circle can leave the post untagged. On a linked draft, **Tag research** opens the activity behind the proposed mention. You review the resulting post and question together. Previously approved text stays unchanged.

To change automatic checks, open **Intelligence → Research → Search preferences**. You can also run **People → Research person** manually. [How Circle reads public activity](Research-provider.md#recent-public-activity).

## Rewrite on Mac

On a supported Mac with Apple Intelligence available, enable `OnDevice` in the [online workspace](Online-workspace.md) configuration. From **Today**, select an eligible LinkedIn or X post or comment, choose **Adjust**, then **Rewrite on Mac**. A blank direction asks for a tighter version. To request a specific change, try “Lead with the cold-start delay and trim the opening.”

The Mac analyzes up to 1,600 characters from that platform’s writing samples. It selects a tone and sentence rhythm from a fixed list. A separate local session gets those descriptors, the existing draft body and your direction. It receives no browser tools, source attachments, contact records or other writing samples. With no samples the editor uses a conversational style. This is a wording pass. It cannot verify claims or assess how well an image fits a rewrite.

Compare both versions. Check numbers, names, tone and whether the meaning has changed. **Back** restores your direction. **Cancel** discards the preview. **Save to Review** commits a new revision to the online workspace. Circle preserves the account, target, artwork, source follow-up and scheduled time. An approval is still required. A newer revision invalidates the preview.

Only standard, untagged posts and comments in Review are eligible. Private correspondence, specialized formats, existing threads and cards bound to a campaign or referral keep their existing controls. Use the regular **Revise draft** action for scheduling, changing destination, restructuring a thread or requesting new artwork. Those changes may require a connected writer.

## Write locally

In local text mode the editor selects a short English opinion or question by topic. Each post has a title and punchline for one of five locally drawn cartoon designs. The local writer can favor shorter posts based on your examples. It supports a small set of edits such as shortening and using one paragraph. It can repeat an angle or miss context, especially in specialist subjects and personal replies. Review the wording against the source before approving it.

## Learn from your writing

Open **Studio → Read your posts** or use **Edit samples**. Keep each example in its own paragraph, separated by a blank line. The profile measures typical length, sentence size, use of first person and question endings. Check any skipped samples. Repeated edits to original posts, public comments and replies can become writing preferences. Circle looks for the same change on at least two approved cards in the last 90 days. It groups comments and replies together and learns separately for original posts. Each network keeps its own history. Only style measures and predefined preferences enter the learning log. Rejected suggestions and schedule changes do not teach the writer a preference.

## How the agent adapts future suggestions

The daily planner keeps each headline or article in one automatic post per day, including stories you already declined. If you have enabled several platforms, Circle can leave a story for a platform where its specific subject has done better. A manual destination, an existing schedule or an approved post stays as you chose it.

- Circle compares a subject with the other posts on the same platform. It uses up to 56 days of public posts, with at least three measured posts per group and a difference of at least one median reaction per 1,000 LinkedIn impressions or one like per 1,000 X views. A missing counter stays unknown. Circle has no comparable reach measurement for Threads.
- On a particular subject, at least four decisions from the past 28 days can shift the order. A confirmed publication you approved as written weighs more than one that required revision. Repeated denials reduce priority. This uses hashed subject keys and account identifiers. The ranking never passes your adjustment notes to a public draft.
- Timing, length and opening comparisons use each platform’s own history. An explicitly selected comparison takes priority. For eligible cloud illustrations, Circle tries dry and absurd humor. Your image labels override the requested direction. A replacement image loses the original label from the request.
- For LinkedIn, the connected writer can invite one person to answer a question specific to the post, or leave it untagged. It can compare up to 12 eligible display names with relevant public posts and available prior activity. A fresh browser check targets the selected person. The Mac checks the evidence and 30-day cooldown again before saving the suggestion for review. A previous response can affect the shortlist. If four or more measured conversations had visible comments and no tagged person replied by the reading, Circle suggests fewer mentions. A post with no observed comments is inconclusive.
- While automatic experimentation is enabled, Circle reserves one day in five to revisit one of the topic, opening, length, timing or image choices. It uses a normal draft slot. A comparison can reveal an association but cannot show that changing the post caused the result.

Open **Impact → What Circle learned** when there are measured differences. The planner uses its existing priorities until there is enough evidence. The fixed editorial mix disables the new automatic reordering and trials.

## Use cloud writing and images

Cloud writing uses your selected ChatGPT plan or API project and can consume usage or credits. See [OpenAI sign-in and billing](OpenAI.md). The [Responses API](https://developers.openai.com/api/docs/quickstart) receives the writing brief. The editor requests [structured output](https://developers.openai.com/api/docs/guides/structured-outputs) from [GPT-6.3 Astra](https://developers.openai.com/api/docs/models/gpt-6.3-astra) by default. It sets `store` to `false`. This setting alone does not guarantee zero retention by the provider.

- Automatic LinkedIn and X replies use the account’s writing samples, approved opinions when relevant and any available style analysis. LinkedIn can include a captured public parent post and comments from that discussion. An X status alone does not establish a parent thread. With a connected writer, a failed automatic reply leaves no stock question in Review. Previously created cards remain unchanged.
- With a connected writer, daily and monitoring runs can personalize eligible conversation drafts, including direct Gmail replies. Researching a public conversation can add several model requests. Private mail stays out of web searches. Circle checks the revision again before saving. Your edits and approvals take priority.
- For LinkedIn and X drafts, the writer can compare up to ten excerpts of recent work on the same account. For responses, the comparison with your own writing stays within the target conversation. Research on the other person can include conversations elsewhere. The writer decides whether to take a different angle or skip a repetitive draft. The review queue still reserves a single slot for the same suggestion on the same day.
- To suggest LinkedIn reactions, the agent can review up to 12 recent public posts in one request. It can select up to three reactions per day and explain each choice, or skip the entire set. Each suggestion requires your approval. If the writer is unavailable Circle skips automatic reaction suggestions.
- The writing brief can include a source label, title, excerpt, your writing preferences, previous draft, feedback and up to four relevant writing examples. A private reply can include the supplied message context. Review your choices before enabling cloud processing.
- Use only your own original writing for style samples. Remove quoted material, third-party replies, private names and reshares. The editor ranks eligible samples by overlapping words. It cannot verify authorship.
- For public drafts, use public evidence and your own material. Never put private email into a public brief. The app adds the source link locally, but text you include in the brief can still contain links or personal details.
- With cloud images enabled, the [Image API](https://developers.openai.com/api/reference/resources/images/methods/generate/) receives the proposed visual scene, title and punchline. With **New image**, the connected writer uses the current post, your style and the previous illustration’s description to develop a new scene, caption and joke. This uses a writing request and, if cloud images are on, an image request. With local rendering, Circle draws one of its existing designs with the new captions. The image adapter excludes private correspondence and writing samples. It requests one square 1024-pixel PNG from [GPT-Image-2.6 Flare](https://developers.openai.com/api/docs/models/gpt-image-2.6-flare). Availability depends on your API account and model access.

Check the final illustration against its proposed alt text. The editor verifies the file format and dimensions. It cannot guarantee that a generated image spells a caption correctly or matches its description. Its checks for English, external links and repeated passages are also approximate. Avoid approving a draft that invents experiences, copies someone else’s work or identifies a private contact.

## Test without accounts

From the project directory, run `go test ./internal/editor`. To check concurrent collection with a supported Go race detector, run `go test -race ./internal/editor`. The tests use synthetic feed data, simulated HTTP responses and an in-memory PNG. They make no provider requests. Publisher availability, model access and output quality require a separate live check.

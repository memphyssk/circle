# Visual formats

## Automatic GIPHY memes in build 63

Draft a post in Studio or Formats. Circle saves it in Today, finds a reaction and attaches the original GIPHY media in the background. The same process covers daily drafts, campaigns and Amplify. Contributor posts join the queue after consent. Publication still needs approval.

The writer and critic can compare five search phrases. The connected writer can check up to eight public GIPHY still frames against the post and describe the selected one. An unavailable preview check falls back to the search results. If a candidate fails, Circle tries other shortlisted reactions, then standard reaction phrases based on the topic. It filters disliked clips and prefers ones it has not used today. GIPHY receives short search phrases and media requests. For mentions and X threads Circle uses GIPHY’s own still frame. Other eligible posts use the original MP4.

If GIPHY is unavailable, the text stays saved and Circle retries automatically. A restart picks up unfinished review cards for today. Edits to the copy trigger fresh automatic matches. You can override an automatic choice in Today. Circle preserves a manual selection when compatible with the edited post.

Text replies, Threads and native polls continue without artwork. Image and video generation remain paused. Previous packages stay saved.

## Archived formats through build 60

The following describes historical tools for reference.

The default artwork uses a local 1024 × 1024 canvas. External video clips retain their original framing and audio. Opening a preview, playing it or saving a file has no effect on the approval queue. Publishing uses the normal review flow.

| Format | Review and export | File prepared for Chrome |
| --- | --- | --- |
| Carousel | Use Previous and Next to check every slide. Save the whole PDF or the current numbered PNG. | LinkedIn receives a PDF document. X receives a gallery of up to four ordered PNGs. |
| Short video | Play, pause or scrub the silent animation. Save a movie or a storyboard PDF. | One MP4 video. WebM is available for local export only. |
| Chart | Check the unit, source, labels and exact counts. Save the PNG. | One PNG with a common zero baseline. |
| Meme | Check both the setup and punchline. Save the PNG. | One PNG with an original cartoon. |

Movies use the local browser’s media encoder, preferring H.264 MP4 and falling back to other available MP4 or WebM encoding. Keep the Mac awake and Circle visible until recording finishes. Chrome publishing requires an MP4 encoder. If recording fails, use Retry preparation after reopening the window. A missing video encoder still allows storyboard export. Video creation takes roughly the runtime of the clip. Each scene lasts three to eight seconds depending on word count. Shorten dense scenes if they are hard to read. Circle rejects empty or oversized video recordings above 12 MiB.

The chart renderer requires a source, a unit and one to seven nonnegative integer counts with at least one observed positive value. It uses the values supplied by the Mac. Missing labels and missing measurements block the export. The example data in the browser test stays inside the test fixture.

The PDF contains a full-page image for each slide. Its text cannot be selected. The preview includes accessible scene descriptions. Attachment descriptions sent to the Chrome bridge are limited to 300 characters. The combined attachment limit for one package is 12 MiB. Each X gallery image may use up to 5 MiB.

## Choosing a reaction or generating a video

Open **Formats** in the live workspace. Choose Meme, Short video, Mini case, Weekly roundup, Public experiment, Prediction or Debate. The writer suggests a short reaction phrase and a film direction alongside the post. Both are editable before generation or selection. They stay separate from the public copy and citations. Guest, poll, chart and carousel packages keep their dedicated review requirements.

**GIPHY memes** opens a grid of up to six matches in site order. Opening a Meme draft runs a search automatically. Only the displayed phrase goes to [GIPHY](https://giphy.com/). Circle reads public search and share pages on the Mac, without a GIPHY login, private API or backend proxy. Select a match to load the share page’s MP4. Use **View original on GIPHY** to check the source. Verify usage rights and audience suitability before publishing. The media grid is temporary. Public page changes, removed files or missing video renditions can make individual results unavailable. A missing thumbnail can still have a playable MP4.

**Muse Video 2** uses the [official Higgsfield CLI](https://github.com/higgsfield-ai/cli) on the paired Mac. For a new installation, install the CLI in a standard Homebrew location or at `~/Library/Application Support/Circle/Tools/higgsfield`. Run `higgsfield auth login`, then `higgsfield workspace list` and `higgsfield workspace set WORKSPACE_ID` with that executable. The creator session stays on the Mac. This route uses the creator plan independently of the developer API credential.

### Comparing five ideas

In **Formats**, choose **Compare five ideas** for a public topic and audience or for an editable saved package. New eligible posts and revisions also request a creative review. The writer looks for a specific, believable contradiction. It produces five competing executions. A separate critic sees the brief and all five, without the writer’s rationale or suggested winner. It looks for the sort of detail a person would send to a colleague. A critic can keep several ideas, select one, or pass on all of them. A second check blocks obvious stock reactions, repeated scripts, invalid checkout math and exact repeats of disliked scripts.

**Creative reviews** retains the last 20 rounds in the private workspace. Choose a topic to replay its pick and open **Review all five ideas** to read each decision. Nothing is published or sent to Higgsfield by comparing ideas. Ratings are independent of approval. Choose **More like this** or **Too forced** and optionally add a short note. **Your reference library** retains up to 40 entries. The latest 16 inform the next writer and critic requests. Use **Forget** to remove a preference. A selected GIPHY asset can be associated with its reaction idea. The Mac filters disliked assets and promotes liked ones in later results. The writer receives the creative examples and notes. Asset IDs stay out of those requests.

- **Screen stories** use a fictional chat, calendar, checkout or notification screen. Preview and export share the same local canvas. No real chat or private desktop is recorded. Prices use integer cents. A still can also be exported as PNG. For posts, choose **Create draft with this idea**, then **Prepare for review** and inspect the resulting MP4 before attaching it.
- **Existing memes and reactions** use the suggested public search phrase. Choose a GIPHY match and check the rights before sharing. A captioned meme can combine the selected clip with the proposed lines on this Mac.
- **Live action** uses Muse Video 2 when performance adds something. Select **Open in Muse Video 2** for the picked scene. Use natural dialogue or a short caption if it helps. An additional critic reviews the exact direction, including edits, before the app reserves any paid job. The app still verifies the price before submitting.
- **Text or a pass** can leave the post without media. Copy the text for manual use. Circle’s existing automatic X and LinkedIn publishing flow for formats requires an attachment. A scheduled pass keeps the copy in Formats as a draft.

The original reference picker is still available for an explicit Muse direction. A saved video stays in place during comparison. The writer and critic are separate requests to the configured model. Their choices are suggestions. Watch the final output to check the timing, wording and any generated footage.

The scene editor accepts up to 1,200 characters. The writer describes the performers’ roles, clothing, posture and eye lines, then places the action in a specific space with practical light and a recognizable prop. Each reference has a six-second shot plan. The first two seconds establish the situation, the next two show a choice, and the last two let the detail register. The Mac includes those directions when pricing and submitting the video, including when you edit a scene. An existing rendered clip keeps its original footage.

1. Edit the scene direction and select **Check credit cost**. Circle includes the same fixed style with the scene for both the estimate and generation, even for an older or edited draft. Existing videos stay unchanged. Only the scene, style and movie settings go to Higgsfield. Never put private instructions or personal data in the scene.
2. Select **Generate** at the displayed credit price. Circle checks the cost again and requests one six-second 16:9 video from `muse_video_2_0`. It never chooses another model. The personal service saves the prompt, estimate and job reference. Only one job may be linked to a draft at a time.
3. Reopening the package checks the existing job. An interrupted submission can be recovered with the job ID from the selected creator workspace. Check the provider history before unlinking. Unlinking never cancels a remote generation or issues a refund.
4. Play the MP4, listen to the sound and edit its description. Use **Add video to review** or **Replace video in review**. Both destinations use the existing native MP4 flow. The workspace stores the selected file and its digest in the review record. The 12 MiB limit applies. A provider URL alone cannot authorize a delivery.
5. Check the saved video, post and source reply in **Today**. Edits keep the chosen clip and require fresh approval. **Restore original** returns to the local visual for the same draft. No generation, search or preview publishes a post.

## Offline checks

Run `python tests/media.py` from the project folder with Python Playwright and Chromium installed. Set `CHROMIUM_PATH` to select a browser executable. If ffprobe is available the test checks actual encoded frame dimensions, count and timing. It uses a local save stub and never posts to a network.

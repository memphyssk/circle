# Ask Me

Your agent starts with the accounts already paired in Settings. A saved account can be offline while Chrome is closed or signed in to a different profile. The two status cards distinguish these situations from a missing pairing.

## Automatic profile generation

Circle Bridge checks the paired [LinkedIn profile and original posts](LinkedIn-owner.md). Circle builds a separate X writing profile from verified public posts on your X account. You can use either network on its own. If both are paired, Circle scans one at a time. Circle manages its own tabs. You can keep using your regular window while it reads.

The Mac validates account ownership, removes duplicate entries and saves evidence. Your selected OpenAI connection analyzes your material and produces a profile, writing voice, recurring subjects and likely audience. If no writer is connected, choose **Settings → Accounts → OpenAI** once. Circle saves the evidence and resumes automatically. It does not substitute a local estimate. Large histories can use several requests, consuming plan quota or API credits.

The synthesis uses up to 500 original posts for each account with up to 3,000 characters per post. It excludes other authors, reshares, pasted writing samples and private interview answers. A partial LinkedIn profile is possible with just the verified sections or just the writing. Review the coverage and selected examples before relying on an inference.

Use **Refresh from Chrome** to repeat the read. **Retry analysis** uses saved evidence when the AI service failed. The last successful profile remains available while new material is being checked. Pausing the agent stops automatic work. An identity change invalidates an in-progress scan.

## Optional interview

When both LinkedIn profile details and original writing are available, expand **Optional interview** to refine the agent’s guidance. Leaving the interview closed does not prevent the agent from building or using a profile.

The connected writer offers a **Counterpoint** and a **Creative** answer using the question, your writing profile and relevant examples. Select either answer to put it in the editor. You can edit it, choose **Undo**, or ask for a **New pair**. **Save answer** records your choice. Suggestions you leave unused have no effect on future guidance.

## Set the pace

Circle offers up to three questions per day by default, one at a time. Choose one per day or **Only when I ask**. There are no interview pop-ups. Use **Choose a question** to focus on a specific decision, or **Ask another question** to keep going after the daily prompts. Postpone a question for a week, skip it, or restore skipped questions later. Skipping and postponing use a prompt for the day.

Type, select a starting answer and edit it, or use **Record answer**.

Questions cover professional goals, business fit, regions, audiences, relationships, experience, writing voice, admired people and boundaries. Other questions challenge an assumption or revisit what happened after a post. Follow-ups draw on saved answers and new writing. Older answers can return for review after 90 days. Treat any suggested interpretation as a question to test.

## Voice answers

Choose **Record answer** in Ask Me or **Record** under a writing field. The first time, allow Speech Recognition and Microphone access in macOS. Start speaking when you see **Listening**. Choose **Stop** to edit the transcript or **Record more** to add another segment. Each segment lasts up to 55 seconds. **Cancel** discards the recording and leaves the original field unchanged.

Use **Insert text** to add the transcript to the end of your draft. Select the words you want to replace before recording to use **Replace selection** instead. You can edit the result and save your answer as usual.

Circle uses Apple Speech and requests on-device transcription whenever supported. If local transcription is unavailable, Apple may process the audio on its servers. Circle keeps no audio files. No API key is needed. If recording is unavailable, the transcript editor offers Mac Dictation, which uses your Keyboard settings.

## Control what your answers influence

- **Private** is the default. Private answers can guide planning, discovery and business ranking. A connected writer may receive private planning context. Public writing prompts exclude those answers.
- **Allow this answer to guide public writing** is offered for selected fields. Only enable it when the wording is suitable for public use. Public guidance can influence a future post or reply. It never approves or publishes one.
- For topics to avoid, list short keywords separated by commas. These help filter local suggestions. Review all outgoing material even when you set a preference.
- Expand **Your answers** to correct, change the scope of or remove an answer. Changes apply to future work. Existing drafts stay unchanged.

## Review and reset

**Profile and writing evidence** shows verified examples and the source of the profile. A suggested interpretation can be dismissed with **That assumption is wrong**. Model observations guide writing style and private planning. They never authorize or publish a post.

**Clear interview** removes the LinkedIn profile snapshot, answers, planning feedback and critiques. Previously collected posts and drafts remain. While the account is paired, automatic scanning can rebuild the profile. Unpairing a network removes its observations and writing profile. Use **Pause agent** to stop automatic checks temporarily.

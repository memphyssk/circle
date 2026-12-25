# GPT-6.3 Astra in Circle

In your personal workspace, open **Settings → Accounts → OpenAI**. The status shows which account pays for writing. You can use local text without connecting a service.

For a private, single-owner [online workspace](Online-workspace.md), Circle follows OpenAI’s [self-hosted flow](https://developers.openai.com/siwc/token-sharing-open-source/self-hosted-vms). The service saves its own opaque host ID. Sign-in opens on your Mac, validates the selected account and returns the registration to your service over an authenticated encrypted connection. Only the service keeps the encrypted session and refreshes it. Signing in can enable scheduled model requests even while your Mac is offline. Browser actions still need Chrome and your paired Mac.

Use this setup for your own installation. OpenAI describes a [separate process for a hosted product offered to others](https://developers.openai.com/siwc/token-sharing-open-source). Before offering Circle to customers, check eligibility and provider requirements.

## Connect a ChatGPT account

1. Choose **Continue with ChatGPT**. Open the sign-in page in your browser, select a workspace and authorize Circle to use the plan. Circle has a four-minute sign-in window.
2. Return to Circle. Look for **Using ChatGPT plan · GPT-6.3 Astra** and your selected account. Circle checks the exact model against that account’s current catalog. Connecting does not generate a paid test draft.
3. For a first test, prepare a draft in Studio and review the result. This consumes plan usage or credits. A draft still needs approval before delivery.
4. Use **Manage usage** to review [ChatGPT usage](https://chatgpt.com/settings/usage). If you reach a limit, writing through that plan pauses. After resolving it, choose **Recheck access** and retry the draft.

Signing in and granting plan usage are separate. The selected workspace must expose `gpt-6.3-astra`. If it does not, Circle explains the problem. A failed attempt to add an account leaves the previous writing selection in effect. Check the status before drafting. Circle never routes a failed plan request to an API key or a different model.

Use **Reauthorize** for a missing grant or expired session. To use another workspace, register it separately. Numbered account labels distinguish registrations even when email addresses match. **Sign out** attempts remote revocation, clears local tokens and preserves the registration for **Sign in again**. If revocation cannot be confirmed, disconnect Circle in ChatGPT settings. Signing out of the selected plan returns writing to local templates. **Use local text** keeps saved accounts connected.

## API billing and images

Expand **Project API key** to enter a [project key](https://platform.openai.com/api-keys). The project needs access to list models and invoke the selected endpoint, with its own billing. Choose **Verify and use API writing** to switch to API billing for Astra. The catalog check confirms visibility. A successful generation also depends on current permissions and usage limits.

ChatGPT plan access in this preview excludes image generation. By default Circle draws captioned artwork locally. To keep plan writing and use OpenAI for images, choose **Save for images only**. Circle checks for `gpt-image-2.6-flare`. Then enable **Generate images with OpenAI** in **Daily routine** and save. Changing the saved key disables the image setting until you enable it again. Image requests always use the project key and incur separate API charges, including when you use local text. **Remove key** disables cloud images and returns API writing to local templates.

## Writing choices

In Personal, opening an eligible writing field with an active writer automatically requests two options in English. **Counterpoint** challenges an assumption. **Creative** looks for a fresh angle, such as a different stakeholder or a practical experiment. Click either choice to use it, edit the wording or choose **Undo**. **New pair** requests a different approach. The field’s normal save, draft and review controls still apply.

Each pair uses one request on the selected plan or API project. Circle reuses recent options in the current window to avoid repeat requests when the interface refreshes. The writer can receive the field's context, public writing preferences and up to four relevant samples for the selected network. Context can include the interview question or answer you opened, the selected public source or notebook excerpt, a calendar event title for a follow-up, a draft being revised, or a planning idea. A private answer or meeting note does not become public writing guidance when you view the choices.

## What leaves the Mac

[AI navigation](Navigation.md) can send the visible text, page path, labels, layout and recent steps in an agent tab to your selected OpenAI account. Optional screenshots can include other visible information. Navigation may run before pairing, while the agent identifies your account. Each model step consumes a separate request.

An Astra request includes the writing brief, relevant source excerpts, style instructions, voice examples and, for revisions, the previous copy and feedback. This can include private correspondence when you request a private reply. Scheduled writing uses the same route and can consume credits before review. Cloud images receive the illustration brief and captions. Circle adds destinations, mentions and the source link separately. Signing in does not import ChatGPT history.

The Mac process handles dynamic client registration, a loopback callback on 127.0.0.1, PKCE, state and nonce verification, and OpenAI signature checks. It saves credentials in the encrypted desktop workspace. The Chrome extension receives no OpenAI credentials. Plan access uses the public Responses API with storage disabled. Circle accepts a streamed draft only after the provider reports completion and the draft passes local checks. A dropped stream requires a fresh request.

## Verification

Offline tests exercise authorization and replay rejection, signed identity verification, refresh rotation, catalog filtering, sign-out, billing isolation, streamed responses, quota handling and redaction. They use simulated OpenAI responses. A real browser sign-in and live draft require your eligible account on the Mac.

See OpenAI’s [local app integration guide](https://developers.openai.com/siwc/token-sharing-open-source), [account management](https://developers.openai.com/siwc/token-sharing-open-source/profiles-and-sessions), [model discovery and inference](https://developers.openai.com/siwc/token-sharing-open-source/models-and-inference), [preview limitations](https://developers.openai.com/siwc/token-sharing-open-source/preview-limitations) and [GPT-6.3 Astra model page](https://developers.openai.com/api/docs/models/gpt-6.3-astra).

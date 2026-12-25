# Calendar and meeting briefs

In Demo, open Calendar and switch between Upcoming and Recent. Try saving a note or preparing a LinkedIn message. These meetings and contacts are fictional.

In an [online workspace](Online-workspace.md), Google sign-in opens on the Mac. The service receives the grant and handles sync. Importing an ICS file sends the calendar text to the service. Saved events, meeting notes and follow-up cards are stored in the encrypted workspace.

## Connect your primary Google calendar

1. Open the [Google Cloud console](https://console.cloud.google.com/). Choose a project, enable the Google Calendar API, and configure Google Auth Platform. Add your Google account under test users if your external app is in testing.
2. Use a **Desktop app** OAuth client. If Circle already has a Gmail desktop client, you can use the same project and client. Calendar requires a separate consent flow.
3. In Personal, open Calendar and choose **Connect using Gmail client** or enter the desktop client ID and client secret. If a calendar file is present, open **Sources** first.
4. Complete consent in your system browser. Return to Circle and check the account and sync time. Use **Refresh** for an immediate check. The daily routine also refreshes a connected calendar.

Circle requests `openid`, `email` and `https://www.googleapis.com/auth/calendar.events.readonly`. The Google grant permits reading events on accessible calendars. Circle requests the primary calendar only. It cannot edit events or send invitations. Desktop sign-in uses an ephemeral loopback port on 127.0.0.1 and PKCE. The workspace stores credentials with its settings and validates the signed-in account on refresh. Reconnect after a revoked or expired grant. To change accounts, disconnect first.

## Prepare and follow up

- Circle shows meetings that overlap the past seven days or next fourteen days, including expanded recurring instances from Google. Routine, birthday and Gmail-created events are included. Each refresh reads up to four pages of 100 events. A notice indicates additional results. Check Google for the complete calendar.
- Exact attendee email matches bring in saved notes, last touch and recent public activity. Declined attendees, rooms and large guest lists are excluded. Keep a private note on an event. A local title-based prompt suggests a question to ask. Event descriptions, attachments and conferencing details are excluded.
- Once a timed meeting ends, edit the suggested message and copy it, or add it to **Today** for LinkedIn approval if the attendee has a saved LinkedIn profile and your account is paired.
- With live LinkedIn writes enabled, a successful Google refresh can prepare up to two follow-ups per day within the existing 20-card limit. Eligible meetings ended in the last 24 hours and have one visible guest matching an unmuted Tier 1 contact. File imports never queue messages automatically. Calendar has no independent sending path.
- Refresh replaces the Google snapshot after a successful read. Removed events lose their notes, and removed or changed events close pending follow-up approvals. **Sources → Disconnect** clears Calendar credentials from Circle and removes the Google snapshot. To revoke Google's grant, visit [Google Account connections](https://myaccount.google.com/connections). Revoking access for a shared project may also affect Gmail.

## Meet people while traveling

Open **Calendar** to see travel alongside meetings. Circle reads explicit calendar entries such as “Flight to New York (JFK)”, “Trip to Paris”, “Conference in London”, or a “Business trip” with a city in the location. Ordinary appointments, virtual meetings and social posts cannot create visits. Unrecognized or ambiguous labels may be skipped. Older manually entered plans remain archived and no longer drive suggestions.

A matching event shows **Meet in** with the city, time zone and people from your guest list or contacts whose profile or notes mention the city. **Opportunities → Plan meeting** opens the same event with the person selected. A contact mention gives a reason to ask if someone is nearby.

Choose coffee, a meeting or dinner and an open time. Circle uses the event clock, or the Mac clock for events without a specified zone, and the arrival clock on flights and trains. Flight suggestions start after arrival on the arrival day. Other visits use the calendar dates. Busy events, all-day blocks and held invitations reserve time with a 15-minute buffer. Events marked free leave the time available. Circle checks your own calendar and uses up to 32 contact matches per event.

**Draft invitation** adds the message to **Today** for approval. Calendar changes, cancellations, conflicting commitments and disconnection close affected pending invitations. After a confirmed delivery, record **Accepted** or **Declined** on the event. **Save .ics** exports a private reminder for an accepted invitation.

## Import a file

Choose or paste a UTF-8 `.ics` calendar up to 512 KB. Circle uses up to 400 eligible events with a UID and a start time. Export individual events or expanded occurrences. Unexpanded recurrence rules are skipped. UTC, standard IANA time zones, floating local times and all-day dates are supported. A successful import replaces the previous file snapshot. A cancellation-only update removes just the matching imported events. The file does not stay linked to its source. Remove it under **Sources**. Google and file imports are separate, so avoid importing the same meetings twice.

## References and verification

See Google's [desktop OAuth guide](https://developers.google.com/identity/protocols/oauth2/native-app), [Calendar scopes](https://developers.google.com/workspace/calendar/api/auth) and [event listing](https://developers.google.com/workspace/calendar/api/v3/reference/events/list). Automated tests use simulated Google responses and fictional meetings. Live sign-in requires your own desktop client and Google account.

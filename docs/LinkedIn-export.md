# Import your LinkedIn export

1. Request a [larger LinkedIn data archive](https://www.linkedin.com/help/linkedin/answer/a566336) that includes connections. Keep the original ZIP. A single extracted CSV works too.
2. In your personal workspace choose **Sources → LinkedIn archive → Choose LinkedIn file**. Use your own export. Pairing LinkedIn first helps identify which messages you sent. An export import does not require Chrome.
3. Inspect recognized groups and a small sample. Choose which groups to keep. The preview lives in memory for up to 15 minutes. Cancel to discard it. If the active account or contact identities change, open the archive again.
4. Click **Import selected**. Review the counts for new, updated, skipped and conflicting records. Open **People**, choose **LinkedIn export**, then search for a name, company or role. Star only the contacts you want in Tier 1. The import does not visit profiles, request connections or approve any action.
5. Use **Sources → Search activity** to revisit earlier writing and reactions. Open **Relationships** for matched recent conversations and **Studio** for your writing samples. A newer export can be imported the same way.

![Choose the sections of an export](images/export-preview.png)

## What gets used

| Export | Use in Circle |
| --- | --- |
| Connections.csv | Names, profiles, available emails, roles, companies, notes and dates. Preview and People use exact normalized profile identity or a unique compatible email. |
| Shares.csv | Local excerpts. Only explicitly public posts automatically contribute writing samples. A public permalink can also enter posting memory. For other posts, choose **Use as writing example** to make the excerpt available to your connected writer. |
| Comments.csv and Reactions.csv | Local searchable excerpts, dates and available LinkedIn links. |
| Invitations.csv | Local history and suppression of repeated suggestions when an outbound profile is identified. |
| messages.csv | Optional recent one-to-one timeline excerpts. Group conversations, uncertain directions, undated entries and unmatched profiles are skipped. No message text enters public samples. |
| Profile.csv, Positions.csv, Skills.csv, Email Addresses.csv | Optional personal background. Selected headline, industry, skills and positions can guide writing. A profile email never authorizes Gmail. |

Existing manual names, notes, stars and mutes are preserved. Conflicting identities are skipped. A name alone cannot join two contacts. Rows with only a name and no usable identifier remain local records. Changed company or date details on such rows can appear as another contact in a future export. Reimporting does not delete people who disappeared from a later file. Use **People** to correct identities.

## Storage and limits

The native picker provides a local path. Circle streams recognized CSVs without extracting the archive. Only selected records enter the encrypted workspace. Raw ZIP files stay where you saved them. A connected AI writer can receive eligible writing samples, selected background and contact context for Ideas. The export is never sent wholesale to the provider.

The importer supports ZIPs up to 2 GiB, 25,000 members and 256 MiB of recognized CSV data, with a maximum of 50,000 contacts and 250,000 input activities. Keep English column headings when possible. Local history retains the most recent 5,000 activity excerpts and up to 5,000 matched messages from the past year. The writing library is limited to 48,000 characters. Very large exports may take time to process. Unknown files, including media, are ignored. LinkedIn can omit email addresses or change export layouts. Check the preview before committing.

Unpairing LinkedIn clears its imported activity, profile background and writing samples. It keeps saved contacts and their role information. Keep your original export if you might need to reimport.

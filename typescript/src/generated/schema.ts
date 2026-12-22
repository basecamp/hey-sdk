// Generated from openapi.json and behavior-model.json. Do not edit.
export interface paths {
    "/accounts/{accountId}/billing.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The plan an account is on, as haystack's billing page shows it: the subscription, the
         *     card on file, HEY for Families, the invoices and the web pages a change of any of them is
         *     made on. Account owner, in sudo; Queenbee is asked for the invoices.
         */
        get: operations["GetAccountBilling"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/cancellation.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Close the account, as HEY web's cancellation page does; it answers 204. Account owner, in
         *     sudo. A paid account whose HEY renewal is running is a 409 {"error": "renewal_active"} with
         *     nothing written: that renewal is canceled on the web first, at GetAccountBilling's
         *     urls.renewal. Never retried.
         */
        post: operations["CreateAccountCancellation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/catchall.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get whether an account's Catch-all is on (Accounts::CatchallsController#show). Only the
         *     account's owner can read it, and only on an account that can have one (on its own domain)
         *     or that still has one on; anyone else is refused with a 403.
         */
        get: operations["GetCatchall"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * @description Flip an account's Catch-all, exactly as HEY web's toggle does, answering its state after
         *     (Accounts::CatchallsController#update). Owner-only, and turning it on needs an account on its
         *     own domain; both are refused with a 403. Turning it off hides what it caught until it is
         *     turned back on; HEY deletes caught mail 90 days on.
         */
        patch: operations["ToggleCatchall"];
        trace?: never;
    };
    "/accounts/{accountId}/closed.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description A closed account, as HEY's closed page shows it: when it and its backups are deleted,
         *     whether it may be deleted now, and the web pages it is reopened and forwarded from. Any
         *     user of a closed account; an open one is redirected.
         */
        get: operations["GetClosedAccount"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/deletion.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Delete the account for good, as HEY's deletion page does, and end the session; it answers
         *     204. The account's owner (403 otherwise). An open account is closed first, which needs
         *     sudo (a 403 {"error": "sudo_required"} asks for it) and cancels a running card renewal;
         *     a closed one needs neither. A `confirmation_phrase` other than "DELETE" is a 422
         *     {"error": "confirmation_phrase"}, and an account HEY will not delete yet a 403. HEY answers
         *     JSON only to a HEY-Native app; any other client is redirected, and only a closed account
         *     is deleted. Never retried.
         */
        post: operations["CreateAccountDeletion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/domains/extenzions/{extenzionId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * @description Delete an extenzion. The id is the extenzion's contact id, the one its app_url
         *     carries. Answers 204; forbidden when the caller cannot edit the extenzion.
         */
        delete: operations["DeleteExtenzion"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/exports.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The person's own exports of the account that have not expired, newest first, and the
         *     kinds being exported now. Any user of the account, in sudo: a 403
         *     {"error": "sudo_required"} asks for it, and a token that cannot enter sudo is a plain 403.
         */
        get: operations["ListAccountExports"];
        put?: never;
        /**
         * @description Start an export of one kind, which HEY prepares in the background and emails the person
         *     about when it is ready, and answer it 201. Where one of that kind is still pending or
         *     processing, HEY starts no second and answers 409 {"error": "..."} with the sentence the web
         *     shows. Any user of the account, in sudo, as ListAccountExports. A kind HEY does not export
         *     is a 400. Never retried.
         */
        post: operations["CreateAccountExport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/exports/{exportId}/download.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Where a processed export is downloaded: a signed storage address good for 24 hours,
         *     which whoever holds it downloads the export with. HEY answers JSON only to a HEY-Native
         *     app; for one, an expired export is a 410 {"error": "expired"}, and one whose file is gone
         *     or that is not the person's a 404. Any other client is redirected to the file itself,
         *     which this operation does not follow: the 3xx is an error carrying its status, rather than
         *     a download of the whole archive into a decoder that expects JSON.
         */
        get: operations["GetAccountExportDownload"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/families.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The account's HEY for Families plan: whether this account organizes it, who is in it and
         *     who is invited, and how many places are left. A HEY-Native app is answered 404 for an
         *     account in no family; any other client is redirected to the page that starts one. A
         *     refusal of the account (not subscribed, or a HEY for Domains account) is a 403
         *     {"error": "..."} for a HEY-Native app and a redirect for anyone else.
         */
        get: operations["GetAccountFamily"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/family_invitation_acceptances.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Accept the account's HEY for Families invitation, the one GetAccountFamilyInvitation read,
         *     as HEY's acceptance page does: the account joins the family, a closed one is reopened, and
         *     the organizer is emailed. It answers 204. HEY answers JSON only to a HEY-Native app; for
         *     one, an `invitation_id` other than the account's invitation is a 409
         *     {"error": "invitation_id"} with nothing written, a refusal a 422 whose error is the
         *     sentence the web shows (an App Store subscription to cancel first, say), and an account
         *     with no invitation a 404. Any other client is redirected. Never retried.
         */
        post: operations["CreateAccountFamilyInvitationAcceptance"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/family_invitation_acceptances/new.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The HEY for Families invitation waiting on the account, as HEY's acceptance page shows it:
         *     who sent it, whether joining ends what this account pays for itself, and the app store
         *     still renewing it. Any user of the account. For a HEY-Native app an account with no
         *     invitation is a 404; any other client is redirected to the billing page.
         */
        get: operations["GetAccountFamilyInvitation"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/invoices/{invoiceId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Where an invoice is read: the signed Queenbee address haystack's invoice page redirects to.
         *     Account owner; no sudo.
         */
        get: operations["GetAccountInvoice"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/accounts/{accountId}/paid_status.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Who bills the account and until when, as the apps' billing screens show it, read from
         *     what HEY last heard from billing and never waiting on it. The account's owner alone (403
         *     otherwise); a closed account answers too, but a deleted or suspended one is a 404. No sudo.
         */
        get: operations["GetAccountPaidStatus"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/advanced_search.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get the options the advanced search refine form offers.
         *
         *     Advanced search: message matches grouped by topic as the search page shows them —
         *     the topic, its posting id, and the matching entries as summaries (no bodies; read a
         *     message with GetMessage). Refinements are the same query parameters the page uses.
         *     The next page, if any, is a Link header.
         */
        get: operations["AdvancedSearch"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/advanced_search_filters.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The advanced search refine form's options: boxes, date ranges, labels and attachment kinds. */
        get: operations["GetAdvancedSearchFilters"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/autocompletable/contacts/addressable.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The recipients HEY suggests in a composer's To, Cc and Bcc fields: the
         *     contacts the identity recently addressed, then every other contact by name,
         *     then "Everyone at …" for each active account with a domain, then the
         *     identity's contact groups. Order is HEY's and is meaningful.
         *
         *     Each row is a bare array of strings, `[value, label]` or
         *     `[value, label, detail]`: `value` is one address for a contact, or the
         *     comma-joined addresses of an account's people or a group's members; `label`
         *     is the name to show (the address itself when there is no name); `detail` is
         *     "@domain" for an account and "Contact group with N people" for a group.
         *     An account with nobody but the identity on it (unless `include_self` is
         *     true) and a group with no members still get a row, with an empty `value`.
         */
        get: operations["ListAddressableContacts"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List all boxes */
        get: operations["ListBoxes"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes/{boxId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get a specific box */
        get: operations["GetBox"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes/{boxId}/designations.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Designate a contact to a box, so everything they send lands there */
        post: operations["CreateBoxDesignation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes/{boxId}/designations/{designationId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Remove a designation from a box. The id is the designation's, not the contact's. */
        delete: operations["DeleteBoxDesignation"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes/{boxId}/glance.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description When The Feed or Paper Trail was last glanced at, for the account the request is narrowed
         *     to: the moment its "New since you last visited" line stands at, null if never. `description`
         *     is that line's words. Any other box, or a demo account's, answers 404.
         */
        get: operations["GetBoxGlance"];
        put?: never;
        /**
         * @description Record a glance at The Feed or Paper Trail, as each visit does on the web, for the account
         *     the request is narrowed to: the line moves to just after the box's newest posting (never
         *     past the start of this second), and a box with no postings is left as it is. 204 with no
         *     body; any other box, or a demo account's, answers 404.
         */
        post: operations["RecordBoxGlance"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes/{boxId}/groups.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List the Set Aside groups in a box */
        get: operations["ListBoxGroups"];
        put?: never;
        /**
         * @description Create a Set Aside group out of a selection of postings.
         *
         *     This endpoint does not split a comma-joined posting_ids string — send an array.
         */
        post: operations["CreateBoxGroup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes/{boxId}/groups/{groupId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Read one Set Aside group with the postings in it.
         *
         *     The postings are paged like a folder's: newest observed first, 30 to a page, with the
         *     next page in the Link header and the total in X-Total-Count.
         */
        get: operations["GetBoxGroup"];
        put?: never;
        post?: never;
        /** @description Break up a Set Aside group, moving its postings back to Previously Seen */
        delete: operations["DeleteBoxGroup"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes/{boxId}/observation.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Mark everything in a box as seen. The work is queued, so the effect is eventually consistent. */
        post: operations["MarkBoxSeen"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/boxes/{boxId}/postings/changes.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Read what changed among a box's postings since a point in time.
         *
         *     This is the incremental sync feed the mail clients follow rather than re-reading a
         *     box. `since` is an ISO 8601 timestamp with milliseconds and is exclusive, and `v` is
         *     the client's contract version — the server answers 409 when the caller is too far
         *     behind for an increment to carry the difference, which means read the box in full
         *     instead. A box's own `posting_changes_url` carries the `since` and `v` to start from,
         *     and the `Link` header names the next page while one remains and the next `since`
         *     cursor on the last page.
         */
        get: operations["GetBoxPostingChanges"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/bubble_up.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the Bubble Up box */
        get: operations["GetBubblebox"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/bulk_replies.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Send one reply to every entry. Answers what was sent, not the replies themselves:
         *     delivery is queued, and delayed while undo is still possible.
         */
        post: operations["CreateBulkReply"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/bulk_replies/new.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Work out which entries a bulk reply would answer. HEY replies to the last replyable
         *     entry of each thread, skipping threads with no reply address, so the postings you hold
         *     are not the entries you send to — this resolves them.
         */
        get: operations["NewBulkReply"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/autocompletable/attendable_contacts.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The people a calendar event's attendee field suggests: every approved contact the identity
         *     can reach, by name, without the identity's own addresses unless `include_self` is true. Each
         *     row is a bare array of two strings, `[email_address, name]`; `name` is the address itself
         *     when the contact has no name.
         */
        get: operations["ListAttendableContacts"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/days.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the days from a date onwards. The server picks how many, so this is a window
         *     rather than a page: read the next one by asking from the last day's date.
         */
        get: operations["ListCalendarDays"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/days/{day}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get one day */
        get: operations["GetCalendarDay"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/days/{day}/habits/{habitId}/completions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Complete a habit for a day */
        post: operations["CompleteHabit"];
        /** @description Uncomplete a habit for a day */
        delete: operations["UncompleteHabit"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/days/{day}/journal_entry": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get journal entry for a day. A day with no entry answers 204 and no body, which every
         *     SDK reads as no result (nil, None, null or undefined) rather than an error.
         */
        get: operations["GetJournalEntry"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * @description Update the journal entry for a day: writes it, creating it if the day has none, and
         *     answers the entry as a recording. Empty content removes the entry instead, and HEY then
         *     answers 204 with no body — which is not this shape, so send that through the SDK's own
         *     journal wrapper rather than here.
         */
        patch: operations["UpdateJournalEntry"];
        trace?: never;
    };
    "/calendar/events/{eventId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Delete a calendar event, cancelling it for every attendee. Answers 204. */
        delete: operations["DeleteCalendarEvent"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/events/{eventId}/occurrences/{occurrence}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * @description Delete one day of a repeating event, or that day and every one after it.
         *     Answers 204. A single day becomes an exception in the series' schedule; with
         *     apply_to_future the series is truncated at the day before, or destroyed if this
         *     was its first day.
         */
        delete: operations["DeleteCalendarEventOccurrence"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/events/{eventId}/outbound_replies.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Reply to an event on the person's calendar that they were invited to (RSVP). accepted,
         *     tentative and declined mail the organizer the answer; needs_action and delegated record
         *     the person's attendance without mailing anyone. A decline on a calendar nobody else is on
         *     deletes the event; on a shared one the decline is recorded and the event stays. 404 for an
         *     event not on the person's calendars, 422 for a status that is none of these or a sender
         *     address that is not the person's, 400 without calendar_event_outbound_reply. A scoped
         *     token needs send, as well as read.
         *
         *     HEY answers a reply with a redirect and no body, 302 or 303: to the event,
         *     /calendar/events/{eventId}, or to the calendar, /calendar/events, when a decline deleted
         *     the event. HEY answers with other redirects when it recorded nothing: to the family
         *     reactivation page when the account's family organizer has to reactivate it. So this
         *     follows no redirect, and a 3xx is an error carrying its status; only a redirect to the
         *     event or the calendar is the reply. The Go, Rust, Kotlin and Swift conveniences read the
         *     Location and answer the reply or an error that says it was not made; TypeScript's error
         *     carries the Location for a redirect on the API's origin, which calendarEventReplied
         *     reads.
         *
         *     Open-world: it mails the organizer. Not resent after a failure, as no open-world write is.
         */
        post: operations["ReplyToCalendarEvent"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/habits.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Start a new habit. Answers the created habit as a recording. */
        post: operations["CreateHabit"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/habits/{habitId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Delete a habit. habitId is the recording's id. */
        delete: operations["DeleteHabit"];
        options?: never;
        head?: never;
        /** @description Edit a habit. habitId is the recording's id. */
        patch: operations["UpdateHabit"];
        trace?: never;
    };
    "/calendar/habits/{habitId}/stop.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Pause a habit, so it stops appearing on the calendar */
        post: operations["StopHabit"];
        /** @description Resume a paused habit */
        delete: operations["ResumeHabit"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/ical/file_uploads.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Import a calendar file into one of the person's own calendars: `ical_file` is the signed id
         *     of a direct upload of a `text/calendar` file. HEY imports it in the background, so the events
         *     arrive as the import makes them. 404 for a calendar that is not the person's or one that
         *     mirrors a feed, 422 for a file that is empty or not `text/calendar`, 400 without
         *     calendar_ical_upload_file.
         *
         *     HEY answers an import with a redirect and no body, to the calendar's weeks, /calendar/weeks.
         *     It answers with other redirects when it imported nothing: to the family reactivation page
         *     when the account's family organizer has to reactivate it. So this follows no redirect, and a
         *     3xx is an error carrying its status; only a redirect to /calendar/weeks is the import. The
         *     Go, Rust, Kotlin and Swift conveniences read the Location and answer the import or an error
         *     that says it was not made; TypeScript's error carries the Location for a redirect on the
         *     API's origin, which icalFileImported reads.
         */
        post: operations["CreateIcalFileUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/identity/first_week_day": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Set which day the identity's calendar weeks start on. Answers the stored
         *     preference. The write reaches every HEY client — web, mobile and this SDK
         *     read the same identity preference.
         */
        put: operations["UpdateFirstWeekDay"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/journal_entries": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List journal entries newest first. The next page, if any, is a Link header.
         *     Pass q to search journal entry content.
         */
        get: operations["ListJournalEntries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/ongoing_time_track.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the ongoing time track (404 = no active track; see ADR-004) */
        get: operations["GetOngoingTimeTrack"];
        put?: never;
        /**
         * @description Start a new time track. Takes no body: haystack's
         *     Calendar::OngoingTimeTracksController#create ignores request parameters and
         *     starts a track with defaults; use UpdateTimeTrack to set notes and category_title,
         *     which also stops the track.
         */
        post: operations["StartTimeTrack"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/time_tracks.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List tracked time — completed tracks only, newest-ended first.
         *
         *     A running track is not here; read that with GetOngoingTimeTrack. The next page, if
         *     any, is a Link header, and the last page carries none, so a nil Link is the end of
         *     the list rather than an error.
         *
         *     category_id narrows the list to one category and 404s if the calendar has no
         *     category by that id.
         *
         *     The calendar's categories come back alongside the tracks, so showing or applying the
         *     filter does not need ListTimeTrackCategories as well.
         */
        get: operations["ListTimeTracks"];
        put?: never;
        /**
         * @description Record a finished stretch of time.
         *
         *     JSON callers send the fields flat; Rails wraps them into calendar_time_track itself.
         */
        post: operations["CreateTimeTrack"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/time_tracks/categories.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List the calendar's time track categories, alphabetically */
        get: operations["ListTimeTrackCategories"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/time_tracks/{timeTrackId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Update a time track (stop by setting ends_at to current time).
         *
         *     Every update completes the track, whether or not ends_at is sent, so this cannot
         *     be used to adjust a running track: it stops it.
         *
         *     Only the fields sent are written, so a partial update leaves the rest of the track
         *     alone. A starts_at or ends_at the server cannot parse is a 400, not a 422.
         */
        put: operations["UpdateTimeTrack"];
        post?: never;
        /** @description Delete a time track. The id is the recording's. */
        delete: operations["DeleteTimeTrack"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/todos.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Create a calendar to-do */
        post: operations["CreateCalendarTodo"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/todos/{todoId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Delete a calendar to-do */
        delete: operations["DeleteCalendarTodo"];
        options?: never;
        head?: never;
        /**
         * @description Edit a calendar to-do. todoId is the recording's id, and every field of the payload
         *     is optional: haystack's `wrap_parameters` accepts title, focused and starts_at, and
         *     changes only what is sent.
         */
        patch: operations["UpdateCalendarTodo"];
        trace?: never;
    };
    "/calendar/todos/{todoId}/completions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Complete a calendar to-do */
        post: operations["CompleteCalendarTodo"];
        /** @description Uncomplete a calendar to-do */
        delete: operations["UncompleteCalendarTodo"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/weeks.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List the weeks around a date — nine of them, centered on it. */
        get: operations["ListCalendarWeeks"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/weeks/{week}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get one week */
        get: operations["GetCalendarWeek"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendar/years/{year}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get one year as the grid it is drawn as */
        get: operations["GetCalendarYear"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendars.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List calendars */
        get: operations["ListCalendars"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendars/{calendarId}/recordings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get recordings for a calendar */
        get: operations["GetCalendarRecordings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/calendars/{calendarId}/toggle": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Switch a calendar in or out of the reader's selection, and answer the selection it
         *     left behind. The selection is what every period read is scoped to, so a toggle is how
         *     a client changes which calendars a day, week or year is drawn from.
         */
        post: operations["ToggleCalendar"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/clearances.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get The Screener — the pending count, and the senders waiting when asked for them */
        get: operations["GetClearances"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/clearances/bulk.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /** @description Screen several senders out at once. ids is a comma-separated list. */
        patch: operations["BulkUpdateClearances"];
        trace?: never;
    };
    "/clearances/punt.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Clear The Screener — every pending sender is punted and reexamined on their next email */
        post: operations["PuntClearances"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/clearances/{clearanceId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * @description Screen a sender in or out of The Screener
         *
         *     designation_box_id files everything they send into that box instead of the Imbox.
         *     spam marks what is already waiting as spam and trains the filter on it.
         */
        patch: operations["UpdateClearance"];
        trace?: never;
    };
    "/clips": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Clip part of an entry. Returns the new clip.
         *
         *     HEY's account guards answer a write for an account that needs attention with a 303 to an
         *     account page; this follows no redirect, so the 3xx is an error carrying its status.
         */
        post: operations["CreateClip"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/clips.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List clips, newest first */
        get: operations["ListClips"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/clips/{clipId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Delete a clip. Returns no content. */
        delete: operations["DeleteClip"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/collections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Create a collection. Without an account_id, HEY uses your first account. Returns the new
         *     collection.
         *
         *     HEY's account guards answer a write for an account that needs attention with a 303 to an
         *     account page; this follows no redirect, so the 3xx is an error carrying its status.
         */
        post: operations["CreateCollection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/collections.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List collections */
        get: operations["ListCollections"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/collections/{collectionId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get a collection and one page of its active, accessible threads */
        get: operations["GetCollection"];
        put?: never;
        post?: never;
        /**
         * @description Delete a collection. The threads in it are left alone. Returns no content.
         *
         *     HEY's account guards answer a write for an account that needs attention with a 303 to an
         *     account page before anything is deleted; that page would read as a success, so this follows
         *     no redirect and the 3xx is an error carrying its status.
         */
        delete: operations["DeleteCollection"];
        options?: never;
        head?: never;
        /** @description Rename a collection or change its summary */
        patch: operations["UpdateCollection"];
        trace?: never;
    };
    "/contacts.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List contacts */
        get: operations["ListContacts"];
        put?: never;
        /** @description Add a contact. Answers the contact that was created. */
        post: operations["CreateContact"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/denied.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get Screened Out: the threads of the senders you screened out, newest first. */
        get: operations["GetScreenedOutTopics"];
        put?: never;
        post?: never;
        /**
         * @description Erase Screened Out: delete every thread from the senders you screened out. HEY deletes them
         *     in the background, so they can take a little while to go.
         */
        delete: operations["EraseScreenedOut"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/imports/{importId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get a contact import: how far HEY got reading its vCard file. status is "pending",
         *     "processing", "processed" or "failed"; processed_cards_count of cards_count are read.
         */
        get: operations["GetContactImport"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get a contact, with a page of the threads they are on */
        get: operations["GetContact"];
        put?: never;
        post?: never;
        /** @description Hide a contact. Nothing is deleted — RevealContact brings them back. */
        delete: operations["HideContact"];
        options?: never;
        head?: never;
        /**
         * @description Edit a contact. HEY rewrites the whole contact, so send every field: a name,
         *     address or alias left out is cleared. Answers the contact, which is not always
         *     the one addressed — promoting an alias makes the alias primary.
         */
        patch: operations["UpdateContact"];
        trace?: never;
    };
    "/contacts/{contactId}/attachments.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The files a contact sent, newest first, as the contact's files page lists them: the primary
         *     copy of each, sent from the contact or any address HEY matches to them. Paged by the Link
         *     header's `page`; a page can hold fewer files than its size, since a file whose upload is gone
         *     is left out. 404 for a contact the person cannot reach.
         */
        get: operations["ListContactAttachments"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/bundle.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Bundle a contact so their mail arrives grouped */
        post: operations["BundleContact"];
        /** @description Stop bundling a contact's mail */
        delete: operations["UnbundleContact"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/clearance.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /** @description Screen a contact in or out. Status is "approved" or "denied". */
        patch: operations["UpdateContactClearance"];
        trace?: never;
    };
    "/contacts/{contactId}/every_from.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The messages a contact sent the person, newest first, as the contact's "Just emails from"
         *     page lists them: from the contact or any address HEY matches to them, to any of the person's
         *     addresses. Paged by the Link header's `page`. 404 for a contact the person cannot reach.
         */
        get: operations["ListContactEmailsFrom"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/every_to.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The messages the person sent a contact, newest first, as the contact's "Just emails to" page
         *     lists them: from any of the person's addresses, to the contact or any address HEY matches to
         *     them. Paged by the Link header's `page`. 404 for a contact the person cannot reach.
         */
        get: operations["ListContactEmailsTo"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/merges.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Merge contacts into this one: each merged contact becomes an alias of it, and its email
         *     address and mail go with it. HEY merges up to three at a time and names the rest unmerged.
         *     A 422 merges nobody: none of the contacts can be merged into this one. HEY has no unmerge.
         */
        post: operations["MergeContacts"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/note.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Read the private note kept on a contact */
        get: operations["GetContactNote"];
        put?: never;
        post?: never;
        /** @description Clear the private note on a contact */
        delete: operations["DeleteContactNote"];
        options?: never;
        head?: never;
        /** @description Write the private note on a contact, replacing whatever was there */
        patch: operations["UpdateContactNote"];
        trace?: never;
    };
    "/contacts/{contactId}/note/typing.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Tell HEY the person is editing the contact's note right now, as HEY's page does while
         *     they type in it: HEY tells whoever has the note open, on the contact's typing stream,
         *     that they are editing it. It answers 204 with nothing, and 404 for a
         *     contact the person cannot reach.
         */
        post: operations["CreateContactNoteTyping"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/reveal.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Put a hidden contact back in the contact list */
        post: operations["RevealContact"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/uploaded_avatar.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Set a contact's avatar to an already uploaded JPEG or PNG Active Storage blob.
         *     CreateDirectUpload returns the signed blob ID this operation accepts.
         */
        put: operations["UpdateContactAvatar"];
        post?: never;
        /** @description Remove a contact's uploaded avatar and return to their default avatar. */
        delete: operations["DeleteContactAvatar"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/user": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Change the name or name tag of a user in the caller's account. Returns no content.
         *     HEY answers 422 when it blocks the name change, and then changes nothing.
         */
        put: operations["UpdateContactUser"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/contacts/{contactId}/user.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the name and name tag of a user in the caller's account, by the user's contact. */
        get: operations["GetContactUser"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/devices.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Register this app's device for pushes and answer it. A token the person has registered
         *     already is that device, now this session's, with nothing else of it changed. Signing the
         *     session out removes the device. A session ended while the request was under way registers
         *     nothing and is a 409; a missing token or platform, or an app or platform HEY has no name
         *     for, is a 422, and a body without `device` a 400.
         */
        post: operations["CreateDevice"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/devices/{deviceId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Remove a device, so HEY pushes to it no more; it answers 204. */
        delete: operations["DestroyDevice"];
        options?: never;
        head?: never;
        /**
         * @description Revise a device with the fields sent, leaving the rest as they are; it answers 204. A
         *     token another of the person's devices has, or an app or platform HEY has no name for, is a
         *     422; a body without `device` a 400.
         */
        patch: operations["UpdateDevice"];
        trace?: never;
    };
    "/domains/{domainId}/attachments.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The files people at a domain sent, newest first, as the domain's files page lists them:
         *     approved senders at the domain, one file for each distinct content. Paged by the Link header's
         *     `page`; a page can hold fewer files than its size, since a file whose upload is gone is left
         *     out. 404 for a domain the person cannot reach.
         */
        get: operations["ListDomainAttachments"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/drafts.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List draft messages */
        get: operations["ListDrafts"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/drafts/all.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * @description Trash all unsent drafts (Entries::DraftsController#destroy with id="all").
         *     Trashed drafts can be restored.
         */
        delete: operations["DeleteAllDrafts"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/drafts/{entryId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * @description Trash a draft (Entries::DraftsController#destroy). The id is the draft's entry id,
         *     as ListDrafts reports it.
         */
        delete: operations["DeleteDraft"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/forwards/new.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get a prefilled forward of an entry, as HEY's own Forward builds it: a "Fwd:" subject,
         *     blank recipients, and content holding the Name Tag of the address it goes from, if any,
         *     then a "---------- Forwarded message ---------" header naming From, Date, Subject and To,
         *     the original body in a blockquote, and each of the original's top-level files as a Trix
         *     `<figure data-trix-attachment>` naming its stored blob by sgid.
         *
         *     A forward starts a new thread of the person's own: fill in the recipients and send the
         *     content with CreateMessage, not CreateReply. CreateMessage attaches the files those
         *     figures name, the original's own rather than copies, so nothing is uploaded again; remove
         *     a figure to leave its file out, as deleting it in HEY's composer does. The sending address
         *     is picked as for a reply, the one the original came to: the prefill's sender, or its
         *     creator when it names none, is the acting_sender_id to send it as.
         *
         *     A scoped token needs read here; a HEY that predates that declaration refuses every scoped
         *     token with insufficient_scope. Saving the forward takes write, and sending it send and
         *     read, as for any CreateMessage.
         */
        get: operations["NewEntryForward"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/ical_events.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the calendar files a message carried, by when each starts, as the web's invitation
         *     card draws each: 50 files a page, ordered by attachment, and the next page in the Link
         *     header. `state` is the card's branch: `reply_received` (a REPLY; `replied_by` is who
         *     answered, when the reply names its sender), `out_of_date` (a newer revision came on
         *     `newer_entry_id`), `cancelled`, `changed` (on a calendar since an older revision),
         *     `on_calendar` (at `recording_id`) and `not_on_calendar`. The words shown are the
         *     calendar's copy when it is on one at this revision, and the file's own otherwise.
         *
         *     `invitation` is a REQUEST the person can answer, from `sender_email_address`;
         *     `reply_status` is the answer the card shows chosen. `calendars` is the picker a file not
         *     on a calendar offers, by name, with `calendar_id` the one chosen for them; a single
         *     calendar is offered alone, and none means there is no calendar to add it to. 404 when the
         *     message is not the person's.
         */
        get: operations["ListEntryIcalEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/ical_events/{icalEventId}/outbound_replies.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Answer an invitation a message carried (RSVP), from `sender_email_address`, one of the
         *     person's own addresses. accepted, tentative and declined mail the organizer the answer;
         *     needs_action and delegated record the person's attendance without mailing anyone. accepted
         *     and tentative put the event on `calendar_id`, one of the person's own calendars, or bring the
         *     calendar's copy up to this revision when it is already on one; a decline takes it off a
         *     calendar nobody else is on, which deletes it. 404 when the message, the file or the calendar
         *     is not the person's; 422 for a status that is none of these or a sender address that is not
         *     the person's; 400 without calendar_event_outbound_reply.
         *
         *     HEY answers a reply with a redirect and no body, 302 or 303, to the calendar file's page,
         *     /entries/{entryId}/ical_events/{icalEventId}. It answers the same redirect having recorded
         *     and sent nothing when the reply is not a decline, names no calendar, and the file is not on
         *     one of the person's calendars yet: the web shows "Please choose a calendar" there. Nothing on
         *     the wire tells the two apart, so give `calendar_id` for an invitation not on a calendar. HEY
         *     answers with other redirects when it recorded nothing: to the family reactivation page when
         *     the account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
         *     is an error carrying its status; only a redirect to the calendar file's page is the answer.
         *     The Go, Rust, Kotlin and Swift conveniences read the Location and answer or raise an error
         *     that says no reply was sent; TypeScript's error carries the Location for a redirect on the
         *     API's origin, which entryIcalEventAnswered reads.
         *
         *     Open-world: it mails the organizer. Not resent after a failure, as no open-world write is.
         */
        post: operations["ReplyToEntryIcalEvent"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/ical_events/{icalEventId}/sync.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Put a calendar file a message carried on a calendar, or bring the calendar's copy up to this
         *     revision. A file already on one of the person's calendars is revised there, whatever
         *     `calendar_id` says; one that is not goes on `calendar_id`, one of the person's own calendars,
         *     and without it is left as it is. Nothing is mailed. 404 when the message, the file or the
         *     calendar is not the person's.
         *
         *     HEY answers with a redirect and no body, 302 or 303, to the calendar file's page,
         *     /entries/{entryId}/ical_events/{icalEventId}, including when it left the file as it was.
         *     It answers with other redirects when it synced nothing: to the family reactivation page when
         *     the account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
         *     is an error carrying its status; only a redirect to the calendar file's page is the sync. The
         *     Go, Rust, Kotlin and Swift conveniences read the Location and answer the sync or an error that
         *     says it was not made; TypeScript's error carries the Location for a redirect on the API's
         *     origin, which entryIcalEventAnswered reads.
         */
        post: operations["SyncEntryIcalEvent"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/redelivery.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Send it again: on the DeliveryError note HEY entered when it gave up sending a message,
         *     send that message again, by its writer, under the same Message-ID and Date. `entryId` is
         *     the DeliveryError note's, never the message's own. 204 when it is pressed (a second press
         *     while the first is on its way counts as pressed); 422 when HEY refuses it (not the
         *     message's writer, not the newest DeliveryError answering it, the thread no longer held, or
         *     the account may not send); 404 when the note answers no message HEY mails. HEY answers
         *     JSON alone here; the web has no such button.
         */
        post: operations["SendEntryAgain"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/replies.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Reply to an entry. A delivered reply answers the sent message; one saved as a draft
         *     (entry.status "drafted") answers 204 with no body: the draft's id is in the Location
         *     header, which names /messages/{entry_id}. The Go, Rust, Kotlin and Swift reply-draft
         *     conveniences read it from there; a direct caller reads that header rather than a body.
         *     A success whose body is empty or does not decode is an empty result, not an error
         *     (heyLenientSuccess). A scheduled reply is a draft with a schedule, so it takes
         *     entry.status "drafted" beside the scheduling fields (without it HEY delivers the reply
         *     now), and is answered as one.
         *
         *     Every redirect sent nothing: HEY's answer to a reply never names a HEY World post. HEY enters the
         *     reply as a draft before it delivers it, and one it then keeps unsent (addressed to no one
         *     it could deliver to, the account at its sending limit, or a delivery it could not queue)
         *     is answered with a 303 to the thread with the draft expanded, or to the draft's editor:
         *     the draft stays in Drafts. Reading the page it points to would report that as a success,
         *     so this follows no redirect: a 3xx is an error carrying its status.
         */
        post: operations["CreateReply"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/replies/new.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get a prefilled reply to an entry: the quoted body and, in addressed, the
         *     participating contacts a reply goes to as HEY computes them — the sender moved onto
         *     the To line and the acting user's own addresses, aliases and catch-alls excluded.
         */
        get: operations["NewEntryReply"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/status/active.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Restore an entry: HEY makes it active again if it was ever sent or received, and a draft
         *     otherwise, whatever status it is in. A trashed message returns to its thread and a
         *     trashed draft is a draft again; an entry in spam comes back the same way, and a message
         *     coming back active is entered into its thread again as when it first arrived, which can
         *     approve the people it was addressed to. HEY changes the entry's status, not its
         *     thread's.
         *
         *     The entry alone is restored, never its topic. A draft that was the only entry of its
         *     topic took the topic to the trash with it (DeleteDraft), and restoring just the entry
         *     leaves a draft on a trashed topic, which HEY empties from the trash with the rest:
         *     restore that one with RestoreTopic, which brings back the topic and the draft together.
         *     This operation is for a draft trashed out of a thread that stayed, which RestoreTopic
         *     leaves in the trash.
         *
         *     Open-world, on two counts. Before it changes anything HEY sends on an entry Undo Send
         *     still holds, as it does before every entry status change, so this is not a way to call a
         *     send back (UndoTopicSend is); the delivery makes the thread active. HEY sends only a draft,
         *     though: a held message DeleteMessage trashed is not sent, its pending send is dropped, and
         *     it comes back an unsent draft. And a draft keeps its
         *     schedule in the trash, so a restored scheduled draft goes when it comes due; a scoped
         *     token needs send for that, as well as write. Not resent after a failure, as no open-world
         *     write is.
         *
         *     HEY answers a restore with a redirect and no body, 302 or 303 to the entry's thread,
         *     /topics/{topicId}. A held message HEY may not send, or one addressed to nobody, goes back
         *     to Drafts unsent and the restore goes on. HEY answers with other redirects when it
         *     restored nothing: to the draft's editor (/messages/{entryId}/edit) when the send of a
         *     message Undo Send holds failed any other way, which it keeps holding, and to the family
         *     reactivation page when the
         *     account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
         *     is an error carrying its status; only a redirect to /topics/{topicId}, the thread alone,
         *     is the restore. The Go, Rust, Kotlin and Swift conveniences read the Location and answer
         *     a restore or an error that says which; TypeScript's error carries the Location for a
         *     redirect on the API's origin.
         */
        put: operations["RestoreEntry"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/entries/{entryId}/status/spam.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Mark an entry as spam. The whole thread goes to spam with it. When the thread was
         *     active, HEY also drops every mail-analysis exception its sender had earned, so their mail
         *     is flagged again as it was before anyone vouched for it; marking the thread not spam
         *     (MarkTopicHam) stores at most this thread's exception again, never the others, so this is
         *     destructive. The sender is screened out for the acting user when every thread from them
         *     that the user can see is spam.
         *
         *     Open-world: before it changes anything HEY sends on an entry Undo Send still holds, as it
         *     does before every entry status change, so marking a message the caller has just sent
         *     delivers it now rather than calling it back (UndoTopicSend calls a send back). Not resent
         *     after a failure, as no open-world write is.
         *
         *     HEY acknowledges the mark with 204 and no body, and only that. A held message HEY may not
         *     send, or one addressed to nobody, goes back to Drafts unsent and the mark goes on. When the
         *     send fails any other way, HEY marks nothing, keeps holding the message, and answers a
         *     redirect to the draft's editor (/messages/{entryId}/edit); an account whose family
         *     organizer has to reactivate it is answered with a redirect too. Neither is a mark, so this
         *     follows no redirect: a 3xx is an error carrying its status.
         */
        put: operations["MarkEntrySpam"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/feedbox.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get The Feed */
        get: operations["GetFeedbox"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/folders": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Create a folder (label) on its own, with no postings filed in it. A name that's already a
         *     label answers that label (200) rather than making a second; a new one answers 201. Both
         *     return the label.
         */
        post: operations["CreateFolder"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/folders/{folderId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get a folder (label) and the postings filed in it */
        get: operations["GetFolder"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/identity.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the current identity (authenticated user profile) */
        get: operations["GetIdentity"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/identity/auto_time_zone": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Turn automatic time zone on or off. With a time_zone, HEY stores that zone
         *     too; without one it keeps the current zone. Returns no content; GetIdentity
         *     serves the stored settings as `auto_time_zone` and `time_zone`.
         */
        put: operations["UpdateAutoTimeZone"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/identity/default_sender": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Choose the address new mail is sent from. A contact_id names one of the
         *     identity's senders (GetIdentity's `senders`); null sends from the address
         *     last used. Returns no content; GetIdentity marks the stored choice as the
         *     sender with `default: true`.
         */
        put: operations["UpdateDefaultSender"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/identity/time_format": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Set whether HEY renders times on a 12-hour or a 24-hour clock. Answers the
         *     stored preference. The parameter is the web toggle's, said honestly: true
         *     for the 24-hour clock, false for the 12-hour one.
         */
        put: operations["UpdateTimeFormat"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/identity/undo_send": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Turn undo send on or off: with it on, HEY holds outgoing mail briefly so it
         *     can be taken back. Returns no content; GetIdentity serves the stored setting
         *     as `undo_send`.
         */
        put: operations["UpdateUndoSend"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/imbox.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the Imbox */
        get: operations["GetImbox"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/imbox/seen.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the Imbox's Previously Seen postings */
        get: operations["GetImboxSeen"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Create a new message (start a new topic).
         *     The acting sender ID must be included; the Go SDK resolves this automatically.
         *     Every message is created drafted on HEY's side; without entry.status the server
         *     delivers it and answers the sent message, while entry.status "drafted" leaves it as a
         *     draft and answers 204 with no body: the draft's id is in the Location header, which
         *     names /messages/{entry_id}. The Go, Rust, Kotlin and Swift draft conveniences read it
         *     from there; a direct caller reads that header rather than a body. A success whose body
         *     is empty or does not decode — that 204, or a delivery whose answer is unreadable — is an
         *     empty result, not an error (heyLenientSuccess). A scheduled send is a draft with a
         *     schedule, so it takes entry.status "drafted" beside the scheduling fields (without it HEY
         *     delivers the message now), and is answered as one: 204 and its Location. A message addressed to HEY World alone,
         *     by an author HEY lets publish, is published rather than mailed, and HEY answers with a
         *     303 to the post (/world/posts/{token}): that redirect is the send. Addressing HEY World
         *     takes a session-equivalent token: under a scoped one HEY refuses the request with an
         *     insufficient_scope error before it writes anything. An author HEY does not let publish
         *     gets an ordinary delivery.
         *
         *     Any other redirect sent nothing. HEY enters every new message as a draft before it
         *     delivers it, and one it then keeps unsent (addressed to no one it could deliver to, the
         *     account at its sending limit, or a delivery it could not queue) is answered with a 303 to
         *     the draft's editor: the draft stays in Drafts. Reading the page it points to would report
         *     that as a success, so this follows no redirect: a 3xx is an error carrying its status,
         *     World's 303 included. The hand-written send conveniences tell the World post from the
         *     rest. A forward is a new message too: HEY's forward form posts to the same action, so a
         *     forward sent here is answered as any other new message is.
         */
        post: operations["CreateMessage"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get a message */
        get: operations["GetMessage"];
        /**
         * @description Revise a message entry (MessagesController#update). With entry.status "drafted" the
         *     entry is saved as a draft (204 + Location, like CreateMessage, and no body); without
         *     it a draft is delivered through the undo-delay window and HEY answers the sent
         *     message; a success whose body is empty or does not decode is an empty result, not an
         *     error (heyLenientSuccess). A draft addressed to HEY World alone is published rather
         *     than mailed, and HEY answers with a 303 to the post (/world/posts/{token}): that
         *     redirect is the send. A trashed draft that was never sent is restored first.
         *
         *     Any other redirect saved or sent nothing: HEY redirects an entry it will not revise (a
         *     message sent and since trashed) to where it was, and a draft it kept unsent (addressed to
         *     no one it could deliver to, the account at its sending limit, or a delivery it could not
         *     queue) to its editor. Reading the page it points to would report that as a success, so
         *     this follows no redirect: a 3xx is an error carrying its status, World's 303 included.
         *     The hand-written SendDraft and UpdateDraft conveniences tell the World post from the rest.
         *     The revision is not a patch: subject, content and any scheduled delivery are rewritten
         *     from this request (an omitted scheduled delivery clears one), while recipients are
         *     replaced only when entry.addressed is present.
         *
         *     Not naturally idempotent despite the PUT: without the drafted status this request
         *     *delivers*, so a transparent retry after an ambiguous first attempt could send the
         *     message again. The client must not retry it.
         */
        put: operations["UpdateMessage"];
        post?: never;
        /**
         * @description Trash one message (MessagesController#destroy), identified by its entry id from
         *     GetMessage or GetTopicEntries, not a topic or box item id. Other active messages
         *     stay in the thread. The thread goes to the trash too when the message is its only
         *     entry, or when the thread is active and this was its last active message; a thread
         *     in Spam with other messages stays in Spam. On a shared thread the message is trashed
         *     for everyone with access, not just the caller: its status is the message's own, not
         *     each person's. This does not recall mail already delivered to recipients.
         *
         *     Destructive: trashing a message Undo Send still holds cancels the send, and no
         *     restore gives it back. When the hold ends HEY delivers the message only if it is
         *     still a draft, so a trashed one goes to no one and its pending send is dropped.
         *     RestoreEntry brings it back as an unsent draft, dropping the pending send first if
         *     the hold has not ended; only a new send delivers it. When this also trashed the
         *     thread (a held new message is its thread's only entry), restore the message with
         *     RestoreEntry before the thread with RestoreTopic: RestoreTopic does not drop the
         *     pending send, so called first, inside the hold, it puts the message back as a draft
         *     that HEY then sends.
         *
         *     HEY answers JSON requests with 204 and no body. RestoreEntry brings the message
         *     back when its thread remains active; RestoreTopic restores a trashed thread.
         *     Unlike DeleteDraft, this accepts sent and received messages as well as drafts.
         */
        delete: operations["DeleteMessage"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/attachments": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description The files attached to a message, in the order they appear in its content, each with its
         *     number: the attachment GetMessageAttachment and GetMessageAttachmentPage take. Numbers
         *     count from 1, and a file that appears twice takes two. They can have gaps: a file since
         *     purged, or one the message doesn't hold, keeps its number and is left out of the list, so
         *     read each item's attachment, never its index. A received or sent message's numbers don't
         *     change; a draft's do as it's edited, each naming the file in that place now. A message whose sender the caller hasn't screened in, or one in Spam, is
         *     forbidden ({"error": "not_screened_in"} or {"error": "spam"}).
         */
        get: operations["ListMessageAttachments"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/attachments/{attachment}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description A file attached to a message: what it is, how many pages it has, and, for plain text and
         *     CSV, its text. attachment is the file's number, as ListMessageAttachments gives it; a
         *     number it doesn't list is not found. A message whose sender the caller hasn't screened in, or one in Spam, is forbidden
         *     ({"error": "not_screened_in"} or {"error": "spam"}). A file HEY
         *     can't read answers 422 with {"error": ...}: "password_protected", "unreadable" or
         *     "too_large". A PDF's pages are counted by the renderer, which answers 503 with
         *     Retry-After while it's busy; that is retried.
         */
        get: operations["GetMessageAttachment"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/attachments/{attachment}/pages/{page}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description One page of a message's attachment, rendered as a JPEG no larger than 1568 pixels on its
         *     long edge: a PDF's page, or an image (page 1 only). attachment is the file's number, as
         *     GetMessageAttachment takes it. page counts from 1 and must be no more than the
         *     attachment's page count; one past it is not found. A file HEY can't render answers 422
         *     with {"error": ...}: "password_protected", "unreadable", "unsupported" (not a PDF or an
         *     image) or "too_large". Rendering is limited per caller (429) and answers 503 with
         *     Retry-After while the renderer is busy; both are retried. Screening and Spam refuse it as
         *     GetMessageAttachment does.
         */
        get: operations["GetMessageAttachmentPage"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/edit.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description A draft's editable state: content, recipients and scheduled delivery as the
         *     composer would load them (GET /messages/{id}/edit).
         */
        get: operations["GetMessageEdit"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/messages/{messageId}/original": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description A message as it was emailed: its whole RFC 822 source, headers and every MIME part, as
         *     the web app's "View original" downloads it. A message that was never emailed, such as a
         *     sign-up welcome, has no original and is a 404. Each SDK writes the source to a destination
         *     as it arrives rather than holding it.
         */
        get: operations["DownloadMessageOriginal"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/accounts/{accountId}/contact_groups.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the caller's contact groups in an account, by name. Each group carries the number of
         *     its contacts; ListContactGroupContacts lists them.
         */
        get: operations["ListContactGroups"];
        put?: never;
        /**
         * @description Add a contact group. Answers the group that was created. A group holds at most 1,000
         *     contacts; HEY refuses more with a 422 and looks up none of them.
         */
        post: operations["CreateContactGroup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/accounts/{accountId}/contact_groups/{contactGroupId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get one of the caller's contact groups. */
        get: operations["GetContactGroup"];
        /**
         * @description Change a contact group. Only the fields sent change. A group holds at most 1,000 contacts;
         *     HEY refuses more with a 422 and changes nothing. Returns no content.
         */
        put: operations["UpdateContactGroup"];
        post?: never;
        /** @description Delete a contact group. The group is gone for good; its contacts stay. Returns no content. */
        delete: operations["DeleteContactGroup"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/accounts/{accountId}/contact_groups/{contactGroupId}/contacts.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List a contact group's contacts, in the order they were added. */
        get: operations["ListContactGroupContacts"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/accounts/{accountId}/publications.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List the caller's threads shared with a public link in an account, newest first. */
        get: operations["ListPublications"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/accounts/{accountId}/publications/{publicationId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * @description Turn off a thread's public link. Publishing the thread again makes a new link, so
         *     the old one is gone for good. Returns no content.
         */
        delete: operations["DeletePublication"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/accounts/{accountId}/recyclables.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List what an account recycles: the Feed, on every page; the contacts and domains with a
         *     recycler, newest first; and, on the first page only, heavy senders HEY suggests recycling.
         */
        get: operations["ListRecyclables"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/accounts/{accountId}/recyclables/{recyclableSgid}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** @description Recycle a contact's or box's mail after a period. Returns no content. */
        put: operations["UpdateRecycler"];
        post?: never;
        /** @description Stop recycling a contact's or box's mail. Returns no content. */
        delete: operations["DeleteRecycler"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/auto_responders.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List the auto responder of every account the identity can reach, newest account first. */
        get: operations["ListAutoResponders"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/clearances.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The senders already screened in or out */
        get: operations["GetMyClearances"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/clearances/{clearanceId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /** @description Rescreen a sender who was already screened in or out */
        patch: operations["UpdateMyClearance"];
        trace?: never;
    };
    "/my/inbound_redeliveries.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List the senders whose mail HEY redelivers, newest first. */
        get: operations["ListInboundRedeliveries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/inbound_redeliveries/{inboundRedeliveryId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Stop redelivering a sender's mail. Returns no content. */
        delete: operations["DeleteInboundRedelivery"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/navigation.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get navigation items */
        get: operations["GetNavigation"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/notification_bells.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the threads, contacts, domains and collections that notify the identity, by kind and
         *     then newest first, and whether the Imbox does. Every page carries the Imbox.
         */
        get: operations["ListNotificationBells"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/notification_bells/{notifiableSgid}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /** @description Get push notifications for a thread, contact or box. Returns no content. */
        put: operations["EnableNotificationBell"];
        post?: never;
        /** @description Stop push notifications for a thread, contact or box. Returns no content. */
        delete: operations["DisableNotificationBell"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/notification_bells/{notifiableSgid}/toggle": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Flip push notifications for a thread, contact or box. Returns no content. */
        post: operations["ToggleNotificationBell"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/spam_spotter.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Join the HEY Spam Corps (My::SpamSpottersController#create). Returns no content; GetIdentity
         *     serves membership as `spam_spotter`.
         */
        post: operations["JoinSpamCorps"];
        /** @description Leave the HEY Spam Corps (My::SpamSpottersController#destroy). Returns no content. */
        delete: operations["LeaveSpamCorps"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/users/{userId}/auto_responder": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Change a user's auto responder. Only the fields sent change. Returns no content.
         *     While it is active HEY answers mail with it, which reaches people outside the
         *     mailbox, so the write is not sent again.
         */
        put: operations["UpdateAutoResponder"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/my/users/{userId}/auto_responder.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get one user's auto responder. */
        get: operations["GetAutoResponder"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/oauth/tokens.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Trade an authorization code, or a refresh token, for tokens. `grant_type` names which:
         *     "authorization_code" sends `code`, `redirect_uri` and `code_verifier` (PKCE), and
         *     "refresh_token" sends `refresh_token`. Every grant names the client and the install it is
         *     for. A refresh answers a refresh token beside the new access token: the one it was sent,
         *     unchanged, unless HEY rotates the client's refresh tokens, when it is the next one and the
         *     one sent is spent. Keep whichever comes back: presenting a spent one again, past a short
         *     grace, revokes the authorization it came from. Not sent again after a failure: a code is redeemed once.
         */
        post: operations["CreateToken"];
        /**
         * @description Revoke an access or a refresh token the client was handed: what a sign-out asks. A token
         *     from an authorization withdraws that authorization, every token minted from it, and a
         *     session it started itself; a browser session it was granted from stays signed in. A token
         *     from before authorizations were recorded ends the session behind it. HEY answers 200 {} for a token that names nothing, the point of
         *     revoking it reached, and refuses one another client was handed (invalid_client, 401).
         *     The token goes in the body, never the query, where logs would keep it, so this DELETE has
         *     a payload: HEY reads its params from either, and every SDK's client sends one.
         */
        delete: operations["RevokeToken"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/paper_trail.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the Paper Trail */
        get: operations["GetTrailbox"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/box_groups.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Add a selection of postings to a Set Aside group */
        post: operations["AddPostingsToBoxGroup"];
        /** @description Remove a selection of postings from their Set Aside group */
        delete: operations["RemovePostingsFromBoxGroup"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/bubble_up.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Schedule a selection of postings to Bubble Up.
         *
         *     HEY's scheduler takes a `slot` — today, tomorrow, weekend, next_week, surprise_me
         *     or custom — and a custom slot also carries the `date` (YYYY-MM-DD) to Bubble Up on,
         *     at HEY's morning hour. The today slot lands at HEY's evening hour of the current
         *     day instead, and both hours are UTC over JSON. An unknown slot, or a custom slot
         *     without a date, is a server error rather than a validation response, so callers
         *     check both first. Responds 201 Created.
         */
        post: operations["SchedulePostingsBubbleUp"];
        /** @description Pop a selection of postings out of Bubble Up */
        delete: operations["CancelPostingsBubbleUp"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/bulk_bubble_up_now.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Bubble a selection of postings up right now */
        post: operations["BubbleUpPostingsNow"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/filings.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description File a selection of postings into an existing folder (label) */
        post: operations["FilePostings"];
        /** @description Remove a selection of postings from a folder, or from every folder when folder_id is omitted */
        delete: operations["UnfilePostings"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/folders.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Create a folder (label) and file a selection of postings into it */
        post: operations["CreateFolderForPostings"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/moves.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Move postings to a box (bulk).
         *     Mirrors HEY's Postings::MovesController: `posting_ids` plus the target `box_id`
         *     (an ID from ListBoxes; the box `kind` field identifies imbox, feedbox, asidebox,
         *     laterbox, trailbox). Responds 204 No Content.
         */
        post: operations["MovePostings"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/mutings.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Mute postings (bulk) — stop notifications for their threads.
         *     Mirrors HEY's Postings::MutingsController#create. Responds 201 Created.
         */
        post: operations["MutePostings"];
        /**
         * @description Unmute postings (bulk).
         *     Mirrors HEY's Postings::MutingsController#destroy. `posting_ids` is sent as a
         *     comma-separated query string because DELETE carries no body. Responds 201 Created.
         */
        delete: operations["UnmutePostings"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/seen.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Mark postings as seen */
        post: operations["MarkPostingsSeen"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/spam.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Mark a selection of postings as spam.
         *
         *     Over ten postings the server hands the work to a background job, so the effect is
         *     eventually consistent.
         */
        post: operations["MarkPostingsSpam"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/trash.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Move postings to the trash (bulk).
         *     Mirrors HEY's Postings::TrashController. For JSON requests the server treats
         *     the removal decision as made (shared topics: your access is removed).
         *     Responds 204 No Content.
         */
        post: operations["TrashPostings"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/unseen.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Mark postings as unseen */
        post: operations["MarkPostingsUnseen"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/postings/{postingId}/bundles/unseen.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description List the unseen postings inside a bundle posting.
         *
         *     A bundle posting groups one contact's unseen mail; this is its contents — the member
         *     postings, newest first, paged by cursor like a box. The posting must be a bundle.
         */
        get: operations["GetBundleUnseenPostings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/rails/active_storage/direct_uploads.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Create an Active Storage direct upload for an outgoing attachment.
         *     The returned URL is self-authenticating and accepts the raw file bytes via PUT.
         */
        post: operations["CreateDirectUpload"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/reply_later.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the Reply Later box */
        get: operations["GetLaterbox"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/sessions/sudo.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Enter sudo with the person's password, which a 403 {"error": "sudo_required"} asks for;
         *     it answers 204, and the refused call is made again. A wrong password is a 422
         *     {"error": "invalid_password"}, a right one that has been breached a 422
         *     {"error": "password_change_required"} with no sudo, and too many tries a 429
         *     {"error": "rate_limited"}. Never retried: each try counts against the limit.
         */
        post: operations["CreateSudoSession"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/set_aside.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get the Set Aside box */
        get: operations["GetAsidebox"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/snippets": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Create a snippet. Returns the new snippet.
         *
         *     HEY's account guards answer a write for an account that needs attention with a 303 to an
         *     account page; this follows no redirect, so the 3xx is an error carrying its status.
         */
        post: operations["CreateSnippet"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/snippets.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List snippets, alphabetically */
        get: operations["ListSnippets"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/snippets/{snippetId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Delete a snippet. Returns no content. */
        delete: operations["DeleteSnippet"];
        options?: never;
        head?: never;
        /** @description Rename a snippet or change its content. Fields left out are left alone. Returns no content. */
        patch: operations["UpdateSnippet"];
        trace?: never;
    };
    "/stickies.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description List stickies, newest position first */
        get: operations["ListStickies"];
        put?: never;
        /** @description Write a new sticky */
        post: operations["CreateSticky"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/stickies/moves.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Reposition a sticky on the board */
        post: operations["MoveSticky"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/stickies/{stickyId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Throw a sticky away */
        delete: operations["DeleteSticky"];
        options?: never;
        head?: never;
        /** @description Edit a sticky */
        patch: operations["UpdateSticky"];
        trace?: never;
    };
    "/storefront/users/{userId}/location.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Where the storefront takes the account owner to pay for HEY: an address carrying a
         *     sign-in token good for 30 seconds, so it is asked for as the person taps and opened at
         *     once. The owner of the user's account alone (403 otherwise). HEY hands it only to a client
         *     that stands in for the person's browser (the iPhone app's token does; a token from the
         *     macOS app or the CLI is a 403), and it is the same answer whatever the User-Agent.
         */
        get: operations["GetStorefrontLocation"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/everything.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get all topics (everything view) */
        get: operations["GetEverythingTopics"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/nettings.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Get the Catch-all: threads sent to addresses on your own domain that nobody has
         *     (Topics::NettingsController#index). Only an account owner with Catch-all turned on can
         *     read it; anyone else is refused with a 403. Pages run newest first by the cursor in `next`,
         *     passed back as `after`.
         */
        get: operations["GetTopicNettings"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/sent.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get sent topics */
        get: operations["GetSentTopics"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/spam.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get spam topics */
        get: operations["GetSpamTopics"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/spam/all.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Empty the spam box. Runs synchronously, so it can take a while on a large mailbox. */
        delete: operations["EmptySpam"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/trash.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get trash topics */
        get: operations["GetTrashTopics"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/trash/all.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** @description Empty the trash. Runs synchronously, so it can take a while on a large mailbox. */
        delete: operations["EmptyTrash"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get a topic */
        get: operations["GetTopic"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * @description Rename a topic. HEY normalizes a blank name to "No subject" and truncates
         *     names to 1024 characters. Returns no content; read the topic to see the saved name.
         *
         *     A topic merged into another is not renamed: HEY answers with a 303 to the topic it was
         *     merged into, whose page would read as a success, so this follows no redirect and the 3xx
         *     is an error carrying its status.
         */
        patch: operations["RenameTopic"];
        trace?: never;
    };
    "/topics/{topicId}/collecting": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description File a topic into a collection. Returns no content.
         *
         *     HEY's account guards answer a write for an account that needs attention with a 303 to an
         *     account page; this follows no redirect, so the 3xx is an error carrying its status.
         */
        post: operations["CreateTopicCollecting"];
        /** @description Take a topic back out of a collection. A shadowed topic is left alone. Returns no content. */
        delete: operations["DeleteTopicCollecting"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/comments.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Add a note to a topic: a comment entry everyone with access to the thread sees,
         *     and which HEY never emails to anyone. On a thread no one else can reach it is a
         *     note to self. Answers the note as an entry of kind "comment", with its id,
         *     topic_id and content, and who it reaches (visible_to, collection_only), as
         *     GetTopicCommentAudience answers before posting.
         *
         *     The content is HTML, as HEY's composer writes it, so escape plain text before
         *     sending it. Blank content answers 422.
         */
        post: operations["CreateTopicComment"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/comments/new.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Who a note on a topic would reach, as HEY's composer shows it before posting:
         *     nothing is written. The same answer CreateTopicComment gives with the note.
         */
        get: operations["GetTopicCommentAudience"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/entries": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Get entries for a topic */
        get: operations["GetTopicEntries"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/moves.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Move a topic to another box.
         *
         *     Answers 204 without moving anything when the acting user has no posting for the topic.
         */
        post: operations["MoveTopic"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/notification_bell": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description Whether the caller's bell is on for a thread. A thread the caller isn't on, such as one in
         *     an account's catch-all net, is not found.
         */
        get: operations["GetTopicNotificationBell"];
        put?: never;
        /**
         * @description Get a push notification for each new message on a thread. Turning on a bell that is
         *     already on changes nothing. Returns no content.
         */
        post: operations["EnableTopicNotificationBell"];
        /**
         * @description Stop push notifications for a thread. Turning off a bell that is already off changes
         *     nothing. Returns no content.
         */
        delete: operations["DisableTopicNotificationBell"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/publication.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description Whether a thread is shared with a public link, and the link */
        get: operations["GetTopicPublication"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/spam_deletion.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Delete one thread from Spam, as emptying Spam does for each of its threads. A thread that has
         *     left Spam since (marked not spam, say) is left alone, and the call still succeeds, so a
         *     client can delete exactly the threads the person saw in Spam and nothing that arrived later.
         */
        post: operations["DeleteSpamTopic"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/status/active.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Restore a topic from the trash or the catch-all. The entries trashed with it come back
         *     too, a draft among them as a draft.
         *
         *     Open-world: a draft keeps its schedule in the trash, so a restored scheduled draft goes
         *     when it comes due; a scoped token needs send for that, as well as write. Not resent after a
         *     failure, as no open-world write is. Unlike RestoreEntry, this does not first settle a send
         *     Undo Send holds: a held message DeleteMessage trashed comes back a draft with its send still
         *     pending, and HEY sends it when the hold ends. Restore such a message with RestoreEntry first.
         */
        put: operations["RestoreTopic"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/status/ham.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Mark a topic as not spam. HEY makes the thread active from whatever status it is in, the
         *     trash included, approves its sender for everyone who can see it, and releases every other
         *     spam thread from that sender that the caller can see. A thread already active is left as
         *     it is. Marking a thread that was spam can also excuse its sender from the mail-analysis
         *     warnings this message raised, so later mail from them is not flagged the same way.
         *
         *     Open-world: a thread brought out of the trash can hold a draft scheduled to send, which
         *     HEY holds back only while its thread is in the trash, so the draft goes when it comes
         *     due. Not resent after a failure, as no open-world write is. Not destructive: marking the
         *     thread spam again (MarkEntrySpam) puts it back, and screening the sender out reverses the
         *     approval.
         */
        put: operations["MarkTopicHam"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/status/trashed.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * @description Trash a topic.
         *
         *     A shared topic redirects to the removal confirmation page unless confirm_destroy is set,
         *     so always pass it when trashing something that might be shared. HEY answers a trashing
         *     with 204. No SDK follows a write's redirect, so the generated operation answers the
         *     confirmation redirect as an API error carrying its status, and the Go, Rust, Kotlin and
         *     Swift conveniences as a usage error asking for confirm_destroy.
         */
        put: operations["TrashTopic"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/undo_send.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Call back the last message the caller sent on a topic, while Undo Send still holds it
         *     (Topics::UndoSendsController#create). The message returns to Drafts, unsent. HEY picks
         *     the message: the caller's last delayed entry on the topic, which need not be the one a
         *     caller has in mind when two were sent to one thread within the delay. A reply that broke
         *     out into a thread of its own is called back on that thread, the one SentMessage's
         *     topic_id names. It goes back to the thread it answered while the caller can still see that
         *     thread, and the breakout thread is deleted once that leaves it empty; otherwise it stays a
         *     draft on the breakout thread.
         *
         *     HEY answers a success with a redirect and no body, 303 to the draft: /messages/{entryId}/edit
         *     for a new message, /topics/{topicId}?expanded_draft={entryId} for a reply. That Location
         *     is the only place HEY names the entry it called back. No SDK follows a write's redirect,
         *     so the generated method answers the 303 as an API error whose status is 303, and that
         *     status is the undo having gone through; the Go, Rust, Kotlin and Swift conveniences read
         *     its Location and answer the entry.
         *     With nothing left to call back (the delay ran out and the message went, or none was held)
         *     HEY answers 400 and changes nothing. A scoped token needs write.
         *
         *     Never sent again after a failure: a second undo calls back the next delayed entry.
         */
        post: operations["UndoTopicSend"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/workflows": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The workflows a topic is on, most recently added first, each with the stage the topic is on. */
        get: operations["ListTopicWorkflows"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/topics/{topicId}/workflows/{workflowId}/stagings": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Add a topic to a workflow, in the given stage or, without one, the first stage. Adding a
         *     topic already in the workflow leaves it where it is.
         */
        post: operations["CreateWorkflowStaging"];
        /** @description Take a topic off a workflow. Returns no content. */
        delete: operations["DeleteWorkflowStaging"];
        options?: never;
        head?: never;
        /** @description Move a staged topic to a workflow stage. */
        patch: operations["MoveWorkflowStaging"];
        trace?: never;
    };
    "/workflows": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The workflows on every account you can reach, alphabetically. Each carries its account_id. */
        get: operations["ListWorkflows"];
        put?: never;
        /**
         * @description Create a workflow with one Untitled stage. Without an account_id, HEY uses your first account.
         *
         *     HEY's account guards answer a write for an account that needs attention with a 303 to an
         *     account page; this follows no redirect, so the 3xx is an error carrying its status.
         */
        post: operations["CreateWorkflow"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/workflows/{workflowId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description A workflow with its stages */
        get: operations["GetWorkflow"];
        put?: never;
        post?: never;
        /** @description Delete a workflow and its stages. The threads on it are left alone. Returns no content. */
        delete: operations["DeleteWorkflow"];
        options?: never;
        head?: never;
        /** @description Rename a workflow. Returns no content. */
        patch: operations["UpdateWorkflow"];
        trace?: never;
    };
    "/workflows/{workflowId}/stage_moves": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Move a stage to a position among the workflow's stages, counting from 0. Returns no content. */
        post: operations["MoveWorkflowStage"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/workflows/{workflowId}/stages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Add a stage at the end of a workflow. Without a name, HEY names it Untitled. */
        post: operations["CreateWorkflowStage"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/workflows/{workflowId}/stages/{stageId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description A workflow stage and the threads on it, in the order the stage shows them. */
        get: operations["GetWorkflowStage"];
        put?: never;
        post?: never;
        /** @description Delete a workflow stage. The threads on it leave the workflow. Returns no content. */
        delete: operations["DeleteWorkflowStage"];
        options?: never;
        head?: never;
        /** @description Rename a workflow stage. Returns no content. */
        patch: operations["UpdateWorkflowStage"];
        trace?: never;
    };
    "/workflows/{workflowId}/stages/{stageId}/staging_moves": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * @description Move a staged topic to a position on a stage, counting from 0. The stage may be another
         *     of the workflow's stages. Returns no content.
         */
        post: operations["RepositionWorkflowStaging"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/workflows/{workflowId}/stages/{stageId}/stagings/destroy_all": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * @description Take every thread you can reach off a workflow stage. Threads you can't reach stay.
         *     Returns no content.
         */
        delete: operations["ClearWorkflowStage"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/world/lists.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description The person's HEY World lists, each with how many posts and confirmed subscribers it has. */
        get: operations["ListWorldLists"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/world/lists/{listId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * @description One HEY World list: the author, the pinned posts, then a page of the rest, newest first. The
         *     list is named by its author's address, dot and all, so the path takes no `.json`: the JSON
         *     comes from the Accept header, and the next page from the Link header.
         */
        get: operations["GetWorldList"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/world/posts/{postToken}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description A post of the person's, with its content as HEY World shows it. */
        get: operations["GetWorldPost"];
        put?: never;
        post?: never;
        /** @description Delete a post from HEY World. Returns no content. */
        delete: operations["DeleteWorldPost"];
        options?: never;
        head?: never;
        /**
         * @description Change a post's subject or content and read it back. HEY World shows the change within a
         *     minute. A refusal is a 422 with the reasons by field.
         */
        patch: operations["UpdateWorldPost"];
        trace?: never;
    };
    "/world/posts/{postToken}/edit.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** @description A post's subject and content as its editor takes them, for UpdateWorldPost. */
        get: operations["GetWorldPostEdit"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/world/posts/{postToken}/pins.json": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** @description Pin a post to the top of its list on HEY World. Returns no content. */
        post: operations["CreateWorldPostPin"];
        /** @description Unpin a post on HEY World. Returns no content. */
        delete: operations["DeleteWorldPostPin"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /** @description Account — a HEY account */
        Account: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            domain?: string;
            status?: components["schemas"]["AccountStatus"];
            /**
             * @description HEY writes "work" for an account on its own domain (the model's "domains"), until
             *     the apps read "domains" (app/views/accounts/_account.json.jbuilder).
             */
            purpose?: components["schemas"]["AccountPurpose"];
            trial?: boolean;
            /**
             * Format: date
             * @description The day a trial account's renewal falls on; null for an account not in trial.
             */
            trial_ends_on?: string;
            burner?: boolean;
            readonly?: boolean;
        };
        /**
         * @description An export of the account, which HEY prepares in the background and emails the person
         *     about once it is processed.
         */
        AccountExport: {
            /** Format: int64 */
            id: number | bigint;
            kind: components["schemas"]["AccountExportKind"];
            status: components["schemas"]["AccountExportStatus"];
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at: string;
        };
        /**
         * @description What an export holds (haystack app/models/export/exportable.rb, `KINDS`).
         * @enum {string}
         */
        AccountExportKind: "calendars" | "contacts" | "emails" | (string & {});
        /**
         * @description Where an export stands (haystack app/models/export.rb, `enum :status`).
         * @enum {string}
         */
        AccountExportStatus: "pending" | "processing" | "processed" | "expired" | "failed" | (string & {});
        /**
         * @description Where an account stands in HEY for Families (haystack app/models/account/paid_status.rb,
         *     `family`).
         * @enum {string}
         */
        AccountFamilyRole: "organizer" | "member" | "none" | (string & {});
        /**
         * @description What an account is for (haystack app/models/account.rb, `enum :purpose`). HEY
         *     writes "work" for a "domains" account until the apps read "domains"
         *     (app/views/accounts/_account.json.jbuilder), so all three can arrive.
         * @enum {string}
         */
        AccountPurpose: "home" | "work" | "domains" | (string & {});
        /**
         * @description An account's state (haystack app/models/account.rb, `enum :status`).
         * @enum {string}
         */
        AccountStatus: "active" | "inactive" | "canceled" | "purged" | (string & {});
        AddPostingsToBoxGroupRequestContent: {
            posting_ids: (number | bigint)[];
            /** Format: int64 */
            box_id: number | bigint;
            /** Format: int64 */
            box_group_id: number | bigint;
        };
        /** @description Addressed recipients */
        Addressed: {
            directly?: components["schemas"]["Contact"][];
            copied?: components["schemas"]["Contact"][];
            blindcopied?: components["schemas"]["Contact"][];
        };
        /** @description AddressedSender — sender context */
        AddressedSender: {
            directly?: components["schemas"]["Contact"][];
        };
        /** @description AdvancedSearchFilters — the options the advanced search refine form offers */
        AdvancedSearchFilters: {
            refine_in?: components["schemas"]["SearchFilterItem"][];
            refine_dates?: components["schemas"]["SearchFilterItem"][];
            refine_labels?: components["schemas"]["SearchFilterItem"][];
            refine_attachments?: components["schemas"]["SearchFilterItem"][];
        };
        AdvancedSearchResponseContent: components["schemas"]["AdvancedSearchResult"];
        AdvancedSearchResult: {
            matches: components["schemas"]["SearchMatch"][];
        };
        /**
         * @description An app store HEY is billed through (haystack app/models/account/paid_status.rb, `STORES`).
         * @enum {string}
         */
        AppStore: "apple" | "google" | (string & {});
        /** @description AttachedEntry — entry reference on a calendar event */
        AttachedEntry: {
            /** Format: int64 */
            id: number | bigint;
            kind?: string;
            title?: string;
            app_url?: string;
        };
        /** @description Attendance — calendar event attendee */
        Attendance: {
            /**
             * Format: int64
             * @description Null on a day of a recurring event that HEY worked out from its schedule.
             */
            id?: (number | bigint) | null;
            email_address?: string;
            status?: components["schemas"]["AttendanceStatus"];
            name?: string;
        };
        /**
         * @description An attendee's answer to an event invitation, RFC 5545 PARTSTAT in lower snake case
         *     (haystack app/models/calendar/event/attendance.rb, `enum :status`).
         * @enum {string}
         */
        AttendanceStatus: "needs_action" | "accepted" | "declined" | "tentative" | "delegated" | (string & {});
        /** @description One user's auto responder: the user's own words, sent back to whoever writes in. */
        AutoResponder: {
            /** Format: int64 */
            user_id: number | bigint;
            /** Format: int64 */
            account_id: number | bigint;
            /** @description The address the auto responder answers for. */
            email_address?: string;
            active: boolean;
            audience: components["schemas"]["AutoResponderAudience"];
            /** @description The reply, as editor HTML. */
            content?: string;
        };
        /**
         * @description Who an auto responder answers (haystack app/models/auto_responder/audience.rb,
         *     `enum :audience`).
         * @enum {string}
         */
        AutoResponderAudience: "screened_only" | "screened_and_new_contacts" | (string & {});
        AutoResponderParams: {
            active?: boolean;
            /** @description "screened_only" or "screened_and_new_contacts". */
            audience?: string;
            /** @description The reply, as HTML. */
            content?: string;
        };
        AutoRespondersResponse: {
            auto_responders: components["schemas"]["AutoResponder"][];
        };
        BadRequestErrorResponseContent: {
            message: string;
        };
        BillingAccount: {
            /** Format: int64 */
            id: number | bigint;
            name: string;
            purpose: components["schemas"]["AccountPurpose"];
        };
        /**
         * @description Where the billing page's close link goes (haystack app/views/accounts/billing/show.json.jbuilder,
         *     `close`): "cancellation", closed on the web, or "renewal", a running renewal to cancel first.
         * @enum {string}
         */
        BillingClose: "cancellation" | "renewal" | (string & {});
        BillingCreditCard: {
            brand: string;
            last4: string;
            /** @description "MM/YY". Null when the billing system has no date for the card. */
            expires?: string | null;
        };
        /**
         * @description The length of one period of a subscription, which HEY derives from its frequency.
         * @enum {string}
         */
        BillingDuration: "year" | "month" | (string & {});
        BillingFamily: {
            /** @description Whether the account organizes a HEY for Families plan. */
            organizer: boolean;
            /** @description Whether the account may switch to organizing one. */
            can_switch: boolean;
            organizing_account?: components["schemas"]["BillingOrganizingAccount"] | null;
        };
        /**
         * @description How often a subscription renews (haystack lib/queenbee/subscriptions.rb, `frequency`).
         * @enum {string}
         */
        BillingFrequency: "yearly" | "monthly" | (string & {});
        BillingInvoice: {
            /**
             * Format: int64
             * @description What GetAccountInvoice is asked with.
             */
            id: number | bigint;
            /**
             * Format: date
             * @description A calendar day, RFC 3339 full-date (`YYYY-MM-DD`), with no time or zone.
             */
            created_on: string;
        };
        BillingOrganizingAccount: {
            name: string;
            email_address: string;
        };
        /**
         * @description What the billing page shows an account as (haystack app/helpers/accounts/billing_helper.rb,
         *     `billing_state`).
         * @enum {string}
         */
        BillingState: "comped" | "paid" | "trial" | "renewal_canceled" | "family_dependent" | (string & {});
        BillingSubscription: {
            name: string;
            /**
             * Format: double
             * @description Dollars.
             */
            price: number;
            frequency?: components["schemas"]["BillingFrequency"] | null;
            /** @description The length of one period: `frequency` as a noun. */
            duration: components["schemas"]["BillingDuration"];
            free: boolean;
            premium: boolean;
        };
        /** @description Absolute web addresses of haystack's pages, for what is changed on the web. */
        BillingUrls: {
            credit_card: string;
            /** @description The renewal's edit page, or its new page where there is no renewal to edit. */
            renewal: string;
            families: string;
            /** @description A family dependent's membership page; null otherwise. */
            family_membership?: string | null;
        };
        /** @description Box — a HEY mailbox */
        Box: {
            /** Format: int64 */
            id: number | bigint;
            kind: string;
            name: string;
            app_url?: string;
            url?: string;
            signed_stream_name?: string;
            posting_changes_url?: string;
            updates_channels?: components["schemas"]["UpdatesChannel"][];
        };
        /** @description BoxGroup — a Set Aside group. The API only ever returns the id. */
        BoxGroup: {
            /** Format: int64 */
            id: number | bigint;
        };
        /** @description BoxGroupWithPostings — a Set Aside group with one page of the postings in it */
        BoxGroupWithPostings: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            box_id?: number | bigint;
            postings?: components["schemas"]["Posting"][];
        };
        /** @description BoxGroupsResponse — the wrapper the groups index answers with */
        BoxGroupsResponse: {
            box_groups?: components["schemas"]["BoxGroup"][];
        };
        /**
         * @description BoxShowResponse — box detail with postings.
         *     The API can return fields at root level or nested under a `box` key.
         *     SDK response decoders normalize the nested variant to flat before decoding.
         */
        BoxShowResponse: {
            /** Format: int64 */
            id: number | bigint;
            kind: string;
            name: string;
            app_url?: string;
            url?: string;
            signed_stream_name?: string;
            posting_changes_url?: string;
            updates_channels?: components["schemas"]["UpdatesChannel"][];
            next_history_url?: string;
            next_incremental_sync_url?: string;
            postings?: components["schemas"]["Posting"][];
        };
        /** @description BubbleUpSchedule */
        BubbleUpSchedule: {
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            bubble_up_at?: string;
            surprise_me?: boolean;
        };
        BulkReplyDelivery: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int32 */
            entries_count: number;
            /** @description True while the send is held open for undo. */
            delayed: boolean;
            /** @description Where to POST to call the replies back, present only while delayed. */
            undo_send_url?: string;
        };
        /** @description The reply as HEY would send it: the prefilled content and the entries it goes to. */
        BulkReplyDraft: {
            /** @description The prefilled body — the name tag when every thread is on the same account. */
            content: string;
            entries: components["schemas"]["BulkReplyEntry"][];
        };
        /** @description One thread a bulk reply answers, with the recipients that thread's reply goes to. */
        BulkReplyEntry: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            topic_id: number | bigint;
            topic_name: string;
            addressed: components["schemas"]["Addressed"];
        };
        BulkReplyMessagePayload: {
            content: string;
        };
        /** @description Wire format: {entry_ids: [...], message: {content}} */
        BulkReplyRequestContent: {
            entry_ids: (number | bigint)[];
            message: components["schemas"]["BulkReplyMessagePayload"];
        };
        BulkUpdateClearancesRequestContent: {
            ids: string;
            status: string;
            spam?: boolean;
        };
        BulkUpdateClearancesResponseContent: components["schemas"]["ClearanceListResponse"];
        /** @description Calendar */
        Calendar: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            kind?: components["schemas"]["CalendarKind"];
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            owned?: boolean;
            color?: string;
            personal?: boolean;
            external?: boolean;
            url?: string;
            recordings_url?: string;
            occurrences_url?: string;
            owner_email_address?: string;
        };
        CalendarDayListPayload: {
            days: components["schemas"]["CalendarPeriod"][];
        };
        /** @description A reply to a calendar event invitation. */
        CalendarEventReply: {
            /**
             * @description accepted, tentative or declined, which mail the organizer, or needs_action or
             *     delegated, which do not.
             */
            status: string;
            /** @description One of the person's own addresses, the one the reply goes from. */
            sender_email_address: string;
        };
        /**
         * @description A calendar's kind (haystack app/models/calendar.rb, `enum :kind`).
         * @enum {string}
         */
        CalendarKind: "normal" | "maybe" | (string & {});
        /** @description CalendarListPayload */
        CalendarListPayload: {
            calendars?: components["schemas"]["CalendarWithRecordingChangesUrl"][];
            calendar_changes_url?: string;
            /**
             * @description The calendars every period read is drawn from. ToggleCalendar changes this and
             *     answers the new one, so a client reads it here once — to open on what is already
             *     on — and takes it from the toggle after that.
             */
            selected_calendar_ids?: (number | bigint)[];
        };
        /**
         * @description CalendarPeriod — a day or a week: its bounds and everything in it, grouped by type.
         *     Recurring events arrive expanded into the occurrences that fall inside the window,
         *     which is what makes this a different answer than the recordings a calendar lists.
         */
        CalendarPeriod: {
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            starts_at: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            ends_at: string;
            /** @description "day" or "week" */
            kind: string;
            recordings?: components["schemas"]["CalendarRecordingsResponse"];
        };
        /** @description CalendarRecordingsResponse — recordings grouped by type */
        CalendarRecordingsResponse: {
            [key: string]: components["schemas"]["Recording"][];
        };
        /** @description CalendarSelection — the calendars a toggle left switched on */
        CalendarSelection: {
            selected_calendar_ids: (number | bigint)[];
        };
        /** @description Nothing here is required: a rename sends a title and leaves the day alone. */
        CalendarTodoChanges: {
            title?: string;
            /**
             * Format: date
             * @description The day the to-do is filed on.
             */
            starts_at?: string;
            focused?: boolean;
        };
        CalendarTodoPayload: {
            title: string;
            /**
             * Format: date
             * @description The day the to-do is filed on. Defaults to today if omitted.
             */
            starts_at?: string;
        };
        CalendarWeekListPayload: {
            weeks: components["schemas"]["CalendarPeriod"][];
        };
        /** @description CalendarWithRecordingChangesUrl — wraps calendar with sync URL */
        CalendarWithRecordingChangesUrl: {
            calendar?: components["schemas"]["Calendar"];
            recording_changes_url?: string;
        };
        /**
         * @description CalendarYear — the grid a year is drawn as. A year carries one entry per day plus the
         *     events that span more than one, not every recording it holds: a year's worth of
         *     expanded occurrences is not something a client asks for by opening a year.
         */
        CalendarYear: {
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            starts_at: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            ends_at: string;
            /** @description "year" */
            kind: string;
            /**
             * Format: int32
             * @description Days between the reader's week start and January 1st, so the grid lines up
             */
            padding_days_count: number;
            days: components["schemas"]["CalendarYearDay"][];
            /** @description All-day and multi-day events, oldest first */
            spanned_events: components["schemas"]["Recording"][];
        };
        CalendarYearDay: {
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            starts_at: string;
            backgrounded: boolean;
        };
        /** @description CatchallSetting — whether an account's Catch-all is on */
        CatchallSetting: {
            /** Format: int64 */
            account_id: number | bigint;
            enabled: boolean;
        };
        /**
         * @description Clearance — screening status for a contact
         *
         *     petitioner and most_recent_entry are only filled in by The Screener's reads. The
         *     contact reads answer a clearance with nothing but its id and status.
         */
        Clearance: {
            /** Format: int64 */
            id: number | bigint;
            status?: components["schemas"]["ClearanceStatus"];
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            petitioner?: components["schemas"]["Contact"];
            most_recent_entry?: components["schemas"]["Entry"];
        };
        /** @description ClearanceListResponse — wire format: {clearances: [...]} */
        ClearanceListResponse: {
            clearances?: components["schemas"]["Clearance"][];
        };
        /**
         * @description Where a first-time sender stands in the Screener (haystack app/models/clearance.rb,
         *     `enum :status`).
         * @enum {string}
         */
        ClearanceStatus: "pending" | "approved" | "denied" | "unexamined" | "punting" | (string & {});
        /**
         * @description ClearanceSummary — The Screener's pending count, and the queue itself when asked for
         *
         *     clearances is only present when the read passes include_clearances. Without it HEY
         *     answers the count alone, which is what its own apps sync.
         */
        ClearanceSummary: {
            /** Format: int32 */
            pending_clearances_count?: number;
            signed_stream_name?: string;
            clearances?: components["schemas"]["Clearance"][];
        };
        Clip: {
            /** Format: int64 */
            id: number | bigint;
            content?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            /** Format: int64 */
            entry_id?: number | bigint;
            creator?: components["schemas"]["Contact"];
            topic?: components["schemas"]["ClipTopic"];
        };
        ClipParams: {
            /** Format: int64 */
            entry_id: number | bigint;
            /** @description The clipped text, as HTML */
            content: string;
        };
        /** @description The topic a clip was taken from */
        ClipTopic: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            app_url?: string;
        };
        /** @description HEY web's pages for a closed account, as absolute addresses. */
        ClosedAccountUrls: {
            reopening: string;
            forwarding: string;
        };
        /** @description Collection — email collection/label */
        Collection: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            app_url?: string;
        };
        CollectionParams: {
            name: string;
            summary?: string;
        };
        CollectionPayload: {
            name?: string;
            summary?: string;
        };
        /** @description CollectionWithPostings — collection detail with its threads as posting objects */
        CollectionWithPostings: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            app_url?: string;
            postings?: components["schemas"]["Posting"][];
        };
        CompleteCalendarTodoResponseContent: components["schemas"]["Recording"];
        CompleteHabitResponseContent: components["schemas"]["Recording"];
        /**
         * @description The request conflicts with current state, e.g. starting a time track while one is
         *     already ongoing. Time tracks answer {"error": "..."}; contact writes answer the
         *     {"errors": [...]} list every other error path uses.
         */
        ConflictErrorResponseContent: {
            error?: string;
            errors?: string[];
            /**
             * Format: int64
             * @description Contact writes only: the contact that was written -- a create that clashes
             *     still creates the contact -- and the contacts already holding the email
             *     addresses that were sent, so a client can offer the merge the web offers.
             */
            contact_id?: number | bigint;
            conflicting_contact_ids?: (number | bigint)[];
        };
        /** @description Contact — the identity of someone in HEY */
        Contact: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            account_id?: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            name?: string;
            email_address?: string;
            avatar_url?: string;
            initials?: string;
            avatar_background_color?: string;
            contactable_type?: string;
            name_tag?: string;
        };
        ContactAvatarPayload: {
            uploaded_avatar: string;
        };
        /** @description Wire format: {contact: {uploaded_avatar: "signed-blob-id"}} */
        ContactAvatarRequestContent: {
            contact: components["schemas"]["ContactAvatarPayload"];
        };
        /** @description ContactDetail — extended contact with additional show fields */
        ContactDetail: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            account_id?: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            name?: string;
            email_address?: string;
            avatar_url?: string;
            initials?: string;
            avatar_background_color?: string;
            contactable_type?: string;
            name_tag?: string;
            /** @description Where to edit the contact in HEY, present only when the caller may edit it. */
            edit_app_url?: string;
            clearance?: components["schemas"]["Clearance"];
            aliases?: components["schemas"]["Contact"][];
            domain?: components["schemas"]["Domain"];
            /** @description The heading HEY gives the thread list, e.g. "All threads with GitHub" */
            entries_title?: string;
            /** @description One page of the threads this contact is on, newest first */
            postings?: components["schemas"]["Posting"][];
        };
        ContactGroup: {
            /** Format: int64 */
            id: number | bigint;
            name: string;
            /** Format: int32 */
            contacts_count: number;
        };
        ContactGroupContactsResponse: {
            contacts: components["schemas"]["Contact"][];
        };
        ContactGroupParams: {
            /** @description "New group" when a new group has none. */
            name?: string;
            /** @description Email addresses. An update replaces the group's contacts with these. */
            contacts?: string[];
        };
        /** @description Wire format: {contact_group: {name, contacts}}, contacts being email addresses. */
        ContactGroupRequestContent: {
            contact_group: components["schemas"]["ContactGroupParams"];
        };
        ContactGroupResponse: {
            contact_group: components["schemas"]["ContactGroup"];
        };
        ContactGroupsResponse: {
            contact_groups: components["schemas"]["ContactGroup"][];
        };
        ContactImport: {
            /** Format: int64 */
            id: number | bigint;
            status: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            /** Format: int32 */
            processed_cards_count: number;
            /** Format: int32 */
            cards_count: number;
            app_url?: string;
        };
        /** @description A contact's private note. Empty strings when there is no note. */
        ContactNote: {
            /** Format: int64 */
            contact_id: number | bigint;
            note: string;
            /** @description The note as editor HTML, the same markup the web hands Trix. */
            note_html: string;
        };
        ContactNotePayload: {
            note: string;
        };
        /** @description Wire format: {contact: {note: "..."}} */
        ContactNoteRequestContent: {
            contact: components["schemas"]["ContactNotePayload"];
        };
        ContactPayload: {
            name: string;
            email_address?: string;
            /** @description Sending the list replaces it: an address left out stops being an alias. */
            alias_email_addresses?: string[];
        };
        /** @description Wire format: {contact: {name, email_address, alias_email_addresses: [...]}} */
        ContactRequestContent: {
            contact: components["schemas"]["ContactPayload"];
        };
        ContactUserNameParams: {
            name?: string;
        };
        ContactUserParams: {
            contact_attributes?: components["schemas"]["ContactUserNameParams"];
            name_tag_attributes?: components["schemas"]["NameTagParams"];
        };
        ContactUserResponse: {
            contact: components["schemas"]["Contact"];
            name_tag: components["schemas"]["NameTag"];
        };
        /** @description Whom a message was addressed to, by how. */
        CorrespondedAddressed: {
            directly: components["schemas"]["Contact"][];
            copied: components["schemas"]["Contact"][];
            blindcopied: components["schemas"]["Contact"][];
        };
        /** @description A message from or to a contact, with whom it was addressed to and its thread. */
        CorrespondedEntry: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at: string;
            creator?: components["schemas"]["Contact"] | null;
            /** @description The name the message was sent under. */
            alternative_sender_name: string;
            summary: string;
            /** @description "message". */
            kind: string;
            app_url: string;
            /** Format: int64 */
            topic_id: number | bigint;
            /** @description The thread's name. */
            subject: string;
            addressed: components["schemas"]["CorrespondedAddressed"];
        };
        CreateAccountDeletionRequestContent: {
            /** @description "DELETE", typed by the person; HEY ignores case and punctuation. */
            confirmation_phrase: string;
        };
        CreateAccountExportRequestContent: {
            /** @description `calendars`, `contacts` or `emails`. */
            kind: string;
        };
        CreateAccountFamilyInvitationAcceptanceRequestContent: {
            /**
             * Format: int64
             * @description The id GetAccountFamilyInvitation answered.
             */
            invitation_id: number | bigint;
        };
        CreateBoxDesignationRequestContent: {
            /** Format: int64 */
            contact_id: number | bigint;
        };
        CreateBoxGroupRequestContent: {
            posting_ids: (number | bigint)[];
        };
        CreateBoxGroupResponseContent: components["schemas"]["BoxGroup"];
        CreateBulkReplyResponseContent: components["schemas"]["BulkReplyDelivery"];
        /** @description Wire format: {calendar_todo: {title, starts_at}} */
        CreateCalendarTodoRequestContent: {
            calendar_todo: components["schemas"]["CalendarTodoPayload"];
        };
        CreateCalendarTodoResponseContent: components["schemas"]["Recording"];
        /** @description Wire format: {clip: {entry_id, content}} */
        CreateClipRequestContent: {
            clip: components["schemas"]["ClipParams"];
        };
        CreateClipResponseContent: components["schemas"]["Clip"];
        /** @description Wire format: {account_id, collection: {name, summary}} */
        CreateCollectionRequestContent: {
            /** Format: int64 */
            account_id?: number | bigint;
            collection: components["schemas"]["CollectionParams"];
        };
        CreateCollectionResponseContent: components["schemas"]["Collection"];
        CreateContactGroupResponseContent: components["schemas"]["ContactGroupResponse"];
        /**
         * @description Wire format: {acting_user_id, contact: {...}} — creating also has to say which account
         *     the contact belongs to, since one identity can hold several.
         */
        CreateContactRequestContent: {
            /**
             * Format: int64
             * @description The identity's user on the account the contact should be filed under; Identity's
             *     all_users carries one per account. Left out, HEY files it under the first account.
             */
            acting_user_id?: number | bigint;
            contact: components["schemas"]["ContactPayload"];
        };
        CreateContactResponseContent: components["schemas"]["Contact"];
        CreateDevicePayload: {
            /** @description The push token the platform gave the app. */
            token: string;
            /** @description `android`, `ios`, `ios_dev` or `macos`, the platforms HEY pushes to. */
            platform: string;
            /** @description The device's name as the person knows it, e.g. "Pixel 9". */
            name?: string;
            /** @description Whether pushes arrive without a sound; left out, they do. */
            silent?: boolean;
            /** @description `email` or `calendar`, the app registering; `unknown` when left out. */
            app?: string;
        };
        CreateDeviceRequestContent: {
            device: components["schemas"]["CreateDevicePayload"];
        };
        CreateDirectUploadRequestContent: {
            blob: components["schemas"]["DirectUploadBlob"];
        };
        /** @description Wire format: {posting_ids: [...], folder: {name, status}} */
        CreateFolderForPostingsRequestContent: {
            posting_ids: (number | bigint)[];
            folder: components["schemas"]["FolderPayload"];
        };
        /** @description Wire format: {folder: {name}} */
        CreateFolderRequestContent: {
            folder: components["schemas"]["FolderParams"];
        };
        CreateFolderResponseContent: components["schemas"]["Folder"];
        CreateHabitResponseContent: components["schemas"]["Recording"];
        CreateIcalFileUploadRequestContent: {
            calendar_ical_upload_file: components["schemas"]["IcalFileUpload"];
        };
        /** @description Wire format: {acting_sender_id, message: {subject, content}, entry: {addressed: {directly: "..."}, scheduled_bubble_up, scheduled_bubble_up_on}} */
        CreateMessageRequestContent: {
            /** Format: int64 */
            acting_sender_id: number | bigint;
            message: components["schemas"]["MessagePayload"];
            entry?: components["schemas"]["MessageEntryPayload"];
        };
        CreateMessageResponseContent: components["schemas"]["SentMessage"];
        /**
         * @description Wire format: {acting_sender_id, message: {subject, content}, entry: {addressed: {directly: [...]}, mark_done, pop, scheduled_bubble_up, scheduled_bubble_up_on}}
         *     entry.addressed is optional on the wire but a reply posted without it is saved as a
         *     draft rather than delivered — HEY does not reply-all for the caller. Resolve the
         *     thread's recipients first and always send them.
         */
        CreateReplyRequestContent: {
            /** Format: int64 */
            acting_sender_id: number | bigint;
            message: components["schemas"]["ReplyMessagePayload"];
            entry?: components["schemas"]["MessageEntryPayload"];
        };
        CreateReplyResponseContent: components["schemas"]["SentMessage"];
        /** @description Wire format: {snippet: {name, content}} */
        CreateSnippetRequestContent: {
            snippet: components["schemas"]["SnippetParams"];
        };
        CreateSnippetResponseContent: components["schemas"]["Snippet"];
        CreateStickyResponseContent: components["schemas"]["Sticky"];
        CreateSudoSessionRequestContent: {
            password: string;
        };
        CreateTimeTrackResponseContent: components["schemas"]["Recording"];
        CreateTokenRequestContent: {
            /** @description "authorization_code" or "refresh_token". */
            grant_type: string;
            /** @description The OAuth client's id. */
            client_id: string;
            /**
             * @description Identifies this installation to HEY as a device: the value the authorization URL
             *     carried, for a code.
             */
            install_id: string;
            /** @description The authorization code the redirect carried (authorization_code). */
            code?: string;
            /** @description The redirect URI the authorization request named (authorization_code). */
            redirect_uri?: string;
            /** @description The PKCE verifier whose challenge the authorization request sent (authorization_code). */
            code_verifier?: string;
            /** @description The refresh token to trade (refresh_token). */
            refresh_token?: string;
        };
        /** @description Wire format: {comment: {content: "<div>…</div>"}} */
        CreateTopicCommentRequestContent: {
            comment: components["schemas"]["TopicCommentPayload"];
        };
        CreateTopicCommentResponseContent: components["schemas"]["Entry"];
        /** @description Wire format: {account_id, workflow: {name}} */
        CreateWorkflowRequestContent: {
            /** Format: int64 */
            account_id?: number | bigint;
            workflow: components["schemas"]["WorkflowParams"];
        };
        CreateWorkflowResponseContent: components["schemas"]["Workflow"];
        /** @description Wire format: {workflow_stage: {name}}, all optional. */
        CreateWorkflowStageRequestContent: {
            workflow_stage?: components["schemas"]["OptionalWorkflowStageParams"];
        };
        CreateWorkflowStageResponseContent: components["schemas"]["WorkflowStageDetail"];
        /** @description Wire format: {workflow_staging: {workflow_stage_id}}, all optional. */
        CreateWorkflowStagingRequestContent: {
            workflow_staging?: components["schemas"]["OptionalWorkflowStagingPayload"];
        };
        /** @description The export CreateAccountExport started, wrapped in `export` as HEY answers it. */
        CreatedAccountExport: {
            export: components["schemas"]["AccountExport"];
        };
        DefaultSenderParams: {
            /**
             * Format: int64
             * @description One of the identity's sender contacts, or null for the last used address.
             */
            contact_id: (number | bigint) | null;
        };
        /** @description DeletedPosting — the stub the changes feed answers with for a posting that is gone */
        DeletedPosting: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            box_id?: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            deleted_at?: string;
        };
        /** @description A device registered for pushes, as HEY keeps it. */
        Device: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: int64
             * @description The session that registered it, or registered its token last.
             */
            session_id: number | bigint;
            /** Format: int64 */
            identity_id: number | bigint;
            name?: string | null;
            /** @description `android`, `ios`, `ios_dev` or `macos`, or a platform an older app registered. */
            platform: string;
            token: string;
            silent: boolean;
            /**
             * @description The HEY app that registered it: `unknown`, `email` or `calendar` (haystack
             *     app/models/device.rb, `enum :app`). A string rather than an enum: `unknown` is a value
             *     here, and every SDK's open enum keeps that name for a value it does not know.
             */
            app: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at: string;
        };
        DirectUpload: {
            signed_id: string;
            attachable_sgid: string;
            direct_upload: components["schemas"]["DirectUploadTarget"];
        };
        DirectUploadBlob: {
            filename: string;
            /** Format: int64 */
            byte_size: number | bigint;
            checksum: string;
            content_type: string;
        };
        DirectUploadHeaders: {
            [key: string]: string;
        };
        DirectUploadTarget: {
            url: string;
            headers?: components["schemas"]["DirectUploadHeaders"];
        };
        /** @description Domain — email domain */
        Domain: {
            /** Format: int64 */
            id: number | bigint;
            address?: string;
            app_url?: string;
            avatar_url?: string;
        };
        /** @description An email's RFC 822 source. */
        DownloadMessageOriginalOutputPayload: string;
        /** @description DraftMessage — a draft entry */
        DraftMessage: {
            /** Format: int64 */
            id: number | bigint;
            subject?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            creator?: components["schemas"]["Contact"];
            /** Format: int64 */
            account_id?: number | bigint;
            summary?: string;
            url?: string;
            app_url?: string;
            edit_url?: string;
            addressed_contacts?: components["schemas"]["Contact"][];
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            scheduled_delivery_at?: string;
            /** Format: int64 */
            topic_id?: number | bigint;
            is_reply?: boolean;
            /** Format: int64 */
            replied_entry_id?: number | bigint;
            sender?: components["schemas"]["Contact"];
        };
        /** @description Entry — a message entry within a topic */
        Entry: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            /**
             * Format: date-time
             * @description Delivery time. Present on the latest entry in Sent topics.
             */
            active_at?: string;
            creator?: components["schemas"]["Contact"];
            alternative_sender_name?: string;
            summary?: string;
            kind?: string;
            app_url?: string;
            subject?: string;
            /** Format: int64 */
            topic_id?: number | bigint;
            addressed?: components["schemas"]["Addressed"];
            /**
             * @description The entry's body as HTML, as GetMessage serves it. Present on the note
             *     CreateTopicComment answers; the topic's entry index carries summaries only.
             */
            content?: string;
            /**
             * @description Who sees the note besides its author. Present on the note CreateTopicComment
             *     answers; see TopicCommentAudience.
             */
            visible_to?: components["schemas"]["Contact"][];
            /**
             * @description Whether the note is seen only on a collection. Present on the note
             *     CreateTopicComment answers; see TopicCommentAudience.
             */
            collection_only?: boolean;
        };
        /** @description A calendar file a message carried, as the invitation card draws it. */
        EntryIcalEvent: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: int64
             * @description The message that carried it.
             */
            entry_id: number | bigint;
            /** @description The file's iTIP method (REQUEST, REPLY, CANCEL or PUBLISH); null for a file that names none. */
            method?: string | null;
            /** @description Whether it is an invitation the person can answer. */
            invitation: boolean;
            state: components["schemas"]["IcalEventState"];
            summary?: string | null;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            starts_at: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            ends_at: string;
            all_day: boolean;
            starts_at_time_zone_name?: string | null;
            ends_at_time_zone_name?: string | null;
            location?: string | null;
            /** @description How it repeats, as "every week 3 times"; null when it does not. */
            recurrence_description?: string | null;
            organizer?: components["schemas"]["IcalEventOrganizer"] | null;
            attendees: components["schemas"]["IcalEventAttendee"][];
            replied_by?: components["schemas"]["IcalEventAttendee"] | null;
            /**
             * Format: int64
             * @description The message carrying the revision that supersedes this one.
             */
            newer_entry_id?: (number | bigint) | null;
            /**
             * Format: int64
             * @description The calendar's copy, when it is on one.
             */
            recording_id?: (number | bigint) | null;
            /** @description The answer the card shows chosen; null where it shows none. */
            reply_status?: components["schemas"]["AttendanceStatus"] | null;
            /** @description The address an answer to the invitation goes from. */
            sender_email_address?: string | null;
            calendars: components["schemas"]["IcalEventCalendar"][];
            /**
             * Format: int64
             * @description The calendar the picker chooses; null when it offers none.
             */
            calendar_id?: (number | bigint) | null;
        };
        /** @description A reply to an invitation a message carried. */
        EntryIcalEventReply: {
            /**
             * @description accepted, tentative or declined, which mail the organizer, or needs_action or
             *     delegated, which do not.
             */
            status: string;
            /** @description One of the person's own addresses, the one the reply goes from. */
            sender_email_address: string;
            /**
             * Format: int64
             * @description One of the person's own calendars, the one accepted or tentative puts the event on.
             */
            calendar_id?: number | bigint;
        };
        /** @description Extenzion — external account extension */
        Extenzion: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            app_url?: string;
        };
        ExternalAccount: {
            /** Format: int64 */
            id: number | bigint;
            contact?: components["schemas"]["Contact"];
        };
        /** @description The account whose family plan sent an invitation. */
        FamilyInvitationOrganizer: {
            name: string;
            /** @description Its primary owner's address. */
            email_address: string;
        };
        FamilyRelation: {
            kind: components["schemas"]["FamilyRelationKind"];
            /** @description Whether this relation is the plan's organizer. */
            organizer: boolean;
            /** @description The account's name; null for an invitation to an address with no account yet. */
            account_name?: string | null;
            email_address: string;
        };
        /**
         * @description What a family relation is (haystack app/views/accounts/families/show.json.jbuilder): an
         *     account in the plan, or an invitation not yet accepted.
         * @enum {string}
         */
        FamilyRelationKind: "membership" | "invitation" | (string & {});
        FilePostingsRequestContent: {
            posting_ids: (number | bigint)[];
            /** Format: int64 */
            folder_id: number | bigint;
        };
        FirstWeekDayParams: {
            /** @description Lowercase day name, sunday through saturday. */
            first_week_day: string;
        };
        FirstWeekDayPreference: {
            /**
             * Format: int32
             * @description 0 is Sunday through 6 Saturday, as GetIdentity serves it.
             */
            first_week_day: number;
        };
        /** @description Folder — email folder */
        Folder: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            app_url?: string;
        };
        FolderParams: {
            name: string;
        };
        FolderPayload: {
            name: string;
            status?: string;
        };
        /** @description FolderWithPostings — folder detail with the postings filed in it */
        FolderWithPostings: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            app_url?: string;
            postings?: components["schemas"]["Posting"][];
        };
        ForbiddenErrorResponseContent: {
            message: string;
        };
        GetAccountBillingResponseContent: {
            account: components["schemas"]["BillingAccount"];
            state: components["schemas"]["BillingState"];
            subscription?: components["schemas"]["BillingSubscription"] | null;
            /**
             * Format: double
             * @description The account's own price in dollars, a domains account's total; null for a home account.
             */
            price?: number | null;
            /** Format: int32 */
            users_count: number;
            /**
             * Format: date
             * @description The next renewal; a trial's end; when a canceled renewal closes the account.
             *     Null for a comped account and a family dependent.
             */
            renews_on?: string | null;
            credit_card?: components["schemas"]["BillingCreditCard"] | null;
            family: components["schemas"]["BillingFamily"];
            close: components["schemas"]["BillingClose"];
            invoices: components["schemas"]["BillingInvoice"][];
            urls: components["schemas"]["BillingUrls"];
        };
        GetAccountExportDownloadResponseContent: {
            url: string;
        };
        GetAccountFamilyInvitationResponseContent: {
            /**
             * Format: int64
             * @description The invitation's id, which CreateAccountFamilyInvitationAcceptance sends back so it
             *     accepts this invitation and no other.
             */
            id: number | bigint;
            organizer: components["schemas"]["FamilyInvitationOrganizer"];
            /** @description Whether joining ends what this account pays for itself. */
            will_stop_paying: boolean;
            /**
             * @description The app store renewing this account's own plan, which is canceled there before the
             *     invitation can be accepted; null when no store renews it.
             */
            renewing_store?: components["schemas"]["AppStore"] | null;
        };
        GetAccountFamilyResponseContent: {
            /** @description Whether this account organizes the plan. */
            organizer: boolean;
            /** @description The plan's members and invitations, as haystack's families page lists them. */
            relations: components["schemas"]["FamilyRelation"][];
            /**
             * Format: int32
             * @description Places left in the plan for the organizer; 0 for anyone else.
             */
            open_slots: number;
        };
        GetAccountInvoiceResponseContent: {
            /** @description Signed: whoever holds it reads the invoice. */
            url: string;
        };
        GetAccountPaidStatusResponseContent: {
            /**
             * @description What pays for the account: billing's payment source (`card`, `check`, `apple` or
             *     `google`), `comped` for an account HEY comps, or `card` for a paying one with no
             *     source on record. Null for a trial with no card.
             */
            billed_by?: string | null;
            /**
             * Format: date
             * @description The day the account is paid until; null for a comped account, whose payment never
             *     ends, and for one nothing bills.
             */
            paid_until?: string | null;
            /**
             * Format: date-time
             * @description Until when the store goes on retrying a renewal it could not charge; null otherwise.
             */
            store_retrying_until?: string | null;
            /** @description Whether the account has a second store subscription beside the one that bills it. */
            second_store_subscription: boolean;
            family: components["schemas"]["AccountFamilyRole"];
            /**
             * @description The id billing issued the account for the app stores to name it by; null when there
             *     is none.
             */
            store_token?: string | null;
        };
        GetAdvancedSearchFiltersResponseContent: components["schemas"]["AdvancedSearchFilters"];
        GetAsideboxResponseContent: components["schemas"]["BoxShowResponse"];
        GetAutoResponderResponseContent: components["schemas"]["AutoResponder"];
        GetBoxGlanceResponseContent: {
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            last_glanced_at?: string | null;
            description: string;
        };
        GetBoxGroupResponseContent: components["schemas"]["BoxGroupWithPostings"];
        GetBoxPostingChangesResponseContent: {
            added?: components["schemas"]["Posting"][];
            updated?: components["schemas"]["Posting"][];
            deleted?: components["schemas"]["DeletedPosting"][];
        };
        GetBoxResponseContent: components["schemas"]["BoxShowResponse"];
        GetBubbleboxResponseContent: components["schemas"]["BoxShowResponse"];
        GetBundleUnseenPostingsResponseContent: {
            contact: components["schemas"]["Contact"];
            postings: components["schemas"]["Posting"][];
        };
        GetCalendarDayResponseContent: components["schemas"]["CalendarPeriod"];
        GetCalendarRecordingsResponseContent: components["schemas"]["CalendarRecordingsResponse"];
        GetCalendarWeekResponseContent: components["schemas"]["CalendarPeriod"];
        GetCalendarYearResponseContent: components["schemas"]["CalendarYear"];
        GetClearancesResponseContent: components["schemas"]["ClearanceSummary"];
        GetClosedAccountResponseContent: {
            purpose: components["schemas"]["AccountPurpose"];
            /** @description A HEY for Domains account's domain; null for any other. */
            domain?: string | null;
            /** @description Whether its mail is deleted already. */
            purged: boolean;
            /** @description Whether it is set to be deleted for good. */
            marked_for_full_deletion: boolean;
            /**
             * Format: date
             * @description The day the account is deleted by, 30 days after it closed; null for a closed account
             *     with no record of its closing.
             */
            deleted_by?: string | null;
            /**
             * Format: date
             * @description The day its backups are deleted by, 60 days after it closed; null as `deleted_by` is.
             */
            backups_deleted_by?: string | null;
            /** @description Whether the person is the account's owner. */
            owner: boolean;
            /** @description Whether CreateAccountDeletion may delete it now. */
            can_delete: boolean;
            /** @description Whether mail to it may still be forwarded elsewhere. */
            allow_outbound_forwarding: boolean;
            urls: components["schemas"]["ClosedAccountUrls"];
        };
        GetCollectionResponseContent: components["schemas"]["CollectionWithPostings"];
        GetContactGroupResponseContent: components["schemas"]["ContactGroupResponse"];
        GetContactNoteResponseContent: components["schemas"]["ContactNote"];
        GetContactResponseContent: components["schemas"]["ContactDetail"];
        GetContactUserResponseContent: components["schemas"]["ContactUserResponse"];
        GetEverythingTopicsResponseContent: components["schemas"]["TopicListResponse"];
        GetFeedboxResponseContent: components["schemas"]["BoxShowResponse"];
        GetFolderResponseContent: components["schemas"]["FolderWithPostings"];
        GetIdentityResponseContent: components["schemas"]["Identity"];
        GetImboxResponseContent: components["schemas"]["BoxShowResponse"];
        GetImboxSeenResponseContent: components["schemas"]["BoxShowResponse"];
        GetJournalEntryResponseContent: components["schemas"]["Recording"];
        GetLaterboxResponseContent: components["schemas"]["BoxShowResponse"];
        GetMessageAttachmentPageResponseContent: {
            /** Format: int32 */
            page: number;
            /** Format: int32 */
            page_count: number;
            /** @description The image's media type: image/jpeg. */
            content_type: string;
            /**
             * @description The page image, base64-encoded (standard alphabet, padded). A string rather than a
             *     binary body, since every SDK reads an operation's 2xx as JSON or a download.
             */
            image: string;
        };
        GetMessageAttachmentResponseContent: {
            /** @description The file's name, as its sender gave it. */
            filename: string;
            content_type: string;
            /** Format: int64 */
            byte_size: number | bigint;
            /**
             * Format: int32
             * @description How many pages GetMessageAttachmentPage can render: a PDF's page count, 1 for an
             *     image, null for any other kind of file. HEY always sends it.
             */
            page_count?: number | null;
            /**
             * @description The file's text, for text/plain and text/csv only: the first 256 KB as UTF-8, with
             *     invalid bytes replaced.
             */
            text?: string;
            /** @description True when text stops short of the whole file. */
            text_truncated?: boolean;
        };
        GetMessageEditResponseContent: components["schemas"]["MessageEditState"];
        GetMessageResponseContent: components["schemas"]["Message"];
        GetMyClearancesResponseContent: components["schemas"]["ClearanceListResponse"];
        GetNavigationResponseContent: components["schemas"]["NavigationResponse"];
        GetOngoingTimeTrackResponseContent: components["schemas"]["Recording"];
        GetScreenedOutTopicsResponseContent: components["schemas"]["TopicListResponse"];
        GetSentTopicsResponseContent: components["schemas"]["TopicListResponse"];
        GetSpamTopicsResponseContent: components["schemas"]["TopicListResponse"];
        GetStorefrontLocationResponseContent: {
            /** @description The storefront's address, carrying its sign-in token: whoever holds it is signed in. */
            url: string;
        };
        GetTopicCommentAudienceResponseContent: components["schemas"]["TopicCommentAudience"];
        GetTopicEntriesResponseContent: components["schemas"]["Entry"][];
        GetTopicNettingsResponseContent: components["schemas"]["TopicNettingsResponse"];
        GetTopicNotificationBellResponseContent: {
            /** @description True while the caller gets a push notification for each new message on the thread. */
            notifying: boolean;
        };
        GetTopicPublicationResponseContent: components["schemas"]["TopicPublication"];
        GetTopicResponseContent: components["schemas"]["Topic"];
        GetTrailboxResponseContent: components["schemas"]["BoxShowResponse"];
        GetTrashTopicsResponseContent: components["schemas"]["TopicListResponse"];
        GetWorkflowResponseContent: components["schemas"]["Workflow"];
        GetWorkflowStageResponseContent: components["schemas"]["WorkflowStageDetail"];
        GetWorldListResponseContent: components["schemas"]["WorldListPage"];
        GetWorldPostEditResponseContent: components["schemas"]["WorldPostEditResponse"];
        GetWorldPostResponseContent: components["schemas"]["WorldPostResponse"];
        /**
         * @description What was asked for is no longer there to have, e.g. an export past its expiry:
         *     {"error": "expired"}.
         */
        GoneErrorResponseContent: {
            error?: string;
        };
        HabitPayload: {
            name?: string;
            icon?: string;
            color?: string;
            /** @description Days of the week the habit runs on, 0 for Sunday through 6 for Saturday */
            days?: number[];
        };
        /** @description Wire format: {calendar_habit: {name, icon, color, days: [0..6]}} */
        HabitRequestContent: {
            calendar_habit: components["schemas"]["HabitPayload"];
        };
        IcalEventAttendee: {
            email_address: string;
            /** @description The person's own name for them, else the file's, else the address. */
            name: string;
            status: components["schemas"]["AttendanceStatus"];
        };
        /** @description A calendar the picker offers. */
        IcalEventCalendar: {
            /** Format: int64 */
            id: number | bigint;
            name?: string | null;
            color?: string | null;
            kind: components["schemas"]["CalendarKind"];
        };
        IcalEventOrganizer: {
            email_address: string;
            /** @description The person's own name for them, else the file's, else the address. */
            name: string;
        };
        /**
         * @description The invitation card's branch for a calendar file
         *     (haystack app/views/entries/calendar/ical_events/_ical_event.json.jbuilder).
         * @enum {string}
         */
        IcalEventState: "reply_received" | "out_of_date" | "cancelled" | "changed" | "on_calendar" | "not_on_calendar" | (string & {});
        /** @description A calendar file to import, and the calendar it goes on. */
        IcalFileUpload: {
            /** @description The signed id of a direct upload of the file. */
            ical_file: string;
            /**
             * Format: int64
             * @description One of the person's own calendars.
             */
            destination_calendar_id: number | bigint;
        };
        Identity: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            avatar_url?: string;
            icon_url?: string;
            time_zone?: string;
            time_zone_name?: string;
            /** Format: int32 */
            time_zone_offset?: number;
            auto_time_zone?: boolean;
            /** Format: int32 */
            first_week_day?: number;
            time_format?: components["schemas"]["TimeFormat"];
            undo_send?: boolean;
            /**
             * @description Whether you're in the HEY Spam Corps. Its members get a Spam button in the Screener and
             *     a way to mark everything waiting there as spam.
             */
            spam_spotter?: boolean;
            primary_contact?: components["schemas"]["Contact"];
            all_users?: components["schemas"]["User"][];
            accounts?: components["schemas"]["Account"][];
            senders?: components["schemas"]["Sender"][];
        };
        ImboxNotificationBell: {
            /** @description Pass to EnableNotificationBell, DisableNotificationBell or ToggleNotificationBell. */
            notifiable_sgid: string;
            notifying: boolean;
        };
        InboundRedeliveriesResponse: {
            inbound_redeliveries: components["schemas"]["InboundRedelivery"][];
        };
        InboundRedelivery: {
            /**
             * Format: int64
             * @description Pass to DeleteInboundRedelivery.
             */
            id: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /** Format: int64 */
            user_id?: number | bigint;
            /** Format: int64 */
            recipient_id?: number | bigint;
            sender?: components["schemas"]["Contact"];
            user?: components["schemas"]["Contact"];
            recipient?: components["schemas"]["Contact"];
        };
        InternalServerErrorResponseContent: {
            message: string;
        };
        /** @description JoinLink — video/meeting join link */
        JoinLink: {
            title?: string;
            url?: string;
        };
        JournalEntryPayload: {
            content: string;
        };
        ListAccountExportsResponseContent: {
            exports: components["schemas"]["AccountExport"][];
            /** @description The kinds with an export pending or processing, which CreateAccountExport refuses. */
            exporting: components["schemas"]["AccountExportKind"][];
            /** @description Whether the account is a HEY for Domains account. */
            domains: boolean;
        };
        ListAddressableContactsResponseContent: string[][];
        ListAttendableContactsResponseContent: string[][];
        ListAutoRespondersResponseContent: components["schemas"]["AutoRespondersResponse"];
        ListBoxGroupsResponseContent: components["schemas"]["BoxGroupsResponse"];
        ListBoxesResponseContent: components["schemas"]["Box"][];
        ListCalendarDaysResponseContent: components["schemas"]["CalendarDayListPayload"];
        ListCalendarWeeksResponseContent: components["schemas"]["CalendarWeekListPayload"];
        ListCalendarsResponseContent: components["schemas"]["CalendarListPayload"];
        ListClipsResponseContent: components["schemas"]["Clip"][];
        ListCollectionsResponseContent: components["schemas"]["Collection"][];
        ListContactAttachmentsResponseContent: components["schemas"]["ListedAttachment"][];
        ListContactEmailsFromResponseContent: components["schemas"]["CorrespondedEntry"][];
        ListContactEmailsToResponseContent: components["schemas"]["CorrespondedEntry"][];
        ListContactGroupContactsResponseContent: components["schemas"]["ContactGroupContactsResponse"];
        ListContactGroupsResponseContent: components["schemas"]["ContactGroupsResponse"];
        ListContactsResponseContent: components["schemas"]["Contact"][];
        ListDomainAttachmentsResponseContent: components["schemas"]["ListedAttachment"][];
        ListDraftsResponseContent: components["schemas"]["DraftMessage"][];
        ListEntryIcalEventsResponseContent: components["schemas"]["EntryIcalEvent"][];
        ListInboundRedeliveriesResponseContent: components["schemas"]["InboundRedeliveriesResponse"];
        ListJournalEntriesResponseContent: components["schemas"]["Recording"][];
        ListMessageAttachmentsResponseContent: components["schemas"]["MessageAttachment"][];
        ListNotificationBellsResponseContent: components["schemas"]["NotificationBellsResponse"];
        ListPublicationsResponseContent: components["schemas"]["PublicationsResponse"];
        ListRecyclablesResponseContent: components["schemas"]["RecyclablesResponse"];
        ListSnippetsResponseContent: components["schemas"]["Snippet"][];
        ListStickiesResponseContent: components["schemas"]["Sticky"][];
        ListTimeTrackCategoriesResponseContent: components["schemas"]["TimeTrackCategory"][];
        ListTimeTracksResponseContent: components["schemas"]["TrackedTime"];
        ListTopicWorkflowsResponseContent: components["schemas"]["TopicWorkflow"][];
        ListWorkflowsResponseContent: components["schemas"]["Workflow"][];
        ListWorldListsResponseContent: components["schemas"]["WorldListsResponse"];
        /** @description A file a message carried, as a contact's or a domain's files page lists it. */
        ListedAttachment: {
            /**
             * Format: int64
             * @description The file's own id, the one its upload is stored under: not a posting's.
             */
            id: number | bigint;
            filename: string;
            content_type?: string | null;
            /** Format: int64 */
            byte_size?: (number | bigint) | null;
            /** @description Where HEY serves the file. */
            url: string;
            /**
             * Format: date-time
             * @description When the message carrying it arrived.
             */
            created_at: string;
            /**
             * Format: int64
             * @description The message that carried it.
             */
            entry_id: number | bigint;
            /** Format: int64 */
            topic_id?: (number | bigint) | null;
            /** @description The thread's name. */
            subject?: string | null;
            creator?: components["schemas"]["Contact"] | null;
        };
        MarkPostingsRequestContent: {
            posting_ids: (number | bigint)[];
        };
        /** @description Wire format: {merging_contact_ids: [id, ...]}. */
        MergeContactsRequestContent: {
            merging_contact_ids: (number | bigint)[];
        };
        MergeContactsResponseContent: {
            contact: components["schemas"]["Contact"];
            merged_contact_ids: (number | bigint)[];
            /** @description Contacts asked for and not merged: past HEY's three, or not mergeable. */
            unmerged_contact_ids: (number | bigint)[];
        };
        /** @description Message — full message detail */
        Message: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            url?: string;
            creator?: components["schemas"]["Contact"];
            sender?: components["schemas"]["Contact"];
            is_reply?: boolean;
            subject?: string;
            /**
             * @description The body as HEY's editor takes it: the sender's style sheets and the class and style on
             *     its images are dropped.
             */
            content?: string;
            /**
             * @description The body as HEY displays it, what the web's message frame holds: the sender's style
             *     sheets and the class and style on its images kept, attachment URLs needing no session.
             *     Present on GetMessage.
             */
            display_content?: string;
            addressed?: components["schemas"]["Addressed"];
            show_addressed_selector?: boolean;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            scheduled_delivery_at?: string;
            posting?: components["schemas"]["MessagePostingContext"];
            addressed_sender?: components["schemas"]["AddressedSender"];
            /** @description The account addresses HEY recorded this inbound message arriving through. */
            received_via?: components["schemas"]["MessageReceivedVia"][];
            /**
             * Format: int64
             * @description The thread the message is on. Present on GetMessage.
             */
            topic_id?: number | bigint;
            /**
             * @description The thread's screened_in, as GetTopic answers it: false while the thread waits in the
             *     Screener for the caller, or after they screened its sender out. Present on GetMessage.
             */
            screened_in?: boolean;
        };
        /**
         * @description Recipients per kind, each a list of email addresses.
         *     haystack applies Array() to each kind, so a JSON array is the correct wire format
         *     (a bare string would be treated as a single address, not split on commas).
         */
        MessageAddressed: {
            directly?: string[];
            copied?: string[];
            blindcopied?: string[];
        };
        /** @description One file attached to a message, as ListMessageAttachments lists it. */
        MessageAttachment: {
            /**
             * Format: int32
             * @description The file's number in the message, counting from 1. Not its index in the list, which
             *     leaves out files that can't be served.
             */
            attachment: number;
            /** @description The file's name, as its sender gave it. */
            filename: string;
            content_type: string;
            /** Format: int64 */
            byte_size: number | bigint;
        };
        /**
         * @description HEY won't serve a message's files: 403 {"error": "not_screened_in"} when the caller hasn't
         *     screened its sender in, {"error": "spam"} when it's in Spam. Any other 403 has no error.
         */
        MessageAttachmentForbiddenErrorResponseContent: {
            error?: string;
        };
        /**
         * @description A file HEY can't read or render: 422 {"error": "password_protected"}, "unreadable",
         *     "too_large", or, for a page, "unsupported".
         */
        MessageAttachmentUnreadableErrorResponseContent: {
            error: string;
        };
        /** @description MessageDraft — a prefilled compose payload (forward, reply). Unsent, so it has no id. */
        MessageDraft: {
            url?: string;
            creator?: components["schemas"]["Contact"];
            sender?: components["schemas"]["Contact"];
            is_reply?: boolean;
            subject?: string;
            content?: string;
            addressed?: components["schemas"]["Addressed"];
            show_addressed_selector?: boolean;
            posting?: components["schemas"]["MessagePostingContext"];
            addressed_sender?: components["schemas"]["AddressedSender"];
        };
        /**
         * @description MessageEditState — a saved draft as the editor sees it. The same compose fields as
         *     MessageDraft, plus the identity and scheduling a saved entry carries.
         */
        MessageEditState: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            url?: string;
            creator?: components["schemas"]["Contact"];
            sender?: components["schemas"]["Contact"];
            is_reply?: boolean;
            subject?: string;
            content?: string;
            addressed?: components["schemas"]["Addressed"];
            show_addressed_selector?: boolean;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            scheduled_delivery_at?: string;
            posting?: components["schemas"]["MessagePostingContext"];
            addressed_sender?: components["schemas"]["AddressedSender"];
            /** Format: int64 */
            topic_id?: number | bigint;
            /** Format: int64 */
            replied_entry_id?: number | bigint;
        };
        MessageEntryPayload: {
            addressed?: components["schemas"]["MessageAddressed"];
            /**
             * @description "drafted" saves the entry as a draft instead of delivering it. Any other value
             *     (or omitting it) delivers through the undo-delay window.
             */
            status?: string;
            /**
             * @description "true" schedules delivery for the date and hour below; the entry stays drafted
             *     with a scheduled_delivery_at until then. On an update, omitting it clears an
             *     existing scheduled delivery.
             */
            scheduled_delivery?: string;
            /**
             * @description The delivery date: YYYY-MM-DD, "today" or "tomorrow", read in UTC, as HEY's
             *     API reads every JSON request's times.
             */
            scheduled_delivery_at_date?: string;
            /**
             * @description The delivery hour, "0" through "23", in UTC like the date — a string so that
             *     midnight survives omitempty. HEY schedules to the hour.
             */
            scheduled_delivery_at_hour?: string;
            /**
             * @description On a reply, "true" moves the sender's own posting of the thread to the Imbox once
             *     the reply is delivered: HEY's "Send & Mark Done" for a thread in Reply Later or
             *     Set Aside. "true" is the only value HEY reads; omit it otherwise.
             */
            mark_done?: string;
            /**
             * @description On a reply, "true" cancels the bubble up on the sender's own posting of the thread
             *     once the reply is delivered: HEY's "Send & Pop" for a bubbled-up thread. "true" is
             *     the only value HEY reads; omit it otherwise.
             */
            pop?: string;
            /**
             * @description "true" bubbles the thread up on scheduled_bubble_up_on unless someone replies by
             *     then: HEY's "Send & Bubble Up if no reply", on a reply or a new message. "true" is
             *     the only value HEY reads; omit it otherwise.
             */
            scheduled_bubble_up?: string;
            /**
             * @description The day to bubble the thread up if no reply has come: YYYY-MM-DD, "today" or
             *     "tomorrow". HEY reads it only with scheduled_bubble_up and ignores a date it can't
             *     parse.
             */
            scheduled_bubble_up_on?: string;
        };
        MessagePayload: {
            subject: string;
            content: string;
        };
        /** @description MessagePostingContext — posting context for a message */
        MessagePostingContext: {
            box?: string;
        };
        /** @description MessageReceivedVia — one delivery address HEY recorded for an inbound message */
        MessageReceivedVia: {
            email_address: string;
            contact?: components["schemas"]["Contact"];
        };
        MovePostingsRequestContent: {
            posting_ids: (number | bigint)[];
            /** Format: int64 */
            box_id: number | bigint;
        };
        /** @description Wire format: {id, position} — both at the top level. */
        MoveStickyRequestContent: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int32 */
            position: number;
        };
        MoveTopicRequestContent: {
            /** Format: int64 */
            box_id: number | bigint;
        };
        /** @description Wire format: {id, position}, id being the stage's. */
        MoveWorkflowStageRequestContent: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int32 */
            position: number;
        };
        MoveWorkflowStagingRequestContent: {
            workflow_staging: components["schemas"]["WorkflowStagingPayload"];
        };
        NameTag: {
            enabled: boolean;
            /** @description Editor HTML. */
            content?: string;
            /**
             * Format: int32
             * @description The most characters the content may have.
             */
            limit?: number;
        };
        NameTagParams: {
            enabled?: boolean;
            /** @description HTML. */
            content?: string;
        };
        /** @description NavigationIcon */
        NavigationIcon: {
            name?: string;
            android_url?: string;
            ios_url?: string;
        };
        /** @description NavigationItem */
        NavigationItem: {
            title?: string;
            app_url?: string;
            platform?: string;
            hotkey?: string;
            highlighted?: boolean;
            icon?: components["schemas"]["NavigationIcon"];
            menu_items?: components["schemas"]["NavigationItem"][];
        };
        /** @description NavigationResponse */
        NavigationResponse: {
            items?: components["schemas"]["NavigationItem"][];
            hotkeys?: components["schemas"]["NavigationItem"][];
        };
        /** @description Netting — a thread the Catch-all caught, by its latest message */
        Netting: {
            /** Format: int64 */
            account_id: number | bigint;
            topic: components["schemas"]["NettingTopic"];
            entry: components["schemas"]["NettingEntry"];
            sender?: components["schemas"]["Contact"];
            /** @description The address on your domain the message was sent to. */
            recipient?: string;
        };
        /** @description NettingEntry — the caught thread's latest message */
        NettingEntry: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            subject?: string;
            summary?: string;
        };
        /** @description NettingTopic — the caught thread */
        NettingTopic: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            active_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
        };
        NewBulkReplyResponseContent: components["schemas"]["BulkReplyDraft"];
        NewEntryForwardResponseContent: components["schemas"]["MessageDraft"];
        NewEntryReplyResponseContent: components["schemas"]["MessageDraft"];
        NotFoundErrorResponseContent: {
            message: string;
        };
        NotificationBell: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            account_id: number | bigint;
            notifiable_type: string;
            /** Format: int64 */
            notifiable_id: number | bigint;
            /** @description Pass to EnableNotificationBell, DisableNotificationBell or ToggleNotificationBell. */
            notifiable_sgid: string;
            kind?: string;
            /** @description The thread's subject, the contact's or the box's name. */
            name?: string;
        };
        NotificationBellsResponse: {
            imbox: components["schemas"]["ImboxNotificationBell"];
            notification_bells: components["schemas"]["NotificationBell"][];
        };
        /**
         * @description A refusal from the token endpoint (RFC 6749 §5.2): invalid_request, invalid_grant,
         *     unsupported_grant_type and the like. `error` is the code a client acts on;
         *     `error_description` is HEY's sentence for a person ("install_id doesn't identify this install.
         *     Upgrade your client.").
         */
        OAuthBadRequestErrorResponseContent: {
            error: string;
            error_description?: string;
        };
        /** @description unauthorized_client, or two_factor_authentication_required. */
        OAuthForbiddenErrorResponseContent: {
            error: string;
            error_description?: string;
        };
        /** @description The tokens a grant answers. */
        OAuthToken: {
            access_token: string;
            /** @description "bearer". */
            token_type: string;
            /**
             * Format: int64
             * @description Seconds the access token lasts from the moment HEY answered.
             */
            expires_in?: number | bigint;
            /**
             * @description The token to refresh with: a new one for a code; for a refresh, the one sent, or the
             *     next one when HEY rotates the client's refresh tokens.
             */
            refresh_token?: string;
            /**
             * @description The scope the access token holds, space-separated: "full" for HEY's own apps, or what
             *     the authorization granted ("read", "write", "send").
             */
            scope?: string;
        };
        /** @description rate_limit_exceeded: too many failed grants within the hour. */
        OAuthTooManyRequestsErrorResponseContent: {
            error: string;
            error_description?: string;
        };
        /**
         * @description invalid_client, or invalid_grant for a dead refresh token: HEY answers that one 401 rather
         *     than RFC 6749's 400, since shipped apps sign out on a refresh 401. The code tells the two
         *     apart.
         */
        OAuthUnauthorizedErrorResponseContent: {
            error: string;
            error_description?: string;
        };
        OptionalSnippetParams: {
            name?: string;
            /** @description Rich-text HTML or plain text */
            content?: string;
        };
        OptionalWorkflowStageParams: {
            name?: string;
        };
        OptionalWorkflowStagingPayload: {
            /**
             * Format: int64
             * @description The stage to add the topic to. It must be one of the workflow's stages.
             */
            workflow_stage_id?: number | bigint;
        };
        /** @description Organizer — calendar event organizer */
        Organizer: {
            email_address?: string;
            name?: string;
        };
        /** @description Posting — polymorphic by `kind` (topic, bundle, entry) */
        Posting: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            observed_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            active_at?: string;
            /** Format: int64 */
            box_id?: number | bigint;
            /** Format: int64 */
            account_id?: number | bigint;
            /** @description Discriminator: "topic", "bundle", or "entry" */
            kind: string;
            seen?: boolean;
            bundled?: boolean;
            muted?: boolean;
            note?: components["schemas"]["PostingNote"];
            preapproved_clearance?: boolean;
            /** Format: int64 */
            box_group_id?: number | bigint;
            includes_attachments?: boolean;
            includes_calendar_invites?: boolean;
            bubbled_up?: boolean;
            bubble_up_waiting_on?: boolean;
            bubble_up_schedule?: components["schemas"]["BubbleUpSchedule"];
            creator?: components["schemas"]["Contact"];
            app_url?: string;
            summary?: string;
            alternative_sender_name?: string;
            name?: string;
            blocked_trackers?: boolean;
            contacts?: components["schemas"]["Contact"][];
            extenzions?: components["schemas"]["Extenzion"][];
            folders?: components["schemas"]["Folder"][];
            collections?: components["schemas"]["Collection"][];
            workflows?: components["schemas"]["Workflow"][];
            /** Format: int32 */
            visible_entry_count?: number;
            entry_kind?: string;
            addressed_contacts?: components["schemas"]["Contact"][];
            app_bundle_url?: string;
        };
        /** @description Note — a posting note */
        PostingNote: {
            /** Format: int64 */
            id: number | bigint;
            content?: string;
        };
        Publication: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            topic_id: number | bigint;
            subject?: string;
            /** @description The public link. */
            url: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
        };
        PublicationsResponse: {
            publications: components["schemas"]["Publication"][];
        };
        /** @description Recording — polymorphic by `type`, with direct and namespaced calendar wire values */
        Recording: {
            /**
             * Format: int64
             * @description Null, with the timestamps, for a day of a recurring event that HEY worked out from its
             *     schedule: no row holds it yet. `parent_id` and `occurrence_id` name it instead.
             */
            id?: (number | bigint) | null;
            /** Format: int64 */
            parent_id?: number | bigint;
            title?: string;
            all_day?: boolean;
            recurring?: boolean;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            starts_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            ends_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string | null;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string | null;
            /** @description Discriminator with direct (`CalendarTodo`) and namespaced (`Calendar::Todo`) values. */
            type: string;
            parent?: components["schemas"]["Recording"];
            starts_at_time_zone?: string;
            ends_at_time_zone?: string;
            reminders_label?: string;
            reminders?: components["schemas"]["Reminder"][];
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            completed_at?: string;
            highlighted?: boolean;
            recurrence_schedule?: components["schemas"]["RecurrenceSchedule"];
            occurrences_url?: string;
            occurrence_id?: string;
            calendar?: components["schemas"]["Calendar"];
            edit_url?: string;
            summary?: string;
            url?: string;
            location?: string;
            manage_attendance?: boolean;
            /** @description The signed-in identity's own answer to the invitation; absent when it is not invited. */
            attendance_status?: components["schemas"]["AttendanceStatus"];
            organizer?: components["schemas"]["Organizer"];
            attendances?: components["schemas"]["Attendance"][];
            attendances_summary?: string;
            description?: string;
            join_link?: components["schemas"]["JoinLink"];
            attached_entry?: components["schemas"]["AttachedEntry"];
            /** Format: int32 */
            position?: number;
            content?: string;
            /**
             * @description Full rich-text HTML of a journal entry (GetJournalEntry / UpdateJournalEntry only;
             *     listings carry a truncated plain-text `content` instead).
             */
            content_html?: string;
            color?: string;
            icon?: string;
            days?: number[];
            icon_url?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            stopped_at?: string;
            notes?: string;
            /** @description HEY emits explicit JSON null when a time track has no category. */
            category?: string | null;
            label?: string;
            image_url?: string;
        };
        /** @description RecurrenceSchedule */
        RecurrenceSchedule: {
            kind?: string;
            description?: string;
            preset?: boolean;
        };
        Recyclable: {
            /** @description Pass to UpdateRecycler or DeleteRecycler. */
            recyclable_sgid: string;
            /** @description "Box", "Contact" or "Domain". */
            recyclable_type: string;
            /** Format: int64 */
            recyclable_id: number | bigint;
            name?: string;
            /** @description Contacts only. */
            email_address?: string;
            /** @description Null when the recyclable is not recycled. */
            period?: components["schemas"]["RecyclerPeriod"] | null;
        };
        RecyclablesResponse: {
            feedbox: components["schemas"]["Recyclable"];
            recyclers: components["schemas"]["Recyclable"][];
            /** @description First page only. */
            suggested_contacts?: components["schemas"]["Recyclable"][];
        };
        /**
         * @description How long recycled mail is kept (haystack app/models/recycler/period.rb, `enum :period`).
         * @enum {string}
         */
        RecyclerPeriod: "1_hour" | "1_day" | "30_days" | "60_days" | "90_days" | "2_years" | (string & {});
        /** @description Reminder */
        Reminder: {
            /**
             * Format: int64
             * @description Null, with the timestamps, for a reminder that a worked-out day of a recurring event
             *     borrows from its series: no row holds it yet.
             */
            id?: (number | bigint) | null;
            summary?: string;
            /** Format: int32 */
            duration?: number;
            default_duration?: boolean;
            iso8601_duration?: string;
            delivered?: boolean;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            remind_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string | null;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string | null;
            label?: string;
        };
        /** @description Wire format: {topic: {name}}. Name is required, including when it is empty. */
        RenameTopicRequestContent: {
            topic: components["schemas"]["TopicNamePayload"];
        };
        /**
         * @description HEY does not derive a subject for a reply: a reply draft saved without message.subject
         *     reads "No subject" in Drafts. NewEntryReply hands back the prefilled subject ("Re: …") —
         *     send it here. Content is the caller's reply body alone: the server appends the quoted
         *     original at delivery (auto_quoting defaults on), so the prefill's quoted content must
         *     not be echoed back.
         */
        ReplyMessagePayload: {
            subject?: string;
            content: string;
        };
        ReplyToCalendarEventRequestContent: {
            calendar_event_outbound_reply: components["schemas"]["CalendarEventReply"];
        };
        ReplyToEntryIcalEventRequestContent: {
            calendar_event_outbound_reply: components["schemas"]["EntryIcalEventReply"];
        };
        /** @description Wire format: {id, position}, id being the staging's (StagedTopic.staging_id). */
        RepositionWorkflowStagingRequestContent: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int32 */
            position: number;
        };
        RevealContactResponseContent: components["schemas"]["Contact"];
        RevokeTokenRequestContent: {
            /** @description The OAuth client's id: the client the token was handed to. */
            client_id: string;
            /** @description The access or refresh token to revoke. */
            token: string;
        };
        SchedulePostingsBubbleUpRequestContent: {
            posting_ids: (number | bigint)[];
            slot: string;
            date?: string;
        };
        /** @description SearchFilterItem — one option offered by the advanced search refine form */
        SearchFilterItem: {
            title?: string;
            value?: string;
        };
        /** @description One matching topic: the topic, your posting of it (if any), and the entries that matched. */
        SearchMatch: {
            topic: components["schemas"]["Topic"];
            /** Format: int64 */
            posting_id?: number | bigint;
            entries?: components["schemas"]["Entry"][];
        };
        /** @description Sender — a contact with default flag */
        Sender: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            account_id?: number | bigint;
            name?: string;
            email_address?: string;
            avatar_url?: string;
            initials?: string;
            avatar_background_color?: string;
            contactable_type?: string;
            name_tag?: string;
            default?: boolean;
        };
        /**
         * @description SentMessage — what HEY answers for a message, a reply or a draft it has just
         *     delivered (entries/_sent.jbuilder). Every member is optional: a HEY that predates
         *     the ids answers {} — or only the undo members, while the delivery is delayed.
         */
        SentMessage: {
            /**
             * Format: int64
             * @description The entry that went out. A reply that breaks out into a thread of its own on a
             *     Domains account is a new entry.
             */
            id?: number | bigint;
            /**
             * Format: int64
             * @description The thread the entry is on — for a reply that broke out, the new thread rather
             *     than the one replied to.
             */
            topic_id?: number | bigint;
            /** @description The subject the message went out with. */
            subject?: string;
            /**
             * @description True while Undo Send holds the delivery back. The entry and its thread already
             *     exist, visible to the sender.
             */
            delayed?: boolean;
            /** @description "Message sent", present only while delayed. */
            notice?: string;
            /**
             * @description Where to POST to call the message back (UndoTopicSend), present only while delayed,
             *     and only for a token that can follow it: a scoped token is offered Undo Send when it
             *     holds write, approved since HEY widened write to cover it.
             */
            undo_action?: string;
            /**
             * Format: int32
             * @description Seconds the undo notice stays up, present beside undo_action.
             */
            undo_timeout?: number;
        };
        ServiceUnavailableErrorResponseContent: {
            message: string;
        };
        Snippet: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /** @description Plain text */
            content?: string;
            /** @description Rich-text HTML */
            content_html?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
        };
        SnippetParams: {
            name: string;
            /** @description Rich-text HTML or plain text */
            content: string;
        };
        /**
         * @description A thread on a workflow stage: the topic as GetTopic answers it (without its entries),
         *     with the staging that puts it on the stage and the counts its card shows.
         */
        StagedTopic: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            active_at?: string;
            status?: string;
            /** Format: int64 */
            account_id?: number | bigint;
            app_url?: string;
            creator?: components["schemas"]["Contact"];
            contacts?: components["schemas"]["Contact"][];
            extenzions?: components["schemas"]["Extenzion"][];
            collections?: components["schemas"]["Collection"][];
            is_forged_sender?: boolean;
            latest_entry?: components["schemas"]["Entry"];
            /**
             * Format: int64
             * @description The staging record that puts the thread on this stage.
             */
            staging_id: number | bigint;
            /**
             * Format: int32
             * @description The thread's active emails.
             */
            emails_count?: number;
            /**
             * Format: int32
             * @description The thread's active notes.
             */
            notes_count?: number;
        };
        StartTimeTrackResponseContent: components["schemas"]["Recording"];
        /** @description Sticky — a note on the stickies board */
        Sticky: {
            /** Format: int64 */
            id: number | bigint;
            body?: string;
            size?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
        };
        StickyPayload: {
            body?: string;
            size?: string;
        };
        /** @description Wire format: {sticky: {body, size}}. Size is "small", "medium" or "large". */
        StickyRequestContent: {
            sticky: components["schemas"]["StickyPayload"];
        };
        /**
         * @description A 403 from a page behind sudo. Out of sudo, a client acting in a session of its own reads
         *     {"error": "sudo_required", "sudo_url": "..."}: CreateSudoSession with the person's password
         *     opens sudo, and the call is made again. Anyone else (not the account's owner, or a client on
         *     the browser's session) gets a bare 403 with no body.
         */
        SudoForbiddenErrorResponseContent: {
            /** @description "sudo_required" when the password is what's missing. */
            error?: string;
            /** @description HEY web's sudo page, for a client that sends the person there instead. */
            sudo_url?: string;
        };
        /**
         * @description A password sudo refused: 422 {"error": "invalid_password"} for a wrong one, or
         *     {"error": "password_change_required"} for a right one that has been breached, which
         *     enters no sudo until the password is changed (haystack
         *     app/controllers/sessions/sudo_controller.rb). A string, not an enum: an error whose one
         *     member names another shape is unwrapped to that shape, and the reason has to stay in its
         *     object.
         */
        SudoPasswordRefusedErrorResponseContent: {
            error: string;
        };
        /**
         * @description Too many wrong passwords: 429 {"error": "rate_limited"}. Not retried: every try counts
         *     against the limit.
         */
        SudoRateLimitedErrorResponseContent: {
            error: string;
        };
        /**
         * @description How an identity reads clock times (haystack
         *     app/models/identity/preference/time_formats.rb, `enum :time_format`).
         * @enum {string}
         */
        TimeFormat: "twelve_hour" | "twenty_four_hour" | (string & {});
        TimeFormatPreference: {
            /** @description As GetIdentity serves it. */
            time_format: components["schemas"]["TimeFormat"];
        };
        TimeTrackCategory: {
            /** Format: int64 */
            id: number | bigint;
            title?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
        };
        TimeTrackRequestContent: {
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            starts_at: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            ends_at: string;
            category_title?: string;
            notes?: string;
        };
        ToggleCalendarResponseContent: components["schemas"]["CalendarSelection"];
        /** @description Topic detail */
        Topic: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            active_at?: string;
            status?: string;
            /** Format: int64 */
            account_id?: number | bigint;
            app_url?: string;
            creator?: components["schemas"]["Contact"];
            contacts?: components["schemas"]["Contact"][];
            extenzions?: components["schemas"]["Extenzion"][];
            collections?: components["schemas"]["Collection"][];
            is_forged_sender?: boolean;
            latest_entry?: components["schemas"]["Entry"];
            posting?: components["schemas"]["Posting"];
            /**
             * @description The topic's first page of entries (summaries, no bodies). Present on GetTopic; use
             *     GetTopicEntries for the rest and GetMessage for a body.
             */
            entries?: components["schemas"]["Entry"][];
            /**
             * @description False while the thread waits in the Screener for the caller, or after they screened
             *     its sender out; true once they screened it in. Tells an unscreened thread from a
             *     screened-in one that sits in the trash or spam. Present on GetTopic.
             */
            screened_in?: boolean;
            /**
             * @description Whether the caller's bell is on for the thread, so they get a push notification for
             *     each new message on it. Present on GetTopic; turn it on or off with
             *     EnableTopicNotificationBell and DisableTopicNotificationBell.
             */
            notifying?: boolean;
        };
        /** @description Who a note on a topic reaches. */
        TopicCommentAudience: {
            /**
             * @description The other users with access to the thread, who see the note. Empty when the
             *     note is a private note for its author alone. Never includes the author.
             */
            visible_to?: components["schemas"]["Contact"][];
            /** @description True on a collection's own thread, where the note is seen only on the collection. */
            collection_only?: boolean;
        };
        TopicCommentPayload: {
            content: string;
        };
        /** @description TopicListResponse — wrapped topic list (sent, spam, trash, everything) */
        TopicListResponse: {
            title?: string;
            description?: string;
            topics?: components["schemas"]["Topic"][];
        };
        TopicNamePayload: {
            name: string;
        };
        /** @description TopicNettingsResponse — one page of the Catch-all */
        TopicNettingsResponse: {
            nettings: components["schemas"]["Netting"][];
            /** @description The cursor for the next page, or null on the last one. */
            next?: string | null;
        };
        TopicPublication: {
            published: boolean;
            /** @description The public link, when published */
            url?: string;
        };
        /** @description A workflow a topic is on, with the staging that puts it there and its stage. */
        TopicWorkflow: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            account_id?: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            app_url?: string;
            /** Format: int64 */
            staging_id: number | bigint;
            stage: components["schemas"]["WorkflowStageDetail"];
        };
        /**
         * @description The tracked-time index: a page of completed tracks, and every category they can be
         *     filed under.
         */
        TrackedTime: {
            time_tracks?: components["schemas"]["Recording"][];
            categories?: components["schemas"]["TimeTrackCategory"][];
        };
        TrashPostingsRequestContent: {
            posting_ids: (number | bigint)[];
            /**
             * @description Omitted, JSON requests default to removing only your own access from shared topics.
             *     "false" trashes them for everyone instead.
             */
            remove_access?: string;
        };
        UnauthorizedErrorResponseContent: {
            message: string;
        };
        UncompleteCalendarTodoResponseContent: components["schemas"]["Recording"];
        UncompleteHabitResponseContent: components["schemas"]["Recording"];
        /**
         * @description The server rejected what was sent. HEY answers {"errors": ["..."]} — the messages
         *     the model itself produced — so a client can show them as they are.
         */
        UnprocessableEntityErrorResponseContent: {
            errors?: string[];
            message?: string;
        };
        /**
         * @description Wire format: {auto_responder: {active, audience, content}}. HEY answers 422 for an
         *     audience it does not know.
         */
        UpdateAutoResponderRequestContent: {
            auto_responder: components["schemas"]["AutoResponderParams"];
        };
        /**
         * @description Wire format: {auto_time_zone_enabled: true, time_zone: "Europe/Zagreb"}.
         *     HEY answers 400 when auto_time_zone_enabled is missing and 422 when it does
         *     not know the time_zone.
         */
        UpdateAutoTimeZoneRequestContent: {
            auto_time_zone_enabled: boolean;
            /** @description An IANA or Rails time zone name. Leave it out to keep the current zone. */
            time_zone?: string;
        };
        /** @description Wire format: {calendar_todo: {title, starts_at, focused}} */
        UpdateCalendarTodoRequestContent: {
            calendar_todo: components["schemas"]["CalendarTodoChanges"];
        };
        UpdateCalendarTodoResponseContent: components["schemas"]["Recording"];
        /** @description Wire format: {status: "approved"|"denied"} — top level, not nested under a clearance key. */
        UpdateClearanceRequestContent: {
            status: string;
            /** Format: int64 */
            designation_box_id?: number | bigint;
            spam?: boolean;
            mark_topics_as_seen?: boolean;
        };
        UpdateClearanceResponseContent: components["schemas"]["Clearance"];
        /** @description Wire format: {collection: {name, summary}} */
        UpdateCollectionRequestContent: {
            collection: components["schemas"]["CollectionPayload"];
        };
        UpdateContactAvatarResponseContent: components["schemas"]["Contact"];
        /** @description Wire format: {status: "approved"|"denied"} — top level, not nested under a clearance key. */
        UpdateContactClearanceRequestContent: {
            status: string;
        };
        UpdateContactNoteResponseContent: components["schemas"]["ContactNote"];
        UpdateContactResponseContent: components["schemas"]["Contact"];
        /** @description Wire format: {user: {contact_attributes: {name}, name_tag_attributes: {enabled, content}}}. */
        UpdateContactUserRequestContent: {
            user: components["schemas"]["ContactUserParams"];
        };
        /**
         * @description Wire format: {identity_default_sender: {contact_id: 123}} or
         *     {identity_default_sender: {contact_id: null}}. HEY answers 400 when
         *     contact_id is missing, so null is sent rather than left out.
         */
        UpdateDefaultSenderRequestContent: {
            identity_default_sender: components["schemas"]["DefaultSenderParams"];
        };
        /** @description Each field left out is left as it is. */
        UpdateDevicePayload: {
            /** @description A new push token, as a platform gives an app one from time to time. */
            token?: string;
            /** @description `android`, `ios`, `ios_dev` or `macos`. */
            platform?: string;
            name?: string;
            silent?: boolean;
            /** @description `unknown`, `email` or `calendar`. */
            app?: string;
        };
        UpdateDeviceRequestContent: {
            device: components["schemas"]["UpdateDevicePayload"];
        };
        /** @description Wire format: {identity_preference: {first_week_day: "monday"}} */
        UpdateFirstWeekDayRequestContent: {
            identity_preference: components["schemas"]["FirstWeekDayParams"];
        };
        UpdateFirstWeekDayResponseContent: components["schemas"]["FirstWeekDayPreference"];
        UpdateHabitResponseContent: components["schemas"]["Recording"];
        /** @description Wire format: {calendar_journal_entry: {content}} */
        UpdateJournalEntryRequestContent: {
            calendar_journal_entry: components["schemas"]["JournalEntryPayload"];
        };
        UpdateJournalEntryResponseContent: components["schemas"]["Recording"];
        UpdateMessageResponseContent: components["schemas"]["SentMessage"];
        UpdateMyClearanceRequestContent: {
            status: string;
        };
        UpdateMyClearanceResponseContent: components["schemas"]["Clearance"];
        /** @description Wire format: {period: "30_days"}. HEY answers 422 for a period it does not know. */
        UpdateRecyclerRequestContent: {
            /** @description 1_hour, 1_day, 30_days, 60_days, 90_days or 2_years. */
            period: string;
        };
        /** @description Wire format: {snippet: {name, content}} */
        UpdateSnippetRequestContent: {
            snippet: components["schemas"]["OptionalSnippetParams"];
        };
        UpdateStickyResponseContent: components["schemas"]["Sticky"];
        UpdateTimeFormatRequestContent: {
            twenty_four_hour_time_format: boolean;
        };
        UpdateTimeFormatResponseContent: components["schemas"]["TimeFormatPreference"];
        UpdateTimeTrackPayload: {
            /**
             * @description Ignored by the server. A time track's title is the constant "Time Track";
             *     HEY dropped per-track titles in 2023. Kept for compatibility only.
             */
            title?: string;
            notes?: string;
            /**
             * @description Ignored by the server, which reads category_title instead. Kept for
             *     compatibility only.
             */
            category?: string;
            /**
             * @description Files the track under this category, creating the category if HEY does not
             *     have one by that name. Blank is a no-op, not a way to clear the category:
             *     once filed, a track can only be moved to another category, or left where it
             *     is by deleting the category itself.
             */
            category_title?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            starts_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            ends_at?: string;
        };
        /** @description Wire format: {calendar_time_track: {notes, category_title, starts_at, ends_at}} */
        UpdateTimeTrackRequestContent: {
            calendar_time_track: components["schemas"]["UpdateTimeTrackPayload"];
        };
        UpdateTimeTrackResponseContent: components["schemas"]["Recording"];
        /** @description Wire format: {undo_send_enabled: true}. HEY answers 400 when the key is missing. */
        UpdateUndoSendRequestContent: {
            undo_send_enabled: boolean;
        };
        /** @description Wire format: {workflow: {name}} */
        UpdateWorkflowRequestContent: {
            workflow: components["schemas"]["WorkflowParams"];
        };
        /** @description Wire format: {workflow_stage: {name}} */
        UpdateWorkflowStageRequestContent: {
            workflow_stage: components["schemas"]["WorkflowStageParams"];
        };
        UpdateWorldPostRequestContent: {
            world_post: components["schemas"]["WorldPostParams"];
        };
        UpdateWorldPostResponseContent: components["schemas"]["WorldPostResponse"];
        /** @description UpdatesChannel — streaming channel for a box */
        UpdatesChannel: {
            signed_stream_name?: string;
        };
        /** @description User — a user within an account */
        User: {
            /** Format: int64 */
            id: number | bigint;
            /** Format: int64 */
            account_id?: number | bigint;
            account_purpose_icon_url?: string;
            contact?: components["schemas"]["Contact"];
            external_accounts?: components["schemas"]["ExternalAccount"][];
            auto_responder?: boolean;
        };
        /** @description Workflow — email workflow/label */
        Workflow: {
            /** Format: int64 */
            id: number | bigint;
            /**
             * Format: int64
             * @description The account the workflow belongs to.
             */
            account_id?: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            app_url?: string;
            /** @description The workflow's stages in position order. Present on GetWorkflow. */
            stages?: components["schemas"]["WorkflowStage"][];
        };
        WorkflowParams: {
            name: string;
        };
        WorkflowStage: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
        };
        /** @description A workflow stage and the threads on it, as GetWorkflowStage answers it. */
        WorkflowStageDetail: {
            /** Format: int64 */
            id: number | bigint;
            name?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at?: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at?: string;
            /** Format: int64 */
            workflow_id?: number | bigint;
            app_url?: string;
            /** @description The threads on the stage, in the order the stage shows them. Not paginated. */
            topics?: components["schemas"]["StagedTopic"][];
        };
        WorkflowStageParams: {
            name: string;
        };
        WorkflowStagingPayload: {
            /** Format: int64 */
            workflow_stage_id: number | bigint;
        };
        /** @description A person HEY doesn't let publish on HEY World: 403 {"error": "ineligible"}. */
        WorldIneligibleErrorResponseContent: {
            error?: string;
        };
        WorldListDetail: {
            email_address: string;
            name?: string;
            avatar_url?: string;
            url: string;
            /** @description The author's bio, as editor HTML, or null. */
            bio?: string | null;
            /** Format: int64 */
            user_id: number | bigint;
            /** Format: int64 */
            subscribers_count: number | bigint;
        };
        WorldListPage: {
            list: components["schemas"]["WorldListDetail"];
            /** @description The pinned posts, on every page. */
            pinned: components["schemas"]["WorldPostRow"][];
            /** @description A page of the posts that aren't pinned, newest first. */
            posts: components["schemas"]["WorldPostRow"][];
        };
        /** @description A HEY World list: its author, the public page it's published at, and its counts. */
        WorldListSummary: {
            email_address: string;
            name?: string;
            avatar_url?: string;
            /** @description The list's public page on HEY World. */
            url: string;
            /** Format: int64 */
            posts_count: number | bigint;
            /** Format: int64 */
            subscribers_count: number | bigint;
        };
        WorldListsResponse: {
            lists: components["schemas"]["WorldListSummary"][];
        };
        WorldPost: {
            /** Format: int64 */
            id: number | bigint;
            token: string;
            /** @description Null on a few old posts. */
            subject?: string | null;
            summary?: string;
            /** @description The post as HEY World shows it, as HTML. */
            content?: string;
            list_email_address: string;
            /** @description Whether it was emailed to the list's subscribers. */
            delivered: boolean;
            /** @description Whether it can still be emailed to them. */
            deliverable: boolean;
            /**
             * Format: date-time
             * @description When it was pinned, or null.
             */
            pinned_at?: string | null;
            /** @description The post's public page on HEY World. */
            url: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            updated_at: string;
        };
        WorldPostEdit: {
            /** Format: int64 */
            id: number | bigint;
            token: string;
            subject?: string;
            /** @description The content as editor HTML, or null when the post has none. */
            content?: string | null;
            list_email_address: string;
        };
        WorldPostEditResponse: {
            post: components["schemas"]["WorldPostEdit"];
        };
        WorldPostFieldErrors: {
            [key: string]: string[];
        };
        /** @description A post HEY refused to save: 422 {"errors": {"subject": ["..."]}}, the reasons by field. */
        WorldPostInvalidErrorResponseContent: {
            errors?: components["schemas"]["WorldPostFieldErrors"];
        };
        WorldPostParams: {
            subject?: string;
            /** @description The content as editor HTML. */
            content?: string;
        };
        WorldPostResponse: {
            post: components["schemas"]["WorldPost"];
        };
        /** @description A post as its list shows it. */
        WorldPostRow: {
            /** Format: int64 */
            id: number | bigint;
            token: string;
            subject?: string;
            summary?: string;
            delivered: boolean;
            /**
             * Format: date-time
             * @description When it was pinned, or null.
             */
            pinned_at?: string | null;
            /** @description The post's public page on HEY World. */
            url: string;
            /**
             * Format: date-time
             * @description ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
             */
            created_at: string;
        };
    };
    responses: never;
    parameters: never;
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    GetAccountBilling: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAccountBilling 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAccountBillingResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description SudoForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SudoForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateAccountCancellation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description CreateAccountCancellation 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description SudoForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SudoForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description ConflictError 409 response */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConflictErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetCatchall: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetCatchall 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CatchallSetting"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ToggleCatchall: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ToggleCatchall 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CatchallSetting"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetClosedAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetClosedAccount 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetClosedAccountResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateAccountDeletion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateAccountDeletionRequestContent"];
            };
        };
        responses: {
            /** @description CreateAccountDeletion 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description SudoForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SudoForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteExtenzion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                extenzionId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteExtenzion 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListAccountExports: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListAccountExports 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListAccountExportsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description SudoForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SudoForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateAccountExport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateAccountExportRequestContent"];
            };
        };
        responses: {
            /** @description CreateAccountExport 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreatedAccountExport"];
                };
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description SudoForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SudoForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description ConflictError 409 response */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConflictErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetAccountExportDownload: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                exportId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAccountExportDownload 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAccountExportDownloadResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description GoneError 410 response */
            410: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GoneErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetAccountFamily: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAccountFamily 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAccountFamilyResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateAccountFamilyInvitationAcceptance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateAccountFamilyInvitationAcceptanceRequestContent"];
            };
        };
        responses: {
            /** @description CreateAccountFamilyInvitationAcceptance 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description ConflictError 409 response */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConflictErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetAccountFamilyInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAccountFamilyInvitation 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAccountFamilyInvitationResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetAccountInvoice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                invoiceId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAccountInvoice 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAccountInvoiceResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetAccountPaidStatus: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAccountPaidStatus 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAccountPaidStatusResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    AdvancedSearch: {
        parameters: {
            query?: {
                /** @description The words to search for */
                q?: string;
                page?: string;
                /**
                 * @description Refinements, e.g. refine[from], refine[to], refine[subject], refine[exact_phrase],
                 *     refine[required], refine[any], refine[none], refine[date], refine[in], refine[label],
                 *     refine[attachment] — passed through as the page sends them.
                 */
                "refine[from]"?: string;
                "refine[to]"?: string;
                "refine[subject]"?: string;
                "refine[exact_phrase]"?: string;
                "refine[required]"?: string;
                "refine[any]"?: string;
                "refine[none]"?: string;
                "refine[date]"?: string;
                "refine[in]"?: string;
                "refine[label]"?: string;
                "refine[attachment]"?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description AdvancedSearch 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AdvancedSearchResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetAdvancedSearchFilters: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAdvancedSearchFilters 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAdvancedSearchFiltersResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListAddressableContacts: {
        parameters: {
            query?: {
                /**
                 * @description true includes the identity's own addresses, as the web composer asks.
                 *     Anything else leaves them out, except an address of its own the
                 *     identity recently wrote to, which the recent contacts still carry.
                 */
                include_self?: boolean;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListAddressableContacts 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListAddressableContactsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListBoxes: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListBoxes 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListBoxesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetBox: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                boxId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetBox 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetBoxResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateBoxDesignation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                boxId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateBoxDesignationRequestContent"];
            };
        };
        responses: {
            /** @description CreateBoxDesignation 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteBoxDesignation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                boxId: number | bigint;
                designationId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteBoxDesignation 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetBoxGlance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                boxId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetBoxGlance 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetBoxGlanceResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    RecordBoxGlance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                boxId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description RecordBoxGlance 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListBoxGroups: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                boxId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListBoxGroups 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListBoxGroupsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateBoxGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                boxId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateBoxGroupRequestContent"];
            };
        };
        responses: {
            /** @description CreateBoxGroup 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateBoxGroupResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetBoxGroup: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                boxId: number | bigint;
                groupId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetBoxGroup 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetBoxGroupResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteBoxGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                boxId: number | bigint;
                groupId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteBoxGroup 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MarkBoxSeen: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                boxId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description MarkBoxSeen 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetBoxPostingChanges: {
        parameters: {
            query: {
                since: string;
                v?: string;
                page?: string;
                per_page?: string;
            };
            header?: never;
            path: {
                boxId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetBoxPostingChanges 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetBoxPostingChangesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description ConflictError 409 response */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConflictErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetBubblebox: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetBubblebox 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetBubbleboxResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateBulkReply: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BulkReplyRequestContent"];
            };
        };
        responses: {
            /** @description CreateBulkReply 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateBulkReplyResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    NewBulkReply: {
        parameters: {
            query: {
                /** @description The postings to reply to, comma separated. */
                posting_ids: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description NewBulkReply 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NewBulkReplyResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListAttendableContacts: {
        parameters: {
            query?: {
                /** @description true includes the identity's own addresses; anything else leaves them out. */
                include_self?: boolean;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListAttendableContacts 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListAttendableContactsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListCalendarDays: {
        parameters: {
            query?: {
                /** @description Date (YYYY-MM-DD) to start from. Defaults to today. */
                starts_at?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListCalendarDays 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListCalendarDaysResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetCalendarDay: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                day: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetCalendarDay 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetCalendarDayResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CompleteHabit: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                day: string;
                habitId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description CompleteHabit 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CompleteHabitResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UncompleteHabit: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                day: string;
                habitId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description UncompleteHabit 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UncompleteHabitResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetJournalEntry: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                day: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetJournalEntry 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetJournalEntryResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateJournalEntry: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                day: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateJournalEntryRequestContent"];
            };
        };
        responses: {
            /** @description UpdateJournalEntry 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateJournalEntryResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteCalendarEvent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                eventId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteCalendarEvent 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteCalendarEventOccurrence: {
        parameters: {
            query?: {
                /** @description Remove this day and every one after it. Off, only this day is removed. */
                apply_to_future?: boolean;
            };
            header?: never;
            path: {
                eventId: number | bigint;
                /** @description The day the occurrence falls on, as YYYY-MM-DD. */
                occurrence: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteCalendarEventOccurrence 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ReplyToCalendarEvent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                eventId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReplyToCalendarEventRequestContent"];
            };
        };
        responses: {
            /** @description ReplyToCalendarEvent 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateHabit: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HabitRequestContent"];
            };
        };
        responses: {
            /** @description CreateHabit 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateHabitResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteHabit: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                habitId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteHabit 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateHabit: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                habitId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HabitRequestContent"];
            };
        };
        responses: {
            /** @description UpdateHabit 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateHabitResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    StopHabit: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                habitId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description StopHabit 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ResumeHabit: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                habitId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ResumeHabit 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateIcalFileUpload: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateIcalFileUploadRequestContent"];
            };
        };
        responses: {
            /** @description CreateIcalFileUpload 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateFirstWeekDay: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateFirstWeekDayRequestContent"];
            };
        };
        responses: {
            /** @description UpdateFirstWeekDay 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateFirstWeekDayResponseContent"];
                };
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListJournalEntries: {
        parameters: {
            query?: {
                page?: string;
                q?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListJournalEntries 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListJournalEntriesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetOngoingTimeTrack: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetOngoingTimeTrack 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetOngoingTimeTrackResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    StartTimeTrack: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description StartTimeTrack 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StartTimeTrackResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ConflictError 409 response */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConflictErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListTimeTracks: {
        parameters: {
            query?: {
                page?: string;
                category_id?: number | bigint;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListTimeTracks 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListTimeTracksResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateTimeTrack: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TimeTrackRequestContent"];
            };
        };
        responses: {
            /** @description CreateTimeTrack 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateTimeTrackResponseContent"];
                };
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListTimeTrackCategories: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListTimeTrackCategories 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListTimeTrackCategoriesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateTimeTrack: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                timeTrackId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateTimeTrackRequestContent"];
            };
        };
        responses: {
            /** @description UpdateTimeTrack 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateTimeTrackResponseContent"];
                };
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteTimeTrack: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                timeTrackId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteTimeTrack 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateCalendarTodo: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateCalendarTodoRequestContent"];
            };
        };
        responses: {
            /** @description CreateCalendarTodo 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateCalendarTodoResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteCalendarTodo: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                todoId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteCalendarTodo 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateCalendarTodo: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                todoId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateCalendarTodoRequestContent"];
            };
        };
        responses: {
            /** @description UpdateCalendarTodo 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateCalendarTodoResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CompleteCalendarTodo: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                todoId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description CompleteCalendarTodo 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CompleteCalendarTodoResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UncompleteCalendarTodo: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                todoId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description UncompleteCalendarTodo 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UncompleteCalendarTodoResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListCalendarWeeks: {
        parameters: {
            query?: {
                /** @description Date (YYYY-MM-DD) of the first week. Takes precedence over centered_at. */
                starts_at?: string;
                /** @description Date (YYYY-MM-DD) to center the nine weeks on. Defaults to today. */
                centered_at?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListCalendarWeeks 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListCalendarWeeksResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetCalendarWeek: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description Any date in the week (YYYY-MM-DD) */
                week: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetCalendarWeek 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetCalendarWeekResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetCalendarYear: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description Any date in the year (YYYY-MM-DD) */
                year: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetCalendarYear 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetCalendarYearResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListCalendars: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListCalendars 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListCalendarsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetCalendarRecordings: {
        parameters: {
            query: {
                /** @description First day of the window, YYYY-MM-DD (or "today"). HEY answers 400 without it. */
                starts_on: string;
                /** @description Last day of the window, YYYY-MM-DD (or "today"). HEY answers 400 without it. */
                ends_on: string;
                page?: string;
            };
            header?: never;
            path: {
                calendarId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetCalendarRecordings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetCalendarRecordingsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ToggleCalendar: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                calendarId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ToggleCalendar 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ToggleCalendarResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetClearances: {
        parameters: {
            query?: {
                include_clearances?: boolean;
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetClearances 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetClearancesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    BulkUpdateClearances: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BulkUpdateClearancesRequestContent"];
            };
        };
        responses: {
            /** @description BulkUpdateClearances 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BulkUpdateClearancesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    PuntClearances: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description PuntClearances 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateClearance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                clearanceId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateClearanceRequestContent"];
            };
        };
        responses: {
            /** @description UpdateClearance 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateClearanceResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateClip: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateClipRequestContent"];
            };
        };
        responses: {
            /** @description CreateClip 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateClipResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListClips: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListClips 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListClipsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteClip: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                clipId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteClip 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateCollection: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateCollectionRequestContent"];
            };
        };
        responses: {
            /** @description CreateCollection 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateCollectionResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListCollections: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListCollections 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListCollectionsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetCollection: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                collectionId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetCollection 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetCollectionResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteCollection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                collectionId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteCollection 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateCollection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                collectionId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateCollectionRequestContent"];
            };
        };
        responses: {
            /** @description UpdateCollection 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListContacts: {
        parameters: {
            query?: {
                page?: string;
                q?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListContacts 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListContactsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateContact: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateContactRequestContent"];
            };
        };
        responses: {
            /** @description CreateContact 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateContactResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ConflictError 409 response */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConflictErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetScreenedOutTopics: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetScreenedOutTopics 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetScreenedOutTopicsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    EraseScreenedOut: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description EraseScreenedOut 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetContactImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                importId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetContactImport 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContactImport"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetContact: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetContact 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetContactResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    HideContact: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description HideContact 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateContact: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContactRequestContent"];
            };
        };
        responses: {
            /** @description UpdateContact 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateContactResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description ConflictError 409 response */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConflictErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListContactAttachments: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListContactAttachments 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListContactAttachmentsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    BundleContact: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description BundleContact 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UnbundleContact: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description UnbundleContact 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateContactClearance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateContactClearanceRequestContent"];
            };
        };
        responses: {
            /** @description UpdateContactClearance 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListContactEmailsFrom: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListContactEmailsFrom 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListContactEmailsFromResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListContactEmailsTo: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListContactEmailsTo 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListContactEmailsToResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MergeContacts: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MergeContactsRequestContent"];
            };
        };
        responses: {
            /** @description MergeContacts 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MergeContactsResponseContent"];
                };
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetContactNote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetContactNote 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetContactNoteResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteContactNote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteContactNote 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateContactNote: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContactNoteRequestContent"];
            };
        };
        responses: {
            /** @description UpdateContactNote 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateContactNoteResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateContactNoteTyping: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description CreateContactNoteTyping 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    RevealContact: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description RevealContact 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RevealContactResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateContactAvatar: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContactAvatarRequestContent"];
            };
        };
        responses: {
            /** @description UpdateContactAvatar 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateContactAvatarResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteContactAvatar: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteContactAvatar 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateContactUser: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateContactUserRequestContent"];
            };
        };
        responses: {
            /** @description UpdateContactUser 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetContactUser: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                contactId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetContactUser 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetContactUserResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateDevice: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateDeviceRequestContent"];
            };
        };
        responses: {
            /** @description CreateDevice 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Device"];
                };
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ConflictError 409 response */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConflictErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DestroyDevice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description The device's push token, or its id. */
                deviceId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DestroyDevice 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateDevice: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description The device's push token, or its id. */
                deviceId: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateDeviceRequestContent"];
            };
        };
        responses: {
            /** @description UpdateDevice 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListDomainAttachments: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                domainId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListDomainAttachments 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListDomainAttachmentsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListDrafts: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListDrafts 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListDraftsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteAllDrafts: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteAllDrafts 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteDraft: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                entryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteDraft 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    NewEntryForward: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                entryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description NewEntryForward 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NewEntryForwardResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListEntryIcalEvents: {
        parameters: {
            query?: {
                /**
                 * @description The calendar the person last chose, which the picker chooses where it offers it; the
                 *     browser's cookie of that name stands in for it on the web.
                 */
                recently_selected_calendar_id?: number | bigint;
                page?: string;
            };
            header?: never;
            path: {
                entryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListEntryIcalEvents 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListEntryIcalEventsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ReplyToEntryIcalEvent: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                entryId: number | bigint;
                icalEventId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ReplyToEntryIcalEventRequestContent"];
            };
        };
        responses: {
            /** @description ReplyToEntryIcalEvent 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    SyncEntryIcalEvent: {
        parameters: {
            query?: {
                /** @description One of the person's own calendars, for a file not on one yet. */
                calendar_id?: number | bigint;
            };
            header?: never;
            path: {
                entryId: number | bigint;
                icalEventId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description SyncEntryIcalEvent 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    SendEntryAgain: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                entryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description SendEntryAgain 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateReply: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                entryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateReplyRequestContent"];
            };
        };
        responses: {
            /** @description CreateReply 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateReplyResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    NewEntryReply: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                entryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description NewEntryReply 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NewEntryReplyResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    RestoreEntry: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                entryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description RestoreEntry 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MarkEntrySpam: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                entryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description MarkEntrySpam 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetFeedbox: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetFeedbox 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetFeedboxResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateFolder: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateFolderRequestContent"];
            };
        };
        responses: {
            /** @description CreateFolder 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateFolderResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetFolder: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                folderId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetFolder 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetFolderResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetIdentity: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetIdentity 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetIdentityResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateAutoTimeZone: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateAutoTimeZoneRequestContent"];
            };
        };
        responses: {
            /** @description UpdateAutoTimeZone 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateDefaultSender: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateDefaultSenderRequestContent"];
            };
        };
        responses: {
            /** @description UpdateDefaultSender 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateTimeFormat: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateTimeFormatRequestContent"];
            };
        };
        responses: {
            /** @description UpdateTimeFormat 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateTimeFormatResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateUndoSend: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateUndoSendRequestContent"];
            };
        };
        responses: {
            /** @description UpdateUndoSend 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetImbox: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetImbox 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetImboxResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetImboxSeen: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetImboxSeen 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetImboxSeenResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateMessage: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateMessageRequestContent"];
            };
        };
        responses: {
            /** @description CreateMessage 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateMessageResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetMessage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetMessage 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetMessageResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateMessage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateMessageRequestContent"];
            };
        };
        responses: {
            /** @description UpdateMessage 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateMessageResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteMessage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteMessage 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListMessageAttachments: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListMessageAttachments 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListMessageAttachmentsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description MessageAttachmentForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessageAttachmentForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetMessageAttachment: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: number | bigint;
                /** @description The file's number in the message, as ListMessageAttachments gives it. */
                attachment: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetMessageAttachment 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetMessageAttachmentResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description MessageAttachmentForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessageAttachmentForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description MessageAttachmentUnreadableError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessageAttachmentUnreadableErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetMessageAttachmentPage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: number | bigint;
                /** @description The file's number in the message, as ListMessageAttachments gives it. */
                attachment: number;
                /** @description The page to render, counting from 1. */
                page: number;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetMessageAttachmentPage 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetMessageAttachmentPageResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description MessageAttachmentForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessageAttachmentForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description MessageAttachmentUnreadableError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MessageAttachmentUnreadableErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetMessageEdit: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetMessageEdit 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetMessageEditResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DownloadMessageOriginal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                messageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DownloadMessageOriginal 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "message/rfc822": components["schemas"]["DownloadMessageOriginalOutputPayload"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListContactGroups: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListContactGroups 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListContactGroupsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateContactGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContactGroupRequestContent"];
            };
        };
        responses: {
            /** @description CreateContactGroup 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateContactGroupResponseContent"];
                };
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetContactGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                contactGroupId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetContactGroup 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetContactGroupResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateContactGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                contactGroupId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContactGroupRequestContent"];
            };
        };
        responses: {
            /** @description UpdateContactGroup 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteContactGroup: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                contactGroupId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteContactGroup 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListContactGroupContacts: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                accountId: number | bigint;
                contactGroupId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListContactGroupContacts 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListContactGroupContactsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListPublications: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListPublications 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListPublicationsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeletePublication: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                publicationId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeletePublication 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListRecyclables: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                accountId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListRecyclables 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListRecyclablesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateRecycler: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                recyclableSgid: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateRecyclerRequestContent"];
            };
        };
        responses: {
            /** @description UpdateRecycler 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteRecycler: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                accountId: number | bigint;
                recyclableSgid: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteRecycler 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListAutoResponders: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListAutoResponders 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListAutoRespondersResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetMyClearances: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetMyClearances 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetMyClearancesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateMyClearance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                clearanceId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateMyClearanceRequestContent"];
            };
        };
        responses: {
            /** @description UpdateMyClearance 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateMyClearanceResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListInboundRedeliveries: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListInboundRedeliveries 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListInboundRedeliveriesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteInboundRedelivery: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                inboundRedeliveryId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteInboundRedelivery 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetNavigation: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetNavigation 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetNavigationResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListNotificationBells: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListNotificationBells 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListNotificationBellsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    EnableNotificationBell: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description A notifiable_sgid from ListNotificationBells. */
                notifiableSgid: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description EnableNotificationBell 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DisableNotificationBell: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description A notifiable_sgid from ListNotificationBells. */
                notifiableSgid: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DisableNotificationBell 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ToggleNotificationBell: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /** @description A notifiable_sgid from ListNotificationBells. */
                notifiableSgid: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ToggleNotificationBell 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    JoinSpamCorps: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description JoinSpamCorps 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    LeaveSpamCorps: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description LeaveSpamCorps 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateAutoResponder: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateAutoResponderRequestContent"];
            };
        };
        responses: {
            /** @description UpdateAutoResponder 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetAutoResponder: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAutoResponder 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAutoResponderResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateToken: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateTokenRequestContent"];
            };
        };
        responses: {
            /** @description CreateToken 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OAuthToken"];
                };
            };
            /** @description OAuthBadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OAuthBadRequestErrorResponseContent"];
                };
            };
            /** @description OAuthUnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OAuthUnauthorizedErrorResponseContent"];
                };
            };
            /** @description OAuthForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OAuthForbiddenErrorResponseContent"];
                };
            };
            /** @description OAuthTooManyRequestsError 429 response */
            429: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OAuthTooManyRequestsErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    RevokeToken: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RevokeTokenRequestContent"];
            };
        };
        responses: {
            /** @description RevokeToken 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description OAuthBadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OAuthBadRequestErrorResponseContent"];
                };
            };
            /** @description OAuthUnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OAuthUnauthorizedErrorResponseContent"];
                };
            };
            /** @description OAuthTooManyRequestsError 429 response */
            429: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OAuthTooManyRequestsErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetTrailbox: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetTrailbox 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetTrailboxResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    AddPostingsToBoxGroup: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AddPostingsToBoxGroupRequestContent"];
            };
        };
        responses: {
            /** @description AddPostingsToBoxGroup 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    RemovePostingsFromBoxGroup: {
        parameters: {
            query: {
                /** @description Posting ids as a comma-joined string, for verbs that carry no body */
                posting_ids: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description RemovePostingsFromBoxGroup 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    SchedulePostingsBubbleUp: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["SchedulePostingsBubbleUpRequestContent"];
            };
        };
        responses: {
            /** @description SchedulePostingsBubbleUp 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CancelPostingsBubbleUp: {
        parameters: {
            query: {
                /** @description Posting ids as a comma-joined string, for verbs that carry no body */
                posting_ids: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description CancelPostingsBubbleUp 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    BubbleUpPostingsNow: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MarkPostingsRequestContent"];
            };
        };
        responses: {
            /** @description BubbleUpPostingsNow 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    FilePostings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["FilePostingsRequestContent"];
            };
        };
        responses: {
            /** @description FilePostings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UnfilePostings: {
        parameters: {
            query: {
                /** @description Posting ids as a comma-joined string, for verbs that carry no body */
                posting_ids: string;
                folder_id?: number | bigint;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description UnfilePostings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateFolderForPostings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateFolderForPostingsRequestContent"];
            };
        };
        responses: {
            /** @description CreateFolderForPostings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MovePostings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MovePostingsRequestContent"];
            };
        };
        responses: {
            /** @description MovePostings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MutePostings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MarkPostingsRequestContent"];
            };
        };
        responses: {
            /** @description MutePostings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UnmutePostings: {
        parameters: {
            query: {
                /** @description Comma-separated posting IDs, e.g. "123,456" */
                posting_ids: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description UnmutePostings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MarkPostingsSeen: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MarkPostingsRequestContent"];
            };
        };
        responses: {
            /** @description MarkPostingsSeen 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MarkPostingsSpam: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MarkPostingsRequestContent"];
            };
        };
        responses: {
            /** @description MarkPostingsSpam 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    TrashPostings: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TrashPostingsRequestContent"];
            };
        };
        responses: {
            /** @description TrashPostings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MarkPostingsUnseen: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MarkPostingsRequestContent"];
            };
        };
        responses: {
            /** @description MarkPostingsUnseen 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetBundleUnseenPostings: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                postingId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetBundleUnseenPostings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetBundleUnseenPostingsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateDirectUpload: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateDirectUploadRequestContent"];
            };
        };
        responses: {
            /** @description CreateDirectUpload 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DirectUpload"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetLaterbox: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetLaterbox 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetLaterboxResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateSudoSession: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateSudoSessionRequestContent"];
            };
        };
        responses: {
            /** @description CreateSudoSession 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description SudoPasswordRefusedError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SudoPasswordRefusedErrorResponseContent"];
                };
            };
            /** @description SudoRateLimitedError 429 response */
            429: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["SudoRateLimitedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetAsidebox: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetAsidebox 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetAsideboxResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateSnippet: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateSnippetRequestContent"];
            };
        };
        responses: {
            /** @description CreateSnippet 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateSnippetResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListSnippets: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListSnippets 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListSnippetsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteSnippet: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                snippetId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteSnippet 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateSnippet: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                snippetId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateSnippetRequestContent"];
            };
        };
        responses: {
            /** @description UpdateSnippet 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListStickies: {
        parameters: {
            query?: {
                /** @description Clamped server-side to 1..100 */
                limit?: number;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListStickies 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListStickiesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateSticky: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["StickyRequestContent"];
            };
        };
        responses: {
            /** @description CreateSticky 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateStickyResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MoveSticky: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MoveStickyRequestContent"];
            };
        };
        responses: {
            /** @description MoveSticky 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteSticky: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                stickyId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteSticky 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateSticky: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                stickyId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["StickyRequestContent"];
            };
        };
        responses: {
            /** @description UpdateSticky 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateStickyResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetStorefrontLocation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                userId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetStorefrontLocation 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetStorefrontLocationResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetEverythingTopics: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetEverythingTopics 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetEverythingTopicsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetTopicNettings: {
        parameters: {
            query?: {
                /** @description The `next` cursor of the page before, to read the page after it. */
                after?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetTopicNettings 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetTopicNettingsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetSentTopics: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetSentTopics 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetSentTopicsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetSpamTopics: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetSpamTopics 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetSpamTopicsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    EmptySpam: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description EmptySpam 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetTrashTopics: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetTrashTopics 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetTrashTopicsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    EmptyTrash: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description EmptyTrash 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetTopic: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetTopic 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetTopicResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    RenameTopic: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RenameTopicRequestContent"];
            };
        };
        responses: {
            /** @description RenameTopic 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateTopicCollecting: {
        parameters: {
            query: {
                collection_id: number | bigint;
            };
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description CreateTopicCollecting 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteTopicCollecting: {
        parameters: {
            query: {
                collection_id: number | bigint;
            };
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteTopicCollecting 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateTopicComment: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateTopicCommentRequestContent"];
            };
        };
        responses: {
            /** @description CreateTopicComment 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateTopicCommentResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetTopicCommentAudience: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetTopicCommentAudience 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetTopicCommentAudienceResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetTopicEntries: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetTopicEntries 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetTopicEntriesResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MoveTopic: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MoveTopicRequestContent"];
            };
        };
        responses: {
            /** @description MoveTopic 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetTopicNotificationBell: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetTopicNotificationBell 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetTopicNotificationBellResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    EnableTopicNotificationBell: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description EnableTopicNotificationBell 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DisableTopicNotificationBell: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DisableTopicNotificationBell 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetTopicPublication: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetTopicPublication 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetTopicPublicationResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteSpamTopic: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteSpamTopic 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    RestoreTopic: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description RestoreTopic 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MarkTopicHam: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description MarkTopicHam 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    TrashTopic: {
        parameters: {
            query?: {
                confirm_destroy?: string;
            };
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description TrashTopic 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UndoTopicSend: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description UndoTopicSend 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description BadRequestError 400 response */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BadRequestErrorResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListTopicWorkflows: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListTopicWorkflows 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListTopicWorkflowsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateWorkflowStaging: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
                workflowId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["CreateWorkflowStagingRequestContent"];
            };
        };
        responses: {
            /** @description CreateWorkflowStaging 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteWorkflowStaging: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
                workflowId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteWorkflowStaging 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MoveWorkflowStaging: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                topicId: number | bigint;
                workflowId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MoveWorkflowStagingRequestContent"];
            };
        };
        responses: {
            /** @description MoveWorkflowStaging 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description ForbiddenError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ForbiddenErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListWorkflows: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListWorkflows 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListWorkflowsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateWorkflow: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateWorkflowRequestContent"];
            };
        };
        responses: {
            /** @description CreateWorkflow 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateWorkflowResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetWorkflow: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetWorkflow 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetWorkflowResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteWorkflow: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteWorkflow 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateWorkflow: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateWorkflowRequestContent"];
            };
        };
        responses: {
            /** @description UpdateWorkflow 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    MoveWorkflowStage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["MoveWorkflowStageRequestContent"];
            };
        };
        responses: {
            /** @description MoveWorkflowStage 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateWorkflowStage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["CreateWorkflowStageRequestContent"];
            };
        };
        responses: {
            /** @description CreateWorkflowStage 201 response */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CreateWorkflowStageResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetWorkflowStage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
                stageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetWorkflowStage 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetWorkflowStageResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteWorkflowStage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
                stageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteWorkflowStage 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateWorkflowStage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
                stageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateWorkflowStageRequestContent"];
            };
        };
        responses: {
            /** @description UpdateWorkflowStage 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description UnprocessableEntityError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnprocessableEntityErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    RepositionWorkflowStaging: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
                /** @description The stage to put the topic on. */
                stageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["RepositionWorkflowStagingRequestContent"];
            };
        };
        responses: {
            /** @description RepositionWorkflowStaging 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ClearWorkflowStage: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                workflowId: number | bigint;
                stageId: number | bigint;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ClearWorkflowStage 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    ListWorldLists: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description ListWorldLists 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ListWorldListsResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description WorldIneligibleError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WorldIneligibleErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetWorldList: {
        parameters: {
            query?: {
                page?: string;
            };
            header?: never;
            path: {
                /** @description The list's author's email address. */
                listId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetWorldList 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetWorldListResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description WorldIneligibleError 403 response */
            403: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WorldIneligibleErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetWorldPost: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                postToken: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetWorldPost 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetWorldPostResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteWorldPost: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                postToken: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteWorldPost 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    UpdateWorldPost: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                postToken: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["UpdateWorldPostRequestContent"];
            };
        };
        responses: {
            /** @description UpdateWorldPost 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UpdateWorldPostResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description WorldPostInvalidError 422 response */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["WorldPostInvalidErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    GetWorldPostEdit: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                postToken: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description GetWorldPostEdit 200 response */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GetWorldPostEditResponseContent"];
                };
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    CreateWorldPostPin: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                postToken: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description CreateWorldPostPin 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
    DeleteWorldPostPin: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                postToken: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description DeleteWorldPostPin 204 response */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description UnauthorizedError 401 response */
            401: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["UnauthorizedErrorResponseContent"];
                };
            };
            /** @description NotFoundError 404 response */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotFoundErrorResponseContent"];
                };
            };
            /** @description InternalServerError 500 response */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InternalServerErrorResponseContent"];
                };
            };
            /** @description ServiceUnavailableError 503 response */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ServiceUnavailableErrorResponseContent"];
                };
            };
        };
    };
}

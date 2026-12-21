$version: "2"

// =============================================================================
// ARCHITECTURAL NOTE: Response Format Mappers
// =============================================================================
// The HEY API returns bare values — arrays for list endpoints and objects for
// single-entity endpoints. Smithy's AWS restJson1 protocol requires outputs to
// be modeled as wrapped structures because @httpPayload only supports string,
// blob, structure, union, and document types — not arrays or bare references.
//
// Two custom OpenApiMappers transform schemas during OpenAPI generation:
//   * BareArrayResponseMapper: List*ResponseContent → bare arrays
//   * BareObjectResponseMapper: Get*ResponseContent (single property) → bare $ref
//
// Multi-field responses (e.g., BoxShowResponse) are left wrapped.
// =============================================================================

// =============================================================================
// SOURCE-OF-TRUTH POLICY
// =============================================================================
// 1. haystack/config/routes.rb — canonical for endpoints
// 2. haystack/app/views/**/*.jbuilder — canonical for response shapes
// 3. iOS/Android clients — discovery aid (must confirm in routes.rb)
// 4. Live behavior — tiebreaker (broken endpoints excluded)
//
// Exception: Rails engine-mounted routes (e.g., ActiveStorage direct_uploads)
// are as canonical as routes.rb entries. See ADR on engine routes.
// =============================================================================

namespace hey

use smithy.api#documentation
use smithy.api#auth
use smithy.api#http
use smithy.api#httpBearerAuth
use smithy.api#httpLabel
use smithy.api#httpQuery
use smithy.api#httpPayload
use smithy.api#mediaType
use smithy.api#required
use smithy.api#readonly
use smithy.api#idempotent
use smithy.api#error
use smithy.api#httpError
use smithy.api#retryable
use smithy.api#sensitive
use smithy.api#tags
use smithy.api#timestampFormat
use aws.protocols#restJson1

use hey.traits#heyRetry
use hey.traits#heyPagination
use hey.traits#heyIdempotent
use hey.traits#heySensitive
use hey.traits#heyNullable
use hey.traits#heyPolymorphic
use hey.traits#heyEmptyOn
use hey.traits#heyDestructive
use hey.traits#heyOpenWorld
use hey.traits#heyDraftWhen
use hey.traits#heyUntrustedContent
use hey.traits#heyLenientSuccess
use hey.traits#heyUnsigned
use hey.traits#heyNoRedirect
use hey.traits#heyAccountScope
use hey.traits#heyWireFormat
use hey.traits#heyResourceRoute

/// ISO 8601 date-time timestamp (overrides restJson1 epoch-seconds default)
@timestampFormat("date-time")
timestamp DateTime

/// A calendar day, RFC 3339 full-date (`YYYY-MM-DD`), with no time or zone.
@heyWireFormat("date")
string ISO8601Date

// =============================================================================
// OPEN ENUMS
// =============================================================================
// A member whose value is one of a set haystack defines is an enum. Every enum is
// open: the OpenAPI writes it as anyOf [the known values, any string]
// (WireFormatSchemaMapper), and every SDK reads a value it does not know without
// failing, keeps the string, and sends it back unchanged. Each enum cites the haystack
// file its values come from, at the revision spec/api-provenance.json pins. Request-side
// statuses and list filters stay strings.

/// An account's state (haystack app/models/account.rb, `enum :status`).
enum AccountStatus {
    ACTIVE = "active"
    INACTIVE = "inactive"
    CANCELED = "canceled"
    PURGED = "purged"
}

/// What an account is for (haystack app/models/account.rb, `enum :purpose`). HEY
/// writes "work" for a "domains" account until the apps read "domains"
/// (app/views/accounts/_account.json.jbuilder), so all three can arrive.
enum AccountPurpose {
    HOME = "home"
    WORK = "work"
    DOMAINS = "domains"
}

/// Where a first-time sender stands in the Screener (haystack app/models/clearance.rb,
/// `enum :status`).
enum ClearanceStatus {
    PENDING = "pending"
    APPROVED = "approved"
    DENIED = "denied"
    UNEXAMINED = "unexamined"
    PUNTING = "punting"
}

/// A calendar's kind (haystack app/models/calendar.rb, `enum :kind`).
enum CalendarKind {
    NORMAL = "normal"
    MAYBE = "maybe"
}

/// An attendee's answer to an event invitation, RFC 5545 PARTSTAT in lower snake case
/// (haystack app/models/calendar/event/attendance.rb, `enum :status`).
enum AttendanceStatus {
    NEEDS_ACTION = "needs_action"
    ACCEPTED = "accepted"
    DECLINED = "declined"
    TENTATIVE = "tentative"
    DELEGATED = "delegated"
}

/// How an identity reads clock times (haystack
/// app/models/identity/preference/time_formats.rb, `enum :time_format`).
enum TimeFormat {
    TWELVE_HOUR = "twelve_hour"
    TWENTY_FOUR_HOUR = "twenty_four_hour"
}

/// HEY API
@restJson1
@httpBearerAuth
@heyAccountScope(query: "filtered_account_id")
service HEY {
    version: "2026-12-21"
    operations: [
        // Identity (4 MVP)
        GetIdentity
        GetNavigation
        UpdateFirstWeekDay
        UpdateTimeFormat
        UpdateUndoSend
        JoinSpamCorps
        LeaveSpamCorps
        UpdateDefaultSender
        UpdateAutoTimeZone

        // Settings
        ListAutoResponders
        GetAutoResponder
        UpdateAutoResponder
        ListNotificationBells
        EnableNotificationBell
        DisableNotificationBell
        ToggleNotificationBell
        ListInboundRedeliveries
        DeleteInboundRedelivery
        ListRecyclables
        UpdateRecycler
        DeleteRecycler
        ListContactGroups
        GetContactGroup
        ListContactGroupContacts
        CreateContactGroup
        UpdateContactGroup
        DeleteContactGroup
        GetContactUser
        UpdateContactUser
        ListPublications
        DeletePublication

        // Boxes (8 MVP)
        ListBoxes
        GetBox
        GetImbox
        GetImboxSeen
        GetFeedbox
        GetTrailbox
        GetAsidebox
        GetLaterbox
        GetBubblebox

        // Topics (6 MVP)
        GetTopic
        RenameTopic
        GetTopicNotificationBell
        EnableTopicNotificationBell
        DisableTopicNotificationBell
        GetTopicEntries
        GetSentTopics
        GetSpamTopics
        GetTrashTopics
        GetEverythingTopics
        GetTopicNettings
        GetCatchall
        ToggleCatchall

        // Topics — notes
        GetTopicCommentAudience
        CreateTopicComment

        // Messages (3 MVP)
        GetMessage
        DownloadMessageOriginal
        ListMessageAttachments
        GetMessageAttachment
        GetMessageAttachmentPage
        CreateMessage
        UpdateMessage
        DeleteMessage
        GetMessageEdit

        // Attachments
        CreateDirectUpload

        // Entries (2 MVP)
        ListDrafts
        DeleteDraft
        DeleteAllDrafts
        CreateReply
        NewEntryReply

        // Contacts (2 MVP)
        ListContacts
        GetContact
        ListAddressableContacts

        // Calendars (2 MVP)
        ListCalendars
        GetCalendarRecordings
        ToggleCalendar

        // Calendar periods
        GetCalendarDay
        ListCalendarDays
        GetCalendarWeek
        ListCalendarWeeks
        GetCalendarYear

        // Calendar Todos (5 MVP)
        CreateCalendarTodo
        UpdateCalendarTodo
        CompleteCalendarTodo
        UncompleteCalendarTodo
        DeleteCalendarTodo

        // Calendar Habits (2 MVP)
        CompleteHabit
        UncompleteHabit

        // Calendar Habits — CRUD
        CreateHabit
        UpdateHabit
        DeleteHabit
        StopHabit
        ResumeHabit

        // Calendar Time Tracks (3 MVP)
        GetOngoingTimeTrack
        StartTimeTrack
        UpdateTimeTrack

        // Calendar Journal (3 MVP)
        ListJournalEntries
        GetJournalEntry
        UpdateJournalEntry

        // Search
        AdvancedSearch
        GetAdvancedSearchFilters

        // Postings (6 MVP)
        MarkPostingsSeen
        MarkPostingsUnseen
        MovePostings
        TrashPostings
        MutePostings
        UnmutePostings

        // Postings — bundles
        GetBundleUnseenPostings

        // Postings — bulk
        MarkPostingsSpam
        AddPostingsToBoxGroup
        RemovePostingsFromBoxGroup
        FilePostings
        UnfilePostings
        CreateFolderForPostings
        CancelPostingsBubbleUp
        BubbleUpPostingsNow
        SchedulePostingsBubbleUp

        // Topics — status and moves
        TrashTopic
        RestoreTopic
        UndoTopicSend
        MarkTopicHam
        EmptyTrash
        EmptySpam
        DeleteSpamTopic
        MoveTopic

        // Entries
        MarkEntrySpam
        RestoreEntry
        NewEntryForward

        // Bulk reply
        NewBulkReply
        CreateBulkReply

        // Contacts — bundles and screening
        GetScreenedOutTopics
        EraseScreenedOut
        BundleContact
        UnbundleContact
        UpdateContactClearance
        MergeContacts
        GetContactImport
        GetClearances
        UpdateClearance
        BulkUpdateClearances
        PuntClearances
        GetMyClearances
        UpdateMyClearance

        // Contacts — writing, avatars and notes
        CreateContact
        UpdateContact
        HideContact
        RevealContact
        UpdateContactAvatar
        DeleteContactAvatar
        GetContactNote
        UpdateContactNote
        DeleteContactNote

        // Boxes — posting sync
        GetBoxPostingChanges

        // Boxes — designations, groups, observation
        CreateBoxDesignation
        DeleteBoxDesignation
        ListBoxGroups
        GetBoxGroup
        CreateBoxGroup
        DeleteBoxGroup
        MarkBoxSeen

        // Folders
        GetFolder
        CreateFolder

        // Collections
        ListCollections
        GetCollection
        CreateCollection
        CreateTopicCollecting
        DeleteTopicCollecting
        UpdateCollection
        DeleteCollection

        // Stickies
        ListStickies
        CreateSticky
        UpdateSticky
        DeleteSticky
        MoveSticky

        // Calendar Time Tracks — write
        CreateTimeTrack
        DeleteTimeTrack

        // Calendar Time Tracks — read
        ListTimeTracks

        // Calendar Time Track categories
        ListTimeTrackCategories

        // Clips, Snippets, Workflows, Publications — reads
        ListClips
        CreateClip
        DeleteClip
        ListSnippets
        CreateSnippet
        UpdateSnippet
        DeleteSnippet
        ListWorkflows
        GetWorkflow
        CreateWorkflow
        UpdateWorkflow
        DeleteWorkflow
        GetWorkflowStage
        CreateWorkflowStage
        UpdateWorkflowStage
        DeleteWorkflowStage
        MoveWorkflowStage
        ClearWorkflowStage
        ListTopicWorkflows
        CreateWorkflowStaging
        MoveWorkflowStaging
        RepositionWorkflowStaging
        DeleteWorkflowStaging
        GetTopicPublication

        // Calendar Events
        DeleteCalendarEvent
        DeleteCalendarEventOccurrence
        ReplyToCalendarEvent

        // Extenzions
        DeleteExtenzion

        // Glances, calendar files and a contact's history
        GetBoxGlance
        RecordBoxGlance
        CreateIcalFileUpload
        ListAttendableContacts
        ListContactAttachments
        ListDomainAttachments
        ListContactEmailsFrom
        ListContactEmailsTo
        ReplyToEntryIcalEvent
        SyncEntryIcalEvent

        // HEY World
        ListWorldLists
        GetWorldList
        GetWorldPost
        GetWorldPostEdit
        UpdateWorldPost
        DeleteWorldPost
        CreateWorldPostPin
        DeleteWorldPostPin

        // Account billing
        GetAccountBilling
        GetAccountInvoice
        CreateAccountCancellation
        CreateSudoSession

        // Account lifecycle: paid status, exports, family invitations, closing and deleting
        GetAccountPaidStatus
        ListAccountExports
        CreateAccountExport
        GetAccountExportDownload
        GetAccountFamilyInvitation
        CreateAccountFamilyInvitationAcceptance
        GetClosedAccount
        CreateAccountDeletion

        // Devices
        CreateDevice
        UpdateDevice
        DestroyDevice

        // OAuth
        CreateToken
        RevokeToken

        // Native-app operations: families, storefront, a message's calendar files, note typing, send again
        GetAccountFamily
        GetStorefrontLocation
        ListEntryIcalEvents
        CreateContactNoteTyping
        SendEntryAgain
    ]
}

// =============================================================================
// ERRORS
// =============================================================================

@error("client")
@httpError(400)
structure BadRequestError {
    @required
    message: String
}

@error("client")
@httpError(401)
structure UnauthorizedError {
    @required
    message: String
}

@error("client")
@httpError(403)
structure ForbiddenError {
    @required
    message: String
}

@error("client")
@httpError(404)
structure NotFoundError {
    @required
    message: String
}

/// The server rejected what was sent. HEY answers {"errors": ["..."]} — the messages
/// the model itself produced — so a client can show them as they are.
@error("client")
@httpError(422)
structure UnprocessableEntityError {
    errors: MessageList

    message: String
}

list MessageList {
    member: String
}

/// The request conflicts with current state, e.g. starting a time track while one is
/// already ongoing. Time tracks answer {"error": "..."}; contact writes answer the
/// {"errors": [...]} list every other error path uses.
@error("client")
@httpError(409)
structure ConflictError {
    error: String

    errors: MessageList

    /// Contact writes only: the contact that was written -- a create that clashes
    /// still creates the contact -- and the contacts already holding the email
    /// addresses that were sent, so a client can offer the merge the web offers.
    contact_id: Long

    conflicting_contact_ids: ContactIdList
}

/// What was asked for is no longer there to have, e.g. an export past its expiry:
/// {"error": "expired"}.
@error("client")
@httpError(410)
structure GoneError {
    error: String
}

@error("client")
@httpError(429)
@retryable(throttling: true)
structure TooManyRequestsError {
    @required
    message: String
}

@error("server")
@httpError(500)
@retryable
structure InternalServerError {
    @required
    message: String
}

@error("server")
@httpError(503)
@retryable
structure ServiceUnavailableError {
    @required
    message: String
}

// =============================================================================
// SHARED SHAPES
// =============================================================================

/// Contact — the identity of someone in HEY
structure Contact {
    @required
    id: Long

    account_id: Long

    updated_at: DateTime

    name: String

    @heySensitive(category: "pii")
    email_address: String

    avatar_url: String

    initials: String

    avatar_background_color: String

    contactable_type: String

    name_tag: String
}

list ContactIdList {
    member: Long
}

list ContactList {
    member: Contact
}

/// MessageReceivedVia — one delivery address HEY recorded for an inbound message
structure MessageReceivedVia {
    @required
    @heySensitive(category: "pii")
    email_address: String

    contact: Contact
}

list MessageReceivedViaList {
    member: MessageReceivedVia
}

/// Extenzion — external account extension
structure Extenzion {
    @required
    id: Long
    name: String
    app_url: String
}

list ExtenzionList {
    member: Extenzion
}

/// Collection — email collection/label
structure Collection {
    @required
    id: Long
    name: String
    created_at: DateTime
    updated_at: DateTime
    app_url: String
}

list CollectionList {
    member: Collection
}

/// CollectionWithPostings — collection detail with its threads as posting objects
structure CollectionWithPostings {
    @required
    id: Long
    name: String
    created_at: DateTime
    updated_at: DateTime
    app_url: String
    postings: PostingList
}

/// Folder — email folder
structure Folder {
    @required
    id: Long
    name: String
    created_at: DateTime
    updated_at: DateTime
    app_url: String
}

list FolderList {
    member: Folder
}

/// Workflow — email workflow/label
structure Workflow {
    @required
    id: Long
    /// The account the workflow belongs to.
    account_id: Long
    name: String
    created_at: DateTime
    updated_at: DateTime
    app_url: String
    /// The workflow's stages in position order. Present on GetWorkflow.
    stages: WorkflowStageList
}

structure WorkflowStage {
    @required
    id: Long
    name: String
}

/// A workflow stage and the threads on it, as GetWorkflowStage answers it.
structure WorkflowStageDetail {
    @required
    id: Long
    name: String
    created_at: DateTime
    updated_at: DateTime
    workflow_id: Long
    app_url: String
    /// The threads on the stage, in the order the stage shows them. Not paginated.
    topics: WorkflowStageTopicList
}

/// A thread on a workflow stage: the topic as GetTopic answers it (without its entries),
/// with the staging that puts it on the stage and the counts its card shows.
structure StagedTopic {
    @required
    id: Long

    name: String
    created_at: DateTime
    updated_at: DateTime
    active_at: DateTime
    status: String
    account_id: Long
    app_url: String
    creator: Contact
    contacts: ContactList
    extenzions: ExtenzionList
    collections: CollectionList
    is_forged_sender: Boolean
    latest_entry: Entry

    /// The staging record that puts the thread on this stage.
    @required
    staging_id: Long
    /// The thread's active emails.
    emails_count: Integer
    /// The thread's active notes.
    notes_count: Integer
}

list WorkflowStageTopicList {
    member: StagedTopic
}

list WorkflowStageList {
    member: WorkflowStage
}

list WorkflowList {
    member: Workflow
}

list PostingIdList {
    member: Long
}

/// Domain — email domain
structure Domain {
    @required
    id: Long
    address: String
    app_url: String
    avatar_url: String
}

/// Clearance — screening status for a contact
///
/// petitioner and most_recent_entry are only filled in by The Screener's reads. The
/// contact reads answer a clearance with nothing but its id and status.
structure Clearance {
    @required
    id: Long
    status: ClearanceStatus
    created_at: DateTime
    updated_at: DateTime
    petitioner: Contact
    most_recent_entry: Entry
}

list ClearanceList {
    member: Clearance
}

/// ClearanceListResponse — wire format: {clearances: [...]}
structure ClearanceListResponse {
    clearances: ClearanceList
}

/// Account — a HEY account
structure Account {
    @required
    id: Long
    name: String
    domain: String
    status: AccountStatus

    /// HEY writes "work" for an account on its own domain (the model's "domains"), until
    /// the apps read "domains" (app/views/accounts/_account.json.jbuilder).
    purpose: AccountPurpose

    trial: Boolean

    /// The day a trial account's renewal falls on; null for an account not in trial.
    trial_ends_on: ISO8601Date
    burner: Boolean
    readonly: Boolean
}

list AccountList {
    member: Account
}

/// User — a user within an account
structure User {
    @required
    id: Long
    account_id: Long
    account_purpose_icon_url: String
    contact: Contact
    external_accounts: ExternalAccountList
    auto_responder: Boolean
}

structure ExternalAccount {
    @required
    id: Long
    contact: Contact
}

list ExternalAccountList {
    member: ExternalAccount
}

list UserList {
    member: User
}

/// Sender — a contact with default flag
structure Sender {
    @required
    id: Long
    account_id: Long
    name: String
    @heySensitive(category: "pii")
    email_address: String
    avatar_url: String
    initials: String
    avatar_background_color: String
    contactable_type: String
    name_tag: String
    default: Boolean
}

list SenderList {
    member: Sender
}

/// Entry — a message entry within a topic
structure Entry {
    @required
    id: Long
    created_at: DateTime
    updated_at: DateTime

    /// Delivery time. Present on the latest entry in Sent topics.
    active_at: DateTime
    creator: Contact
    alternative_sender_name: String
    summary: String
    kind: String
    app_url: String
    subject: String
    topic_id: Long

    /// Exact recipients, grouped by delivery kind. Present on the latest entry in Sent topics.
    addressed: Addressed

    /// The entry's body as HTML, as GetMessage serves it. Present on the note
    /// CreateTopicComment answers; the topic's entry index carries summaries only.
    content: String

    /// Who sees the note besides its author. Present on the note CreateTopicComment
    /// answers; see TopicCommentAudience.
    visible_to: ContactList

    /// Whether the note is seen only on a collection. Present on the note
    /// CreateTopicComment answers; see TopicCommentAudience.
    collection_only: Boolean
}

list EntryList {
    member: Entry
}

/// Note — a posting note
structure PostingNote {
    @required
    id: Long
    content: String
}

/// BubbleUpSchedule
structure BubbleUpSchedule {
    bubble_up_at: DateTime
    surprise_me: Boolean
}

/// Posting — polymorphic by `kind` (topic, bundle, entry)
@heyPolymorphic(
    discriminator: "kind"
    variants: {
        "topic": ["name", "blocked_trackers", "contacts", "extenzions", "folders",
                  "collections", "workflows", "visible_entry_count"]
        "bundle": ["name", "blocked_trackers", "app_bundle_url"]
        "entry": ["entry_kind", "addressed_contacts"]
    }
)
structure Posting {
    @required
    id: Long

    created_at: DateTime
    updated_at: DateTime
    observed_at: DateTime
    active_at: DateTime
    box_id: Long
    account_id: Long

    /// Discriminator: "topic", "bundle", or "entry"
    @required
    kind: String

    seen: Boolean
    bundled: Boolean
    muted: Boolean
    note: PostingNote
    preapproved_clearance: Boolean
    box_group_id: Long
    includes_attachments: Boolean
    includes_calendar_invites: Boolean
    bubbled_up: Boolean
    bubble_up_waiting_on: Boolean
    bubble_up_schedule: BubbleUpSchedule

    // Shared across kinds
    creator: Contact
    app_url: String
    summary: String
    alternative_sender_name: String

    // Topic-kind fields
    name: String
    blocked_trackers: Boolean
    contacts: ContactList
    extenzions: ExtenzionList
    folders: FolderList
    collections: CollectionList
    workflows: WorkflowList
    visible_entry_count: Integer

    // Entry-kind fields
    entry_kind: String
    addressed_contacts: ContactList

    // Bundle-kind fields
    app_bundle_url: String
}

list PostingList {
    member: Posting
}

/// UpdatesChannel — streaming channel for a box
structure UpdatesChannel {
    signed_stream_name: String
}

list UpdatesChannelList {
    member: UpdatesChannel
}

/// Box — a HEY mailbox
structure Box {
    @required
    id: Long

    @required
    kind: String

    @required
    name: String

    app_url: String
    url: String
    signed_stream_name: String
    posting_changes_url: String
    updates_channels: UpdatesChannelList
}

list BoxList {
    member: Box
}

/// BoxShowResponse — box detail with postings.
/// The API can return fields at root level or nested under a `box` key.
/// SDK response decoders normalize the nested variant to flat before decoding.
structure BoxShowResponse {
    @required
    id: Long

    @required
    kind: String

    @required
    name: String

    app_url: String
    url: String
    signed_stream_name: String
    posting_changes_url: String
    updates_channels: UpdatesChannelList

    next_history_url: String
    next_incremental_sync_url: String
    postings: PostingList
}

/// Topic detail
structure Topic {
    @required
    id: Long

    name: String
    created_at: DateTime
    updated_at: DateTime
    active_at: DateTime
    status: String
    account_id: Long
    app_url: String
    creator: Contact
    contacts: ContactList
    extenzions: ExtenzionList
    collections: CollectionList
    is_forged_sender: Boolean
    latest_entry: Entry

    /// Your posting on the thread, as its box lists it: the one posting you have on it, in
    /// whichever box it sits. Present on GetSentTopics, so a client can show and act on Sent
    /// threads by the posting it already keeps.
    posting: Posting

    /// The topic's first page of entries (summaries, no bodies). Present on GetTopic; use
    /// GetTopicEntries for the rest and GetMessage for a body.
    entries: EntryList

    /// False while the thread waits in the Screener for the caller, or after they screened
    /// its sender out; true once they screened it in. Tells an unscreened thread from a
    /// screened-in one that sits in the trash or spam. Present on GetTopic.
    screened_in: Boolean

    /// Whether the caller's bell is on for the thread, so they get a push notification for
    /// each new message on it. Present on GetTopic; turn it on or off with
    /// EnableTopicNotificationBell and DisableTopicNotificationBell.
    notifying: Boolean
}

list TopicList {
    member: Topic
}

/// TopicListResponse — wrapped topic list (sent, spam, trash, everything)
structure TopicListResponse {
    title: String
    description: String
    topics: TopicList
}

/// Addressed recipients
structure Addressed {
    directly: ContactList
    copied: ContactList
    blindcopied: ContactList
}

/// MessagePostingContext — posting context for a message
structure MessagePostingContext {
    box: String
}

/// AddressedSender — sender context
structure AddressedSender {
    directly: ContactList
}

/// Message — full message detail
structure Message {
    @required
    id: Long

    created_at: DateTime
    updated_at: DateTime
    url: String
    creator: Contact
    sender: Contact
    is_reply: Boolean
    subject: String

    /// The body as HEY's editor takes it: the sender's style sheets and the class and style on
    /// its images are dropped.
    content: String

    /// The body as HEY displays it, what the web's message frame holds: the sender's style
    /// sheets and the class and style on its images kept, attachment URLs needing no session.
    /// Present on GetMessage.
    display_content: String
    addressed: Addressed
    show_addressed_selector: Boolean
    scheduled_delivery_at: DateTime
    posting: MessagePostingContext
    addressed_sender: AddressedSender

    /// The account addresses HEY recorded this inbound message arriving through.
    received_via: MessageReceivedViaList

    /// The thread the message is on. Present on GetMessage.
    topic_id: Long

    /// The thread's screened_in, as GetTopic answers it: false while the thread waits in the
    /// Screener for the caller, or after they screened its sender out. Present on GetMessage.
    screened_in: Boolean
}

/// DraftMessage — a draft entry
structure DraftMessage {
    @required
    id: Long

    subject: String
    updated_at: DateTime
    creator: Contact
    account_id: Long
    summary: String
    url: String
    app_url: String
    edit_url: String
    addressed_contacts: ContactList
    scheduled_delivery_at: DateTime
    topic_id: Long
    is_reply: Boolean
    replied_entry_id: Long
    sender: Contact
}

list DraftMessageList {
    member: DraftMessage
}

/// Calendar
structure Calendar {
    @required
    id: Long

    name: String
    kind: CalendarKind
    created_at: DateTime
    updated_at: DateTime
    owned: Boolean
    color: String
    personal: Boolean
    external: Boolean
    url: String
    recordings_url: String
    occurrences_url: String
    owner_email_address: String
}

list CalendarList {
    member: Calendar
}

/// CalendarWithRecordingChangesUrl — wraps calendar with sync URL
structure CalendarWithRecordingChangesUrl {
    calendar: Calendar
    recording_changes_url: String
}

list CalendarWithRecordingChangesUrlList {
    member: CalendarWithRecordingChangesUrl
}

/// CalendarListPayload
structure CalendarListPayload {
    calendars: CalendarWithRecordingChangesUrlList
    calendar_changes_url: String

    /// The calendars every period read is drawn from. ToggleCalendar changes this and
    /// answers the new one, so a client reads it here once — to open on what is already
    /// on — and takes it from the toggle after that.
    selected_calendar_ids: CalendarIdList
}

/// RecurrenceSchedule
structure RecurrenceSchedule {
    kind: String
    description: String
    preset: Boolean
}

/// Reminder
structure Reminder {
    /// Null, with the timestamps, for a reminder that a worked-out day of a recurring event
    /// borrows from its series: no row holds it yet.
    @heyNullable
    id: Long

    summary: String
    duration: Integer
    default_duration: Boolean
    iso8601_duration: String
    delivered: Boolean
    remind_at: DateTime

    @heyNullable
    created_at: DateTime

    @heyNullable
    updated_at: DateTime

    label: String
}

list ReminderList {
    member: Reminder
}

/// Attendance — calendar event attendee
structure Attendance {
    /// Null on a day of a recurring event that HEY worked out from its schedule.
    @heyNullable
    id: Long

    email_address: String
    status: AttendanceStatus
    name: String
}

list AttendanceList {
    member: Attendance
}

/// Organizer — calendar event organizer
structure Organizer {
    email_address: String
    name: String
}

/// JoinLink — video/meeting join link
structure JoinLink {
    title: String
    url: String
}

/// AttachedEntry — entry reference on a calendar event
structure AttachedEntry {
    @required
    id: Long

    kind: String
    title: String
    app_url: String
}

/// Recording — polymorphic by `type`, with direct and namespaced calendar wire values
@heyPolymorphic(
    discriminator: "type"
    variants: {
        "Calendar::Event": ["edit_url", "summary", "url", "location",
                            "manage_attendance", "attendance_status", "organizer",
                            "attendances", "attendances_summary", "description",
                            "join_link", "attached_entry"]
        "Calendar::Todo": ["position"]
        "Calendar::JournalEntry": ["content"]
        "Calendar::Habit": ["color", "icon", "days", "icon_url", "stopped_at"]
        "Calendar::TimeTrack": ["notes", "category"]
        "Calendar::Countdown": ["label"]
        "Calendar::DayBackground": ["image_url"]
    }
    discriminatorValues: {
        "Calendar::Event": ["CalendarEvent", "Calendar::Event"]
        "Calendar::Todo": ["CalendarTodo", "Calendar::Todo"]
        "Calendar::JournalEntry": ["CalendarJournalEntry", "Calendar::JournalEntry"]
        "Calendar::Habit": ["CalendarHabit", "Calendar::Habit"]
        "Calendar::TimeTrack": ["CalendarTimeTrack", "Calendar::TimeTrack"]
        "Calendar::Countdown": ["CalendarCountdown", "Calendar::Countdown"]
        "Calendar::DayBackground": ["CalendarDayBackground", "Calendar::DayBackground"]
    }
)
structure Recording {
    /// Null, with the timestamps, for a day of a recurring event that HEY worked out from its
    /// schedule: no row holds it yet. `parent_id` and `occurrence_id` name it instead.
    @heyNullable
    id: Long

    parent_id: Long
    title: String
    all_day: Boolean
    recurring: Boolean
    starts_at: DateTime
    ends_at: DateTime

    @heyNullable
    created_at: DateTime

    @heyNullable
    updated_at: DateTime

    /// Discriminator with direct (`CalendarTodo`) and namespaced (`Calendar::Todo`) values.
    @required
    type: String

    parent: Recording
    starts_at_time_zone: String
    ends_at_time_zone: String
    reminders_label: String
    reminders: ReminderList
    completed_at: DateTime
    highlighted: Boolean
    recurrence_schedule: RecurrenceSchedule
    occurrences_url: String
    occurrence_id: String
    calendar: Calendar

    // CalendarEvent fields
    edit_url: String
    summary: String
    url: String
    location: String
    manage_attendance: Boolean

    /// The signed-in identity's own answer to the invitation; absent when it is not invited.
    attendance_status: AttendanceStatus
    organizer: Organizer
    attendances: AttendanceList
    attendances_summary: String
    description: String
    join_link: JoinLink
    attached_entry: AttachedEntry

    // CalendarTodo fields
    position: Integer

    // CalendarJournalEntry fields
    content: String
    /// Full rich-text HTML of a journal entry (GetJournalEntry / UpdateJournalEntry only;
    /// listings carry a truncated plain-text `content` instead).
    content_html: String

    // CalendarHabit fields
    color: String
    icon: String
    days: DaysList
    icon_url: String
    stopped_at: DateTime

    // CalendarTimeTrack fields
    notes: String
    /// HEY emits explicit JSON null when a time track has no category.
    @heyNullable
    category: String

    // CalendarCountdown fields
    label: String

    // CalendarDayBackground fields
    image_url: String
}

list DaysList {
    member: Integer
}

list RecordingList {
    member: Recording
}

/// CalendarRecordingsResponse — recordings grouped by type
map CalendarRecordingsResponse {
    key: String
    value: RecordingList
}

/// CalendarPeriod — a day or a week: its bounds and everything in it, grouped by type.
/// Recurring events arrive expanded into the occurrences that fall inside the window,
/// which is what makes this a different answer than the recordings a calendar lists.
structure CalendarPeriod {
    @required
    starts_at: DateTime

    @required
    ends_at: DateTime

    /// "day" or "week"
    @required
    kind: String

    /// HEY leaves this out of a period with nothing in it.
    recordings: CalendarRecordingsResponse
}

list CalendarPeriodList {
    member: CalendarPeriod
}

structure CalendarDayListPayload {
    @required
    days: CalendarPeriodList
}

structure CalendarWeekListPayload {
    @required
    weeks: CalendarPeriodList
}

/// CalendarYear — the grid a year is drawn as. A year carries one entry per day plus the
/// events that span more than one, not every recording it holds: a year's worth of
/// expanded occurrences is not something a client asks for by opening a year.
structure CalendarYear {
    @required
    starts_at: DateTime

    @required
    ends_at: DateTime

    /// "year"
    @required
    kind: String

    /// Days between the reader's week start and January 1st, so the grid lines up
    @required
    padding_days_count: Integer

    @required
    days: CalendarYearDayList

    /// All-day and multi-day events, oldest first
    @required
    spanned_events: RecordingList
}

structure CalendarYearDay {
    @required
    starts_at: DateTime

    @required
    backgrounded: Boolean
}

list CalendarYearDayList {
    member: CalendarYearDay
}

list CalendarIdList {
    member: Long
}

/// CalendarSelection — the calendars a toggle left switched on
structure CalendarSelection {
    @required
    selected_calendar_ids: CalendarIdList
}

/// NavigationIcon
structure NavigationIcon {
    name: String
    android_url: String
    ios_url: String
}

/// NavigationItem
structure NavigationItem {
    title: String
    app_url: String
    platform: String
    hotkey: String
    highlighted: Boolean
    icon: NavigationIcon
    menu_items: NavigationItemList
}

list NavigationItemList {
    member: NavigationItem
}

/// NavigationResponse
structure NavigationResponse {
    items: NavigationItemList
    hotkeys: NavigationItemList
}

/// SearchFilterItem — one option offered by the advanced search refine form
structure SearchFilterItem {
    title: String
    value: String
}

list SearchFilterItemList {
    member: SearchFilterItem
}

/// AdvancedSearchFilters — the options the advanced search refine form offers
structure AdvancedSearchFilters {
    refine_in: SearchFilterItemList
    refine_dates: SearchFilterItemList
    refine_labels: SearchFilterItemList
    refine_attachments: SearchFilterItemList
}

// =============================================================================
// IDENTITY OPERATIONS
// =============================================================================

/// Get the current identity (authenticated user profile)
@readonly
@http(method: "GET", uri: "/identity.json")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
@heyResourceRoute(kind: "Identity")
operation GetIdentity {
    output: GetIdentityOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetIdentityOutput {
    @required
    identity: Identity
}

structure Identity {
    @required
    id: Long

    name: String
    avatar_url: String
    icon_url: String
    time_zone: String
    time_zone_name: String
    time_zone_offset: Integer
    auto_time_zone: Boolean
    first_week_day: Integer
    time_format: TimeFormat
    undo_send: Boolean
    /// Whether you're in the HEY Spam Corps. Its members get a Spam button in the Screener and
    /// a way to mark everything waiting there as spam.
    spam_spotter: Boolean
    primary_contact: Contact
    all_users: UserList
    accounts: AccountList
    senders: SenderList
}

/// Get navigation items
@readonly
@http(method: "GET", uri: "/my/navigation.json")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetNavigation {
    output: GetNavigationOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetNavigationOutput {
    @required
    navigation: NavigationResponse
}

/// Set which day the identity's calendar weeks start on. Answers the stored
/// preference. The write reaches every HEY client — web, mobile and this SDK
/// read the same identity preference.
@idempotent
@http(method: "PUT", uri: "/calendar/identity/first_week_day")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateFirstWeekDay {
    input: UpdateFirstWeekDayInput
    output: UpdateFirstWeekDayOutput
    errors: [UnauthorizedError, BadRequestError, InternalServerError, ServiceUnavailableError]
}

structure UpdateFirstWeekDayInput {
    @httpPayload
    @required
    body: UpdateFirstWeekDayRequestContent
}

/// Wire format: {identity_preference: {first_week_day: "monday"}}
structure UpdateFirstWeekDayRequestContent {
    @required
    identity_preference: FirstWeekDayParams
}

structure FirstWeekDayParams {
    /// Lowercase day name, sunday through saturday.
    @required
    first_week_day: String
}

structure UpdateFirstWeekDayOutput {
    @required
    preference: FirstWeekDayPreference
}

structure FirstWeekDayPreference {
    /// 0 is Sunday through 6 Saturday, as GetIdentity serves it.
    @required
    first_week_day: Integer
}

/// Set whether HEY renders times on a 12-hour or a 24-hour clock. Answers the
/// stored preference. The parameter is the web toggle's, said honestly: true
/// for the 24-hour clock, false for the 12-hour one.
@idempotent
@http(method: "PUT", uri: "/identity/time_format")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateTimeFormat {
    input: UpdateTimeFormatInput
    output: UpdateTimeFormatOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure UpdateTimeFormatInput {
    @httpPayload
    @required
    body: UpdateTimeFormatRequestContent
}

structure UpdateTimeFormatRequestContent {
    @required
    twenty_four_hour_time_format: Boolean
}

structure UpdateTimeFormatOutput {
    @required
    preference: TimeFormatPreference
}

structure TimeFormatPreference {
    /// As GetIdentity serves it.
    @required
    time_format: TimeFormat
}

/// Turn undo send on or off: with it on, HEY holds outgoing mail briefly so it
/// can be taken back. Returns no content; GetIdentity serves the stored setting
/// as `undo_send`.
@idempotent
@http(method: "PUT", uri: "/identity/undo_send", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateUndoSend {
    input: UpdateUndoSendInput
    errors: [UnauthorizedError, BadRequestError, InternalServerError, ServiceUnavailableError]
}

structure UpdateUndoSendInput {
    @httpPayload
    @required
    body: UpdateUndoSendRequestContent
}

/// Wire format: {undo_send_enabled: true}. HEY answers 400 when the key is missing.
structure UpdateUndoSendRequestContent {
    @required
    undo_send_enabled: Boolean
}

/// Join the HEY Spam Corps (My::SpamSpottersController#create). Returns no content; GetIdentity
/// serves membership as `spam_spotter`.
@idempotent
@http(method: "POST", uri: "/my/spam_spotter.json", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation JoinSpamCorps {
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// Leave the HEY Spam Corps (My::SpamSpottersController#destroy). Returns no content.
@idempotent
@http(method: "DELETE", uri: "/my/spam_spotter.json", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation LeaveSpamCorps {
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// Choose the address new mail is sent from. A contact_id names one of the
/// identity's senders (GetIdentity's `senders`); null sends from the address
/// last used. Returns no content; GetIdentity marks the stored choice as the
/// sender with `default: true`.
@idempotent
@http(method: "PUT", uri: "/identity/default_sender", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateDefaultSender {
    input: UpdateDefaultSenderInput
    errors: [UnauthorizedError, BadRequestError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure UpdateDefaultSenderInput {
    @httpPayload
    @required
    body: UpdateDefaultSenderRequestContent
}

/// Wire format: {identity_default_sender: {contact_id: 123}} or
/// {identity_default_sender: {contact_id: null}}. HEY answers 400 when
/// contact_id is missing, so null is sent rather than left out.
structure UpdateDefaultSenderRequestContent {
    @required
    identity_default_sender: DefaultSenderParams
}

structure DefaultSenderParams {
    /// One of the identity's sender contacts, or null for the last used address.
    @required
    @heyNullable
    contact_id: Long
}

/// Turn automatic time zone on or off. With a time_zone, HEY stores that zone
/// too; without one it keeps the current zone. Returns no content; GetIdentity
/// serves the stored settings as `auto_time_zone` and `time_zone`.
@idempotent
@http(method: "PUT", uri: "/identity/auto_time_zone", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateAutoTimeZone {
    input: UpdateAutoTimeZoneInput
    errors: [UnauthorizedError, BadRequestError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateAutoTimeZoneInput {
    @httpPayload
    @required
    body: UpdateAutoTimeZoneRequestContent
}

/// Wire format: {auto_time_zone_enabled: true, time_zone: "Europe/Zagreb"}.
/// HEY answers 400 when auto_time_zone_enabled is missing and 422 when it does
/// not know the time_zone.
structure UpdateAutoTimeZoneRequestContent {
    @required
    auto_time_zone_enabled: Boolean

    /// An IANA or Rails time zone name. Leave it out to keep the current zone.
    time_zone: String
}

// =============================================================================
// SETTINGS OPERATIONS
// =============================================================================

/// Who an auto responder answers (haystack app/models/auto_responder/audience.rb,
/// `enum :audience`).
enum AutoResponderAudience {
    SCREENED_ONLY = "screened_only"
    SCREENED_AND_NEW_CONTACTS = "screened_and_new_contacts"
}

/// How long recycled mail is kept (haystack app/models/recycler/period.rb, `enum :period`).
enum RecyclerPeriod {
    ONE_HOUR = "1_hour"
    ONE_DAY = "1_day"
    THIRTY_DAYS = "30_days"
    SIXTY_DAYS = "60_days"
    NINETY_DAYS = "90_days"
    TWO_YEARS = "2_years"
}

/// List the auto responder of every account the identity can reach, newest account first.
@readonly
@http(method: "GET", uri: "/my/auto_responders.json")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(false)
operation ListAutoResponders {
    input: PagedInput
    output: ListAutoRespondersOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListAutoRespondersOutput {
    @required
    response: AutoRespondersResponse
}

structure AutoRespondersResponse {
    @required
    auto_responders: AutoResponderList
}

list AutoResponderList {
    member: AutoResponder
}

/// One user's auto responder: the user's own words, sent back to whoever writes in.
structure AutoResponder {
    @required
    user_id: Long

    @required
    account_id: Long

    /// The address the auto responder answers for.
    email_address: String

    @required
    active: Boolean

    @required
    audience: AutoResponderAudience

    /// The reply, as editor HTML.
    content: String
}

/// Get one user's auto responder.
@readonly
@http(method: "GET", uri: "/my/users/{userId}/auto_responder.json")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetAutoResponder {
    input: GetAutoResponderInput
    output: GetAutoResponderOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetAutoResponderInput {
    @httpLabel
    @required
    userId: Long
}

structure GetAutoResponderOutput {
    @required
    auto_responder: AutoResponder
}

/// Change a user's auto responder. Only the fields sent change. Returns no content.
/// While it is active HEY answers mail with it, which reaches people outside the
/// mailbox, so the write is not sent again.
@http(method: "PUT", uri: "/my/users/{userId}/auto_responder", code: 204)
@tags(["Identity"])
@heyIdempotent(natural: false)
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation UpdateAutoResponder {
    input: UpdateAutoResponderInput
    errors: [UnauthorizedError, BadRequestError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateAutoResponderInput {
    @httpLabel
    @required
    userId: Long

    @httpPayload
    @required
    body: UpdateAutoResponderRequestContent
}

/// Wire format: {auto_responder: {active, audience, content}}. HEY answers 422 for an
/// audience it does not know.
structure UpdateAutoResponderRequestContent {
    @required
    auto_responder: AutoResponderParams
}

structure AutoResponderParams {
    active: Boolean

    /// "screened_only" or "screened_and_new_contacts".
    audience: String

    /// The reply, as HTML.
    content: String
}

/// List the threads, contacts, domains and collections that notify the identity, by kind and
/// then newest first, and whether the Imbox does. Every page carries the Imbox.
@readonly
@http(method: "GET", uri: "/my/notification_bells.json")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListNotificationBells {
    input: PagedInput
    output: ListNotificationBellsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListNotificationBellsOutput {
    @required
    response: NotificationBellsResponse
}

structure NotificationBellsResponse {
    @required
    imbox: ImboxNotificationBell

    @required
    notification_bells: NotificationBellList
}

structure ImboxNotificationBell {
    /// Pass to EnableNotificationBell, DisableNotificationBell or ToggleNotificationBell.
    @required
    notifiable_sgid: String

    @required
    notifying: Boolean
}

list NotificationBellList {
    member: NotificationBell
}

structure NotificationBell {
    @required
    id: Long

    @required
    account_id: Long

    @required
    notifiable_type: String

    @required
    notifiable_id: Long

    /// Pass to EnableNotificationBell, DisableNotificationBell or ToggleNotificationBell.
    @required
    notifiable_sgid: String

    kind: String

    /// The thread's subject, the contact's or the box's name.
    name: String
}

/// Get push notifications for a thread, contact or box. Returns no content.
@idempotent
@http(method: "PUT", uri: "/my/notification_bells/{notifiableSgid}", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation EnableNotificationBell {
    input: NotificationBellInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Stop push notifications for a thread, contact or box. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/my/notification_bells/{notifiableSgid}", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DisableNotificationBell {
    input: NotificationBellInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Flip push notifications for a thread, contact or box. Returns no content.
@http(method: "POST", uri: "/my/notification_bells/{notifiableSgid}/toggle", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation ToggleNotificationBell {
    input: NotificationBellInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure NotificationBellInput {
    /// A notifiable_sgid from ListNotificationBells.
    @httpLabel
    @required
    notifiableSgid: String
}

/// List the senders whose mail HEY redelivers, newest first.
@readonly
@http(method: "GET", uri: "/my/inbound_redeliveries.json")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListInboundRedeliveries {
    input: PagedInput
    output: ListInboundRedeliveriesOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListInboundRedeliveriesOutput {
    @required
    response: InboundRedeliveriesResponse
}

structure InboundRedeliveriesResponse {
    @required
    inbound_redeliveries: InboundRedeliveryList
}

list InboundRedeliveryList {
    member: InboundRedelivery
}

structure InboundRedelivery {
    /// Pass to DeleteInboundRedelivery.
    @required
    id: Long

    created_at: DateTime

    user_id: Long

    recipient_id: Long

    /// Whose mail is redelivered.
    sender: Contact

    /// The contact of the caller's user the mail arrives for.
    user: Contact

    /// The contact of the caller's user it is redelivered to.
    recipient: Contact
}

/// Stop redelivering a sender's mail. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/my/inbound_redeliveries/{inboundRedeliveryId}", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteInboundRedelivery {
    input: DeleteInboundRedeliveryInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteInboundRedeliveryInput {
    @httpLabel
    @required
    inboundRedeliveryId: Long
}

/// List what an account recycles: the Feed, on every page; the contacts and domains with a
/// recycler, newest first; and, on the first page only, heavy senders HEY suggests recycling.
@readonly
@http(method: "GET", uri: "/my/accounts/{accountId}/recyclables.json")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListRecyclables {
    input: ListRecyclablesInput
    output: ListRecyclablesOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListRecyclablesInput {
    @httpLabel
    @required
    accountId: Long

    @httpQuery("page")
    page: String
}

structure ListRecyclablesOutput {
    @required
    response: RecyclablesResponse
}

structure RecyclablesResponse {
    @required
    feedbox: Recyclable

    @required
    recyclers: RecyclableList

    /// First page only.
    suggested_contacts: RecyclableList
}

list RecyclableList {
    member: Recyclable
}

structure Recyclable {
    /// Pass to UpdateRecycler or DeleteRecycler.
    @required
    recyclable_sgid: String

    /// "Box", "Contact" or "Domain".
    @required
    recyclable_type: String

    @required
    recyclable_id: Long

    name: String

    /// Contacts only.
    email_address: String

    /// Null when the recyclable is not recycled.
    @heyNullable
    period: RecyclerPeriod
}

/// Recycle a contact's or box's mail after a period. Returns no content.
@idempotent
@http(method: "PUT", uri: "/my/accounts/{accountId}/recyclables/{recyclableSgid}", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateRecycler {
    input: UpdateRecyclerInput
    errors: [UnauthorizedError, BadRequestError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateRecyclerInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    recyclableSgid: String

    @httpPayload
    @required
    body: UpdateRecyclerRequestContent
}

/// Wire format: {period: "30_days"}. HEY answers 422 for a period it does not know.
structure UpdateRecyclerRequestContent {
    /// 1_hour, 1_day, 30_days, 60_days, 90_days or 2_years.
    @required
    period: String
}

/// Stop recycling a contact's or box's mail. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/my/accounts/{accountId}/recyclables/{recyclableSgid}", code: 204)
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteRecycler {
    input: DeleteRecyclerInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteRecyclerInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    recyclableSgid: String
}

/// List the caller's contact groups in an account, by name. Each group carries the number of
/// its contacts; ListContactGroupContacts lists them.
@readonly
@http(method: "GET", uri: "/my/accounts/{accountId}/contact_groups.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListContactGroups {
    input: ListContactGroupsInput
    output: ListContactGroupsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListContactGroupsInput {
    @httpLabel
    @required
    accountId: Long

    @httpQuery("page")
    page: String
}

structure ListContactGroupsOutput {
    @required
    response: ContactGroupsResponse
}

structure ContactGroupsResponse {
    @required
    contact_groups: ContactGroupList
}

list ContactGroupList {
    member: ContactGroup
}

structure ContactGroup {
    @required
    id: Long

    @required
    name: String

    @required
    contacts_count: Integer
}

/// Get one of the caller's contact groups.
@readonly
@http(method: "GET", uri: "/my/accounts/{accountId}/contact_groups/{contactGroupId}")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation GetContactGroup {
    input: ContactGroupInput
    output: GetContactGroupOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ContactGroupInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    contactGroupId: Long
}

structure GetContactGroupOutput {
    @required
    response: ContactGroupResponse
}

/// List a contact group's contacts, in the order they were added.
@readonly
@http(method: "GET", uri: "/my/accounts/{accountId}/contact_groups/{contactGroupId}/contacts.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListContactGroupContacts {
    input: ListContactGroupContactsInput
    output: ListContactGroupContactsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListContactGroupContactsInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    contactGroupId: Long

    @httpQuery("page")
    page: String
}

structure ListContactGroupContactsOutput {
    @required
    response: ContactGroupContactsResponse
}

structure ContactGroupContactsResponse {
    @required
    contacts: ContactList
}

/// Add a contact group. Answers the group that was created. A group holds at most 1,000
/// contacts; HEY refuses more with a 422 and looks up none of them.
@http(method: "POST", uri: "/my/accounts/{accountId}/contact_groups.json", code: 201)
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation CreateContactGroup {
    input: CreateContactGroupInput
    output: CreateContactGroupOutput
    errors: [UnauthorizedError, BadRequestError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateContactGroupInput {
    @httpLabel
    @required
    accountId: Long

    @httpPayload
    @required
    body: ContactGroupRequestContent
}

/// Wire format: {contact_group: {name, contacts}}, contacts being email addresses.
structure ContactGroupRequestContent {
    @required
    contact_group: ContactGroupParams
}

structure ContactGroupParams {
    /// "New group" when a new group has none.
    name: String

    /// Email addresses. An update replaces the group's contacts with these.
    contacts: EmailAddressList
}

list EmailAddressList {
    member: String
}

structure CreateContactGroupOutput {
    @required
    response: ContactGroupResponse
}

structure ContactGroupResponse {
    @required
    contact_group: ContactGroup
}

/// Change a contact group. Only the fields sent change. A group holds at most 1,000 contacts;
/// HEY refuses more with a 422 and changes nothing. Returns no content.
@idempotent
@http(method: "PUT", uri: "/my/accounts/{accountId}/contact_groups/{contactGroupId}", code: 204)
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateContactGroup {
    input: UpdateContactGroupInput
    errors: [UnauthorizedError, BadRequestError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateContactGroupInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    contactGroupId: Long

    @httpPayload
    @required
    body: ContactGroupRequestContent
}

/// Delete a contact group. The group is gone for good; its contacts stay. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/my/accounts/{accountId}/contact_groups/{contactGroupId}", code: 204)
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteContactGroup {
    input: DeleteContactGroupInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteContactGroupInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    contactGroupId: Long
}

/// Get the name and name tag of a user in the caller's account, by the user's contact.
@readonly
@http(method: "GET", uri: "/contacts/{contactId}/user.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation GetContactUser {
    input: GetContactUserInput
    output: GetContactUserOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetContactUserInput {
    @httpLabel
    @required
    contactId: Long
}

structure GetContactUserOutput {
    @required
    response: ContactUserResponse
}

structure ContactUserResponse {
    @required
    contact: Contact

    @required
    name_tag: NameTag
}

structure NameTag {
    @required
    enabled: Boolean

    /// Editor HTML.
    content: String

    /// The most characters the content may have.
    limit: Integer
}

/// Change the name or name tag of a user in the caller's account. Returns no content.
/// HEY answers 422 when it blocks the name change, and then changes nothing.
@idempotent
@http(method: "PUT", uri: "/contacts/{contactId}/user", code: 204)
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateContactUser {
    input: UpdateContactUserInput
    errors: [UnauthorizedError, BadRequestError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateContactUserInput {
    @httpLabel
    @required
    contactId: Long

    @httpPayload
    @required
    body: UpdateContactUserRequestContent
}

/// Wire format: {user: {contact_attributes: {name}, name_tag_attributes: {enabled, content}}}.
structure UpdateContactUserRequestContent {
    @required
    user: ContactUserParams
}

structure ContactUserParams {
    contact_attributes: ContactUserNameParams
    name_tag_attributes: NameTagParams
}

structure ContactUserNameParams {
    name: String
}

structure NameTagParams {
    enabled: Boolean

    /// HTML.
    content: String
}

/// List the caller's threads shared with a public link in an account, newest first.
@readonly
@http(method: "GET", uri: "/my/accounts/{accountId}/publications.json")
@tags(["Publications"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListPublications {
    input: ListPublicationsInput
    output: ListPublicationsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListPublicationsInput {
    @httpLabel
    @required
    accountId: Long

    @httpQuery("page")
    page: String
}

structure ListPublicationsOutput {
    @required
    response: PublicationsResponse
}

structure PublicationsResponse {
    @required
    publications: PublicationList
}

list PublicationList {
    member: Publication
}

structure Publication {
    @required
    id: Long

    @required
    topic_id: Long

    subject: String

    /// The public link.
    @required
    url: String

    created_at: DateTime
}

/// Turn off a thread's public link. Publishing the thread again makes a new link, so
/// the old one is gone for good. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/my/accounts/{accountId}/publications/{publicationId}", code: 204)
@tags(["Publications"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeletePublication {
    input: DeletePublicationInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeletePublicationInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    publicationId: Long
}

// =============================================================================
// BOX OPERATIONS
// =============================================================================

/// List all boxes
@readonly
@http(method: "GET", uri: "/boxes.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(false)
operation ListBoxes {
    output: ListBoxesOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListBoxesOutput {
    @required
    boxes: BoxList
}

/// Get a specific box
@readonly
@http(method: "GET", uri: "/boxes/{boxId}")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Box")
operation GetBox {
    input: GetBoxInput
    output: GetBoxOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetBoxInput {
    @httpLabel
    @required
    boxId: Long

    @httpQuery("page")
    page: String
}

structure GetBoxOutput {
    @required
    box: BoxShowResponse
}

/// Get the Imbox
@readonly
@http(method: "GET", uri: "/imbox.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Imbox", paths: ["/"])
operation GetImbox {
    input: GetNamedBoxInput
    output: GetNamedBoxOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetNamedBoxInput {
    @httpQuery("page")
    page: String
}

structure GetNamedBoxOutput {
    @required
    box: BoxShowResponse
}

/// Get the Imbox's Previously Seen postings
@readonly
@http(method: "GET", uri: "/imbox/seen.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "ImboxSeen")
operation GetImboxSeen {
    input: GetNamedBoxInput
    output: GetImboxSeenOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetImboxSeenOutput {
    @required
    box: BoxShowResponse
}

/// Get The Feed
@readonly
@http(method: "GET", uri: "/feedbox.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Feedbox")
operation GetFeedbox {
    input: GetNamedBoxInput
    output: GetFeedboxOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetFeedboxOutput {
    @required
    box: BoxShowResponse
}

/// Get the Paper Trail
@readonly
@http(method: "GET", uri: "/paper_trail.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Trailbox")
operation GetTrailbox {
    input: GetNamedBoxInput
    output: GetTrailboxOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetTrailboxOutput {
    @required
    box: BoxShowResponse
}

/// Get the Set Aside box
@readonly
@http(method: "GET", uri: "/set_aside.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Asidebox")
operation GetAsidebox {
    input: GetNamedBoxInput
    output: GetAsideboxOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetAsideboxOutput {
    @required
    box: BoxShowResponse
}

/// Get the Reply Later box
@readonly
@http(method: "GET", uri: "/reply_later.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Laterbox")
operation GetLaterbox {
    input: GetNamedBoxInput
    output: GetLaterboxOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetLaterboxOutput {
    @required
    box: BoxShowResponse
}

/// Get the Bubble Up box
@readonly
@http(method: "GET", uri: "/bubble_up.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Bubblebox")
operation GetBubblebox {
    input: GetNamedBoxInput
    output: GetBubbleboxOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetBubbleboxOutput {
    @required
    box: BoxShowResponse
}

// =============================================================================
// TOPIC OPERATIONS
// =============================================================================

/// Get a topic
@readonly
@http(method: "GET", uri: "/topics/{topicId}")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Topic")
operation GetTopic {
    input: GetTopicInput
    output: GetTopicOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetTopicInput {
    @httpLabel
    @required
    topicId: Long
}

structure GetTopicOutput {
    @required
    topic: Topic
}

/// Whether the caller's bell is on for a thread. A thread the caller isn't on, such as one in
/// an account's catch-all net, is not found.
@readonly
@http(method: "GET", uri: "/topics/{topicId}/notification_bell")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetTopicNotificationBell {
    input: TopicNotificationBellInput
    output: GetTopicNotificationBellOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetTopicNotificationBellOutput {
    /// True while the caller gets a push notification for each new message on the thread.
    @required
    notifying: Boolean
}

/// Get a push notification for each new message on a thread. Turning on a bell that is
/// already on changes nothing. Returns no content.
@idempotent
@http(method: "POST", uri: "/topics/{topicId}/notification_bell", code: 204)
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation EnableTopicNotificationBell {
    input: TopicNotificationBellInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Stop push notifications for a thread. Turning off a bell that is already off changes
/// nothing. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/topics/{topicId}/notification_bell", code: 204)
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DisableTopicNotificationBell {
    input: TopicNotificationBellInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure TopicNotificationBellInput {
    @httpLabel
    @required
    topicId: Long
}

/// Rename a topic. HEY normalizes a blank name to "No subject" and truncates
/// names to 1024 characters. Returns no content; read the topic to see the saved name.
///
/// A topic merged into another is not renamed: HEY answers with a 303 to the topic it was
/// merged into, whose page would read as a success, so this follows no redirect and the 3xx
/// is an error carrying its status.
@idempotent
@http(method: "PATCH", uri: "/topics/{topicId}", code: 204)
@tags(["Topics"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation RenameTopic {
    input: RenameTopicInput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure RenameTopicInput {
    @httpLabel
    @required
    topicId: Long

    @httpPayload
    @required
    body: RenameTopicRequestContent
}

/// Wire format: {topic: {name}}. Name is required, including when it is empty.
structure RenameTopicRequestContent {
    @required
    topic: TopicNamePayload
}

structure TopicNamePayload {
    @required
    name: String
}

/// Get entries for a topic
@readonly
@http(method: "GET", uri: "/topics/{topicId}/entries")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
operation GetTopicEntries {
    input: GetTopicEntriesInput
    output: GetTopicEntriesOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetTopicEntriesInput {
    @httpLabel
    @required
    topicId: Long

    @httpQuery("page")
    page: String
}

structure GetTopicEntriesOutput {
    @required
    entries: EntryList
}

/// Who a note on a topic would reach, as HEY's composer shows it before posting:
/// nothing is written. The same answer CreateTopicComment gives with the note.
@readonly
@http(method: "GET", uri: "/topics/{topicId}/comments/new.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation GetTopicCommentAudience {
    input: GetTopicInput
    output: GetTopicCommentAudienceOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetTopicCommentAudienceOutput {
    @required
    audience: TopicCommentAudience
}

/// Who a note on a topic reaches.
structure TopicCommentAudience {
    /// The other users with access to the thread, who see the note. Empty when the
    /// note is a private note for its author alone. Never includes the author.
    visible_to: ContactList

    /// True on a collection's own thread, where the note is seen only on the collection.
    collection_only: Boolean
}

/// Add a note to a topic: a comment entry everyone with access to the thread sees,
/// and which HEY never emails to anyone. On a thread no one else can reach it is a
/// note to self. Answers the note as an entry of kind "comment", with its id,
/// topic_id and content, and who it reaches (visible_to, collection_only), as
/// GetTopicCommentAudience answers before posting.
///
/// The content is HTML, as HEY's composer writes it, so escape plain text before
/// sending it. Blank content answers 422.
@http(method: "POST", uri: "/topics/{topicId}/comments.json", code: 201)
@tags(["Topics"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation CreateTopicComment {
    input: CreateTopicCommentInput
    output: CreateTopicCommentOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateTopicCommentInput {
    @httpLabel
    @required
    topicId: Long

    @httpPayload
    @required
    body: CreateTopicCommentRequestContent
}

/// Wire format: {comment: {content: "<div>…</div>"}}
structure CreateTopicCommentRequestContent {
    @required
    comment: TopicCommentPayload
}

structure TopicCommentPayload {
    @required
    content: String
}

structure CreateTopicCommentOutput {
    @required
    entry: Entry
}

/// Get sent topics
@readonly
@http(method: "GET", uri: "/topics/sent.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "SentTopics")
operation GetSentTopics {
    input: PagedInput
    output: GetSentTopicsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure PagedInput {
    @httpQuery("page")
    page: String
}

structure GetSentTopicsOutput {
    @required
    response: TopicListResponse
}

/// Get spam topics
@readonly
@http(method: "GET", uri: "/topics/spam.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "SpamTopics")
operation GetSpamTopics {
    input: PagedInput
    output: GetSpamTopicsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetSpamTopicsOutput {
    @required
    response: TopicListResponse
}

/// Get Screened Out: the threads of the senders you screened out, newest first.
@readonly
@http(method: "GET", uri: "/contacts/denied.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "ScreenedOutTopics")
operation GetScreenedOutTopics {
    input: PagedInput
    output: GetScreenedOutTopicsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetScreenedOutTopicsOutput {
    @required
    response: TopicListResponse
}

/// Erase Screened Out: delete every thread from the senders you screened out. HEY deletes them
/// in the background, so they can take a little while to go.
@idempotent
@http(method: "DELETE", uri: "/contacts/denied.json", code: 204)
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation EraseScreenedOut {
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// Get trash topics
@readonly
@http(method: "GET", uri: "/topics/trash.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "TrashTopics")
operation GetTrashTopics {
    input: PagedInput
    output: GetTrashTopicsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetTrashTopicsOutput {
    @required
    response: TopicListResponse
}

/// Get all topics (everything view)
@readonly
@http(method: "GET", uri: "/topics/everything.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "EverythingTopics")
operation GetEverythingTopics {
    input: PagedInput
    output: GetEverythingTopicsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetEverythingTopicsOutput {
    @required
    response: TopicListResponse
}

/// Get the Catch-all: threads sent to addresses on your own domain that nobody has
/// (Topics::NettingsController#index). Only an account owner with Catch-all turned on can
/// read it; anyone else is refused with a 403. Pages run newest first by the cursor in `next`,
/// passed back as `after`.
@readonly
@http(method: "GET", uri: "/topics/nettings.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "TopicNettings")
operation GetTopicNettings {
    input: GetTopicNettingsInput
    output: GetTopicNettingsOutput
    errors: [UnauthorizedError, ForbiddenError, InternalServerError, ServiceUnavailableError]
}

structure GetTopicNettingsInput {
    /// The `next` cursor of the page before, to read the page after it.
    @httpQuery("after")
    after: String
}

structure GetTopicNettingsOutput {
    @required
    response: TopicNettingsResponse
}

/// TopicNettingsResponse — one page of the Catch-all
structure TopicNettingsResponse {
    @required
    nettings: NettingList

    /// The cursor for the next page, or null on the last one.
    @heyNullable
    next: String
}

/// Get whether an account's Catch-all is on (Accounts::CatchallsController#show). Only the
/// account's owner can read it, and only on an account that can have one (on its own domain)
/// or that still has one on; anyone else is refused with a 403.
@readonly
@http(method: "GET", uri: "/accounts/{accountId}/catchall.json")
@tags(["Accounts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
@heyResourceRoute(kind: "Catchall")
operation GetCatchall {
    input: CatchallInput
    output: CatchallOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Flip an account's Catch-all, exactly as HEY web's toggle does, answering its state after
/// (Accounts::CatchallsController#update). Owner-only, and turning it on needs an account on its
/// own domain; both are refused with a 403. Turning it off hides what it caught until it is
/// turned back on; HEY deletes caught mail 90 days on.
@http(method: "PATCH", uri: "/accounts/{accountId}/catchall.json")
@tags(["Accounts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation ToggleCatchall {
    input: CatchallInput
    output: CatchallOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure CatchallInput {
    @httpLabel
    @required
    accountId: Long
}

structure CatchallOutput {
    @httpPayload
    @required
    setting: CatchallSetting
}

/// CatchallSetting — whether an account's Catch-all is on
structure CatchallSetting {
    @required
    account_id: Long

    @required
    enabled: Boolean
}

list NettingList {
    member: Netting
}

/// Netting — a thread the Catch-all caught, by its latest message
structure Netting {
    @required
    account_id: Long

    @required
    topic: NettingTopic

    @required
    entry: NettingEntry

    sender: Contact

    /// The address on your domain the message was sent to.
    recipient: String
}

/// NettingTopic — the caught thread
structure NettingTopic {
    @required
    id: Long

    name: String
    active_at: DateTime
    updated_at: DateTime
}

/// NettingEntry — the caught thread's latest message
structure NettingEntry {
    @required
    id: Long

    created_at: DateTime
    subject: String
    summary: String
}

// =============================================================================
// MESSAGE OPERATIONS
// =============================================================================

/// Get a message
@readonly
@http(method: "GET", uri: "/messages/{messageId}")
@tags(["Messages"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Message")
operation GetMessage {
    input: GetMessageInput
    output: GetMessageOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetMessageInput {
    @httpLabel
    @required
    messageId: Long
}

structure GetMessageOutput {
    @required
    message: Message
}

/// A message as it was emailed: its whole RFC 822 source, headers and every MIME part, as
/// the web app's "View original" downloads it. A message that was never emailed, such as a
/// sign-up welcome, has no original and is a 404. Each SDK writes the source to a destination
/// as it arrives rather than holding it.
@readonly
@http(method: "GET", uri: "/messages/{messageId}/original")
@tags(["Messages"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation DownloadMessageOriginal {
    input: DownloadMessageOriginalInput
    output: DownloadMessageOriginalOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DownloadMessageOriginalInput {
    @httpLabel
    @required
    messageId: Long
}

structure DownloadMessageOriginalOutput {
    @httpPayload
    @required
    original: MessageOriginal
}

/// An email's RFC 822 source.
@mediaType("message/rfc822")
blob MessageOriginal

/// The files attached to a message, in the order they appear in its content, each with its
/// number: the attachment GetMessageAttachment and GetMessageAttachmentPage take. Numbers
/// count from 1, and a file that appears twice takes two. They can have gaps: a file since
/// purged, or one the message doesn't hold, keeps its number and is left out of the list, so
/// read each item's attachment, never its index. A received or sent message's numbers don't
/// change; a draft's do as it's edited, each naming the file in that place now. A message whose sender the caller hasn't screened in, or one in Spam, is
/// forbidden ({"error": "not_screened_in"} or {"error": "spam"}).
@readonly
@http(method: "GET", uri: "/messages/{messageId}/attachments")
@tags(["Messages"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation ListMessageAttachments {
    input: ListMessageAttachmentsInput
    output: ListMessageAttachmentsOutput
    errors: [UnauthorizedError, MessageAttachmentForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// HEY won't serve a message's files: 403 {"error": "not_screened_in"} when the caller hasn't
/// screened its sender in, {"error": "spam"} when it's in Spam. Any other 403 has no error.
@error("client")
@httpError(403)
structure MessageAttachmentForbiddenError {
    error: String
}

/// A file HEY can't read or render: 422 {"error": "password_protected"}, "unreadable",
/// "too_large", or, for a page, "unsupported".
@error("client")
@httpError(422)
structure MessageAttachmentUnreadableError {
    @required
    error: String
}

structure ListMessageAttachmentsInput {
    @httpLabel
    @required
    messageId: Long
}

structure ListMessageAttachmentsOutput {
    @required
    attachments: MessageAttachmentList
}

list MessageAttachmentList {
    member: MessageAttachment
}

/// One file attached to a message, as ListMessageAttachments lists it.
structure MessageAttachment {
    /// The file's number in the message, counting from 1. Not its index in the list, which
    /// leaves out files that can't be served.
    @required
    attachment: Integer

    /// The file's name, as its sender gave it.
    @required
    filename: String

    @required
    content_type: String

    @required
    byte_size: Long
}

/// A file attached to a message: what it is, how many pages it has, and, for plain text and
/// CSV, its text. attachment is the file's number, as ListMessageAttachments gives it; a
/// number it doesn't list is not found. A message whose sender the caller hasn't screened in, or one in Spam, is forbidden
/// ({"error": "not_screened_in"} or {"error": "spam"}). A file HEY
/// can't read answers 422 with {"error": ...}: "password_protected", "unreadable" or
/// "too_large". A PDF's pages are counted by the renderer, which answers 503 with
/// Retry-After while it's busy; that is retried.
@readonly
@http(method: "GET", uri: "/messages/{messageId}/attachments/{attachment}")
@tags(["Messages"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation GetMessageAttachment {
    input: GetMessageAttachmentInput
    output: GetMessageAttachmentOutput
    errors: [UnauthorizedError, MessageAttachmentForbiddenError, NotFoundError, MessageAttachmentUnreadableError, InternalServerError, ServiceUnavailableError]
}

structure GetMessageAttachmentInput {
    @httpLabel
    @required
    messageId: Long

    /// The file's number in the message, as ListMessageAttachments gives it.
    @httpLabel
    @required
    attachment: Integer
}

structure GetMessageAttachmentOutput {
    /// The file's name, as its sender gave it.
    @required
    filename: String

    @required
    content_type: String

    @required
    byte_size: Long

    /// How many pages GetMessageAttachmentPage can render: a PDF's page count, 1 for an
    /// image, null for any other kind of file. HEY always sends it.
    @heyNullable
    page_count: Integer

    /// The file's text, for text/plain and text/csv only: the first 256 KB as UTF-8, with
    /// invalid bytes replaced.
    text: String

    /// True when text stops short of the whole file.
    text_truncated: Boolean
}

/// One page of a message's attachment, rendered as a JPEG no larger than 1568 pixels on its
/// long edge: a PDF's page, or an image (page 1 only). attachment is the file's number, as
/// GetMessageAttachment takes it. page counts from 1 and must be no more than the
/// attachment's page count; one past it is not found. A file HEY can't render answers 422
/// with {"error": ...}: "password_protected", "unreadable", "unsupported" (not a PDF or an
/// image) or "too_large". Rendering is limited per caller (429) and answers 503 with
/// Retry-After while the renderer is busy; both are retried. Screening and Spam refuse it as
/// GetMessageAttachment does.
@readonly
@http(method: "GET", uri: "/messages/{messageId}/attachments/{attachment}/pages/{page}")
@tags(["Messages"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation GetMessageAttachmentPage {
    input: GetMessageAttachmentPageInput
    output: GetMessageAttachmentPageOutput
    errors: [UnauthorizedError, MessageAttachmentForbiddenError, NotFoundError, MessageAttachmentUnreadableError, InternalServerError, ServiceUnavailableError]
}

structure GetMessageAttachmentPageInput {
    @httpLabel
    @required
    messageId: Long

    /// The file's number in the message, as ListMessageAttachments gives it.
    @httpLabel
    @required
    attachment: Integer

    /// The page to render, counting from 1.
    @httpLabel
    @required
    page: Integer
}

structure GetMessageAttachmentPageOutput {
    @required
    page: Integer

    @required
    page_count: Integer

    /// The image's media type: image/jpeg.
    @required
    content_type: String

    /// The page image, base64-encoded (standard alphabet, padded). A string rather than a
    /// binary body, since every SDK reads an operation's 2xx as JSON or a download.
    @required
    image: String
}

/// Create a new message (start a new topic).
/// The acting sender ID must be included; the Go SDK resolves this automatically.
/// Every message is created drafted on HEY's side; without entry.status the server
/// delivers it and answers the sent message, while entry.status "drafted" leaves it as a
/// draft and answers 204 with no body: the draft's id is in the Location header, which
/// names /messages/{entry_id}. The Go, Rust, Kotlin and Swift draft conveniences read it
/// from there; a direct caller reads that header rather than a body. A success whose body
/// is empty or does not decode — that 204, or a delivery whose answer is unreadable — is an
/// empty result, not an error (heyLenientSuccess). A scheduled send is a draft with a
/// schedule, so it takes entry.status "drafted" beside the scheduling fields (without it HEY
/// delivers the message now), and is answered as one: 204 and its Location. A message addressed to HEY World alone,
/// by an author HEY lets publish, is published rather than mailed, and HEY answers with a
/// 303 to the post (/world/posts/{token}): that redirect is the send. Addressing HEY World
/// takes a session-equivalent token: under a scoped one HEY refuses the request with an
/// insufficient_scope error before it writes anything. An author HEY does not let publish
/// gets an ordinary delivery.
///
/// Any other redirect sent nothing. HEY enters every new message as a draft before it
/// delivers it, and one it then keeps unsent (addressed to no one it could deliver to, the
/// account at its sending limit, or a delivery it could not queue) is answered with a 303 to
/// the draft's editor: the draft stays in Drafts. Reading the page it points to would report
/// that as a success, so this follows no redirect: a 3xx is an error carrying its status,
/// World's 303 included. The hand-written send conveniences tell the World post from the
/// rest. A forward is a new message too: HEY's forward form posts to the same action, so a
/// forward sent here is answered as any other new message is.
@http(method: "POST", uri: "/messages.json")
@tags(["Messages"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(true)
@heyDraftWhen([
    { pointer: "/entry/status", equals: "drafted" }
    { pointer: "/entry/scheduled_delivery", notEquals: "true" }
])
@heyUntrustedContent(false)
@heyLenientSuccess
operation CreateMessage {
    input: CreateMessageInput
    output: CreateMessageOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateMessageOutput {
    @required
    message: SentMessage
}

/// SentMessage — what HEY answers for a message, a reply or a draft it has just
/// delivered (entries/_sent.jbuilder). Every member is optional: a HEY that predates
/// the ids answers {} — or only the undo members, while the delivery is delayed.
structure SentMessage {
    /// The entry that went out. A reply that breaks out into a thread of its own on a
    /// Domains account is a new entry.
    id: Long

    /// The thread the entry is on — for a reply that broke out, the new thread rather
    /// than the one replied to.
    topic_id: Long

    /// The subject the message went out with.
    subject: String

    /// True while Undo Send holds the delivery back. The entry and its thread already
    /// exist, visible to the sender.
    delayed: Boolean

    /// "Message sent", present only while delayed.
    notice: String

    /// Where to POST to call the message back (UndoTopicSend), present only while delayed,
    /// and only for a token that can follow it: a scoped token is offered Undo Send when it
    /// holds write, approved since HEY widened write to cover it.
    undo_action: String

    /// Seconds the undo notice stays up, present beside undo_action.
    undo_timeout: Integer
}

structure CreateMessageInput {
    @httpPayload
    @required
    body: CreateMessageRequestContent
}

/// Wire format: {acting_sender_id, message: {subject, content}, entry: {addressed: {directly: "..."}, scheduled_bubble_up, scheduled_bubble_up_on}}
structure CreateMessageRequestContent {
    @required
    acting_sender_id: Long

    @required
    message: MessagePayload

    entry: MessageEntryPayload
}

structure MessagePayload {
    @required
    subject: String

    @required
    content: String
}

/// Revise a message entry (MessagesController#update). With entry.status "drafted" the
/// entry is saved as a draft (204 + Location, like CreateMessage, and no body); without
/// it a draft is delivered through the undo-delay window and HEY answers the sent
/// message; a success whose body is empty or does not decode is an empty result, not an
/// error (heyLenientSuccess). A draft addressed to HEY World alone is published rather
/// than mailed, and HEY answers with a 303 to the post (/world/posts/{token}): that
/// redirect is the send. A trashed draft that was never sent is restored first.
///
/// Any other redirect saved or sent nothing: HEY redirects an entry it will not revise (a
/// message sent and since trashed) to where it was, and a draft it kept unsent (addressed to
/// no one it could deliver to, the account at its sending limit, or a delivery it could not
/// queue) to its editor. Reading the page it points to would report that as a success, so
/// this follows no redirect: a 3xx is an error carrying its status, World's 303 included.
/// The hand-written SendDraft and UpdateDraft conveniences tell the World post from the rest.
/// The revision is not a patch: subject, content and any scheduled delivery are rewritten
/// from this request (an omitted scheduled delivery clears one), while recipients are
/// replaced only when entry.addressed is present.
///
/// Not naturally idempotent despite the PUT: without the drafted status this request
/// *delivers*, so a transparent retry after an ambiguous first attempt could send the
/// message again. The client must not retry it.
@http(method: "PUT", uri: "/messages/{messageId}")
@tags(["Messages"])
@heyIdempotent(natural: false)
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(true)
@heyDraftWhen([
    { pointer: "/entry/status", equals: "drafted" }
    { pointer: "/entry/scheduled_delivery", notEquals: "true" }
])
@heyUntrustedContent(false)
@heyLenientSuccess
operation UpdateMessage {
    input: UpdateMessageInput
    output: UpdateMessageOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateMessageOutput {
    @required
    message: SentMessage
}

structure UpdateMessageInput {
    @httpLabel
    @required
    messageId: Long

    @httpPayload
    @required
    body: CreateMessageRequestContent
}

/// Trash one message (MessagesController#destroy), identified by its entry id from
/// GetMessage or GetTopicEntries, not a topic or box item id. Other active messages
/// stay in the thread. The thread goes to the trash too when the message is its only
/// entry, or when the thread is active and this was its last active message; a thread
/// in Spam with other messages stays in Spam. On a shared thread the message is trashed
/// for everyone with access, not just the caller: its status is the message's own, not
/// each person's. This does not recall mail already delivered to recipients.
///
/// Destructive: trashing a message Undo Send still holds cancels the send, and no
/// restore gives it back. When the hold ends HEY delivers the message only if it is
/// still a draft, so a trashed one goes to no one and its pending send is dropped.
/// RestoreEntry brings it back as an unsent draft, dropping the pending send first if
/// the hold has not ended; only a new send delivers it. When this also trashed the
/// thread (a held new message is its thread's only entry), restore the message with
/// RestoreEntry before the thread with RestoreTopic: RestoreTopic does not drop the
/// pending send, so called first, inside the hold, it puts the message back as a draft
/// that HEY then sends.
///
/// HEY answers JSON requests with 204 and no body. RestoreEntry brings the message
/// back when its thread remains active; RestoreTopic restores a trashed thread.
/// Unlike DeleteDraft, this accepts sent and received messages as well as drafts.
@idempotent
@http(method: "DELETE", uri: "/messages/{messageId}", code: 204)
@tags(["Messages"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteMessage {
    input: DeleteMessageInput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteMessageInput {
    @httpLabel
    @required
    messageId: Long
}

/// A draft's editable state: content, recipients and scheduled delivery as the
/// composer would load them (GET /messages/{id}/edit).
@readonly
@http(method: "GET", uri: "/messages/{messageId}/edit.json")
@tags(["Messages"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Draft")
operation GetMessageEdit {
    input: GetMessageEditInput
    output: GetMessageEditOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetMessageEditInput {
    @httpLabel
    @required
    messageId: Long
}

structure GetMessageEditOutput {
    @required
    message: MessageEditState
}

/// MessageEditState — a saved draft as the editor sees it. The same compose fields as
/// MessageDraft, plus the identity and scheduling a saved entry carries.
structure MessageEditState {
    @required
    id: Long

    created_at: DateTime
    updated_at: DateTime
    url: String
    creator: Contact
    sender: Contact
    is_reply: Boolean
    subject: String
    content: String
    addressed: Addressed
    show_addressed_selector: Boolean
    scheduled_delivery_at: DateTime
    posting: MessagePostingContext
    addressed_sender: AddressedSender
    topic_id: Long
    replied_entry_id: Long
}

// =============================================================================
// ATTACHMENT OPERATIONS
// =============================================================================

/// Create an Active Storage direct upload for an outgoing attachment.
/// The returned URL is self-authenticating and accepts the raw file bytes via PUT.
@http(method: "POST", uri: "/rails/active_storage/direct_uploads.json")
@tags(["Attachments"])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateDirectUpload {
    input: CreateDirectUploadInput
    output: CreateDirectUploadOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateDirectUploadInput {
    @httpPayload
    @required
    body: CreateDirectUploadRequestContent
}

structure CreateDirectUploadRequestContent {
    @required
    blob: DirectUploadBlob
}

structure DirectUploadBlob {
    @required
    filename: String

    @required
    byte_size: Long

    @required
    checksum: String

    @required
    content_type: String
}

map DirectUploadHeaders {
    key: String
    value: String
}

structure DirectUploadTarget {
    @required
    url: String

    headers: DirectUploadHeaders
}

structure DirectUpload {
    @required
    signed_id: String

    @required
    attachable_sgid: String

    @required
    direct_upload: DirectUploadTarget
}

structure CreateDirectUploadOutput {
    @httpPayload
    @required
    upload: DirectUpload
}

structure MessageEntryPayload {
    addressed: MessageAddressed

    /// "drafted" saves the entry as a draft instead of delivering it. Any other value
    /// (or omitting it) delivers through the undo-delay window.
    status: String

    /// "true" schedules delivery for the date and hour below; the entry stays drafted
    /// with a scheduled_delivery_at until then. On an update, omitting it clears an
    /// existing scheduled delivery.
    scheduled_delivery: String

    /// The delivery date: YYYY-MM-DD, "today" or "tomorrow", read in UTC, as HEY's
    /// API reads every JSON request's times.
    scheduled_delivery_at_date: String

    /// The delivery hour, "0" through "23", in UTC like the date — a string so that
    /// midnight survives omitempty. HEY schedules to the hour.
    scheduled_delivery_at_hour: String

    /// On a reply, "true" moves the sender's own posting of the thread to the Imbox once
    /// the reply is delivered: HEY's "Send & Mark Done" for a thread in Reply Later or
    /// Set Aside. "true" is the only value HEY reads; omit it otherwise.
    mark_done: String

    /// On a reply, "true" cancels the bubble up on the sender's own posting of the thread
    /// once the reply is delivered: HEY's "Send & Pop" for a bubbled-up thread. "true" is
    /// the only value HEY reads; omit it otherwise.
    pop: String

    /// "true" bubbles the thread up on scheduled_bubble_up_on unless someone replies by
    /// then: HEY's "Send & Bubble Up if no reply", on a reply or a new message. "true" is
    /// the only value HEY reads; omit it otherwise.
    scheduled_bubble_up: String

    /// The day to bubble the thread up if no reply has come: YYYY-MM-DD, "today" or
    /// "tomorrow". HEY reads it only with scheduled_bubble_up and ignores a date it can't
    /// parse.
    scheduled_bubble_up_on: String
}

/// Recipients per kind, each a list of email addresses.
/// haystack applies Array() to each kind, so a JSON array is the correct wire format
/// (a bare string would be treated as a single address, not split on commas).
structure MessageAddressed {
    directly: EmailAddressList
    copied: EmailAddressList
    blindcopied: EmailAddressList
}

list EmailAddressList {
    member: String
}

// =============================================================================
// ENTRY OPERATIONS
// =============================================================================

/// List draft messages
@readonly
@http(method: "GET", uri: "/entries/drafts.json")
@tags(["Entries"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Drafts")
operation ListDrafts {
    input: PagedInput
    output: ListDraftsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListDraftsOutput {
    @required
    drafts: DraftMessageList
}

/// Trash a draft (Entries::DraftsController#destroy). The id is the draft's entry id,
/// as ListDrafts reports it.
@idempotent
@http(method: "DELETE", uri: "/entries/drafts/{entryId}")
@tags(["Entries"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteDraft {
    input: DeleteDraftInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteDraftInput {
    @httpLabel
    @required
    entryId: Long
}

/// Trash all unsent drafts (Entries::DraftsController#destroy with id="all").
/// Trashed drafts can be restored.
@idempotent
@http(method: "DELETE", uri: "/entries/drafts/all.json")
@tags(["Entries"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteAllDrafts {
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// Reply to an entry. A delivered reply answers the sent message; one saved as a draft
/// (entry.status "drafted") answers 204 with no body: the draft's id is in the Location
/// header, which names /messages/{entry_id}. The Go, Rust, Kotlin and Swift reply-draft
/// conveniences read it from there; a direct caller reads that header rather than a body.
/// A success whose body is empty or does not decode is an empty result, not an error
/// (heyLenientSuccess). A scheduled reply is a draft with a schedule, so it takes
/// entry.status "drafted" beside the scheduling fields (without it HEY delivers the reply
/// now), and is answered as one.
///
/// Every redirect sent nothing: HEY's answer to a reply never names a HEY World post. HEY enters the
/// reply as a draft before it delivers it, and one it then keeps unsent (addressed to no one
/// it could deliver to, the account at its sending limit, or a delivery it could not queue)
/// is answered with a 303 to the thread with the draft expanded, or to the draft's editor:
/// the draft stays in Drafts. Reading the page it points to would report that as a success,
/// so this follows no redirect: a 3xx is an error carrying its status.
@http(method: "POST", uri: "/entries/{entryId}/replies.json")
@tags(["Entries"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(true)
@heyDraftWhen([
    { pointer: "/entry/status", equals: "drafted" }
    { pointer: "/entry/scheduled_delivery", notEquals: "true" }
])
@heyUntrustedContent(false)
@heyLenientSuccess
operation CreateReply {
    input: CreateReplyInput
    output: CreateReplyOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateReplyOutput {
    @required
    message: SentMessage
}

/// Get a prefilled reply to an entry: the quoted body and, in addressed, the
/// participating contacts a reply goes to as HEY computes them — the sender moved onto
/// the To line and the acting user's own addresses, aliases and catch-alls excluded.
@readonly
@http(method: "GET", uri: "/entries/{entryId}/replies/new.json")
@tags(["Entries"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation NewEntryReply {
    input: EntryStatusInput
    output: NewEntryReplyOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure NewEntryReplyOutput {
    @required
    reply: MessageDraft
}

structure CreateReplyInput {
    @httpLabel
    @required
    entryId: Long

    @httpPayload
    @required
    body: CreateReplyRequestContent
}

/// Wire format: {acting_sender_id, message: {subject, content}, entry: {addressed: {directly: [...]}, mark_done, pop, scheduled_bubble_up, scheduled_bubble_up_on}}
/// entry.addressed is optional on the wire but a reply posted without it is saved as a
/// draft rather than delivered — HEY does not reply-all for the caller. Resolve the
/// thread's recipients first and always send them.
structure CreateReplyRequestContent {
    @required
    acting_sender_id: Long

    @required
    message: ReplyMessagePayload

    entry: MessageEntryPayload
}

/// HEY does not derive a subject for a reply: a reply draft saved without message.subject
/// reads "No subject" in Drafts. NewEntryReply hands back the prefilled subject ("Re: …") —
/// send it here. Content is the caller's reply body alone: the server appends the quoted
/// original at delivery (auto_quoting defaults on), so the prefill's quoted content must
/// not be echoed back.
structure ReplyMessagePayload {
    subject: String

    @required
    content: String
}

// =============================================================================
// CONTACT OPERATIONS
// =============================================================================

/// List contacts
@readonly
@http(method: "GET", uri: "/contacts.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
operation ListContacts {
    input: ListContactsInput
    output: ListContactsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListContactsInput {
    @httpQuery("page")
    page: String

    @httpQuery("q")
    q: String
}

structure ListContactsOutput {
    @required
    contacts: ContactList
}

/// Get a contact, with a page of the threads they are on
@readonly
@http(method: "GET", uri: "/contacts/{contactId}")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Contact")
operation GetContact {
    input: GetContactInput
    output: GetContactOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetContactInput {
    @httpLabel
    @required
    contactId: Long

    @httpQuery("page")
    page: String
}

/// ContactDetail — extended contact with additional show fields
structure ContactDetail {
    @required
    id: Long
    account_id: Long
    updated_at: DateTime
    name: String
    @heySensitive(category: "pii")
    email_address: String
    avatar_url: String
    initials: String
    avatar_background_color: String
    contactable_type: String
    name_tag: String
    /// Where to edit the contact in HEY, present only when the caller may edit it.
    edit_app_url: String
    clearance: Clearance
    aliases: ContactList
    domain: Domain

    /// The heading HEY gives the thread list, e.g. "All threads with GitHub"
    entries_title: String

    /// One page of the threads this contact is on, newest first
    postings: PostingList
}

structure GetContactOutput {
    @required
    contact: ContactDetail
}

/// The recipients HEY suggests in a composer's To, Cc and Bcc fields: the
/// contacts the identity recently addressed, then every other contact by name,
/// then "Everyone at …" for each active account with a domain, then the
/// identity's contact groups. Order is HEY's and is meaningful.
///
/// Each row is a bare array of strings, `[value, label]` or
/// `[value, label, detail]`: `value` is one address for a contact, or the
/// comma-joined addresses of an account's people or a group's members; `label`
/// is the name to show (the address itself when there is no name); `detail` is
/// "@domain" for an account and "Contact group with N people" for a group.
/// An account with nobody but the identity on it (unless `include_self` is
/// true) and a group with no members still get a row, with an empty `value`.
@readonly
@http(method: "GET", uri: "/autocompletable/contacts/addressable.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation ListAddressableContacts {
    input: ListAddressableContactsInput
    output: ListAddressableContactsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListAddressableContactsInput {
    /// true includes the identity's own addresses, as the web composer asks.
    /// Anything else leaves them out, except an address of its own the
    /// identity recently wrote to, which the recent contacts still carry.
    @httpQuery("include_self")
    include_self: Boolean
}

structure ListAddressableContactsOutput {
    @required
    recipients: AddressableContactRowList
}

/// One suggestion: `[value, label]` or `[value, label, detail]`.
list AddressableContactRow {
    member: String
}

list AddressableContactRowList {
    member: AddressableContactRow
}

/// Add a contact. Answers the contact that was created.
@http(method: "POST", uri: "/contacts.json", code: 201)
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation CreateContact {
    input: CreateContactInput
    output: ContactWriteOutput
    errors: [UnauthorizedError, ConflictError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateContactInput {
    @httpPayload
    @required
    body: CreateContactRequestContent
}

/// Edit a contact. HEY rewrites the whole contact, so send every field: a name,
/// address or alias left out is cleared. Answers the contact, which is not always
/// the one addressed — promoting an alias makes the alias primary.
@idempotent
@http(method: "PATCH", uri: "/contacts/{contactId}")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation UpdateContact {
    input: UpdateContactInput
    output: ContactWriteOutput
    errors: [UnauthorizedError, NotFoundError, ConflictError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateContactInput {
    @httpLabel
    @required
    contactId: Long

    @httpPayload
    @required
    body: ContactRequestContent
}

/// Hide a contact. Nothing is deleted — RevealContact brings them back.
@idempotent
@http(method: "DELETE", uri: "/contacts/{contactId}")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation HideContact {
    input: ContactActionInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Put a hidden contact back in the contact list
@http(method: "POST", uri: "/contacts/{contactId}/reveal.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation RevealContact {
    input: ContactActionInput
    output: ContactWriteOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Wire format: {contact: {name, email_address, alias_email_addresses: [...]}}
structure ContactRequestContent {
    @required
    contact: ContactPayload
}

/// Wire format: {acting_user_id, contact: {...}} — creating also has to say which account
/// the contact belongs to, since one identity can hold several.
structure CreateContactRequestContent {
    /// The identity's user on the account the contact should be filed under; Identity's
    /// all_users carries one per account. Left out, HEY files it under the first account.
    acting_user_id: Long

    @required
    contact: ContactPayload
}

structure ContactPayload {
    @required
    name: String

    @heySensitive(category: "pii")
    email_address: String

    /// Sending the list replaces it: an address left out stops being an alias.
    alias_email_addresses: EmailAddressList
}

/// The written contact, as the contact list renders it.
structure ContactWriteOutput {
    @required
    contact: Contact
}

/// Set a contact's avatar to an already uploaded JPEG or PNG Active Storage blob.
/// CreateDirectUpload returns the signed blob ID this operation accepts.
@idempotent
@http(method: "PUT", uri: "/contacts/{contactId}/uploaded_avatar.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation UpdateContactAvatar {
    input: UpdateContactAvatarInput
    output: ContactWriteOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateContactAvatarInput {
    @httpLabel
    @required
    contactId: Long

    @httpPayload
    @required
    body: ContactAvatarRequestContent
}

/// Wire format: {contact: {uploaded_avatar: "signed-blob-id"}}
structure ContactAvatarRequestContent {
    @required
    contact: ContactAvatarPayload
}

structure ContactAvatarPayload {
    @required
    uploaded_avatar: String
}

/// Remove a contact's uploaded avatar and return to their default avatar.
@idempotent
@http(method: "DELETE", uri: "/contacts/{contactId}/uploaded_avatar.json", code: 204)
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteContactAvatar {
    input: ContactActionInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Read the private note kept on a contact
@readonly
@http(method: "GET", uri: "/contacts/{contactId}/note.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
@heyResourceRoute(kind: "ContactNote")
operation GetContactNote {
    input: ContactActionInput
    output: GetContactNoteOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetContactNoteOutput {
    @required
    note: ContactNote
}

/// A contact's private note. Empty strings when there is no note.
structure ContactNote {
    @required
    contact_id: Long

    @required
    note: String

    /// The note as editor HTML, the same markup the web hands Trix.
    @required
    note_html: String
}

/// Write the private note on a contact, replacing whatever was there
@idempotent
@http(method: "PATCH", uri: "/contacts/{contactId}/note.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateContactNote {
    input: UpdateContactNoteInput
    output: GetContactNoteOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateContactNoteInput {
    @httpLabel
    @required
    contactId: Long

    @httpPayload
    @required
    body: ContactNoteRequestContent
}

/// Wire format: {contact: {note: "..."}}
structure ContactNoteRequestContent {
    @required
    contact: ContactNotePayload
}

structure ContactNotePayload {
    @required
    note: String
}

/// Clear the private note on a contact
@idempotent
@http(method: "DELETE", uri: "/contacts/{contactId}/note.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteContactNote {
    input: ContactActionInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

// =============================================================================
// EXTENZION OPERATIONS
// =============================================================================

/// Delete an extenzion. The id is the extenzion's contact id, the one its app_url
/// carries. Answers 204; forbidden when the caller cannot edit the extenzion.
@idempotent
@http(method: "DELETE", uri: "/accounts/{accountId}/domains/extenzions/{extenzionId}")
@tags(["Extenzions"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteExtenzion {
    input: DeleteExtenzionInput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteExtenzionInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    extenzionId: Long
}

// =============================================================================
// ACCOUNT BILLING OPERATIONS
// =============================================================================
// The plan and its invoices, each the `.json` form of the haystack page at the same path,
// with that controller's guards: the owner alone reads the plan and its invoices (403
// otherwise), and Queenbee's being down is a 503.
//
// Billing is behind sudo. Out of it, it answers 403 {"error": "sudo_required"};
// CreateSudoSession with the person's password opens it, and the call is made again.
// A client that doesn't act in a session of its own (an old CLI token on the browser's
// session) gets a bare 403 instead, and can only send the person to the web page.

/// A 403 from a page behind sudo. Out of sudo, a client acting in a session of its own reads
/// {"error": "sudo_required", "sudo_url": "..."}: CreateSudoSession with the person's password
/// opens sudo, and the call is made again. Anyone else (not the account's owner, or a client on
/// the browser's session) gets a bare 403 with no body.
@error("client")
@httpError(403)
structure SudoForbiddenError {
    /// "sudo_required" when the password is what's missing.
    error: String

    /// HEY web's sudo page, for a client that sends the person there instead.
    sudo_url: String
}

/// The plan an account is on, as haystack's billing page shows it: the subscription, the
/// card on file, HEY for Families, the invoices and the web pages a change of any of them is
/// made on. Account owner, in sudo; Queenbee is asked for the invoices.
@readonly
@http(method: "GET", uri: "/accounts/{accountId}/billing.json")
@tags(["Accounts"])
@heyResourceRoute(kind: "Billing")
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation GetAccountBilling {
    input: GetAccountBillingInput
    output: GetAccountBillingOutput
    errors: [UnauthorizedError, SudoForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetAccountBillingInput {
    @httpLabel
    @required
    accountId: Long
}

structure GetAccountBillingOutput {
    @required
    account: BillingAccount

    @required
    state: BillingState

    @heyNullable
    subscription: BillingSubscription

    /// The account's own price in dollars, a domains account's total; null for a home account.
    @heyNullable
    price: Double

    @required
    users_count: Integer

    /// The next renewal; a trial's end; when a canceled renewal closes the account.
    /// Null for a comped account and a family dependent.
    @heyNullable
    renews_on: ISO8601Date

    /// The card on file, null when there is none.
    @heyNullable
    credit_card: BillingCreditCard

    @required
    family: BillingFamily

    @required
    close: BillingClose

    @required
    invoices: BillingInvoiceList

    @required
    urls: BillingUrls
}

structure BillingAccount {
    @required
    id: Long

    @required
    name: String

    @required
    purpose: AccountPurpose
}

structure BillingSubscription {
    @required
    name: String

    /// Dollars.
    @required
    price: Double

    @heyNullable
    frequency: BillingFrequency

    /// The length of one period: `frequency` as a noun.
    @required
    duration: BillingDuration

    @required
    free: Boolean

    @required
    premium: Boolean
}

structure BillingCreditCard {
    @required
    brand: String

    @required
    last4: String

    /// "MM/YY". Null when the billing system has no date for the card.
    @heyNullable
    expires: String
}

structure BillingFamily {
    /// Whether the account organizes a HEY for Families plan.
    @required
    organizer: Boolean

    /// Whether the account may switch to organizing one.
    @required
    can_switch: Boolean

    /// The account that pays for this one, for a family dependent; null otherwise.
    @heyNullable
    organizing_account: BillingOrganizingAccount
}

structure BillingOrganizingAccount {
    @required
    name: String

    @required
    @heySensitive(category: "pii")
    email_address: String
}

list BillingInvoiceList {
    member: BillingInvoice
}

structure BillingInvoice {
    /// What GetAccountInvoice is asked with.
    @required
    id: Long

    @required
    created_on: ISO8601Date
}

/// Absolute web addresses of haystack's pages, for what is changed on the web.
structure BillingUrls {
    @required
    credit_card: String

    /// The renewal's edit page, or its new page where there is no renewal to edit.
    @required
    renewal: String

    @required
    families: String

    /// A family dependent's membership page; null otherwise.
    @heyNullable
    family_membership: String
}

/// What the billing page shows an account as (haystack app/helpers/accounts/billing_helper.rb,
/// `billing_state`).
enum BillingState {
    COMPED = "comped"
    PAID = "paid"
    TRIAL = "trial"
    RENEWAL_CANCELED = "renewal_canceled"
    FAMILY_DEPENDENT = "family_dependent"
}

/// Where the billing page's close link goes (haystack app/views/accounts/billing/show.json.jbuilder,
/// `close`): "cancellation", closed on the web, or "renewal", a running renewal to cancel first.
enum BillingClose {
    CANCELLATION = "cancellation"
    RENEWAL = "renewal"
}

/// How often a subscription renews (haystack lib/queenbee/subscriptions.rb, `frequency`).
enum BillingFrequency {
    YEARLY = "yearly"
    MONTHLY = "monthly"
}

/// The length of one period of a subscription, which HEY derives from its frequency.
enum BillingDuration {
    YEAR = "year"
    MONTH = "month"
}

/// Where an invoice is read: the signed Queenbee address haystack's invoice page redirects to.
/// Account owner; no sudo.
@readonly
@http(method: "GET", uri: "/accounts/{accountId}/invoices/{invoiceId}")
@tags(["Accounts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetAccountInvoice {
    input: GetAccountInvoiceInput
    output: GetAccountInvoiceOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetAccountInvoiceInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    invoiceId: Long
}

structure GetAccountInvoiceOutput {
    /// Signed: whoever holds it reads the invoice.
    @required
    @heySensitive(category: "credential", bearer: true)
    url: String
}

/// Close the account, as HEY web's cancellation page does; it answers 204. Account owner, in
/// sudo. A paid account whose HEY renewal is running is a 409 {"error": "renewal_active"} with
/// nothing written: that renewal is canceled on the web first, at GetAccountBilling's
/// urls.renewal. Never retried.
@http(method: "POST", uri: "/accounts/{accountId}/cancellation.json", code: 204)
@tags(["Accounts"])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateAccountCancellation {
    input: CreateAccountCancellationInput
    errors: [UnauthorizedError, SudoForbiddenError, NotFoundError, ConflictError, InternalServerError, ServiceUnavailableError]
}

structure CreateAccountCancellationInput {
    @httpLabel
    @required
    accountId: Long
}

/// Enter sudo with the person's password, which a 403 {"error": "sudo_required"} asks for;
/// it answers 204, and the refused call is made again. A wrong password is a 422
/// {"error": "invalid_password"}, a right one that has been breached a 422
/// {"error": "password_change_required"} with no sudo, and too many tries a 429
/// {"error": "rate_limited"}. Never retried: each try counts against the limit.
@http(method: "POST", uri: "/sessions/sudo.json", code: 204)
@tags(["Identity"])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
@heyNoRedirect
operation CreateSudoSession {
    input: CreateSudoSessionInput
    errors: [UnauthorizedError, ForbiddenError, SudoPasswordRefusedError, SudoRateLimitedError, InternalServerError, ServiceUnavailableError]
}

/// A password sudo refused: 422 {"error": "invalid_password"} for a wrong one, or
/// {"error": "password_change_required"} for a right one that has been breached, which
/// enters no sudo until the password is changed (haystack
/// app/controllers/sessions/sudo_controller.rb). A string, not an enum: an error whose one
/// member names another shape is unwrapped to that shape, and the reason has to stay in its
/// object.
@error("client")
@httpError(422)
structure SudoPasswordRefusedError {
    @required
    error: String
}

/// Too many wrong passwords: 429 {"error": "rate_limited"}. Not retried: every try counts
/// against the limit.
@error("client")
@httpError(429)
structure SudoRateLimitedError {
    @required
    error: String
}

structure CreateSudoSessionInput {
    @httpPayload
    @required
    body: CreateSudoSessionRequestContent
}

structure CreateSudoSessionRequestContent {
    @required
    @heySensitive(category: "credential", bearer: true)
    password: String
}

// =============================================================================
// ACCOUNT LIFECYCLE: PAID STATUS, EXPORTS, FAMILY INVITATIONS, CLOSING AND DELETING
// =============================================================================
//
// Several of these answer JSON only to a request whose User-Agent names a HEY-Native app
// (`HEY-Native/<version> (<app>; <platform>; build <n>)`, haystack's native_app_json?); any
// other client gets the web's redirect, which the SDKs take as an error. Each says so.

/// Who bills the account and until when, as the apps' billing screens show it, read from
/// what HEY last heard from billing and never waiting on it. The account's owner alone (403
/// otherwise); a closed account answers too, but a deleted or suspended one is a 404. No sudo.
@readonly
@http(method: "GET", uri: "/accounts/{accountId}/paid_status.json")
@tags(["Accounts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetAccountPaidStatus {
    input: GetAccountPaidStatusInput
    output: GetAccountPaidStatusOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetAccountPaidStatusInput {
    @httpLabel
    @required
    accountId: Long
}

structure GetAccountPaidStatusOutput {
    /// What pays for the account: billing's payment source (`card`, `check`, `apple` or
    /// `google`), `comped` for an account HEY comps, or `card` for a paying one with no
    /// source on record. Null for a trial with no card.
    @heyNullable
    billed_by: String

    /// The day the account is paid until; null for a comped account, whose payment never
    /// ends, and for one nothing bills.
    @heyNullable
    paid_until: ISO8601Date

    /// Until when the store goes on retrying a renewal it could not charge; null otherwise.
    @heyNullable
    store_retrying_until: DateTime

    /// Whether the account has a second store subscription beside the one that bills it.
    @required
    second_store_subscription: Boolean

    @required
    family: AccountFamilyRole

    /// The id billing issued the account for the app stores to name it by; null when there
    /// is none.
    @heyNullable
    store_token: String
}

/// Where an account stands in HEY for Families (haystack app/models/account/paid_status.rb,
/// `family`).
enum AccountFamilyRole {
    ORGANIZER = "organizer"
    MEMBER = "member"
    NONE = "none"
}

/// The person's own exports of the account that have not expired, newest first, and the
/// kinds being exported now. Any user of the account, in sudo: a 403
/// {"error": "sudo_required"} asks for it, and a token that cannot enter sudo is a plain 403.
@readonly
@http(method: "GET", uri: "/accounts/{accountId}/exports.json")
@tags(["Accounts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListAccountExports {
    input: ListAccountExportsInput
    output: ListAccountExportsOutput
    errors: [UnauthorizedError, SudoForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListAccountExportsInput {
    @httpLabel
    @required
    accountId: Long
}

structure ListAccountExportsOutput {
    @required
    exports: AccountExportList

    /// The kinds with an export pending or processing, which CreateAccountExport refuses.
    @required
    exporting: AccountExportKindList

    /// Whether the account is a HEY for Domains account.
    @required
    domains: Boolean
}

list AccountExportList {
    member: AccountExport
}

list AccountExportKindList {
    member: AccountExportKind
}

/// What an export holds (haystack app/models/export/exportable.rb, `KINDS`).
enum AccountExportKind {
    CALENDARS = "calendars"
    CONTACTS = "contacts"
    EMAILS = "emails"
}

/// Where an export stands (haystack app/models/export.rb, `enum :status`).
enum AccountExportStatus {
    PENDING = "pending"
    PROCESSING = "processing"
    PROCESSED = "processed"
    EXPIRED = "expired"
    FAILED = "failed"
}

/// An export of the account, which HEY prepares in the background and emails the person
/// about once it is processed.
structure AccountExport {
    @required
    id: Long

    @required
    kind: AccountExportKind

    @required
    status: AccountExportStatus

    @required
    created_at: DateTime
}

/// Start an export of one kind, which HEY prepares in the background and emails the person
/// about when it is ready, and answer it 201. Where one of that kind is still pending or
/// processing, HEY starts no second and answers 409 {"error": "..."} with the sentence the web
/// shows. Any user of the account, in sudo, as ListAccountExports. A kind HEY does not export
/// is a 400. Never retried.
@http(method: "POST", uri: "/accounts/{accountId}/exports.json", code: 201)
@tags(["Accounts"])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateAccountExport {
    input: CreateAccountExportInput
    output: CreateAccountExportOutput
    errors: [UnauthorizedError, BadRequestError, SudoForbiddenError, NotFoundError, ConflictError, InternalServerError, ServiceUnavailableError]
}

structure CreateAccountExportInput {
    @httpLabel
    @required
    accountId: Long

    @httpPayload
    @required
    body: CreateAccountExportRequestContent
}

structure CreateAccountExportRequestContent {
    /// `calendars`, `contacts` or `emails`.
    @required
    kind: String
}

structure CreateAccountExportOutput {
    @httpPayload
    @required
    body: CreatedAccountExport
}

/// The export CreateAccountExport started, wrapped in `export` as HEY answers it.
structure CreatedAccountExport {
    @required
    export: AccountExport
}

/// Where a processed export is downloaded: a signed storage address good for 24 hours,
/// which whoever holds it downloads the export with. HEY answers JSON only to a HEY-Native
/// app; for one, an expired export is a 410 {"error": "expired"}, and one whose file is gone
/// or that is not the person's a 404. Any other client is redirected to the file itself,
/// which this operation does not follow: the 3xx is an error carrying its status, rather than
/// a download of the whole archive into a decoder that expects JSON.
@readonly
@heyNoRedirect
@http(method: "GET", uri: "/accounts/{accountId}/exports/{exportId}/download.json")
@tags(["Accounts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetAccountExportDownload {
    input: GetAccountExportDownloadInput
    output: GetAccountExportDownloadOutput
    errors: [UnauthorizedError, NotFoundError, GoneError, InternalServerError, ServiceUnavailableError]
}

structure GetAccountExportDownloadInput {
    @httpLabel
    @required
    accountId: Long

    @httpLabel
    @required
    exportId: Long
}

structure GetAccountExportDownloadOutput {
    @required
    @heySensitive(category: "credential", bearer: true)
    url: String
}

/// The HEY for Families invitation waiting on the account, as HEY's acceptance page shows it:
/// who sent it, whether joining ends what this account pays for itself, and the app store
/// still renewing it. Any user of the account. For a HEY-Native app an account with no
/// invitation is a 404; any other client is redirected to the billing page.
@readonly
@http(method: "GET", uri: "/accounts/{accountId}/family_invitation_acceptances/new.json")
@tags(["Accounts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation GetAccountFamilyInvitation {
    input: GetAccountFamilyInvitationInput
    output: GetAccountFamilyInvitationOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetAccountFamilyInvitationInput {
    @httpLabel
    @required
    accountId: Long
}

structure GetAccountFamilyInvitationOutput {
    /// The invitation's id, which CreateAccountFamilyInvitationAcceptance sends back so it
    /// accepts this invitation and no other.
    @required
    id: Long

    @required
    organizer: FamilyInvitationOrganizer

    /// Whether joining ends what this account pays for itself.
    @required
    will_stop_paying: Boolean

    /// The app store renewing this account's own plan, which is canceled there before the
    /// invitation can be accepted; null when no store renews it.
    @heyNullable
    renewing_store: AppStore
}

/// An app store HEY is billed through (haystack app/models/account/paid_status.rb, `STORES`).
enum AppStore {
    APPLE = "apple"
    GOOGLE = "google"
}

/// The account whose family plan sent an invitation.
structure FamilyInvitationOrganizer {
    @required
    name: String

    /// Its primary owner's address.
    @required
    @heySensitive(category: "pii")
    email_address: String
}

/// Accept the account's HEY for Families invitation, the one GetAccountFamilyInvitation read,
/// as HEY's acceptance page does: the account joins the family, a closed one is reopened, and
/// the organizer is emailed. It answers 204. HEY answers JSON only to a HEY-Native app; for
/// one, an `invitation_id` other than the account's invitation is a 409
/// {"error": "invitation_id"} with nothing written, a refusal a 422 whose error is the
/// sentence the web shows (an App Store subscription to cancel first, say), and an account
/// with no invitation a 404. Any other client is redirected. Never retried.
@http(method: "POST", uri: "/accounts/{accountId}/family_invitation_acceptances.json", code: 204)
@tags(["Accounts"])
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation CreateAccountFamilyInvitationAcceptance {
    input: CreateAccountFamilyInvitationAcceptanceInput
    errors: [UnauthorizedError, NotFoundError, ConflictError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateAccountFamilyInvitationAcceptanceInput {
    @httpLabel
    @required
    accountId: Long

    @httpPayload
    @required
    body: CreateAccountFamilyInvitationAcceptanceRequestContent
}

structure CreateAccountFamilyInvitationAcceptanceRequestContent {
    /// The id GetAccountFamilyInvitation answered.
    @required
    invitation_id: Long
}

/// A closed account, as HEY's closed page shows it: when it and its backups are deleted,
/// whether it may be deleted now, and the web pages it is reopened and forwarded from. Any
/// user of a closed account; an open one is redirected.
@readonly
@http(method: "GET", uri: "/accounts/{accountId}/closed.json")
@tags(["Accounts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetClosedAccount {
    input: GetClosedAccountInput
    output: GetClosedAccountOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetClosedAccountInput {
    @httpLabel
    @required
    accountId: Long
}

structure GetClosedAccountOutput {
    @required
    purpose: AccountPurpose

    /// A HEY for Domains account's domain; null for any other.
    @heyNullable
    domain: String

    /// Whether its mail is deleted already.
    @required
    purged: Boolean

    /// Whether it is set to be deleted for good.
    @required
    marked_for_full_deletion: Boolean

    /// The day the account is deleted by, 30 days after it closed; null for a closed account
    /// with no record of its closing.
    @heyNullable
    deleted_by: ISO8601Date

    /// The day its backups are deleted by, 60 days after it closed; null as `deleted_by` is.
    @heyNullable
    backups_deleted_by: ISO8601Date

    /// Whether the person is the account's owner.
    @required
    owner: Boolean

    /// Whether CreateAccountDeletion may delete it now.
    @required
    can_delete: Boolean

    /// Whether mail to it may still be forwarded elsewhere.
    @required
    allow_outbound_forwarding: Boolean

    @required
    urls: ClosedAccountUrls
}

/// HEY web's pages for a closed account, as absolute addresses.
structure ClosedAccountUrls {
    @required
    reopening: String

    @required
    forwarding: String
}

/// Delete the account for good, as HEY's deletion page does, and end the session; it answers
/// 204. The account's owner (403 otherwise). An open account is closed first, which needs
/// sudo (a 403 {"error": "sudo_required"} asks for it) and cancels a running card renewal;
/// a closed one needs neither. A `confirmation_phrase` other than "DELETE" is a 422
/// {"error": "confirmation_phrase"}, and an account HEY will not delete yet a 403. HEY answers
/// JSON only to a HEY-Native app; any other client is redirected, and only a closed account
/// is deleted. Never retried.
@http(method: "POST", uri: "/accounts/{accountId}/deletion.json", code: 204)
@tags(["Accounts"])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateAccountDeletion {
    input: CreateAccountDeletionInput
    errors: [UnauthorizedError, SudoForbiddenError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateAccountDeletionInput {
    @httpLabel
    @required
    accountId: Long

    @httpPayload
    @required
    body: CreateAccountDeletionRequestContent
}

structure CreateAccountDeletionRequestContent {
    /// "DELETE", typed by the person; HEY ignores case and punctuation.
    @required
    confirmation_phrase: String
}

// =============================================================================
// DEVICES
// =============================================================================
//
// The devices a person's apps register for pushes (haystack app/controllers/devices_controller.rb).
// A device is the person's own, found by its push token first and its id after; another
// person's, or none, is a 404. None of these writes is retried: a registration, a revision or
// a removal sent twice on the client's own would answer the second time for the first.

/// Register this app's device for pushes and answer it. A token the person has registered
/// already is that device, now this session's, with nothing else of it changed. Signing the
/// session out removes the device. A session ended while the request was under way registers
/// nothing and is a 409; a missing token or platform, or an app or platform HEY has no name
/// for, is a 422, and a body without `device` a 400.
@http(method: "POST", uri: "/devices.json")
@tags(["Devices"])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateDevice {
    input: CreateDeviceInput
    output: CreateDeviceOutput
    errors: [UnauthorizedError, BadRequestError, ConflictError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateDeviceInput {
    @httpPayload
    @required
    body: CreateDeviceRequestContent
}

structure CreateDeviceRequestContent {
    @required
    device: CreateDevicePayload
}

structure CreateDevicePayload {
    /// The push token the platform gave the app.
    @required
    token: String

    /// `android`, `ios`, `ios_dev` or `macos`, the platforms HEY pushes to.
    @required
    platform: String

    /// The device's name as the person knows it, e.g. "Pixel 9".
    name: String

    /// Whether pushes arrive without a sound; left out, they do.
    silent: Boolean

    /// `email` or `calendar`, the app registering; `unknown` when left out.
    app: String
}

structure CreateDeviceOutput {
    @httpPayload
    @required
    device: Device
}

/// Revise a device with the fields sent, leaving the rest as they are; it answers 204. A
/// token another of the person's devices has, or an app or platform HEY has no name for, is a
/// 422; a body without `device` a 400.
// The live path ends in .json; see UpdateTimeTrack for why it is written without.
@http(method: "PATCH", uri: "/devices/{deviceId}", code: 204)
@tags(["Devices"])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateDevice {
    input: UpdateDeviceInput
    errors: [UnauthorizedError, BadRequestError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateDeviceInput {
    /// The device's push token, or its id.
    @httpLabel
    @required
    deviceId: String

    @httpPayload
    @required
    body: UpdateDeviceRequestContent
}

structure UpdateDeviceRequestContent {
    @required
    device: UpdateDevicePayload
}

/// Each field left out is left as it is.
structure UpdateDevicePayload {
    /// A new push token, as a platform gives an app one from time to time.
    token: String

    /// `android`, `ios`, `ios_dev` or `macos`.
    platform: String

    name: String

    silent: Boolean

    /// `unknown`, `email` or `calendar`.
    app: String
}

/// Remove a device, so HEY pushes to it no more; it answers 204.
// The live path ends in .json; see UpdateTimeTrack for why it is written without.
@http(method: "DELETE", uri: "/devices/{deviceId}", code: 204)
@tags(["Devices"])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DestroyDevice {
    input: DestroyDeviceInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DestroyDeviceInput {
    /// The device's push token, or its id.
    @httpLabel
    @required
    deviceId: String
}

/// A device registered for pushes, as HEY keeps it.
structure Device {
    @required
    id: Long

    /// The session that registered it, or registered its token last.
    @required
    session_id: Long

    @required
    identity_id: Long

    @heyNullable
    name: String

    /// `android`, `ios`, `ios_dev` or `macos`, or a platform an older app registered.
    @required
    platform: String

    @required
    token: String

    @required
    silent: Boolean

    /// The HEY app that registered it: `unknown`, `email` or `calendar` (haystack
    /// app/models/device.rb, `enum :app`). A string rather than an enum: `unknown` is a value
    /// here, and every SDK's open enum keeps that name for a value it does not know.
    @required
    app: String

    @required
    created_at: DateTime

    @required
    updated_at: DateTime
}

// =============================================================================
// CALENDAR OPERATIONS
// =============================================================================

/// List calendars
@readonly
@http(method: "GET", uri: "/calendars.json")
@tags(["Calendars"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation ListCalendars {
    output: ListCalendarsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListCalendarsOutput {
    @required
    response: CalendarListPayload
}

/// Get recordings for a calendar
@readonly
@http(method: "GET", uri: "/calendars/{calendarId}/recordings")
@tags(["Calendars"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "window")
@heyUntrustedContent(true)
operation GetCalendarRecordings {
    input: GetCalendarRecordingsInput
    output: GetCalendarRecordingsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetCalendarRecordingsInput {
    @httpLabel
    @required
    calendarId: Long

    /// First day of the window, YYYY-MM-DD (or "today"). HEY answers 400 without it.
    @httpQuery("starts_on")
    @required
    starts_on: String

    /// Last day of the window, YYYY-MM-DD (or "today"). HEY answers 400 without it.
    @httpQuery("ends_on")
    @required
    ends_on: String

    @httpQuery("page")
    page: String
}

structure GetCalendarRecordingsOutput {
    @required
    recordings: CalendarRecordingsResponse
}

/// Switch a calendar in or out of the reader's selection, and answer the selection it
/// left behind. The selection is what every period read is scoped to, so a toggle is how
/// a client changes which calendars a day, week or year is drawn from.
@http(method: "POST", uri: "/calendars/{calendarId}/toggle")
@tags(["Calendars"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation ToggleCalendar {
    input: ToggleCalendarInput
    output: ToggleCalendarOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ToggleCalendarInput {
    @httpLabel
    @required
    calendarId: Long
}

structure ToggleCalendarOutput {
    @required
    selection: CalendarSelection
}

// =============================================================================
// CALENDAR EVENT OPERATIONS
// =============================================================================

/// Delete a calendar event, cancelling it for every attendee. Answers 204.
@idempotent
@http(method: "DELETE", uri: "/calendar/events/{eventId}")
@tags(["Calendar Events"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation DeleteCalendarEvent {
    input: DeleteCalendarEventInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteCalendarEventInput {
    @httpLabel
    @required
    eventId: Long
}

/// Delete one day of a repeating event, or that day and every one after it.
/// Answers 204. A single day becomes an exception in the series' schedule; with
/// apply_to_future the series is truncated at the day before, or destroyed if this
/// was its first day.
@idempotent
@http(method: "DELETE", uri: "/calendar/events/{eventId}/occurrences/{occurrence}")
@tags(["Calendar Events"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation DeleteCalendarEventOccurrence {
    input: DeleteCalendarEventOccurrenceInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteCalendarEventOccurrenceInput {
    @httpLabel
    @required
    eventId: Long

    /// The day the occurrence falls on, as YYYY-MM-DD.
    @httpLabel
    @required
    occurrence: String

    /// Remove this day and every one after it. Off, only this day is removed.
    @httpQuery("apply_to_future")
    applyToFuture: Boolean
}

/// Reply to an event on the person's calendar that they were invited to (RSVP). accepted,
/// tentative and declined mail the organizer the answer; needs_action and delegated record
/// the person's attendance without mailing anyone. A decline on a calendar nobody else is on
/// deletes the event; on a shared one the decline is recorded and the event stays. 404 for an
/// event not on the person's calendars, 422 for a status that is none of these or a sender
/// address that is not the person's, 400 without calendar_event_outbound_reply. A scoped
/// token needs send, as well as read.
///
/// HEY answers a reply with a redirect and no body, 302 or 303: to the event,
/// /calendar/events/{eventId}, or to the calendar, /calendar/events, when a decline deleted
/// the event. HEY answers with other redirects when it recorded nothing: to the family
/// reactivation page when the account's family organizer has to reactivate it. So this
/// follows no redirect, and a 3xx is an error carrying its status; only a redirect to the
/// event or the calendar is the reply. The Go, Rust, Kotlin and Swift conveniences read the
/// Location and answer the reply or an error that says it was not made; TypeScript's error
/// carries the Location for a redirect on the API's origin, which calendarEventReplied
/// reads.
///
/// Open-world: it mails the organizer. Not resent after a failure, as no open-world write is.
@http(method: "POST", uri: "/calendar/events/{eventId}/outbound_replies.json")
@tags(["Calendar Events"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation ReplyToCalendarEvent {
    input: ReplyToCalendarEventInput
    errors: [BadRequestError, UnauthorizedError, ForbiddenError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure ReplyToCalendarEventInput {
    @httpLabel
    @required
    eventId: Long

    @httpPayload
    @required
    body: ReplyToCalendarEventRequestContent
}

structure ReplyToCalendarEventRequestContent {
    @required
    calendar_event_outbound_reply: CalendarEventReply
}

/// A reply to a calendar event invitation.
structure CalendarEventReply {
    /// accepted, tentative or declined, which mail the organizer, or needs_action or
    /// delegated, which do not.
    @required
    status: String

    /// One of the person's own addresses, the one the reply goes from.
    @required
    sender_email_address: String
}

// =============================================================================
// GLANCES, CALENDAR FILES AND A CONTACT'S HISTORY
// =============================================================================
//
// A box's "New since you last visited" line, importing a calendar file, the attendees a
// calendar event's form suggests, a contact's or a domain's files, a contact's emails, and
// answering or syncing a calendar file a message carried.

/// When The Feed or Paper Trail was last glanced at, for the account the request is narrowed
/// to: the moment its "New since you last visited" line stands at, null if never. `description`
/// is that line's words. Any other box, or a demo account's, answers 404.
@readonly
@http(method: "GET", uri: "/boxes/{boxId}/glance.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetBoxGlance {
    input: BoxGlanceInput
    output: GetBoxGlanceOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure BoxGlanceInput {
    @httpLabel
    @required
    boxId: Long
}

structure GetBoxGlanceOutput {
    @heyNullable
    last_glanced_at: DateTime

    @required
    description: String
}

/// Record a glance at The Feed or Paper Trail, as each visit does on the web, for the account
/// the request is narrowed to: the line moves to just after the box's newest posting (never
/// past the start of this second), and a box with no postings is left as it is. 204 with no
/// body; any other box, or a demo account's, answers 404.
@http(method: "POST", uri: "/boxes/{boxId}/glance.json", code: 204)
@tags(["Boxes"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation RecordBoxGlance {
    input: BoxGlanceInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Import a calendar file into one of the person's own calendars: `ical_file` is the signed id
/// of a direct upload of a `text/calendar` file. HEY imports it in the background, so the events
/// arrive as the import makes them. 404 for a calendar that is not the person's or one that
/// mirrors a feed, 422 for a file that is empty or not `text/calendar`, 400 without
/// calendar_ical_upload_file.
///
/// HEY answers an import with a redirect and no body, to the calendar's weeks, /calendar/weeks.
/// It answers with other redirects when it imported nothing: to the family reactivation page
/// when the account's family organizer has to reactivate it. So this follows no redirect, and a
/// 3xx is an error carrying its status; only a redirect to /calendar/weeks is the import. The
/// Go, Rust, Kotlin and Swift conveniences read the Location and answer the import or an error
/// that says it was not made; TypeScript's error carries the Location for a redirect on the
/// API's origin, which icalFileImported reads.
@http(method: "POST", uri: "/calendar/ical/file_uploads.json")
@tags(["Calendars"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateIcalFileUpload {
    input: CreateIcalFileUploadInput
    errors: [BadRequestError, UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateIcalFileUploadInput {
    @httpPayload
    @required
    body: CreateIcalFileUploadRequestContent
}

structure CreateIcalFileUploadRequestContent {
    @required
    calendar_ical_upload_file: IcalFileUpload
}

/// A calendar file to import, and the calendar it goes on.
structure IcalFileUpload {
    /// The signed id of a direct upload of the file.
    @required
    ical_file: String

    /// One of the person's own calendars.
    @required
    destination_calendar_id: Long
}

/// The people a calendar event's attendee field suggests: every approved contact the identity
/// can reach, by name, without the identity's own addresses unless `include_self` is true. Each
/// row is a bare array of two strings, `[email_address, name]`; `name` is the address itself
/// when the contact has no name.
@readonly
@http(method: "GET", uri: "/calendar/autocompletable/attendable_contacts.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation ListAttendableContacts {
    input: ListAttendableContactsInput
    output: ListAttendableContactsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListAttendableContactsInput {
    /// true includes the identity's own addresses; anything else leaves them out.
    @httpQuery("include_self")
    include_self: Boolean
}

structure ListAttendableContactsOutput {
    @required
    attendees: AddressableContactRowList
}

/// The files a contact sent, newest first, as the contact's files page lists them: the primary
/// copy of each, sent from the contact or any address HEY matches to them. Paged by the Link
/// header's `page`; a page can hold fewer files than its size, since a file whose upload is gone
/// is left out. 404 for a contact the person cannot reach.
@readonly
@http(method: "GET", uri: "/contacts/{contactId}/attachments.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListContactAttachments {
    input: ListContactAttachmentsInput
    output: ListContactAttachmentsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListContactAttachmentsInput {
    @httpLabel
    @required
    contactId: Long

    @httpQuery("page")
    page: String
}

structure ListContactAttachmentsOutput {
    @required
    attachments: ListedAttachmentList
}

/// The files people at a domain sent, newest first, as the domain's files page lists them:
/// approved senders at the domain, one file for each distinct content. Paged by the Link header's
/// `page`; a page can hold fewer files than its size, since a file whose upload is gone is left
/// out. 404 for a domain the person cannot reach.
@readonly
@http(method: "GET", uri: "/domains/{domainId}/attachments.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListDomainAttachments {
    input: ListDomainAttachmentsInput
    output: ListDomainAttachmentsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListDomainAttachmentsInput {
    @httpLabel
    @required
    domainId: Long

    @httpQuery("page")
    page: String
}

structure ListDomainAttachmentsOutput {
    @required
    attachments: ListedAttachmentList
}

list ListedAttachmentList {
    member: ListedAttachment
}

/// A file a message carried, as a contact's or a domain's files page lists it.
structure ListedAttachment {
    /// The file's own id, the one its upload is stored under: not a posting's.
    @required
    id: Long

    @required
    filename: String

    @heyNullable
    content_type: String

    @heyNullable
    byte_size: Long

    /// Where HEY serves the file.
    @required
    url: String

    /// When the message carrying it arrived.
    @required
    created_at: DateTime

    /// The message that carried it.
    @required
    entry_id: Long

    @heyNullable
    topic_id: Long

    /// The thread's name.
    @heyNullable
    subject: String

    /// Who sent it.
    @heyNullable
    creator: Contact
}

/// The messages a contact sent the person, newest first, as the contact's "Just emails from"
/// page lists them: from the contact or any address HEY matches to them, to any of the person's
/// addresses. Paged by the Link header's `page`. 404 for a contact the person cannot reach.
@readonly
@http(method: "GET", uri: "/contacts/{contactId}/every_from.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListContactEmailsFrom {
    input: ListContactEmailsInput
    output: ListContactEmailsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// The messages the person sent a contact, newest first, as the contact's "Just emails to" page
/// lists them: from any of the person's addresses, to the contact or any address HEY matches to
/// them. Paged by the Link header's `page`. 404 for a contact the person cannot reach.
@readonly
@http(method: "GET", uri: "/contacts/{contactId}/every_to.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListContactEmailsTo {
    input: ListContactEmailsInput
    output: ListContactEmailsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListContactEmailsInput {
    @httpLabel
    @required
    contactId: Long

    @httpQuery("page")
    page: String
}

structure ListContactEmailsOutput {
    @required
    entries: CorrespondedEntryList
}

list CorrespondedEntryList {
    member: CorrespondedEntry
}

/// A message from or to a contact, with whom it was addressed to and its thread.
structure CorrespondedEntry {
    @required
    id: Long

    @required
    created_at: DateTime

    @required
    updated_at: DateTime

    @heyNullable
    creator: Contact

    /// The name the message was sent under.
    @required
    alternative_sender_name: String

    @required
    summary: String

    /// "message".
    @required
    kind: String

    @required
    app_url: String

    @required
    topic_id: Long

    /// The thread's name.
    @required
    subject: String

    @required
    addressed: CorrespondedAddressed
}

/// Whom a message was addressed to, by how.
structure CorrespondedAddressed {
    @required
    directly: ContactList

    @required
    copied: ContactList

    @required
    blindcopied: ContactList
}

/// Answer an invitation a message carried (RSVP), from `sender_email_address`, one of the
/// person's own addresses. accepted, tentative and declined mail the organizer the answer;
/// needs_action and delegated record the person's attendance without mailing anyone. accepted
/// and tentative put the event on `calendar_id`, one of the person's own calendars, or bring the
/// calendar's copy up to this revision when it is already on one; a decline takes it off a
/// calendar nobody else is on, which deletes it. 404 when the message, the file or the calendar
/// is not the person's; 422 for a status that is none of these or a sender address that is not
/// the person's; 400 without calendar_event_outbound_reply.
///
/// HEY answers a reply with a redirect and no body, 302 or 303, to the calendar file's page,
/// /entries/{entryId}/ical_events/{icalEventId}. It answers the same redirect having recorded
/// and sent nothing when the reply is not a decline, names no calendar, and the file is not on
/// one of the person's calendars yet: the web shows "Please choose a calendar" there. Nothing on
/// the wire tells the two apart, so give `calendar_id` for an invitation not on a calendar. HEY
/// answers with other redirects when it recorded nothing: to the family reactivation page when
/// the account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
/// is an error carrying its status; only a redirect to the calendar file's page is the answer.
/// The Go, Rust, Kotlin and Swift conveniences read the Location and answer or raise an error
/// that says no reply was sent; TypeScript's error carries the Location for a redirect on the
/// API's origin, which entryIcalEventAnswered reads.
///
/// Open-world: it mails the organizer. Not resent after a failure, as no open-world write is.
@http(method: "POST", uri: "/entries/{entryId}/ical_events/{icalEventId}/outbound_replies.json")
@tags(["Calendar Events"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation ReplyToEntryIcalEvent {
    input: ReplyToEntryIcalEventInput
    errors: [BadRequestError, UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure ReplyToEntryIcalEventInput {
    @httpLabel
    @required
    entryId: Long

    @httpLabel
    @required
    icalEventId: Long

    @httpPayload
    @required
    body: ReplyToEntryIcalEventRequestContent
}

structure ReplyToEntryIcalEventRequestContent {
    @required
    calendar_event_outbound_reply: EntryIcalEventReply
}

/// A reply to an invitation a message carried.
structure EntryIcalEventReply {
    /// accepted, tentative or declined, which mail the organizer, or needs_action or
    /// delegated, which do not.
    @required
    status: String

    /// One of the person's own addresses, the one the reply goes from.
    @required
    sender_email_address: String

    /// One of the person's own calendars, the one accepted or tentative puts the event on.
    calendar_id: Long
}

/// Put a calendar file a message carried on a calendar, or bring the calendar's copy up to this
/// revision. A file already on one of the person's calendars is revised there, whatever
/// `calendar_id` says; one that is not goes on `calendar_id`, one of the person's own calendars,
/// and without it is left as it is. Nothing is mailed. 404 when the message, the file or the
/// calendar is not the person's.
///
/// HEY answers with a redirect and no body, 302 or 303, to the calendar file's page,
/// /entries/{entryId}/ical_events/{icalEventId}, including when it left the file as it was.
/// It answers with other redirects when it synced nothing: to the family reactivation page when
/// the account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
/// is an error carrying its status; only a redirect to the calendar file's page is the sync. The
/// Go, Rust, Kotlin and Swift conveniences read the Location and answer the sync or an error that
/// says it was not made; TypeScript's error carries the Location for a redirect on the API's
/// origin, which entryIcalEventAnswered reads.
@http(method: "POST", uri: "/entries/{entryId}/ical_events/{icalEventId}/sync.json")
@tags(["Calendar Events"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation SyncEntryIcalEvent {
    input: SyncEntryIcalEventInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure SyncEntryIcalEventInput {
    @httpLabel
    @required
    entryId: Long

    @httpLabel
    @required
    icalEventId: Long

    /// One of the person's own calendars, for a file not on one yet.
    @httpQuery("calendar_id")
    calendarId: Long
}

// =============================================================================
// CALENDAR PERIOD OPERATIONS
//
// A day, a week and a year, each scoped to the reader's calendar selection. `day`,
// `week` and `year` are dates (YYYY-MM-DD); a day also takes the literal `now`.
// =============================================================================

/// Get one day
@readonly
@http(method: "GET", uri: "/calendar/days/{day}")
@tags(["Calendar Periods"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "CalendarDay", dates: ["day"])
operation GetCalendarDay {
    input: GetCalendarDayInput
    output: GetCalendarDayOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetCalendarDayInput {
    @httpLabel
    @required
    day: String
}

structure GetCalendarDayOutput {
    @required
    day: CalendarPeriod
}

/// List the days from a date onwards. The server picks how many, so this is a window
/// rather than a page: read the next one by asking from the last day's date.
@readonly
@http(method: "GET", uri: "/calendar/days.json")
@tags(["Calendar Periods"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation ListCalendarDays {
    input: ListCalendarDaysInput
    output: ListCalendarDaysOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListCalendarDaysInput {
    /// Date (YYYY-MM-DD) to start from. Defaults to today.
    @httpQuery("starts_at")
    starts_at: String
}

structure ListCalendarDaysOutput {
    @required
    response: CalendarDayListPayload
}

/// Get one week
@readonly
@http(method: "GET", uri: "/calendar/weeks/{week}")
@tags(["Calendar Periods"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "CalendarWeek", dates: ["week"])
operation GetCalendarWeek {
    input: GetCalendarWeekInput
    output: GetCalendarWeekOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetCalendarWeekInput {
    /// Any date in the week (YYYY-MM-DD)
    @httpLabel
    @required
    week: String
}

structure GetCalendarWeekOutput {
    @required
    week: CalendarPeriod
}

/// List the weeks around a date — nine of them, centered on it.
@readonly
@http(method: "GET", uri: "/calendar/weeks.json")
@tags(["Calendar Periods"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation ListCalendarWeeks {
    input: ListCalendarWeeksInput
    output: ListCalendarWeeksOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListCalendarWeeksInput {
    /// Date (YYYY-MM-DD) of the first week. Takes precedence over centered_at.
    @httpQuery("starts_at")
    starts_at: String

    /// Date (YYYY-MM-DD) to center the nine weeks on. Defaults to today.
    @httpQuery("centered_at")
    centered_at: String
}

structure ListCalendarWeeksOutput {
    @required
    response: CalendarWeekListPayload
}

/// Get one year as the grid it is drawn as
@readonly
@http(method: "GET", uri: "/calendar/years/{year}")
@tags(["Calendar Periods"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "CalendarYear", dates: ["year"])
operation GetCalendarYear {
    input: GetCalendarYearInput
    output: GetCalendarYearOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetCalendarYearInput {
    /// Any date in the year (YYYY-MM-DD)
    @httpLabel
    @required
    year: String
}

structure GetCalendarYearOutput {
    @required
    year: CalendarYear
}

// =============================================================================
// CALENDAR TODO OPERATIONS
// =============================================================================

/// Create a calendar to-do
@http(method: "POST", uri: "/calendar/todos.json")
@tags(["Calendar Todos"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateCalendarTodo {
    input: CreateCalendarTodoInput
    output: CreateCalendarTodoOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateCalendarTodoInput {
    @httpPayload
    @required
    body: CreateCalendarTodoRequestContent
}

/// Wire format: {calendar_todo: {title, starts_at}}
structure CreateCalendarTodoRequestContent {
    @required
    calendar_todo: CalendarTodoPayload
}

structure CalendarTodoPayload {
    @required
    title: String

    /// The day the to-do is filed on. Defaults to today if omitted.
    starts_at: ISO8601Date
}

structure CreateCalendarTodoOutput {
    @required
    recording: Recording
}

/// Edit a calendar to-do. todoId is the recording's id, and every field of the payload
/// is optional: haystack's `wrap_parameters` accepts title, focused and starts_at, and
/// changes only what is sent.
@idempotent
@http(method: "PATCH", uri: "/calendar/todos/{todoId}")
@tags(["Calendar Todos"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateCalendarTodo {
    input: UpdateCalendarTodoInput
    output: UpdateCalendarTodoOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateCalendarTodoInput {
    @httpLabel
    @required
    todoId: Long

    @httpPayload
    @required
    body: UpdateCalendarTodoRequestContent
}

/// Wire format: {calendar_todo: {title, starts_at, focused}}
structure UpdateCalendarTodoRequestContent {
    @required
    calendar_todo: CalendarTodoChanges
}

/// Nothing here is required: a rename sends a title and leaves the day alone.
structure CalendarTodoChanges {
    title: String

    /// The day the to-do is filed on.
    starts_at: ISO8601Date

    focused: Boolean
}

/// The edited to-do as a recording (haystack renders calendar/recordings/_recording).
structure UpdateCalendarTodoOutput {
    @required
    recording: Recording
}

/// Complete a calendar to-do
@http(method: "POST", uri: "/calendar/todos/{todoId}/completions")
@tags(["Calendar Todos"])
@heyIdempotent(natural: true)
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CompleteCalendarTodo {
    input: CalendarTodoCompletionInput
    output: CalendarTodoCompletionOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure CalendarTodoCompletionInput {
    @httpLabel
    @required
    todoId: Long
}

structure CalendarTodoCompletionOutput {
    @required
    recording: Recording
}

/// Uncomplete a calendar to-do
@idempotent
@http(method: "DELETE", uri: "/calendar/todos/{todoId}/completions")
@tags(["Calendar Todos"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UncompleteCalendarTodo {
    input: CalendarTodoCompletionInput
    output: CalendarTodoCompletionOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Delete a calendar to-do
@idempotent
@http(method: "DELETE", uri: "/calendar/todos/{todoId}")
@tags(["Calendar Todos"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteCalendarTodo {
    input: DeleteCalendarTodoInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteCalendarTodoInput {
    @httpLabel
    @required
    todoId: Long
}

// =============================================================================
// CALENDAR HABIT OPERATIONS
// =============================================================================

/// Complete a habit for a day
@http(method: "POST", uri: "/calendar/days/{day}/habits/{habitId}/completions")
@tags(["Calendar Habits"])
@heyIdempotent(natural: true)
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CompleteHabit {
    input: HabitCompletionInput
    output: HabitCompletionOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure HabitCompletionInput {
    @httpLabel
    @required
    day: String

    @httpLabel
    @required
    habitId: Long
}

structure HabitCompletionOutput {
    @required
    recording: Recording
}

/// Uncomplete a habit for a day
@idempotent
@http(method: "DELETE", uri: "/calendar/days/{day}/habits/{habitId}/completions")
@tags(["Calendar Habits"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UncompleteHabit {
    input: HabitCompletionInput
    output: HabitCompletionOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

// =============================================================================
// CALENDAR TIME TRACK OPERATIONS
// =============================================================================

/// List tracked time — completed tracks only, newest-ended first.
///
/// A running track is not here; read that with GetOngoingTimeTrack. The next page, if
/// any, is a Link header, and the last page carries none, so a nil Link is the end of
/// the list rather than an error.
///
/// category_id narrows the list to one category and 404s if the calendar has no
/// category by that id.
///
/// The calendar's categories come back alongside the tracks, so showing or applying the
/// filter does not need ListTimeTrackCategories as well.
@readonly
@http(method: "GET", uri: "/calendar/time_tracks.json")
@tags(["Calendar Time Tracks"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(false)
operation ListTimeTracks {
    input: ListTimeTracksInput
    output: ListTimeTracksOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListTimeTracksInput {
    @httpQuery("page")
    page: String

    @httpQuery("category_id")
    category_id: Long
}

structure ListTimeTracksOutput {
    @required
    tracked_time: TrackedTime
}

/// The tracked-time index: a page of completed tracks, and every category they can be
/// filed under.
structure TrackedTime {
    time_tracks: RecordingList
    categories: TimeTrackCategoryList
}

/// Get the ongoing time track (404 = no active track; see ADR-004)
@readonly
@http(method: "GET", uri: "/calendar/ongoing_time_track.json")
@tags(["Calendar Time Tracks"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyEmptyOn(statusCodes: [404])
@heyUntrustedContent(false)
operation GetOngoingTimeTrack {
    output: GetOngoingTimeTrackOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetOngoingTimeTrackOutput {
    @required
    recording: Recording
}

/// Start a new time track. Takes no body: haystack's
/// Calendar::OngoingTimeTracksController#create ignores request parameters and
/// starts a track with defaults; use UpdateTimeTrack to set notes and category_title,
/// which also stops the track.
@http(method: "POST", uri: "/calendar/ongoing_time_track.json")
@tags(["Calendar Time Tracks"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation StartTimeTrack {
    output: StartTimeTrackOutput
    errors: [UnauthorizedError, ConflictError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure StartTimeTrackOutput {
    @required
    recording: Recording
}

/// Update a time track (stop by setting ends_at to current time).
///
/// Every update completes the track, whether or not ends_at is sent, so this cannot
/// be used to adjust a running track: it stops it.
///
/// Only the fields sent are written, so a partial update leaves the rest of the track
/// alone. A starts_at or ends_at the server cannot parse is a 400, not a 422.
@idempotent
// NOTE: The live path is /calendar/time_tracks/{id}.json, but Smithy forbids a
// literal after a label inside one segment. The generated client appends .json to
// extension-less paths at request time (see initGeneratedClient), so URIs that end
// in a label are written without it here.
@http(method: "PUT", uri: "/calendar/time_tracks/{timeTrackId}")
@tags(["Calendar Time Tracks"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateTimeTrack {
    input: UpdateTimeTrackInput
    output: UpdateTimeTrackOutput
    errors: [UnauthorizedError, BadRequestError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateTimeTrackInput {
    @httpLabel
    @required
    timeTrackId: Long

    @httpPayload
    @required
    body: UpdateTimeTrackRequestContent
}

/// Wire format: {calendar_time_track: {notes, category_title, starts_at, ends_at}}
structure UpdateTimeTrackRequestContent {
    @required
    calendar_time_track: UpdateTimeTrackPayload
}

structure UpdateTimeTrackPayload {
    /// Ignored by the server. A time track's title is the constant "Time Track";
    /// HEY dropped per-track titles in 2023. Kept for compatibility only.
    title: String

    notes: String

    /// Ignored by the server, which reads category_title instead. Kept for
    /// compatibility only.
    category: String

    /// Files the track under this category, creating the category if HEY does not
    /// have one by that name. Blank is a no-op, not a way to clear the category:
    /// once filed, a track can only be moved to another category, or left where it
    /// is by deleting the category itself.
    category_title: String

    starts_at: DateTime
    ends_at: DateTime
}

structure UpdateTimeTrackOutput {
    @required
    recording: Recording
}

// =============================================================================
// CALENDAR JOURNAL OPERATIONS
// =============================================================================

/// List journal entries newest first. The next page, if any, is a Link header.
/// Pass q to search journal entry content.
@readonly
@http(method: "GET", uri: "/calendar/journal_entries")
@tags(["Calendar Journal"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(false)
operation ListJournalEntries {
    input: ListJournalEntriesInput
    output: ListJournalEntriesOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListJournalEntriesInput {
    @httpQuery("page")
    page: String

    @httpQuery("q")
    q: String
}

structure ListJournalEntriesOutput {
    @required
    entries: RecordingList
}

/// Get journal entry for a day. A day with no entry answers 204 and no body, which every
/// SDK reads as no result (nil, None, null or undefined) rather than an error.
@readonly
@http(method: "GET", uri: "/calendar/days/{day}/journal_entry")
@tags(["Calendar Journal"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyEmptyOn(statusCodes: [204])
@heyUntrustedContent(false)
@heyResourceRoute(kind: "JournalEntry", dates: ["day"])
operation GetJournalEntry {
    input: JournalEntryInput
    output: GetJournalEntryOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure JournalEntryInput {
    @httpLabel
    @required
    day: String
}

structure GetJournalEntryOutput {
    @required
    recording: Recording
}

/// Update the journal entry for a day: writes it, creating it if the day has none, and
/// answers the entry as a recording. Empty content removes the entry instead, and HEY then
/// answers 204 with no body — which is not this shape, so send that through the SDK's own
/// journal wrapper rather than here.
@http(method: "PATCH", uri: "/calendar/days/{day}/journal_entry")
@tags(["Calendar Journal"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateJournalEntry {
    input: UpdateJournalEntryInput
    output: UpdateJournalEntryOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateJournalEntryOutput {
    @required
    recording: Recording
}

structure UpdateJournalEntryInput {
    @httpLabel
    @required
    day: String

    @httpPayload
    @required
    body: UpdateJournalEntryRequestContent
}

/// Wire format: {calendar_journal_entry: {content}}
structure UpdateJournalEntryRequestContent {
    @required
    calendar_journal_entry: JournalEntryPayload
}

structure JournalEntryPayload {
    @required
    content: String
}

// =============================================================================
// SEARCH OPERATIONS
// =============================================================================

/// Get the options the advanced search refine form offers.
///
/// Advanced search: message matches grouped by topic as the search page shows them —
/// the topic, its posting id, and the matching entries as summaries (no bodies; read a
/// message with GetMessage). Refinements are the same query parameters the page uses.
/// The next page, if any, is a Link header.
@readonly
@http(method: "GET", uri: "/advanced_search.json")
@tags(["Search"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation AdvancedSearch {
    input: AdvancedSearchInput
    output: AdvancedSearchOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure AdvancedSearchInput {
    /// The words to search for
    @httpQuery("q")
    q: String

    @httpQuery("page")
    page: String

    /// Refinements, e.g. refine[from], refine[to], refine[subject], refine[exact_phrase],
    /// refine[required], refine[any], refine[none], refine[date], refine[in], refine[label],
    /// refine[attachment] — passed through as the page sends them.
    @httpQuery("refine[from]")
    from: String

    @httpQuery("refine[to]")
    to: String

    @httpQuery("refine[subject]")
    subject: String

    @httpQuery("refine[exact_phrase]")
    exact_phrase: String

    @httpQuery("refine[required]")
    required: String

    @httpQuery("refine[any]")
    any: String

    @httpQuery("refine[none]")
    none: String

    @httpQuery("refine[date]")
    date: String

    @httpQuery("refine[in]")
    in: String

    @httpQuery("refine[label]")
    label: String

    @httpQuery("refine[attachment]")
    attachment: String
}

structure AdvancedSearchOutput {
    @required
    result: AdvancedSearchResult
}

structure AdvancedSearchResult {
    @required
    matches: SearchMatchList
}

/// One matching topic: the topic, your posting of it (if any), and the entries that matched.
structure SearchMatch {
    @required
    topic: Topic
    posting_id: Long
    entries: EntryList
}

list SearchMatchList {
    member: SearchMatch
}

/// The advanced search refine form's options: boxes, date ranges, labels and attachment kinds.
@readonly
@http(method: "GET", uri: "/advanced_search_filters.json")
@tags(["Search"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetAdvancedSearchFilters {
    output: GetAdvancedSearchFiltersOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetAdvancedSearchFiltersOutput {
    @required
    filters: AdvancedSearchFilters
}

// =============================================================================
// POSTINGS — mark seen/unseen, move between boxes, trash, mute (all bulk)
// =============================================================================

/// Mark postings as seen
@http(method: "POST", uri: "/postings/seen.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MarkPostingsSeen {
    input: MarkPostingsInput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// Mark postings as unseen
@http(method: "POST", uri: "/postings/unseen.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MarkPostingsUnseen {
    input: MarkPostingsInput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure MarkPostingsInput {
    @httpPayload
    @required
    body: MarkPostingsRequestContent
}

structure MarkPostingsRequestContent {
    @required
    posting_ids: PostingIdList
}

/// Move postings to a box (bulk).
/// Mirrors HEY's Postings::MovesController: `posting_ids` plus the target `box_id`
/// (an ID from ListBoxes; the box `kind` field identifies imbox, feedbox, asidebox,
/// laterbox, trailbox). Responds 204 No Content.
@http(method: "POST", uri: "/postings/moves.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MovePostings {
    input: MovePostingsInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure MovePostingsInput {
    @httpPayload
    @required
    body: MovePostingsRequestContent
}

structure MovePostingsRequestContent {
    @required
    posting_ids: PostingIdList

    @required
    box_id: Long
}

/// Move postings to the trash (bulk).
/// Mirrors HEY's Postings::TrashController. For JSON requests the server treats
/// the removal decision as made (shared topics: your access is removed).
/// Responds 204 No Content.
@http(method: "POST", uri: "/postings/trash.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation TrashPostings {
    input: TrashPostingsInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure TrashPostingsInput {
    @httpPayload
    @required
    body: TrashPostingsRequestContent
}

structure TrashPostingsRequestContent {
    @required
    posting_ids: PostingIdList

    /// Omitted, JSON requests default to removing only your own access from shared topics.
    /// "false" trashes them for everyone instead.
    remove_access: String
}

/// Mute postings (bulk) — stop notifications for their threads.
/// Mirrors HEY's Postings::MutingsController#create. Responds 201 Created.
@http(method: "POST", uri: "/postings/mutings.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MutePostings {
    input: MarkPostingsInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Unmute postings (bulk).
/// Mirrors HEY's Postings::MutingsController#destroy. `posting_ids` is sent as a
/// comma-separated query string because DELETE carries no body. Responds 201 Created.
@idempotent
@http(method: "DELETE", uri: "/postings/mutings.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UnmutePostings {
    input: UnmutePostingsInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure UnmutePostingsInput {
    /// Comma-separated posting IDs, e.g. "123,456"
    @httpQuery("posting_ids")
    @required
    posting_ids: String
}

// =============================================================================
// SHARED SHAPES — added for the 1.0 coverage pass
// =============================================================================

/// Sticky — a note on the stickies board
structure Sticky {
    @required
    id: Long

    body: String
    size: String
    created_at: DateTime
    updated_at: DateTime
}

list StickyList {
    member: Sticky
}

/// BoxGroup — a Set Aside group. The API only ever returns the id.
structure BoxGroup {
    @required
    id: Long
}

list BoxGroupList {
    member: BoxGroup
}

/// BoxGroupsResponse — the wrapper the groups index answers with
structure BoxGroupsResponse {
    box_groups: BoxGroupList
}

/// BoxGroupWithPostings — a Set Aside group with one page of the postings in it
structure BoxGroupWithPostings {
    @required
    id: Long

    box_id: Long
    postings: PostingList
}

/// FolderWithPostings — folder detail with the postings filed in it
structure FolderWithPostings {
    @required
    id: Long

    name: String
    created_at: DateTime
    updated_at: DateTime
    app_url: String
    postings: PostingList
}

/// ClearanceSummary — The Screener's pending count, and the queue itself when asked for
///
/// clearances is only present when the read passes include_clearances. Without it HEY
/// answers the count alone, which is what its own apps sync.
structure ClearanceSummary {
    pending_clearances_count: Integer
    signed_stream_name: String
    clearances: ClearanceList
}

/// MessageDraft — a prefilled compose payload (forward, reply). Unsent, so it has no id.
structure MessageDraft {
    url: String
    creator: Contact
    sender: Contact
    is_reply: Boolean
    subject: String
    content: String
    addressed: Addressed
    show_addressed_selector: Boolean
    posting: MessagePostingContext
    addressed_sender: AddressedSender
}

/// Posting ids as a comma-joined string, for verbs that carry no body
string PostingIdsParam

/// List the unseen postings inside a bundle posting.
///
/// A bundle posting groups one contact's unseen mail; this is its contents — the member
/// postings, newest first, paged by cursor like a box. The posting must be a bundle.
@readonly
@http(method: "GET", uri: "/postings/{postingId}/bundles/unseen.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "BundleUnseenPostings")
operation GetBundleUnseenPostings {
    input: GetBundleUnseenPostingsInput
    output: GetBundleUnseenPostingsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetBundleUnseenPostingsInput {
    @httpLabel
    @required
    postingId: Long

    @httpQuery("page")
    page: String
}

structure GetBundleUnseenPostingsOutput {
    @required
    contact: Contact

    @required
    postings: PostingList
}

// =============================================================================
// POSTINGS — bulk actions across a selection
// =============================================================================

/// Mark a selection of postings as spam.
///
/// Over ten postings the server hands the work to a background job, so the effect is
/// eventually consistent.
@http(method: "POST", uri: "/postings/spam.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MarkPostingsSpam {
    input: MarkPostingsInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// A posting selection carried in the query string, for verbs that send no body
structure PostingSelectionInput {
    @httpQuery("posting_ids")
    @required
    posting_ids: PostingIdsParam
}

/// Add a selection of postings to a Set Aside group
@http(method: "POST", uri: "/postings/box_groups.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation AddPostingsToBoxGroup {
    input: AddPostingsToBoxGroupInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure AddPostingsToBoxGroupInput {
    @httpPayload
    @required
    body: AddPostingsToBoxGroupRequestContent
}

structure AddPostingsToBoxGroupRequestContent {
    @required
    posting_ids: PostingIdList

    @required
    box_id: Long

    @required
    box_group_id: Long
}

/// Remove a selection of postings from their Set Aside group
@idempotent
@http(method: "DELETE", uri: "/postings/box_groups.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation RemovePostingsFromBoxGroup {
    input: PostingSelectionInput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// File a selection of postings into an existing folder (label)
@http(method: "POST", uri: "/postings/filings.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation FilePostings {
    input: FilePostingsInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure FilePostingsInput {
    @httpPayload
    @required
    body: FilePostingsRequestContent
}

structure FilePostingsRequestContent {
    @required
    posting_ids: PostingIdList

    @required
    folder_id: Long
}

/// Remove a selection of postings from a folder, or from every folder when folder_id is omitted
@idempotent
@http(method: "DELETE", uri: "/postings/filings.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UnfilePostings {
    input: UnfilePostingsInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure UnfilePostingsInput {
    @httpQuery("posting_ids")
    @required
    posting_ids: PostingIdsParam

    @httpQuery("folder_id")
    folder_id: Long
}

/// Create a folder (label) and file a selection of postings into it
@http(method: "POST", uri: "/postings/folders.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateFolderForPostings {
    input: CreateFolderForPostingsInput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateFolderForPostingsInput {
    @httpPayload
    @required
    body: CreateFolderForPostingsRequestContent
}

/// Wire format: {posting_ids: [...], folder: {name, status}}
structure CreateFolderForPostingsRequestContent {
    @required
    posting_ids: PostingIdList

    @required
    folder: FolderPayload
}

structure FolderPayload {
    @required
    name: String

    status: String
}

/// Pop a selection of postings out of Bubble Up
@idempotent
@http(method: "DELETE", uri: "/postings/bubble_up.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CancelPostingsBubbleUp {
    input: PostingSelectionInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Bubble a selection of postings up right now
@http(method: "POST", uri: "/postings/bulk_bubble_up_now.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation BubbleUpPostingsNow {
    input: MarkPostingsInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Schedule a selection of postings to Bubble Up.
///
/// HEY's scheduler takes a `slot` — today, tomorrow, weekend, next_week, surprise_me
/// or custom — and a custom slot also carries the `date` (YYYY-MM-DD) to Bubble Up on,
/// at HEY's morning hour. The today slot lands at HEY's evening hour of the current
/// day instead, and both hours are UTC over JSON. An unknown slot, or a custom slot
/// without a date, is a server error rather than a validation response, so callers
/// check both first. Responds 201 Created.
@http(method: "POST", uri: "/postings/bubble_up.json")
@tags(["Postings"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation SchedulePostingsBubbleUp {
    input: SchedulePostingsBubbleUpInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure SchedulePostingsBubbleUpInput {
    @httpPayload
    @required
    body: SchedulePostingsBubbleUpRequestContent
}

structure SchedulePostingsBubbleUpRequestContent {
    @required
    posting_ids: PostingIdList

    @required
    slot: String

    date: String
}

// =============================================================================
// TOPIC STATUS AND MOVES
// =============================================================================

/// Trash a topic.
///
/// A shared topic redirects to the removal confirmation page unless confirm_destroy is set,
/// so always pass it when trashing something that might be shared. HEY answers a trashing
/// with 204. No SDK follows a write's redirect, so the generated operation answers the
/// confirmation redirect as an API error carrying its status, and the Go, Rust, Kotlin and
/// Swift conveniences as a usage error asking for confirm_destroy.
@idempotent
@http(method: "PUT", uri: "/topics/{topicId}/status/trashed.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation TrashTopic {
    input: TrashTopicInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure TrashTopicInput {
    @httpLabel
    @required
    topicId: Long

    @httpQuery("confirm_destroy")
    confirm_destroy: String
}

/// Restore a topic from the trash or the catch-all. The entries trashed with it come back
/// too, a draft among them as a draft.
///
/// Open-world: a draft keeps its schedule in the trash, so a restored scheduled draft goes
/// when it comes due; a scoped token needs send for that, as well as write. Not resent after a
/// failure, as no open-world write is. Unlike RestoreEntry, this does not first settle a send
/// Undo Send holds: a held message DeleteMessage trashed comes back a draft with its send still
/// pending, and HEY sends it when the hold ends. Restore such a message with RestoreEntry first.
@http(method: "PUT", uri: "/topics/{topicId}/status/active.json")
@tags(["Topics"])
@heyIdempotent(natural: false)
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation RestoreTopic {
    input: TopicStatusInput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Call back the last message the caller sent on a topic, while Undo Send still holds it
/// (Topics::UndoSendsController#create). The message returns to Drafts, unsent. HEY picks
/// the message: the caller's last delayed entry on the topic, which need not be the one a
/// caller has in mind when two were sent to one thread within the delay. A reply that broke
/// out into a thread of its own is called back on that thread, the one SentMessage's
/// topic_id names. It goes back to the thread it answered while the caller can still see that
/// thread, and the breakout thread is deleted once that leaves it empty; otherwise it stays a
/// draft on the breakout thread.
///
/// HEY answers a success with a redirect and no body, 303 to the draft: /messages/{entryId}/edit
/// for a new message, /topics/{topicId}?expanded_draft={entryId} for a reply. That Location
/// is the only place HEY names the entry it called back. No SDK follows a write's redirect,
/// so the generated method answers the 303 as an API error whose status is 303, and that
/// status is the undo having gone through; the Go, Rust, Kotlin and Swift conveniences read
/// its Location and answer the entry.
/// With nothing left to call back (the delay ran out and the message went, or none was held)
/// HEY answers 400 and changes nothing. A scoped token needs write.
///
/// Never sent again after a failure: a second undo calls back the next delayed entry.
@http(method: "POST", uri: "/topics/{topicId}/undo_send.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 1, baseDelayMs: 1000, backoff: "exponential", retryOn: [])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UndoTopicSend {
    input: TopicStatusInput
    errors: [BadRequestError, UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Mark a topic as not spam. HEY makes the thread active from whatever status it is in, the
/// trash included, approves its sender for everyone who can see it, and releases every other
/// spam thread from that sender that the caller can see. A thread already active is left as
/// it is. Marking a thread that was spam can also excuse its sender from the mail-analysis
/// warnings this message raised, so later mail from them is not flagged the same way.
///
/// Open-world: a thread brought out of the trash can hold a draft scheduled to send, which
/// HEY holds back only while its thread is in the trash, so the draft goes when it comes
/// due. Not resent after a failure, as no open-world write is. Not destructive: marking the
/// thread spam again (MarkEntrySpam) puts it back, and screening the sender out reverses the
/// approval.
@http(method: "PUT", uri: "/topics/{topicId}/status/ham.json")
@tags(["Topics"])
@heyIdempotent(natural: false)
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation MarkTopicHam {
    input: TopicStatusInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure TopicStatusInput {
    @httpLabel
    @required
    topicId: Long
}

/// Empty the trash. Runs synchronously, so it can take a while on a large mailbox.
@idempotent
@http(method: "DELETE", uri: "/topics/trash/all.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation EmptyTrash {
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// Empty the spam box. Runs synchronously, so it can take a while on a large mailbox.
@idempotent
@http(method: "DELETE", uri: "/topics/spam/all.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation EmptySpam {
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// Delete one thread from Spam, as emptying Spam does for each of its threads. A thread that has
/// left Spam since (marked not spam, say) is left alone, and the call still succeeds, so a
/// client can delete exactly the threads the person saw in Spam and nothing that arrived later.
@idempotent
@http(method: "POST", uri: "/topics/{topicId}/spam_deletion.json", code: 204)
@tags(["Topics"])
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteSpamTopic {
    input: DeleteSpamTopicInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteSpamTopicInput {
    @httpLabel
    @required
    topicId: Long
}

/// Move a topic to another box.
///
/// Answers 204 without moving anything when the acting user has no posting for the topic.
@http(method: "POST", uri: "/topics/{topicId}/moves.json")
@tags(["Topics"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MoveTopic {
    input: MoveTopicInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure MoveTopicInput {
    @httpLabel
    @required
    topicId: Long

    @httpPayload
    @required
    body: MoveTopicRequestContent
}

structure MoveTopicRequestContent {
    @required
    box_id: Long
}

// =============================================================================
// ENTRY STATUS AND FORWARDS
// =============================================================================

/// Mark an entry as spam. The whole thread goes to spam with it. When the thread was
/// active, HEY also drops every mail-analysis exception its sender had earned, so their mail
/// is flagged again as it was before anyone vouched for it; marking the thread not spam
/// (MarkTopicHam) stores at most this thread's exception again, never the others, so this is
/// destructive. The sender is screened out for the acting user when every thread from them
/// that the user can see is spam.
///
/// Open-world: before it changes anything HEY sends on an entry Undo Send still holds, as it
/// does before every entry status change, so marking a message the caller has just sent
/// delivers it now rather than calling it back (UndoTopicSend calls a send back). Not resent
/// after a failure, as no open-world write is.
///
/// HEY acknowledges the mark with 204 and no body, and only that. A held message HEY may not
/// send, or one addressed to nobody, goes back to Drafts unsent and the mark goes on. When the
/// send fails any other way, HEY marks nothing, keeps holding the message, and answers a
/// redirect to the draft's editor (/messages/{entryId}/edit); an account whose family
/// organizer has to reactivate it is answered with a redirect too. Neither is a mark, so this
/// follows no redirect: a 3xx is an error carrying its status.
@http(method: "PUT", uri: "/entries/{entryId}/status/spam.json")
@tags(["Entries"])
@heyIdempotent(natural: false)
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation MarkEntrySpam {
    input: EntryStatusInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Restore an entry: HEY makes it active again if it was ever sent or received, and a draft
/// otherwise, whatever status it is in. A trashed message returns to its thread and a
/// trashed draft is a draft again; an entry in spam comes back the same way, and a message
/// coming back active is entered into its thread again as when it first arrived, which can
/// approve the people it was addressed to. HEY changes the entry's status, not its
/// thread's.
///
/// The entry alone is restored, never its topic. A draft that was the only entry of its
/// topic took the topic to the trash with it (DeleteDraft), and restoring just the entry
/// leaves a draft on a trashed topic, which HEY empties from the trash with the rest:
/// restore that one with RestoreTopic, which brings back the topic and the draft together.
/// This operation is for a draft trashed out of a thread that stayed, which RestoreTopic
/// leaves in the trash.
///
/// Open-world, on two counts. Before it changes anything HEY sends on an entry Undo Send
/// still holds, as it does before every entry status change, so this is not a way to call a
/// send back (UndoTopicSend is); the delivery makes the thread active. HEY sends only a draft,
/// though: a held message DeleteMessage trashed is not sent, its pending send is dropped, and
/// it comes back an unsent draft. And a draft keeps its
/// schedule in the trash, so a restored scheduled draft goes when it comes due; a scoped
/// token needs send for that, as well as write. Not resent after a failure, as no open-world
/// write is.
///
/// HEY answers a restore with a redirect and no body, 302 or 303 to the entry's thread,
/// /topics/{topicId}. A held message HEY may not send, or one addressed to nobody, goes back
/// to Drafts unsent and the restore goes on. HEY answers with other redirects when it
/// restored nothing: to the draft's editor (/messages/{entryId}/edit) when the send of a
/// message Undo Send holds failed any other way, which it keeps holding, and to the family
/// reactivation page when the
/// account's family organizer has to reactivate it. So this follows no redirect, and a 3xx
/// is an error carrying its status; only a redirect to /topics/{topicId}, the thread alone,
/// is the restore. The Go, Rust, Kotlin and Swift conveniences read the Location and answer
/// a restore or an error that says which; TypeScript's error carries the Location for a
/// redirect on the API's origin.
@http(method: "PUT", uri: "/entries/{entryId}/status/active.json")
@tags(["Entries"])
@heyIdempotent(natural: false)
@heyNoRedirect
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation RestoreEntry {
    input: EntryStatusInput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure EntryStatusInput {
    @httpLabel
    @required
    entryId: Long
}

/// Get a prefilled forward of an entry, as HEY's own Forward builds it: a "Fwd:" subject,
/// blank recipients, and content holding the Name Tag of the address it goes from, if any,
/// then a "---------- Forwarded message ---------" header naming From, Date, Subject and To,
/// the original body in a blockquote, and each of the original's top-level files as a Trix
/// `<figure data-trix-attachment>` naming its stored blob by sgid.
///
/// A forward starts a new thread of the person's own: fill in the recipients and send the
/// content with CreateMessage, not CreateReply. CreateMessage attaches the files those
/// figures name, the original's own rather than copies, so nothing is uploaded again; remove
/// a figure to leave its file out, as deleting it in HEY's composer does. The sending address
/// is picked as for a reply, the one the original came to: the prefill's sender, or its
/// creator when it names none, is the acting_sender_id to send it as.
///
/// A scoped token needs read here; a HEY that predates that declaration refuses every scoped
/// token with insufficient_scope. Saving the forward takes write, and sending it send and
/// read, as for any CreateMessage.
@readonly
@http(method: "GET", uri: "/entries/{entryId}/forwards/new.json")
@tags(["Entries"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation NewEntryForward {
    input: EntryStatusInput
    output: NewEntryForwardOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure NewEntryForwardOutput {
    @required
    forward: MessageDraft
}

// =============================================================================
// BULK REPLY
// =============================================================================

/// Work out which entries a bulk reply would answer. HEY replies to the last replyable
/// entry of each thread, skipping threads with no reply address, so the postings you hold
/// are not the entries you send to — this resolves them.
@readonly
@http(method: "GET", uri: "/bulk_replies/new.json")
@tags(["Bulk Reply"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation NewBulkReply {
    input: NewBulkReplyInput
    output: NewBulkReplyOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure NewBulkReplyInput {
    /// The postings to reply to, comma separated.
    @httpQuery("posting_ids")
    @required
    posting_ids: String
}

structure NewBulkReplyOutput {
    @required
    draft: BulkReplyDraft
}

/// The reply as HEY would send it: the prefilled content and the entries it goes to.
structure BulkReplyDraft {
    /// The prefilled body — the name tag when every thread is on the same account.
    @required
    content: String

    @required
    entries: BulkReplyEntryList
}

list BulkReplyEntryList {
    member: BulkReplyEntry
}

/// One thread a bulk reply answers, with the recipients that thread's reply goes to.
structure BulkReplyEntry {
    @required
    id: Long

    @required
    topic_id: Long

    @required
    topic_name: String

    @required
    addressed: Addressed
}

/// Send one reply to every entry. Answers what was sent, not the replies themselves:
/// delivery is queued, and delayed while undo is still possible.
@http(method: "POST", uri: "/bulk_replies.json", code: 201)
@tags(["Bulk Reply"])
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation CreateBulkReply {
    input: CreateBulkReplyInput
    output: CreateBulkReplyOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateBulkReplyInput {
    @httpPayload
    @required
    body: BulkReplyRequestContent
}

/// Wire format: {entry_ids: [...], message: {content}}
structure BulkReplyRequestContent {
    @required
    entry_ids: PostingIdList

    @required
    message: BulkReplyMessagePayload
}

structure BulkReplyMessagePayload {
    @required
    content: String
}

structure CreateBulkReplyOutput {
    @required
    delivery: BulkReplyDelivery
}

structure BulkReplyDelivery {
    @required
    id: Long

    @required
    entries_count: Integer

    /// True while the send is held open for undo.
    @required
    delayed: Boolean

    /// Where to POST to call the replies back, present only while delayed.
    undo_send_url: String
}

// =============================================================================
// CONTACT BUNDLES AND SCREENING
// =============================================================================

/// Bundle a contact so their mail arrives grouped
@http(method: "POST", uri: "/contacts/{contactId}/bundle.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation BundleContact {
    input: ContactActionInput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Stop bundling a contact's mail
@idempotent
@http(method: "DELETE", uri: "/contacts/{contactId}/bundle.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UnbundleContact {
    input: ContactActionInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ContactActionInput {
    @httpLabel
    @required
    contactId: Long
}

/// Screen a contact in or out. Status is "approved" or "denied".
@idempotent
@http(method: "PATCH", uri: "/contacts/{contactId}/clearance.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateContactClearance {
    input: UpdateContactClearanceInput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateContactClearanceInput {
    @httpLabel
    @required
    contactId: Long

    @httpPayload
    @required
    body: UpdateContactClearanceRequestContent
}

/// Wire format: {status: "approved"|"denied"} — top level, not nested under a clearance key.
structure UpdateContactClearanceRequestContent {
    @required
    status: String
}

/// Merge contacts into this one: each merged contact becomes an alias of it, and its email
/// address and mail go with it. HEY merges up to three at a time and names the rest unmerged.
/// A 422 merges nobody: none of the contacts can be merged into this one. HEY has no unmerge.
@http(method: "POST", uri: "/contacts/{contactId}/merges.json", code: 200)
@tags(["Contacts"])
@heyNoRedirect
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation MergeContacts {
    input: MergeContactsInput
    output: MergeContactsOutput
    errors: [BadRequestError, UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure MergeContactsInput {
    @httpLabel
    @required
    contactId: Long

    @httpPayload
    @required
    body: MergeContactsRequestContent
}

/// Wire format: {merging_contact_ids: [id, ...]}.
structure MergeContactsRequestContent {
    @required
    merging_contact_ids: ContactIdList
}

structure MergeContactsOutput {
    /// The contact the others were merged into.
    @required
    contact: Contact

    @required
    merged_contact_ids: ContactIdList

    /// Contacts asked for and not merged: past HEY's three, or not mergeable.
    @required
    unmerged_contact_ids: ContactIdList
}

/// Get a contact import: how far HEY got reading its vCard file. status is "pending",
/// "processing", "processed" or "failed"; processed_cards_count of cards_count are read.
@readonly
@http(method: "GET", uri: "/contacts/imports/{importId}")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
@heyResourceRoute(kind: "ContactImport")
operation GetContactImport {
    input: GetContactImportInput
    output: GetContactImportOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetContactImportInput {
    @httpLabel
    @required
    importId: Long
}

structure GetContactImportOutput {
    @httpPayload
    @required
    contactImport: ContactImport
}

structure ContactImport {
    @required
    id: Long

    @required
    status: String

    created_at: DateTime
    updated_at: DateTime

    @required
    processed_cards_count: Integer

    @required
    cards_count: Integer

    app_url: String
}

/// Get The Screener — the pending count, and the senders waiting when asked for them
@readonly
@http(method: "GET", uri: "/clearances.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Clearances")
operation GetClearances {
    input: GetClearancesInput
    output: GetClearancesOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetClearancesInput {
    @httpQuery("include_clearances")
    include_clearances: Boolean

    @httpQuery("page")
    page: String
}

structure GetClearancesOutput {
    @required
    summary: ClearanceSummary
}

/// Screen a sender in or out of The Screener
///
/// designation_box_id files everything they send into that box instead of the Imbox.
/// spam marks what is already waiting as spam and trains the filter on it.
@idempotent
@http(method: "PATCH", uri: "/clearances/{clearanceId}")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation UpdateClearance {
    input: UpdateClearanceInput
    output: UpdateClearanceOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure UpdateClearanceInput {
    @httpLabel
    @required
    clearanceId: Long

    @httpPayload
    @required
    body: UpdateClearanceRequestContent
}

/// Wire format: {status: "approved"|"denied"} — top level, not nested under a clearance key.
structure UpdateClearanceRequestContent {
    @required
    status: String

    designation_box_id: Long
    spam: Boolean
    mark_topics_as_seen: Boolean
}

structure UpdateClearanceOutput {
    @required
    clearance: Clearance
}

/// Screen several senders out at once. ids is a comma-separated list.
@idempotent
@http(method: "PATCH", uri: "/clearances/bulk.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation BulkUpdateClearances {
    input: BulkUpdateClearancesInput
    output: BulkUpdateClearancesOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure BulkUpdateClearancesInput {
    @httpPayload
    @required
    body: BulkUpdateClearancesRequestContent
}

structure BulkUpdateClearancesRequestContent {
    @required
    ids: String

    @required
    status: String

    spam: Boolean
}

structure BulkUpdateClearancesOutput {
    @required
    response: ClearanceListResponse
}

/// Clear The Screener — every pending sender is punted and reexamined on their next email
@http(method: "POST", uri: "/clearances/punt.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation PuntClearances {
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

/// The senders already screened in or out
@readonly
@http(method: "GET", uri: "/my/clearances.json")
@tags(["Contacts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
operation GetMyClearances {
    input: PagedInput
    output: GetMyClearancesOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure GetMyClearancesOutput {
    @required
    response: ClearanceListResponse
}

/// Rescreen a sender who was already screened in or out
@idempotent
@http(method: "PATCH", uri: "/my/clearances/{clearanceId}")
@tags(["Contacts"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation UpdateMyClearance {
    input: UpdateMyClearanceInput
    output: UpdateMyClearanceOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure UpdateMyClearanceInput {
    @httpLabel
    @required
    clearanceId: Long

    @httpPayload
    @required
    body: UpdateMyClearanceRequestContent
}

structure UpdateMyClearanceRequestContent {
    @required
    status: String
}

structure UpdateMyClearanceOutput {
    @required
    clearance: Clearance
}

// =============================================================================
// BOX DESIGNATIONS, GROUPS AND OBSERVATION
// =============================================================================

/// Designate a contact to a box, so everything they send lands there
@http(method: "POST", uri: "/boxes/{boxId}/designations.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateBoxDesignation {
    input: CreateBoxDesignationInput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure CreateBoxDesignationInput {
    @httpLabel
    @required
    boxId: Long

    @httpPayload
    @required
    body: CreateBoxDesignationRequestContent
}

structure CreateBoxDesignationRequestContent {
    @required
    contact_id: Long
}

/// Remove a designation from a box. The id is the designation's, not the contact's.
@idempotent
@http(method: "DELETE", uri: "/boxes/{boxId}/designations/{designationId}")
@tags(["Boxes"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteBoxDesignation {
    input: DeleteBoxDesignationInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteBoxDesignationInput {
    @httpLabel
    @required
    boxId: Long

    @httpLabel
    @required
    designationId: Long
}

/// Read what changed among a box's postings since a point in time.
///
/// This is the incremental sync feed the mail clients follow rather than re-reading a
/// box. `since` is an ISO 8601 timestamp with milliseconds and is exclusive, and `v` is
/// the client's contract version — the server answers 409 when the caller is too far
/// behind for an increment to carry the difference, which means read the box in full
/// instead. A box's own `posting_changes_url` carries the `since` and `v` to start from,
/// and the `Link` header names the next page while one remains and the next `since`
/// cursor on the last page.
@readonly
@http(method: "GET", uri: "/boxes/{boxId}/postings/changes.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count", pageParameter: "page")
@heyUntrustedContent(true)
operation GetBoxPostingChanges {
    input: GetBoxPostingChangesInput
    output: GetBoxPostingChangesOutput
    errors: [UnauthorizedError, NotFoundError, ConflictError, InternalServerError, ServiceUnavailableError]
}

structure GetBoxPostingChangesInput {
    @httpLabel
    @required
    boxId: Long

    @httpQuery("since")
    @required
    since: String

    @httpQuery("v")
    v: String

    @httpQuery("page")
    page: String

    @httpQuery("per_page")
    per_page: String
}

structure GetBoxPostingChangesOutput {
    added: PostingList

    updated: PostingList

    deleted: DeletedPostingList
}

/// DeletedPosting — the stub the changes feed answers with for a posting that is gone
structure DeletedPosting {
    @required
    id: Long

    box_id: Long
    deleted_at: DateTime
}

list DeletedPostingList {
    member: DeletedPosting
}

/// List the Set Aside groups in a box
@readonly
@http(method: "GET", uri: "/boxes/{boxId}/groups.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListBoxGroups {
    input: BoxGroupsInput
    output: ListBoxGroupsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure BoxGroupsInput {
    @httpLabel
    @required
    boxId: Long
}

structure ListBoxGroupsOutput {
    @required
    response: BoxGroupsResponse
}

/// Read one Set Aside group with the postings in it.
///
/// The postings are paged like a folder's: newest observed first, 30 to a page, with the
/// next page in the Link header and the total in X-Total-Count.
@readonly
@http(method: "GET", uri: "/boxes/{boxId}/groups/{groupId}")
@tags(["Boxes"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "BoxGroup")
operation GetBoxGroup {
    input: GetBoxGroupInput
    output: GetBoxGroupOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetBoxGroupInput {
    @httpLabel
    @required
    boxId: Long

    @httpLabel
    @required
    groupId: Long

    @httpQuery("page")
    page: String
}

structure GetBoxGroupOutput {
    @required
    group: BoxGroupWithPostings
}

/// Create a Set Aside group out of a selection of postings.
///
/// This endpoint does not split a comma-joined posting_ids string — send an array.
@http(method: "POST", uri: "/boxes/{boxId}/groups.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateBoxGroup {
    input: CreateBoxGroupInput
    output: CreateBoxGroupOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure CreateBoxGroupInput {
    @httpLabel
    @required
    boxId: Long

    @httpPayload
    @required
    body: CreateBoxGroupRequestContent
}

structure CreateBoxGroupRequestContent {
    @required
    posting_ids: PostingIdList
}

structure CreateBoxGroupOutput {
    @required
    group: BoxGroup
}

/// Break up a Set Aside group, moving its postings back to Previously Seen
@idempotent
@http(method: "DELETE", uri: "/boxes/{boxId}/groups/{groupId}")
@tags(["Boxes"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteBoxGroup {
    input: DeleteBoxGroupInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteBoxGroupInput {
    @httpLabel
    @required
    boxId: Long

    @httpLabel
    @required
    groupId: Long
}

/// Mark everything in a box as seen. The work is queued, so the effect is eventually consistent.
@http(method: "POST", uri: "/boxes/{boxId}/observation.json")
@tags(["Boxes"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MarkBoxSeen {
    input: MarkBoxSeenInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure MarkBoxSeenInput {
    @httpLabel
    @required
    boxId: Long
}

// =============================================================================
// FOLDERS
// =============================================================================

/// Get a folder (label) and the postings filed in it
@readonly
@http(method: "GET", uri: "/folders/{folderId}")
@tags(["Folders"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Folder")
operation GetFolder {
    input: GetFolderInput
    output: GetFolderOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetFolderInput {
    @httpLabel
    @required
    folderId: Long

    @httpQuery("page")
    page: String
}

structure GetFolderOutput {
    @required
    folder: FolderWithPostings
}

/// Create a folder (label) on its own, with no postings filed in it. A name that's already a
/// label answers that label (200) rather than making a second; a new one answers 201. Both
/// return the label.
@http(method: "POST", uri: "/folders", code: 201)
@tags(["Folders"])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateFolder {
    input: CreateFolderInput
    output: FolderWriteOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateFolderInput {
    @httpPayload
    @required
    body: CreateFolderRequestContent
}

/// Wire format: {folder: {name}}
structure CreateFolderRequestContent {
    @required
    folder: FolderParams
}

structure FolderParams {
    @required
    name: String
}

/// The written folder.
structure FolderWriteOutput {
    @required
    folder: Folder
}

// =============================================================================
// COLLECTIONS
// =============================================================================

/// List collections
@readonly
@http(method: "GET", uri: "/collections.json")
@tags(["Collections"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListCollections {
    output: ListCollectionsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListCollectionsOutput {
    @required
    collections: CollectionList
}

/// Get a collection and one page of its active, accessible threads
@readonly
@http(method: "GET", uri: "/collections/{collectionId}")
@tags(["Collections"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
@heyResourceRoute(kind: "Collection")
operation GetCollection {
    input: GetCollectionInput
    output: GetCollectionOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetCollectionInput {
    @httpLabel
    @required
    collectionId: Long

    @httpQuery("page")
    page: String
}

structure GetCollectionOutput {
    @required
    collection: CollectionWithPostings
}

/// Create a collection. Without an account_id, HEY uses your first account. Returns the new
/// collection.
///
/// HEY's account guards answer a write for an account that needs attention with a 303 to an
/// account page; this follows no redirect, so the 3xx is an error carrying its status.
@http(method: "POST", uri: "/collections", code: 201)
@tags(["Collections"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateCollection {
    input: CreateCollectionInput
    output: CollectionWriteOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateCollectionInput {
    @httpPayload
    @required
    body: CreateCollectionRequestContent
}

/// Wire format: {account_id, collection: {name, summary}}
structure CreateCollectionRequestContent {
    account_id: Long

    @required
    collection: CollectionParams
}

structure CollectionParams {
    @required
    name: String
    summary: String
}

/// The written collection.
structure CollectionWriteOutput {
    @required
    collection: Collection
}

/// File a topic into a collection. Returns no content.
///
/// HEY's account guards answer a write for an account that needs attention with a 303 to an
/// account page; this follows no redirect, so the 3xx is an error carrying its status.
@idempotent
@http(method: "POST", uri: "/topics/{topicId}/collecting", code: 204)
@tags(["Collections"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateTopicCollecting {
    input: TopicCollectingInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Take a topic back out of a collection. A shadowed topic is left alone. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/topics/{topicId}/collecting", code: 204)
@tags(["Collections"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteTopicCollecting {
    input: TopicCollectingInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure TopicCollectingInput {
    @httpLabel
    @required
    topicId: Long

    @httpQuery("collection_id")
    @required
    collectionId: Long
}

/// Rename a collection or change its summary
@idempotent
@http(method: "PATCH", uri: "/collections/{collectionId}")
@tags(["Collections"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateCollection {
    input: UpdateCollectionInput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateCollectionInput {
    @httpLabel
    @required
    collectionId: Long

    @httpPayload
    @required
    body: UpdateCollectionRequestContent
}

/// Delete a collection. The threads in it are left alone. Returns no content.
///
/// HEY's account guards answer a write for an account that needs attention with a 303 to an
/// account page before anything is deleted; that page would read as a success, so this follows
/// no redirect and the 3xx is an error carrying its status.
@idempotent
@http(method: "DELETE", uri: "/collections/{collectionId}", code: 204)
@tags(["Collections"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteCollection {
    input: DeleteCollectionInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteCollectionInput {
    @httpLabel
    @required
    collectionId: Long
}

/// Wire format: {collection: {name, summary}}
structure UpdateCollectionRequestContent {
    @required
    collection: CollectionPayload
}

structure CollectionPayload {
    name: String
    summary: String
}

// =============================================================================
// STICKIES
// =============================================================================

/// List stickies, newest position first
@readonly
@http(method: "GET", uri: "/stickies.json")
@tags(["Stickies"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListStickies {
    input: ListStickiesInput
    output: ListStickiesOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListStickiesInput {
    /// Clamped server-side to 1..100
    @httpQuery("limit")
    limit: Integer
}

structure ListStickiesOutput {
    @required
    stickies: StickyList
}

/// Write a new sticky
@http(method: "POST", uri: "/stickies.json")
@tags(["Stickies"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateSticky {
    input: CreateStickyInput
    output: StickyOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateStickyInput {
    @httpPayload
    @required
    body: StickyRequestContent
}

/// Wire format: {sticky: {body, size}}. Size is "small", "medium" or "large".
structure StickyRequestContent {
    @required
    sticky: StickyPayload
}

structure StickyPayload {
    body: String
    size: String
}

structure StickyOutput {
    @required
    sticky: Sticky
}

/// Edit a sticky
@idempotent
@http(method: "PATCH", uri: "/stickies/{stickyId}")
@tags(["Stickies"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateSticky {
    input: UpdateStickyInput
    output: StickyOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateStickyInput {
    @httpLabel
    @required
    stickyId: Long

    @httpPayload
    @required
    body: StickyRequestContent
}

/// Throw a sticky away
@idempotent
@http(method: "DELETE", uri: "/stickies/{stickyId}")
@tags(["Stickies"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteSticky {
    input: DeleteStickyInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteStickyInput {
    @httpLabel
    @required
    stickyId: Long
}

/// Reposition a sticky on the board
@http(method: "POST", uri: "/stickies/moves.json")
@tags(["Stickies"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MoveSticky {
    input: MoveStickyInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure MoveStickyInput {
    @httpPayload
    @required
    body: MoveStickyRequestContent
}

/// Wire format: {id, position} — both at the top level.
structure MoveStickyRequestContent {
    @required
    id: Long

    @required
    position: Integer
}

// =============================================================================
// CALENDAR TIME TRACK WRITES
// =============================================================================

/// Record a finished stretch of time.
///
/// JSON callers send the fields flat; Rails wraps them into calendar_time_track itself.
@http(method: "POST", uri: "/calendar/time_tracks.json")
@tags(["Calendar Time Tracks"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateTimeTrack {
    input: CreateTimeTrackInput
    output: CreateTimeTrackOutput
    errors: [UnauthorizedError, BadRequestError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateTimeTrackInput {
    @httpPayload
    @required
    body: TimeTrackRequestContent
}

structure TimeTrackRequestContent {
    @required
    starts_at: DateTime

    @required
    ends_at: DateTime

    category_title: String
    notes: String
}

structure CreateTimeTrackOutput {
    @required
    recording: Recording
}

/// Delete a time track. The id is the recording's.
@idempotent
@http(method: "DELETE", uri: "/calendar/time_tracks/{timeTrackId}")
@tags(["Calendar Time Tracks"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteTimeTrack {
    input: DeleteTimeTrackInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteTimeTrackInput {
    @httpLabel
    @required
    timeTrackId: Long
}

// =============================================================================
// CALENDAR HABIT CRUD
// =============================================================================

/// Start a new habit. Answers the created habit as a recording.
@http(method: "POST", uri: "/calendar/habits.json", code: 201)
@tags(["Calendar Habits"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateHabit {
    input: CreateHabitInput
    output: CreateHabitOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateHabitInput {
    @httpPayload
    @required
    body: HabitRequestContent
}

structure CreateHabitOutput {
    @required
    recording: Recording
}

/// Wire format: {calendar_habit: {name, icon, color, days: [0..6]}}
structure HabitRequestContent {
    @required
    calendar_habit: HabitPayload
}

structure HabitPayload {
    name: String
    icon: String
    color: String

    /// Days of the week the habit runs on, 0 for Sunday through 6 for Saturday
    days: DaysList
}

/// Edit a habit. habitId is the recording's id.
@idempotent
@http(method: "PATCH", uri: "/calendar/habits/{habitId}")
@tags(["Calendar Habits"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateHabit {
    input: UpdateHabitInput
    output: UpdateHabitOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

/// The edited habit as a recording (haystack renders calendar/recordings/_recording).
structure UpdateHabitOutput {
    @required
    recording: Recording
}

structure UpdateHabitInput {
    @httpLabel
    @required
    habitId: Long

    @httpPayload
    @required
    body: HabitRequestContent
}

/// Delete a habit. habitId is the recording's id.
@idempotent
@http(method: "DELETE", uri: "/calendar/habits/{habitId}")
@tags(["Calendar Habits"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteHabit {
    input: HabitInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure HabitInput {
    @httpLabel
    @required
    habitId: Long
}

/// Pause a habit, so it stops appearing on the calendar
@http(method: "POST", uri: "/calendar/habits/{habitId}/stop.json")
@tags(["Calendar Habits"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation StopHabit {
    input: HabitInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// Resume a paused habit
@idempotent
@http(method: "DELETE", uri: "/calendar/habits/{habitId}/stop.json")
@tags(["Calendar Habits"])
@heyRetry(maxAttempts: 2, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation ResumeHabit {
    input: HabitInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

// =============================================================================
// TIME TRACK CATEGORIES, CLIPS, SNIPPETS, WORKFLOWS, PUBLICATIONS — reads
// =============================================================================

/// List the calendar's time track categories, alphabetically
@readonly
@http(method: "GET", uri: "/calendar/time_tracks/categories.json")
@tags(["Calendar Time Tracks"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListTimeTrackCategories {
    output: ListTimeTrackCategoriesOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListTimeTrackCategoriesOutput {
    @required
    categories: TimeTrackCategoryList
}

structure TimeTrackCategory {
    @required
    id: Long
    title: String
    created_at: DateTime
    updated_at: DateTime
}

list TimeTrackCategoryList {
    member: TimeTrackCategory
}

/// List clips, newest first
@readonly
@http(method: "GET", uri: "/clips.json")
@tags(["Clips"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link", totalCountHeader: "X-Total-Count")
@heyUntrustedContent(true)
operation ListClips {
    input: PagedInput
    output: ListClipsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListClipsOutput {
    @required
    clips: ClipList
}

structure Clip {
    @required
    id: Long
    content: String
    created_at: DateTime
    updated_at: DateTime
    entry_id: Long
    /// Who wrote the clipped entry
    creator: Contact
    topic: ClipTopic
}

/// The topic a clip was taken from
structure ClipTopic {
    @required
    id: Long
    name: String
    app_url: String
}

list ClipList {
    member: Clip
}

/// Clip part of an entry. Returns the new clip.
///
/// HEY's account guards answer a write for an account that needs attention with a 303 to an
/// account page; this follows no redirect, so the 3xx is an error carrying its status.
@http(method: "POST", uri: "/clips", code: 201)
@tags(["Clips"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(true)
operation CreateClip {
    input: CreateClipInput
    output: ClipWriteOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateClipInput {
    @httpPayload
    @required
    body: CreateClipRequestContent
}

/// Wire format: {clip: {entry_id, content}}
structure CreateClipRequestContent {
    @required
    clip: ClipParams
}

structure ClipParams {
    @required
    entry_id: Long

    /// The clipped text, as HTML
    @required
    content: String
}

/// The written clip.
structure ClipWriteOutput {
    @required
    clip: Clip
}

/// Delete a clip. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/clips/{clipId}", code: 204)
@tags(["Clips"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteClip {
    input: DeleteClipInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteClipInput {
    @httpLabel
    @required
    clipId: Long
}

/// List snippets, alphabetically
@readonly
@http(method: "GET", uri: "/snippets.json")
@tags(["Snippets"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListSnippets {
    output: ListSnippetsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListSnippetsOutput {
    @required
    snippets: SnippetList
}

structure Snippet {
    @required
    id: Long
    name: String
    /// Plain text
    content: String
    /// Rich-text HTML
    content_html: String
    created_at: DateTime
    updated_at: DateTime
}

list SnippetList {
    member: Snippet
}

/// Create a snippet. Returns the new snippet.
///
/// HEY's account guards answer a write for an account that needs attention with a 303 to an
/// account page; this follows no redirect, so the 3xx is an error carrying its status.
@http(method: "POST", uri: "/snippets", code: 201)
@tags(["Snippets"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateSnippet {
    input: CreateSnippetInput
    output: SnippetWriteOutput
    errors: [UnauthorizedError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateSnippetInput {
    @httpPayload
    @required
    body: CreateSnippetRequestContent
}

/// Wire format: {snippet: {name, content}}
structure CreateSnippetRequestContent {
    @required
    snippet: SnippetParams
}

structure SnippetParams {
    @required
    name: String

    /// Rich-text HTML or plain text
    @required
    content: String
}

/// The written snippet.
structure SnippetWriteOutput {
    @required
    snippet: Snippet
}

/// Rename a snippet or change its content. Fields left out are left alone. Returns no content.
@idempotent
@http(method: "PATCH", uri: "/snippets/{snippetId}", code: 204)
@tags(["Snippets"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateSnippet {
    input: UpdateSnippetInput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateSnippetInput {
    @httpLabel
    @required
    snippetId: Long

    @httpPayload
    @required
    body: UpdateSnippetRequestContent
}

/// Wire format: {snippet: {name, content}}
structure UpdateSnippetRequestContent {
    @required
    snippet: OptionalSnippetParams
}

structure OptionalSnippetParams {
    name: String

    /// Rich-text HTML or plain text
    content: String
}

/// Delete a snippet. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/snippets/{snippetId}", code: 204)
@tags(["Snippets"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteSnippet {
    input: DeleteSnippetInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteSnippetInput {
    @httpLabel
    @required
    snippetId: Long
}

/// A workflow with its stages
@readonly
@http(method: "GET", uri: "/workflows/{workflowId}")
@tags(["Workflows"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
@heyResourceRoute(kind: "Workflow")
operation GetWorkflow {
    input: GetWorkflowInput
    output: GetWorkflowOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

/// A workflow stage and the threads on it, in the order the stage shows them.
@readonly
@http(method: "GET", uri: "/workflows/{workflowId}/stages/{stageId}")
@tags(["Workflows"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
@heyResourceRoute(kind: "WorkflowStage")
operation GetWorkflowStage {
    input: GetWorkflowStageInput
    output: GetWorkflowStageOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetWorkflowStageInput {
    @httpLabel
    @required
    workflowId: Long
    @httpLabel
    @required
    stageId: Long
}

structure GetWorkflowStageOutput {
    @required
    stage: WorkflowStageDetail
}

structure GetWorkflowInput {
    @httpLabel
    @required
    workflowId: Long
}

structure GetWorkflowOutput {
    @required
    workflow: Workflow
}

/// Add a topic to a workflow, in the given stage or, without one, the first stage. Adding a
/// topic already in the workflow leaves it where it is.
@http(method: "POST", uri: "/topics/{topicId}/workflows/{workflowId}/stagings", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateWorkflowStaging {
    input: CreateWorkflowStagingInput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateWorkflowStagingInput {
    @httpLabel
    @required
    topicId: Long

    @httpLabel
    @required
    workflowId: Long

    @httpPayload
    body: CreateWorkflowStagingRequestContent
}

/// Wire format: {workflow_staging: {workflow_stage_id}}, all optional.
structure CreateWorkflowStagingRequestContent {
    workflow_staging: OptionalWorkflowStagingPayload
}

structure OptionalWorkflowStagingPayload {
    /// The stage to add the topic to. It must be one of the workflow's stages.
    workflow_stage_id: Long
}

/// Move a staged topic to a workflow stage.
@idempotent
@http(method: "PATCH", uri: "/topics/{topicId}/workflows/{workflowId}/stagings", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MoveWorkflowStaging {
    input: MoveWorkflowStagingInput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure MoveWorkflowStagingInput {
    @httpLabel
    @required
    topicId: Long

    @httpLabel
    @required
    workflowId: Long

    @httpPayload
    @required
    body: MoveWorkflowStagingRequestContent
}

structure MoveWorkflowStagingRequestContent {
    @required
    workflow_staging: WorkflowStagingPayload
}

structure WorkflowStagingPayload {
    @required
    workflow_stage_id: Long
}

/// The workflows on every account you can reach, alphabetically. Each carries its account_id.
@readonly
@http(method: "GET", uri: "/workflows")
@tags(["Workflows"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListWorkflows {
    output: ListWorkflowsOutput
    errors: [UnauthorizedError, InternalServerError, ServiceUnavailableError]
}

structure ListWorkflowsOutput {
    @required
    workflows: WorkflowList
}

/// Create a workflow with one Untitled stage. Without an account_id, HEY uses your first account.
///
/// HEY's account guards answer a write for an account that needs attention with a 303 to an
/// account page; this follows no redirect, so the 3xx is an error carrying its status.
@http(method: "POST", uri: "/workflows", code: 201)
@tags(["Workflows"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateWorkflow {
    input: CreateWorkflowInput
    output: WorkflowWriteOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateWorkflowInput {
    @httpPayload
    @required
    body: CreateWorkflowRequestContent
}

/// Wire format: {account_id, workflow: {name}}
structure CreateWorkflowRequestContent {
    account_id: Long

    @required
    workflow: WorkflowParams
}

structure WorkflowParams {
    @required
    name: String
}

/// The written workflow, with its stages.
structure WorkflowWriteOutput {
    @required
    workflow: Workflow
}

/// Rename a workflow. Returns no content.
@idempotent
@http(method: "PATCH", uri: "/workflows/{workflowId}", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateWorkflow {
    input: UpdateWorkflowInput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateWorkflowInput {
    @httpLabel
    @required
    workflowId: Long

    @httpPayload
    @required
    body: UpdateWorkflowRequestContent
}

/// Wire format: {workflow: {name}}
structure UpdateWorkflowRequestContent {
    @required
    workflow: WorkflowParams
}

/// Delete a workflow and its stages. The threads on it are left alone. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/workflows/{workflowId}", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteWorkflow {
    input: DeleteWorkflowInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteWorkflowInput {
    @httpLabel
    @required
    workflowId: Long
}

/// Add a stage at the end of a workflow. Without a name, HEY names it Untitled.
@http(method: "POST", uri: "/workflows/{workflowId}/stages", code: 201)
@tags(["Workflows"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateWorkflowStage {
    input: CreateWorkflowStageInput
    output: WorkflowStageWriteOutput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure CreateWorkflowStageInput {
    @httpLabel
    @required
    workflowId: Long

    @httpPayload
    body: CreateWorkflowStageRequestContent
}

/// Wire format: {workflow_stage: {name}}, all optional.
structure CreateWorkflowStageRequestContent {
    workflow_stage: OptionalWorkflowStageParams
}

structure OptionalWorkflowStageParams {
    name: String
}

/// The written stage, without its threads.
structure WorkflowStageWriteOutput {
    @required
    stage: WorkflowStageDetail
}

/// Rename a workflow stage. Returns no content.
@idempotent
@http(method: "PATCH", uri: "/workflows/{workflowId}/stages/{stageId}", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation UpdateWorkflowStage {
    input: UpdateWorkflowStageInput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure UpdateWorkflowStageInput {
    @httpLabel
    @required
    workflowId: Long

    @httpLabel
    @required
    stageId: Long

    @httpPayload
    @required
    body: UpdateWorkflowStageRequestContent
}

/// Wire format: {workflow_stage: {name}}
structure UpdateWorkflowStageRequestContent {
    @required
    workflow_stage: WorkflowStageParams
}

structure WorkflowStageParams {
    @required
    name: String
}

/// Delete a workflow stage. The threads on it leave the workflow. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/workflows/{workflowId}/stages/{stageId}", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteWorkflowStage {
    input: DeleteWorkflowStageInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteWorkflowStageInput {
    @httpLabel
    @required
    workflowId: Long

    @httpLabel
    @required
    stageId: Long
}

/// Move a stage to a position among the workflow's stages, counting from 0. Returns no content.
@idempotent
@http(method: "POST", uri: "/workflows/{workflowId}/stage_moves", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation MoveWorkflowStage {
    input: MoveWorkflowStageInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure MoveWorkflowStageInput {
    @httpLabel
    @required
    workflowId: Long

    @httpPayload
    @required
    body: MoveWorkflowStageRequestContent
}

/// Wire format: {id, position}, id being the stage's.
structure MoveWorkflowStageRequestContent {
    @required
    id: Long

    @required
    position: Integer
}

/// Take every thread you can reach off a workflow stage. Threads you can't reach stay.
/// Returns no content.
@idempotent
@http(method: "DELETE", uri: "/workflows/{workflowId}/stages/{stageId}/stagings/destroy_all", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation ClearWorkflowStage {
    input: ClearWorkflowStageInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ClearWorkflowStageInput {
    @httpLabel
    @required
    workflowId: Long

    @httpLabel
    @required
    stageId: Long
}

/// The workflows a topic is on, most recently added first, each with the stage the topic is on.
@readonly
@http(method: "GET", uri: "/topics/{topicId}/workflows")
@tags(["Workflows"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListTopicWorkflows {
    input: ListTopicWorkflowsInput
    output: ListTopicWorkflowsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListTopicWorkflowsInput {
    @httpLabel
    @required
    topicId: Long
}

structure ListTopicWorkflowsOutput {
    @required
    workflows: TopicWorkflowList
}

/// A workflow a topic is on, with the staging that puts it there and its stage.
structure TopicWorkflow {
    @required
    id: Long
    account_id: Long
    name: String
    created_at: DateTime
    updated_at: DateTime
    app_url: String

    @required
    staging_id: Long

    @required
    stage: WorkflowStageDetail
}

list TopicWorkflowList {
    member: TopicWorkflow
}

/// Move a staged topic to a position on a stage, counting from 0. The stage may be another
/// of the workflow's stages. Returns no content.
@idempotent
@http(method: "POST", uri: "/workflows/{workflowId}/stages/{stageId}/staging_moves", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation RepositionWorkflowStaging {
    input: RepositionWorkflowStagingInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure RepositionWorkflowStagingInput {
    @httpLabel
    @required
    workflowId: Long

    /// The stage to put the topic on.
    @httpLabel
    @required
    stageId: Long

    @httpPayload
    @required
    body: RepositionWorkflowStagingRequestContent
}

/// Wire format: {id, position}, id being the staging's (StagedTopic.staging_id).
structure RepositionWorkflowStagingRequestContent {
    @required
    id: Long

    @required
    position: Integer
}

/// Take a topic off a workflow. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/topics/{topicId}/workflows/{workflowId}/stagings", code: 204)
@tags(["Workflows"])
@heyNoRedirect
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation DeleteWorkflowStaging {
    input: DeleteWorkflowStagingInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteWorkflowStagingInput {
    @httpLabel
    @required
    topicId: Long

    @httpLabel
    @required
    workflowId: Long
}

/// Whether a thread is shared with a public link, and the link
@readonly
@http(method: "GET", uri: "/topics/{topicId}/publication.json")
@tags(["Publications"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
@heyResourceRoute(kind: "TopicPublication")
operation GetTopicPublication {
    input: GetTopicPublicationInput
    output: GetTopicPublicationOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetTopicPublicationInput {
    @httpLabel
    @required
    topicId: Long
}

structure GetTopicPublicationOutput {
    @required
    publication: TopicPublication
}

structure TopicPublication {
    @required
    published: Boolean
    /// The public link, when published
    url: String
}

// =============================================================================
// NATIVE-APP OPERATIONS
// =============================================================================
//
// Operations HEY's native apps call. Several answer JSON only to a request whose User-Agent
// names a HEY-Native app (`HEY-Native/<version> (<app>; <platform>; build <n>)`, haystack's
// ApplicationPlatform::HeyNative); any other client gets the web's redirect. The Kotlin
// library's heyNativeUserAgent builds that product token.

/// The account's HEY for Families plan: whether this account organizes it, who is in it and
/// who is invited, and how many places are left. A HEY-Native app is answered 404 for an
/// account in no family; any other client is redirected to the page that starts one. A
/// refusal of the account (not subscribed, or a HEY for Domains account) is a 403
/// {"error": "..."} for a HEY-Native app and a redirect for anyone else.
@readonly
@http(method: "GET", uri: "/accounts/{accountId}/families.json")
@tags(["Accounts"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(true)
operation GetAccountFamily {
    input: GetAccountFamilyInput
    output: GetAccountFamilyOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetAccountFamilyInput {
    @httpLabel
    @required
    accountId: Long
}

structure GetAccountFamilyOutput {
    /// Whether this account organizes the plan.
    @required
    organizer: Boolean

    /// The plan's members and invitations, as haystack's families page lists them.
    @required
    relations: FamilyRelationList

    /// Places left in the plan for the organizer; 0 for anyone else.
    @required
    open_slots: Integer
}

list FamilyRelationList {
    member: FamilyRelation
}

/// What a family relation is (haystack app/views/accounts/families/show.json.jbuilder): an
/// account in the plan, or an invitation not yet accepted.
enum FamilyRelationKind {
    MEMBERSHIP = "membership"
    INVITATION = "invitation"
}

structure FamilyRelation {
    @required
    kind: FamilyRelationKind

    /// Whether this relation is the plan's organizer.
    @required
    organizer: Boolean

    /// The account's name; null for an invitation to an address with no account yet.
    @heyNullable
    account_name: String

    @required
    @heySensitive(category: "pii")
    email_address: String
}

/// Where the storefront takes the account owner to pay for HEY: an address carrying a
/// sign-in token good for 30 seconds, so it is asked for as the person taps and opened at
/// once. The owner of the user's account alone (403 otherwise). HEY hands it only to a client
/// that stands in for the person's browser (the iPhone app's token does; a token from the
/// macOS app or the CLI is a 403), and it is the same answer whatever the User-Agent.
@readonly
@http(method: "GET", uri: "/storefront/users/{userId}/location.json")
@tags(["Identity"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetStorefrontLocation {
    input: GetStorefrontLocationInput
    output: GetStorefrontLocationOutput
    errors: [UnauthorizedError, ForbiddenError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetStorefrontLocationInput {
    @httpLabel
    @required
    userId: Long
}

structure GetStorefrontLocationOutput {
    /// The storefront's address, carrying its sign-in token: whoever holds it is signed in.
    @required
    @heySensitive(category: "credential", bearer: true)
    url: String
}

/// List the calendar files a message carried, by when each starts, as the web's invitation
/// card draws each: 50 files a page, ordered by attachment, and the next page in the Link
/// header. `state` is the card's branch: `reply_received` (a REPLY; `replied_by` is who
/// answered, when the reply names its sender), `out_of_date` (a newer revision came on
/// `newer_entry_id`), `cancelled`, `changed` (on a calendar since an older revision),
/// `on_calendar` (at `recording_id`) and `not_on_calendar`. The words shown are the
/// calendar's copy when it is on one at this revision, and the file's own otherwise.
///
/// `invitation` is a REQUEST the person can answer, from `sender_email_address`;
/// `reply_status` is the answer the card shows chosen. `calendars` is the picker a file not
/// on a calendar offers, by name, with `calendar_id` the one chosen for them; a single
/// calendar is offered alone, and none means there is no calendar to add it to. 404 when the
/// message is not the person's.
@readonly
@http(method: "GET", uri: "/entries/{entryId}/ical_events.json")
@tags(["Calendar Events"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(true)
operation ListEntryIcalEvents {
    input: ListEntryIcalEventsInput
    output: ListEntryIcalEventsOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure ListEntryIcalEventsInput {
    @httpLabel
    @required
    entryId: Long

    /// The calendar the person last chose, which the picker chooses where it offers it; the
    /// browser's cookie of that name stands in for it on the web.
    @httpQuery("recently_selected_calendar_id")
    recentlySelectedCalendarId: Long

    @httpQuery("page")
    page: String
}

structure ListEntryIcalEventsOutput {
    @required
    ical_events: EntryIcalEventList
}

list EntryIcalEventList {
    member: EntryIcalEvent
}

/// The invitation card's branch for a calendar file
/// (haystack app/views/entries/calendar/ical_events/_ical_event.json.jbuilder).
enum IcalEventState {
    REPLY_RECEIVED = "reply_received"
    OUT_OF_DATE = "out_of_date"
    CANCELLED = "cancelled"
    CHANGED = "changed"
    ON_CALENDAR = "on_calendar"
    NOT_ON_CALENDAR = "not_on_calendar"
}

/// A calendar file a message carried, as the invitation card draws it.
structure EntryIcalEvent {
    @required
    id: Long

    /// The message that carried it.
    @required
    entry_id: Long

    /// The file's iTIP method (REQUEST, REPLY, CANCEL or PUBLISH); null for a file that names none.
    @heyNullable
    method: String

    /// Whether it is an invitation the person can answer.
    @required
    invitation: Boolean

    @required
    state: IcalEventState

    @heyNullable
    summary: String

    @required
    starts_at: DateTime

    @required
    ends_at: DateTime

    @required
    all_day: Boolean

    @heyNullable
    starts_at_time_zone_name: String

    @heyNullable
    ends_at_time_zone_name: String

    @heyNullable
    location: String

    /// How it repeats, as "every week 3 times"; null when it does not.
    @heyNullable
    recurrence_description: String

    @heyNullable
    organizer: IcalEventOrganizer

    @required
    attendees: IcalEventAttendeeList

    @heyNullable
    replied_by: IcalEventAttendee

    /// The message carrying the revision that supersedes this one.
    @heyNullable
    newer_entry_id: Long

    /// The calendar's copy, when it is on one.
    @heyNullable
    recording_id: Long

    /// The answer the card shows chosen; null where it shows none.
    @heyNullable
    reply_status: AttendanceStatus

    /// The address an answer to the invitation goes from.
    @heyNullable
    @heySensitive(category: "pii")
    sender_email_address: String

    @required
    calendars: IcalEventCalendarList

    /// The calendar the picker chooses; null when it offers none.
    @heyNullable
    calendar_id: Long
}

structure IcalEventOrganizer {
    @required
    @heySensitive(category: "pii")
    email_address: String

    /// The person's own name for them, else the file's, else the address.
    @required
    name: String
}

structure IcalEventAttendee {
    @required
    @heySensitive(category: "pii")
    email_address: String

    /// The person's own name for them, else the file's, else the address.
    @required
    name: String

    @required
    status: AttendanceStatus
}

list IcalEventAttendeeList {
    member: IcalEventAttendee
}

/// A calendar the picker offers.
structure IcalEventCalendar {
    @required
    id: Long

    @heyNullable
    name: String

    @heyNullable
    color: String

    @required
    kind: CalendarKind
}

list IcalEventCalendarList {
    member: IcalEventCalendar
}

/// Tell HEY the person is editing the contact's note right now, as HEY's page does while
/// they type in it: HEY tells whoever has the note open, on the contact's typing stream,
/// that they are editing it. It answers 204 with nothing, and 404 for a
/// contact the person cannot reach.
@http(method: "POST", uri: "/contacts/{contactId}/note/typing.json", code: 204)
@tags(["Contacts"])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
operation CreateContactNoteTyping {
    input: CreateContactNoteTypingInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure CreateContactNoteTypingInput {
    @httpLabel
    @required
    contactId: Long
}

/// Send it again: on the DeliveryError note HEY entered when it gave up sending a message,
/// send that message again, by its writer, under the same Message-ID and Date. `entryId` is
/// the DeliveryError note's, never the message's own. 204 when it is pressed (a second press
/// while the first is on its way counts as pressed); 422 when HEY refuses it (not the
/// message's writer, not the newest DeliveryError answering it, the thread no longer held, or
/// the account may not send); 404 when the note answers no message HEY mails. HEY answers
/// JSON alone here; the web has no such button.
@http(method: "POST", uri: "/entries/{entryId}/redelivery.json", code: 204)
@tags(["Entries"])
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation SendEntryAgain {
    input: SendEntryAgainInput
    errors: [UnauthorizedError, NotFoundError, UnprocessableEntityError, InternalServerError, ServiceUnavailableError]
}

structure SendEntryAgainInput {
    @httpLabel
    @required
    entryId: Long
}

// =============================================================================
// OAUTH
// =============================================================================
//
// HEY's token endpoint, /oauth/tokens (haystack's Oauth::TokensController): a POST grants
// tokens, a DELETE revokes one. Both are sent unsigned and follow no redirect. HEY reads the
// request's params, so the body goes as JSON like any other; RFC 6749's form encoding is what
// a client of some other server would send. A refusal answers RFC 6749 §5.2's
// {"error": "...", "error_description": "..."}: 400 for most, 401 for invalid_client and for a
// dead refresh token (invalid_grant), 403 for unauthorized_client, 429 once failures pass the
// rate limit.

/// Trade an authorization code, or a refresh token, for tokens. `grant_type` names which:
/// "authorization_code" sends `code`, `redirect_uri` and `code_verifier` (PKCE), and
/// "refresh_token" sends `refresh_token`. Every grant names the client and the install it is
/// for. A refresh answers a refresh token beside the new access token: the one it was sent,
/// unchanged, unless HEY rotates the client's refresh tokens, when it is the next one and the
/// one sent is spent. Keep whichever comes back: presenting a spent one again, past a short
/// grace, revokes the authorization it came from. Not sent again after a failure: a code is redeemed once.
@http(method: "POST", uri: "/oauth/tokens.json")
@tags(["OAuth"])
@heyRetry(maxAttempts: 1, baseDelayMs: 1000, backoff: "exponential", retryOn: [])
@heyDestructive(false)
@heyOpenWorld(false)
@heyUntrustedContent(false)
@heyUnsigned
@heyNoRedirect
@auth([])
operation CreateToken {
    input: CreateTokenInput
    output: CreateTokenOutput
    errors: [OAuthBadRequestError, OAuthUnauthorizedError, OAuthForbiddenError, OAuthTooManyRequestsError, InternalServerError, ServiceUnavailableError]
}

structure CreateTokenInput {
    @httpPayload
    @required
    body: CreateTokenRequestContent
}

structure CreateTokenRequestContent {
    /// "authorization_code" or "refresh_token".
    @required
    grant_type: String

    /// The OAuth client's id.
    @required
    client_id: String

    /// Identifies this installation to HEY as a device: the value the authorization URL
    /// carried, for a code.
    @required
    install_id: String

    /// The authorization code the redirect carried (authorization_code).
    @heySensitive(category: "credential", bearer: true)
    code: String

    /// The redirect URI the authorization request named (authorization_code).
    redirect_uri: String

    /// The PKCE verifier whose challenge the authorization request sent (authorization_code).
    @heySensitive(category: "credential", bearer: true)
    code_verifier: String

    /// The refresh token to trade (refresh_token).
    @heySensitive(category: "credential", bearer: true)
    refresh_token: String
}

structure CreateTokenOutput {
    @httpPayload
    @required
    body: OAuthToken
}

/// The tokens a grant answers.
structure OAuthToken {
    @required
    @heySensitive(category: "credential", bearer: true)
    access_token: String

    /// "bearer".
    @required
    token_type: String

    /// Seconds the access token lasts from the moment HEY answered.
    expires_in: Long

    /// The token to refresh with: a new one for a code; for a refresh, the one sent, or the
    /// next one when HEY rotates the client's refresh tokens.
    @heySensitive(category: "credential", bearer: true)
    refresh_token: String

    /// The scope the access token holds, space-separated: "full" for HEY's own apps, or what
    /// the authorization granted ("read", "write", "send").
    scope: String
}

/// Revoke an access or a refresh token the client was handed: what a sign-out asks. A token
/// from an authorization withdraws that authorization, every token minted from it, and a
/// session it started itself; a browser session it was granted from stays signed in. A token
/// from before authorizations were recorded ends the session behind it. HEY answers 200 {} for a token that names nothing, the point of
/// revoking it reached, and refuses one another client was handed (invalid_client, 401).
/// The token goes in the body, never the query, where logs would keep it, so this DELETE has
/// a payload: HEY reads its params from either, and every SDK's client sends one.
@suppress(["HttpMethodSemantics"])
@http(method: "DELETE", uri: "/oauth/tokens.json")
@tags(["OAuth"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyDestructive(true)
@heyOpenWorld(false)
@heyUntrustedContent(false)
@heyUnsigned
@heyNoRedirect
@auth([])
operation RevokeToken {
    input: RevokeTokenInput
    output: RevokeTokenOutput
    errors: [OAuthBadRequestError, OAuthUnauthorizedError, OAuthTooManyRequestsError, InternalServerError, ServiceUnavailableError]
}

structure RevokeTokenInput {
    @httpPayload
    @required
    body: RevokeTokenRequestContent
}

structure RevokeTokenRequestContent {
    /// The OAuth client's id: the client the token was handed to.
    @required
    client_id: String

    /// The access or refresh token to revoke.
    @required
    @heySensitive(category: "credential", bearer: true)
    token: String
}

/// HEY answers {}.
structure RevokeTokenOutput {}

/// A refusal from the token endpoint (RFC 6749 §5.2): invalid_request, invalid_grant,
/// unsupported_grant_type and the like. `error` is the code a client acts on;
/// `error_description` is HEY's sentence for a person ("install_id doesn't identify this install.
/// Upgrade your client.").
@error("client")
@httpError(400)
structure OAuthBadRequestError {
    @required
    error: String

    error_description: String
}

/// invalid_client, or invalid_grant for a dead refresh token: HEY answers that one 401 rather
/// than RFC 6749's 400, since shipped apps sign out on a refresh 401. The code tells the two
/// apart.
@error("client")
@httpError(401)
structure OAuthUnauthorizedError {
    @required
    error: String

    error_description: String
}

/// unauthorized_client, or two_factor_authentication_required.
@error("client")
@httpError(403)
structure OAuthForbiddenError {
    @required
    error: String

    error_description: String
}

/// rate_limit_exceeded: too many failed grants within the hour.
@error("client")
@httpError(429)
@retryable(throttling: true)
structure OAuthTooManyRequestsError {
    @required
    error: String

    error_description: String
}

// =============================================================================
// HEY WORLD
// =============================================================================
// The person's HEY World lists and the posts on them, each the `.json` form of the haystack
// page at the same path. A person HEY doesn't let publish gets 403 {"error": "ineligible"} from
// the lists. Posts are found by their token, and only the person's own.

/// The person's HEY World lists, each with how many posts and confirmed subscribers it has.
@readonly
@http(method: "GET", uri: "/world/lists.json")
@tags(["World"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation ListWorldLists {
    output: ListWorldListsOutput
    errors: [UnauthorizedError, WorldIneligibleError, InternalServerError, ServiceUnavailableError]
}

structure ListWorldListsOutput {
    @required
    response: WorldListsResponse
}

structure WorldListsResponse {
    @required
    lists: WorldListSummaryList
}

list WorldListSummaryList {
    member: WorldListSummary
}

/// A HEY World list: its author, the public page it's published at, and its counts.
structure WorldListSummary {
    @required
    email_address: String

    name: String

    avatar_url: String

    /// The list's public page on HEY World.
    @required
    url: String

    @required
    posts_count: Long

    @required
    subscribers_count: Long
}

/// One HEY World list: the author, the pinned posts, then a page of the rest, newest first. The
/// list is named by its author's address, dot and all, so the path takes no `.json`: the JSON
/// comes from the Accept header, and the next page from the Link header.
@readonly
@http(method: "GET", uri: "/world/lists/{listId}")
@tags(["World"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyPagination(style: "link")
@heyUntrustedContent(false)
operation GetWorldList {
    input: GetWorldListInput
    output: GetWorldListOutput
    errors: [UnauthorizedError, WorldIneligibleError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetWorldListInput {
    /// The list's author's email address.
    @httpLabel
    @required
    listId: String

    @httpQuery("page")
    page: String
}

structure GetWorldListOutput {
    @required
    response: WorldListPage
}

structure WorldListPage {
    @required
    list: WorldListDetail

    /// The pinned posts, on every page.
    @required
    pinned: WorldPostRowList

    /// A page of the posts that aren't pinned, newest first.
    @required
    posts: WorldPostRowList
}

structure WorldListDetail {
    @required
    email_address: String

    name: String

    avatar_url: String

    @required
    url: String

    /// The author's bio, as editor HTML, or null.
    @heyNullable
    bio: String

    @required
    user_id: Long

    @required
    subscribers_count: Long
}

list WorldPostRowList {
    member: WorldPostRow
}

/// A post as its list shows it.
structure WorldPostRow {
    @required
    id: Long

    @required
    token: String

    subject: String

    summary: String

    @required
    delivered: Boolean

    /// When it was pinned, or null.
    @heyNullable
    pinned_at: DateTime

    /// The post's public page on HEY World.
    @required
    url: String

    @required
    created_at: DateTime
}

/// A post of the person's, with its content as HEY World shows it.
@readonly
@http(method: "GET", uri: "/world/posts/{postToken}")
@tags(["World"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetWorldPost {
    input: GetWorldPostInput
    output: GetWorldPostOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetWorldPostInput {
    @httpLabel
    @required
    postToken: String
}

structure GetWorldPostOutput {
    @required
    response: WorldPostResponse
}

structure WorldPostResponse {
    @required
    post: WorldPost
}

structure WorldPost {
    @required
    id: Long

    @required
    token: String

    /// Null on a few old posts.
    @heyNullable
    subject: String

    summary: String

    /// The post as HEY World shows it, as HTML.
    content: String

    @required
    list_email_address: String

    /// Whether it was emailed to the list's subscribers.
    @required
    delivered: Boolean

    /// Whether it can still be emailed to them.
    @required
    deliverable: Boolean

    /// When it was pinned, or null.
    @heyNullable
    pinned_at: DateTime

    /// The post's public page on HEY World.
    @required
    url: String

    @required
    created_at: DateTime

    @required
    updated_at: DateTime
}

/// A post's subject and content as its editor takes them, for UpdateWorldPost.
@readonly
@http(method: "GET", uri: "/world/posts/{postToken}/edit.json")
@tags(["World"])
@heyRetry(maxAttempts: 3, baseDelayMs: 1000, backoff: "exponential", retryOn: [429, 503])
@heyUntrustedContent(false)
operation GetWorldPostEdit {
    input: GetWorldPostEditInput
    output: GetWorldPostEditOutput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure GetWorldPostEditInput {
    @httpLabel
    @required
    postToken: String
}

structure GetWorldPostEditOutput {
    @required
    response: WorldPostEditResponse
}

structure WorldPostEditResponse {
    @required
    post: WorldPostEdit
}

structure WorldPostEdit {
    @required
    id: Long

    @required
    token: String

    subject: String

    /// The content as editor HTML, or null when the post has none.
    @heyNullable
    content: String

    @required
    list_email_address: String
}

/// Change a post's subject or content and read it back. HEY World shows the change within a
/// minute. A refusal is a 422 with the reasons by field.
@heyIdempotent(natural: false)
@http(method: "PATCH", uri: "/world/posts/{postToken}", code: 200)
@tags(["World"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation UpdateWorldPost {
    input: UpdateWorldPostInput
    output: UpdateWorldPostOutput
    errors: [UnauthorizedError, NotFoundError, WorldPostInvalidError, InternalServerError, ServiceUnavailableError]
}

structure UpdateWorldPostInput {
    @httpLabel
    @required
    postToken: String

    @httpPayload
    @required
    body: UpdateWorldPostRequestContent
}

structure UpdateWorldPostRequestContent {
    @required
    world_post: WorldPostParams
}

structure WorldPostParams {
    subject: String

    /// The content as editor HTML.
    content: String
}

structure UpdateWorldPostOutput {
    @required
    response: WorldPostResponse
}

/// Delete a post from HEY World. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/world/posts/{postToken}", code: 204)
@tags(["World"])
@heyNoRedirect
@heyDestructive(true)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation DeleteWorldPost {
    input: DeleteWorldPostInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteWorldPostInput {
    @httpLabel
    @required
    postToken: String
}

/// Pin a post to the top of its list on HEY World. Returns no content.
@heyIdempotent(natural: false)
@http(method: "POST", uri: "/world/posts/{postToken}/pins.json", code: 204)
@tags(["World"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation CreateWorldPostPin {
    input: CreateWorldPostPinInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure CreateWorldPostPinInput {
    @httpLabel
    @required
    postToken: String
}

/// Unpin a post on HEY World. Returns no content.
@idempotent
@http(method: "DELETE", uri: "/world/posts/{postToken}/pins.json", code: 204)
@tags(["World"])
@heyNoRedirect
@heyDestructive(false)
@heyOpenWorld(true)
@heyUntrustedContent(false)
operation DeleteWorldPostPin {
    input: DeleteWorldPostPinInput
    errors: [UnauthorizedError, NotFoundError, InternalServerError, ServiceUnavailableError]
}

structure DeleteWorldPostPinInput {
    @httpLabel
    @required
    postToken: String
}

/// A person HEY doesn't let publish on HEY World: 403 {"error": "ineligible"}.
@error("client")
@httpError(403)
structure WorldIneligibleError {
    error: String
}

/// A post HEY refused to save: 422 {"errors": {"subject": ["..."]}}, the reasons by field.
@error("client")
@httpError(422)
structure WorldPostInvalidError {
    errors: WorldPostFieldErrors
}

map WorldPostFieldErrors {
    key: String
    value: MessageList
}


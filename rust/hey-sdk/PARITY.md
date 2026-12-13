# Go ↔ Rust parity

What the Go SDK's hand-written service methods (`go/pkg/hey/*.go`) map to in the Rust crate,
where the Rust half is a generated method (`src/generated/services/*.rs`, one per modelled
operation) or a hand-written convenience (`src/services/*.rs`). Parity is semantic — the same
request with the same behaviour — not one method name per method name: Rust types what Go
passes as strings and zero values, and answers `Page<T>` where Go unwraps the payload.

Counts at the time of writing: 209 Go methods; 136 modelled operations, each a Rust route and
a generated method; 123 Rust conveniences. Every Go method has a Rust route to the same
request except the waivers at the end. Both runners dispatch the whole shared conformance
suite.

## Behaviour the model declares, and who honours it

| contract | Go | Rust |
|---|---|---|
| idempotency | per-operation literal in the generated client; a form post is sent once, plus the one resend after a refreshed 401 | `Route::idempotent` → `Operation` → the retry budget; `Client::form` sends once, plus that same resend |
| empty-on statuses | by hand at the one call site (`GetOngoing`) | `Route::empty_on` → `send_optional` → `Option` |
| lenient success (ADR-005) | the generated `Parse*Response` template leaves the payload nil; the delivery wrappers read the body themselves | `Route::lenient_success` → `send` answers what `{}` decodes to |
| pagination style | by hand per `*Page` method | `Route::pagination` → generated methods answer `Page<T>`; `next_page`/`each_page` keep the route's policy |
| retry policy | model policy under the client ceiling (#164) | model policy under the client ceiling (#154) |
| HTML representation | `GetHTML` by hand; no modelled operation answers HTML | `Route::html` → `Operation` asks as written; no modelled route sets it |

## Go method → Rust

Unqualified Rust names are conveniences; `gen` marks a generated method.

A form convenience's row names the answers it refuses: a redirect or a 2xx other than its own
success. An error status maps as any request's does, so a 422 is `validation` in Rust; in Go a
form write's error status, but for a 401, is an `api_error` carrying it.

| Go | sends | Rust | notes |
|---|---|---|---|
| Postings.MarkSeen / MarkUnseen | MarkPostingsSeen / MarkPostingsUnseen | `mark_postings_seen` / `mark_postings_unseen` | every bulk method refuses an empty selection, as Go's `bulkAction` does |
| Postings.Move(boxID, ids) | MovePostings | `move_to_box(box_id, ids)` | |
| Postings.MoveToBox(kind) | ListBoxes + MovePostings | `move_to_kind(BoxKind)` | Go re-reads the box index on every miss; Rust reads once per client |
| Postings.MoveToImbox … MoveToPaperTrail | as above | `move_to_imbox` … `move_to_paper_trail` | |
| Postings.MoveToTrash / TrashForEveryone | TrashPostings | `move_to_trash` / `trash_for_everyone` | |
| Postings.Mute / Unmute / MarkSpam | MutePostings / UnmutePostings / MarkPostingsSpam | `mute_postings` / `unmute_postings` / `mark_postings_spam` | |
| Postings.AddToBoxGroup / RemoveFromBoxGroup | AddPostingsToBoxGroup / RemovePostingsFromBoxGroup | `add_postings_to_box_group` / `remove_postings_from_box_group` | |
| Postings.File / Unfile / CreateFolder | FilePostings / UnfilePostings / CreateFolderForPostings | `file_postings` / `unfile_postings` / `create_folder_for_postings` | `Unfile` omits `folder_id` when zero in both |
| Postings.CancelBubbleUp / BubbleUpNow | CancelPostingsBubbleUp / BubbleUpPostingsNow | `cancel_postings_bubble_up` / `bubble_up_postings_now` | |
| Postings.ScheduleBubbleUp(date) / ScheduleBubbleUpFor(slot) | SchedulePostingsBubbleUp | `schedule_postings_bubble_up(BubbleUpSlot, ids)` | one method, typed slot |
| Postings.BundleUnseenPage | GetBundleUnseenPostings | gen `get_bundle_unseen` → `Page` | |
| Postings.AllChanges / Changes | GetBoxPostingChanges | `all_changes` / `changes` | 409 → `full_sync_required`; both bypass the cache |
| Boxes.List / Get / GetPage | ListBoxes / GetBox | gen `list` / `get` → `Page` | |
| Boxes.GetImbox … GetBubblebox | GetImbox … GetBubblebox | gen `get_imbox` … `get_bubblebox` | |
| Boxes.ListGroups / GetGroup / GetGroupPage / DeleteGroup / MarkSeen | ListBoxGroups / GetBoxGroup / DeleteBoxGroup / MarkBoxSeen | gen | |
| Boxes.CreateGroup(boxID, ids) | CreateBoxGroup | `create_box_group` | |
| Topics.Get / GetEntries / GetEntriesPage | GetTopic / GetTopicEntries | gen `get` / `get_entries` → `Page` | |
| Topics.GetSent / GetSpam / GetTrash / GetEverything | same ids | gen → `Page` | |
| Topics.Trash(id, confirm) | TrashTopic | `trash_topic` | both turn the removal redirect into a usage error, and any other into an API error |
| Topics.Restore / MarkHam / EmptyTrash / EmptySpam | same ids | gen | |
| Topics.UndoSend(topicID) | UndoTopicSend | `undo_topic_send` → `Option<i64>` | both take HEY's 303 as the answer rather than follow it, and read the entry called back out of its `Location` (`hey.UndoneEntryID`, `services::undone_entry_id`): 0 in Go and `None` in Rust when it names none. A 400 is "nothing to undo" in both; neither resends. gen `undo_send` follows the redirect and answers nothing |
| Topics.CreateComment(topicID, content) | CreateTopicComment | gen `create_comment` | Go builds the `{comment: {content}}` body; Rust takes it |
| Topics.GetCommentAudience | GetTopicCommentAudience | gen `get_comment_audience` | |
| Topics.Move(topicID, boxID) | MoveTopic | `move_to_box(topic_id, box_id)` | added with this file; gen `move_topic` takes the body |
| Contacts.List / Get / ThreadsPage | ListContacts / GetContact | gen `list` / `get` → `Page` | |
| Contacts.Bundle / Unbundle / Hide / Reveal / Note / DeleteNote | same ids | gen | |
| Contacts.Screen(id, status) | UpdateContactClearance | `screen(id, ClearanceStatus)` | |
| Contacts.Addressable(includeSelf) | ListAddressableContacts | `addressable(include_self)` → `Vec<AddressableRecipient>` | gen `list_addressable` answers the bare rows; both skip a row shorter than two strings or with an empty value. Rust's `value` is a `SensitiveString` |
| Contacts.Create / Update / SetNote | CreateContact / UpdateContact / UpdateContactNote | `create_contact` / `update_contact` / `set_note` | Rust always sends the alias list, so `Some(vec![])` clears it, which Go's `omitempty` cannot |
| Clearances.PendingCount / Summary / Pending / PendingPage | GetClearances | `pending_count` / `summary` / `pending` / `pending_page` | |
| Clearances.Screen / ScreenMany / Punt | UpdateClearance / BulkUpdateClearances / PuntClearances | `screen` / `screen_many` / gen `punt` | |
| Clearances.Screened / ScreenedPage / Rescreen | GetMyClearances / UpdateMyClearance | `screened` / `screened_page` / `rescreen` | |
| Messages.Get / GetEdit | GetMessage / GetMessageEdit | gen | |
| Messages.Create | CreateMessage | `send(&MessageContent)` | Rust adds an optional `acting_sender_id`; both answer the `SentMessage`, and neither fails a delivery over an answer it cannot read. A redirect is no send in both (a message HEY kept as an unsent draft), an API error carrying its status, but for the 302 or 303 to a post HEY World published, which is the send and answers an empty `SentMessage`; neither follows one |
| Messages.CreateDraft / UpdateDraft / SendDraft | CreateMessage / UpdateMessage | `create_draft` / `update_draft` / `send_draft` | neither resends; Go parses 422 `errors[]` itself, Rust maps 422 to `Validation` with the server message. Both take an UpdateDraft redirect (a trashed sent entry) as no save, an API error carrying its status, and follow none. A SendDraft redirect is no send in both, but for the 302 or 303 to a post HEY World published, which is the send and answers an empty `SentMessage`. A CreateDraft redirect is no save in both |
| Entries.ListDrafts / ListDraftsPage | ListDrafts | gen `list_drafts` → `Page` | |
| Entries.CreateReply / CreateReplyDraft | CreateReply | `reply` / `reply_draft` | a reply refuses no recipients in both; a draft may have none. Any redirect is no send or save in both, an API error carrying its status, and neither follows one |
| Entries.MarkSpam / DeleteDraft / NewReply / NewForward | same ids | gen | MarkEntrySpam follows no redirect and is sent once: its 204 is the mark, a redirect an API error with its status |
| Entries.Restore | RestoreEntry | `restore_entry` → `i64` | both take a redirect to the entry's thread as the restore without following it, and any other redirect (the draft's editor, family reactivation) as an API error with its status; Rust answers the thread (`restored_topic_id`, Go `hey.RestoredTopicID`), Go nil. Neither resends. gen `restore` errors on every redirect |
| Entries.SendAgain | SendEntryAgain | `send_again` → `SentAgain` | both answer HEY's 204, 422 and 404 as pressed, refused and no such message rather than an error, and any other failure as the error it is; the hooks hear an answer end without error. Neither resends. gen `send_entry_again` errors on the 422 and 404 |
| Calendars.List / GetRecordings / GetRecordingsPage | ListCalendars / GetCalendarRecordings | gen | |
| Calendars.Toggle | ToggleCalendar | `toggle_selection` | |
| Calendars.ListWithChanges | GET `/calendars.json` | `list_with_changes` | |
| Calendars.AllCalendarChanges / CalendarChanges / AllRecordingChanges / RecordingChanges | unmodelled change feeds | same names | |
| CalendarEvents.Create / Update / UpdateOccurrence | forms | `create` / `update_event` / `update_occurrence` | each takes only the 2xx recording HEY answers the `.json` form as success in both; any redirect (an account guard answers a `.json` write with a redirect or a 404) is an API error carrying its status and request id, and neither follows one, and a 2xx with no recording is one too. The occurrence update alone also takes a recording whose `id` is `null` (one HEY rendered without saving, as it does after a "this and following" split from a day not yet realized) as its success, read with id 0, in both. Rust also has a narrower `update`, which takes only a 2xx the same way |
| CalendarEvents.Delete / DeleteOccurrence | DeleteCalendarEvent / DeleteCalendarEventOccurrence | gen `delete` / `delete_occurrence_scoped` (hand-written over gen `delete_occurrence`) | |
| CalendarPeriods.Day / Days / Week / Weeks / Year | GetCalendarDay … GetCalendarYear | `day` / `days` / `week` / `weeks` / `year` | |
| CalendarTodos.Create / Update | CreateCalendarTodo / UpdateCalendarTodo | `create_todo(title, Option<Date>)` / `update_todo` | both bypass the generated timestamp payload for a bare date |
| CalendarTodos.Complete / Uncomplete / Delete | same ids | gen | |
| Habits.Create / Update | CreateHabit / UpdateHabit | `create_habit` / `update_habit` | |
| Habits.Complete / Uncomplete / Delete / Stop / Resume | same ids | gen | |
| Journal.ListPage | ListJournalEntries | gen `list_entries` → `Page` | |
| Journal.Get / GetContent / Update | GetJournalEntry / UpdateJournalEntry | gen `get_entry` (or `entry`) / `get_content` / `update_content` → `Option` | a 204 is "nothing there" in both; `get_entry` from the model's `empty_on` |
| Identity.GetIdentity / GetNavigation | GetIdentity / GetNavigation | gen | |
| Identity.UpdateFirstWeekDay / UpdateTimeFormat | same ids | `set_first_week_day(Weekday)` / `set_time_format` | |
| TimeTracks.List / ListPage / Update / Create / Delete / Categories | same ids | gen | |
| TimeTracks.GetOngoing | GetOngoingTimeTrack | gen `get_ongoing` → `Option` | from the model's `empty_on` |
| TimeTracks.Start | StartTimeTrack | `start_tracking` | 409 → conflict |
| TimeTracks.Stop / StopAndFile | UpdateTimeTrack as `StopTimeTrack` | `stop` / `stop_and_file` | |
| TimeTracks.CreateCategory / UpdateCategory / DeleteCategory / Export | forms, CSV | same names | a create or delete takes only the 302 or 303 to `/calendar/time_tracks/categories` as success, an update only the one to its own category, in both; any other redirect or 2xx, an account guard's redirect included, is an API error carrying its status and request id, and neither follows one |
| Workflows.List | ListWorkflows | gen `list` → `Vec<Workflow>`, every account's, each with `account_id` | Go filters to one account; Rust callers filter by `account_id` |
| Workflows.Get / Stages | GetWorkflow | gen `get` / `stages` | |
| Workflows.GetStage → WorkflowStageView | GetWorkflowStage | `stage` → `WorkflowStageView`; gen `get_stage` → `WorkflowStageDetail` | the same reduction: `topic_id` ← `id`, `subject` ← `name`, `entry_count` ← `emails_count`; a stage HEY does not have is a 404 in both |
| Workflows.Create / Update / Delete / CreateStage / UpdateStage / DeleteStage / MoveStage / ClearStage | CreateWorkflow, UpdateWorkflow, DeleteWorkflow, CreateWorkflowStage, UpdateWorkflowStage, DeleteWorkflowStage, MoveWorkflowStage, ClearWorkflowStage | gen `create` / `update` / `delete` / `create_stage` / `update_stage` / `delete_stage` / `move_stage` / `clear_stage` | JSON in both: a create answers `201` with the record, the rest `204`; any `3xx`, an account guard's redirect included, is an API error carrying its status and is not followed |
| Workflows.StageTopic / MoveTopic / RepositionTopic / UnstageTopic / TopicWorkflows | CreateWorkflowStaging, MoveWorkflowStaging, RepositionWorkflowStaging, DeleteWorkflowStaging, ListTopicWorkflows | gen `create_staging` / `move_staging` / `reposition_staging` / `delete_staging` / `list_topic` | one JSON request each; staging takes an optional stage, without one the first stage |
| World.Publish / Update / Delete / ExportSubscribers / ImportSubscribers | forms, CSV, multipart | `publish` / `update_post` / `delete_post` / `export_subscribers` / `import_subscribers` | Publish takes only a redirect to `/world/posts/{token}`, the token lowercase hex (so `/world/posts/new` is an error), and answers the token, under one operation with its sender read inside it (quiet in Rust, so the read neither passes the gate again nor announces itself; a nested `GetIdentity` in Go); Update only the one to its own post; Delete one to `/world/lists/{list}` or, for a native app's User-Agent, `/recede_historical_location`; any other redirect or 2xx, an account guard's redirect included, is an API error carrying its status and request id, and neither follows one. For an import, HEY's 302 or 303 to `/world/lists/{list}/imports/{id}` is an import HEY accepted and processes in the background, in both; any other redirect or success (the upload form HEY sends a refused file back to) is an API error carrying its status and request id, and an error status maps as any request's does: a 422 is `validation` in Rust and an `api_error` carrying 422 in Go |
| Search.Search / SearchPage / Filters | AdvancedSearch / GetAdvancedSearchFilters | `search` / `search_page` / gen `get_advanced_filters` | |
| Publications.Get / Create / Delete | GetTopicPublication, forms | gen `get` / `publish` / `unpublish` | Create takes only the redirect to `/topics/{id}/publication/edit` and then reads the publication back, both inside one operation; Delete only the one to the topic; any other redirect or 2xx, an account guard's redirect included, is an API error carrying its status and request id, and neither follows one |
| Extenzions.List | GetNavigation | `list` | Go announces a nested `GetNavigation`; Rust announces `ListExtenzions` only |
| Extenzions.Create / Update / Delete | forms, DeleteExtenzion | `create` / `update` → `Option<Extenzion>` / gen `delete` | Create and Update take only a 2xx as success in both, `None` when it carries no body; any redirect (an account guard answers a `.json` write with a redirect or a 404) is an API error carrying its status and request id, and neither follows one |
| Attachments.CreateDirectUpload / Upload | CreateDirectUpload, storage PUT | gen `create_direct_upload` / `upload` | Go refuses an empty reservation at the single call; Rust inside `upload` |
| BulkReplies.Draft / Send / Undo | NewBulkReply / CreateBulkReply, form | `draft` / `send` / `undo` | Undo takes only the redirect to its own bulk reply as success in both; any other redirect or 2xx, an account guard's redirect included, is an API error carrying its status and request id, and neither follows one, the one to `/` once the replies went out among them |
| Collections.List / Get / GetPage | ListCollections / GetCollection | gen | |
| Collections.Update / Create / AddTopic / RemoveTopic | UpdateCollection, CreateCollection, CreateTopicCollecting, DeleteTopicCollecting | `update_collection` / `create_collection` / `add_topic` / `remove_topic` | Create answers the new collection in both; a `3xx` from any of them is an error carrying its status, and neither follows one |
| Collections.Delete | DeleteCollection | `delete` | HEY answers 204 No Content, in both |
| Folders.Get / GetPage | GetFolder | gen `get` → `Page` | |
| Clips.List / Create / Delete | ListClips, CreateClip, DeleteClip | gen `list` → `Page` / `create_clip` / gen `delete` | Create answers the new clip in both; a `3xx` from either write is an error carrying its status, and neither follows one |
| Designations.Create / Destroy | CreateBoxDesignation / DeleteBoxDesignation | `create_box_designation` / gen `delete` | |
| Snippets.List / Create / Update / Delete | ListSnippets, CreateSnippet, UpdateSnippet, DeleteSnippet | gen `list` / `create_snippet` / `update_snippet` / gen `delete` | Create answers the new snippet in both; a `3xx` from any write is an error carrying its status, and neither follows one |
| Stickies.List(limit) / Create / Update / Delete / Move | ListStickies … MoveSticky | `list_up_to` / `create_sticky` / `update_sticky` / gen `delete` / `move_to` | both clamp the limit to 100 |

## Rust-only

`CalendarEvents::update` (a six-field partial revision), `Boxes::kinds`, `FromStr` for the
typed enums, `ContactConflict::from_error`, `services::write_info`, and every generated
method Go reaches only through its generated client (`messages.create`, `topics.trash` with
params, `clearances.get`, …).

## Waived

- `Contacts.Clearances` — deprecated in Go; `clearances().summary()` is the same read.
- `Client.BoxIDByKind` lives on Go's client; Rust's `Boxes::id_by_kind` is the counterpart.

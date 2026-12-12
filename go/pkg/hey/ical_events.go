package hey

import (
	"context"
	"net/http"
	"strconv"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// ImportIcalFile imports a calendar file into one of the person's own calendars, calendarID:
// signedID is the signed id of a direct upload of a text/calendar file. HEY imports it in the
// background, so the events arrive as the import makes them. CodeNotFound for a calendar that
// is not the person's or one that mirrors a feed; CodeValidation for a file that is empty or
// not text/calendar.
//
// HEY answers an import with a redirect to the calendar's weeks, /calendar/weeks, and the SDK
// takes that redirect as the answer rather than follow it. Any other redirect is HEY importing
// nothing, and is an API error whose HTTPStatus is the redirect's: one to the family
// reactivation page when the account's family organizer has to reactivate it.
func (s *CalendarsService) ImportIcalFile(ctx context.Context, signedID string, calendarID int64) error {
	op := OperationInfo{
		Service: "Calendars", Operation: "CreateIcalFileUpload",
		ResourceType: "calendar", IsMutation: true, ResourceID: calendarID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.CreateIcalFileUploadRequestContent{
			CalendarIcalUploadFile: generated.IcalFileUpload{IcalFile: signedID, DestinationCalendarId: calendarID},
		}
		// The raw request, so the redirect is read before its body, which may fail to arrive.
		resp, err := s.client.genClient().CreateIcalFileUpload(contextWithRedirectAsAnswer(ctx), body)
		if err != nil {
			return err
		}
		if location, redirected := redirectAnswer(resp); redirected {
			_ = resp.Body.Close()
			if IcalFileImported(location) {
				return nil
			}
			return calendarWriteRedirected(resp, location, "imported",
				"HEY answered with a redirect that is not the calendar, so nothing is known to be imported")
		}
		parsed, perr := generated.ParseCreateIcalFileUploadResponse(resp)
		if perr != nil {
			return perr
		}
		return CheckResponse(parsed.HTTPResponse)
	})
}

// IcalFileImported reads the redirect HEY answers a calendar file import with, for a caller
// holding that Location: the calendar's weeks, /calendar/weeks, is the import, and anything
// else is no import.
func IcalFileImported(location string) bool {
	parts := locationSegments(location)
	return len(parts) == 2 && parts[0] == "calendar" && parts[1] == "weeks"
}

// ReplyToEntryIcalEvent answers an invitation a message carried (RSVP), from
// reply.SenderEmailAddress, one of the person's own addresses. accepted, tentative and
// declined mail the organizer; needs_action and delegated record the attendance alone.
// accepted and tentative put the event on reply.CalendarId, one of the person's own calendars,
// or revise the calendar's copy when it is already on one; a decline takes it off a calendar
// nobody else is on, which deletes it.
//
// HEY answers a reply with a redirect to the calendar file's page,
// /entries/{entryID}/ical_events/{icalEventID}, and the SDK takes that redirect as the answer
// rather than follow it. HEY answers the same redirect having recorded and sent nothing when
// the reply is not a decline, names no calendar, and the file is not on one of the person's
// calendars yet, so a nil error says HEY took the request, not that a reply went out; give
// reply.CalendarId for an invitation not on a calendar. Any other redirect is HEY recording
// nothing, and is an API error whose HTTPStatus is the redirect's: one to the family
// reactivation page when the account's family organizer has to reactivate it. The reply mails
// the organizer, so it is never sent twice.
func (s *CalendarEventsService) ReplyToEntryIcalEvent(ctx context.Context, entryID, icalEventID int64, reply generated.EntryIcalEventReply) error {
	op := OperationInfo{
		Service: "CalendarEvents", Operation: "ReplyToEntryIcalEvent",
		ResourceType: "calendar_event", IsMutation: true, ResourceID: icalEventID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.ReplyToEntryIcalEventRequestContent{CalendarEventOutboundReply: reply}
		// The raw request, so the redirect is read before its body, which may fail to arrive.
		resp, err := s.client.genClient().ReplyToEntryIcalEvent(contextWithRedirectAsAnswer(ctx), entryID, icalEventID, body)
		if err != nil {
			return err
		}
		if location, redirected := redirectAnswer(resp); redirected {
			_ = resp.Body.Close()
			if EntryIcalEventAnswered(location, entryID, icalEventID) {
				return nil
			}
			return calendarWriteRedirected(resp, location, "sent",
				"HEY answered with a redirect that is not the calendar file, so no reply is known to be sent")
		}
		parsed, perr := generated.ParseReplyToEntryIcalEventResponse(resp)
		if perr != nil {
			return perr
		}
		return CheckResponse(parsed.HTTPResponse)
	})
}

// SyncEntryIcalEvent puts a calendar file a message carried on a calendar, or brings the
// calendar's copy up to this revision. A file already on one of the person's calendars is
// revised there, whatever calendarID says; one that is not goes on calendarID, one of the
// person's own calendars, and with calendarID zero is left as it is. Nothing is mailed.
//
// HEY answers with a redirect to the calendar file's page,
// /entries/{entryID}/ical_events/{icalEventID}, including when it left the file as it was, and
// the SDK takes that redirect as the answer rather than follow it. Any other redirect is HEY
// syncing nothing, and is an API error whose HTTPStatus is the redirect's: one to the family
// reactivation page when the account's family organizer has to reactivate it.
func (s *CalendarEventsService) SyncEntryIcalEvent(ctx context.Context, entryID, icalEventID, calendarID int64) error {
	op := OperationInfo{
		Service: "CalendarEvents", Operation: "SyncEntryIcalEvent",
		ResourceType: "calendar_event", IsMutation: true, ResourceID: icalEventID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		params := &generated.SyncEntryIcalEventParams{}
		if calendarID != 0 {
			params.CalendarId = &calendarID
		}
		// The raw request, so the redirect is read before its body, which may fail to arrive.
		resp, err := s.client.genClient().SyncEntryIcalEvent(contextWithRedirectAsAnswer(ctx), entryID, icalEventID, params)
		if err != nil {
			return err
		}
		if location, redirected := redirectAnswer(resp); redirected {
			_ = resp.Body.Close()
			if EntryIcalEventAnswered(location, entryID, icalEventID) {
				return nil
			}
			return calendarWriteRedirected(resp, location, "synced",
				"HEY answered with a redirect that is not the calendar file, so nothing is known to be synced")
		}
		parsed, perr := generated.ParseSyncEntryIcalEventResponse(resp)
		if perr != nil {
			return perr
		}
		return CheckResponse(parsed.HTTPResponse)
	})
}

// EntryIcalEventAnswered reads the redirect HEY answers a reply to, or a sync of, calendar file
// icalEventID on message entryID with, for a caller holding that Location: the calendar file's
// page, /entries/{entryID}/ical_events/{icalEventID}, is HEY taking the request, and anything
// else is HEY doing nothing. HEY answers a reply it refused for want of a calendar with the same
// page, so true does not say a reply was sent.
func EntryIcalEventAnswered(location string, entryID, icalEventID int64) bool {
	parts := locationSegments(location)
	return len(parts) == 4 && parts[0] == "entries" && parts[1] == strconv.FormatInt(entryID, 10) &&
		parts[2] == "ical_events" && parts[3] == strconv.FormatInt(icalEventID, 10)
}

// calendarWriteRedirected is the error for a redirect HEY answered a calendar write with in
// place of making it. done says in the past tense what the write would have done ("synced"),
// and otherwise is the message for a redirect the SDK has no reading of. The redirect's own
// status is the error's, and the Location is not quoted.
func calendarWriteRedirected(resp *http.Response, location, done, otherwise string) *Error {
	message := otherwise
	if isFamilyReactivation(location) {
		message = "the account is inactive until its family organizer reactivates it, so nothing was " + done
	}
	e := ErrAPI(resp.StatusCode, message)
	e.RequestID = resp.Header.Get("X-Request-Id")
	return e
}

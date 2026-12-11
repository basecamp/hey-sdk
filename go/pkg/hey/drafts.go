package hey

import (
	"html"
	"strconv"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// DraftSentAs answers the contact a saved draft sends as, the way HEY reckons it
// (Entry#sent_as): its sender, else its creator. HEY names a sender only when it
// differs from the creator, so a draft sent from the person's own address carries a
// creator and no sender, and that creator need not be the account's default sender.
// Its Id is the ActingSenderID a revision of the draft carries; a zero Contact means
// HEY named neither.
func DraftSentAs(edit *generated.MessageEditState) generated.Contact {
	if edit == nil {
		return generated.Contact{}
	}
	return sentAs(edit.Sender, edit.Creator)
}

// ReplySentAs answers the contact a reply goes out as, from NewReply's prefill: the
// sender HEY resolved from the thread when it differs from the acting user, else the
// creator, the acting user's own contact. Its Id is the actingSenderID CreateReply and
// CreateReplyDraft take. Passing the prefill's Sender.Id alone sends zero for a
// reply from the person's own address, and zero falls back to the account's default
// sender, which need not be that address.
func ReplySentAs(prefill *generated.MessageDraft) generated.Contact {
	if prefill == nil {
		return generated.Contact{}
	}
	return sentAs(prefill.Sender, prefill.Creator)
}

func sentAs(sender, creator generated.Contact) generated.Contact {
	if sender.Id != 0 {
		return sender
	}
	return creator
}

// DraftContentFromEdit is a draft's edit state as the whole DraftContent a revision
// sends back: its subject, body, recipients, the identity it is sent as
// (DraftSentAs) and its scheduled delivery. HEY revises a draft from the whole of what
// is sent, so an edit starts here and changes only what it means to: a hand-built
// DraftContent left with a zero ActingSenderID moves the draft to the account's
// default sender, and one with a nil Schedule unschedules it.
//
// The schedule is said back as the served moment's own UTC date and hour, which is how
// HEY's API reads a schedule's date and hour. HEY schedules to the hour, so a moment
// between whole hours (set from a HEY app on a fractional-offset clock) comes back
// truncated to its hour; a caller that must not move it checks the minutes first.
func DraftContentFromEdit(edit *generated.MessageEditState) DraftContent {
	if edit == nil {
		return DraftContent{}
	}
	content := DraftContent{
		Subject:        edit.Subject,
		Content:        edit.Content,
		To:             contactAddresses(edit.Addressed.Directly),
		CC:             contactAddresses(edit.Addressed.Copied),
		BCC:            contactAddresses(edit.Addressed.Blindcopied),
		ActingSenderID: DraftSentAs(edit).Id,
	}
	if !edit.ScheduledDeliveryAt.IsZero() {
		at := edit.ScheduledDeliveryAt.UTC()
		content.Schedule = &DraftSchedule{Date: at.Format("2006-01-02"), Hour: at.Hour()}
	}
	return content
}

// contactAddresses is the email addresses of contacts, skipping any HEY served
// without one.
func contactAddresses(contacts []generated.Contact) []string {
	var addresses []string
	for _, contact := range contacts {
		if contact.EmailAddress != "" {
			addresses = append(addresses, contact.EmailAddress)
		}
	}
	return addresses
}

const actionTextAttachmentTag = "action-text-attachment"

// DraftAttachment holds structured metadata extracted from an embedded
// <action-text-attachment> element in ActionText / Trix HTML content.
type DraftAttachment struct {
	RawHTML     string `json:"raw_html"`
	SGID        string `json:"sgid,omitempty"`
	Filename    string `json:"filename,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	ByteSize    int64  `json:"byte_size,omitempty"`
}

// ExtractDraftAttachments extracts all <action-text-attachment ...> elements from
// Trix / ActionText HTML content and returns the remaining HTML with those elements
// removed alongside structured attachment metadata.
func ExtractDraftAttachments(content string) (string, []DraftAttachment) {
	if content == "" {
		return "", nil
	}
	z := nethtml.NewTokenizer(strings.NewReader(content))
	var (
		out         strings.Builder
		attachments []DraftAttachment
	)
	for {
		tt := z.Next()
		if tt == nethtml.ErrorToken {
			if raw := z.Raw(); len(raw) > 0 {
				out.Write(raw)
			}
			break
		}
		if tt == nethtml.StartTagToken || tt == nethtml.SelfClosingTagToken {
			raw := string(z.Raw())
			name, hasAttr := z.TagName()
			if string(name) == actionTextAttachmentTag {
				attrs := make(map[string]string)
				for hasAttr {
					var k, v []byte
					k, v, hasAttr = z.TagAttr()
					if key := string(k); key != "" {
						attrs[key] = string(v)
					}
				}
				elemHTML := raw
				var unclosedTail strings.Builder
				if tt == nethtml.StartTagToken {
					depth := 1
					var inner strings.Builder
					for depth > 0 {
						nt := z.Next()
						if nt == nethtml.ErrorToken {
							if tail := z.Raw(); len(tail) > 0 {
								inner.Write(tail)
							}
							break
						}
						inner.Write(z.Raw())
						switch nt {
						case nethtml.StartTagToken:
							nname, _ := z.TagName()
							if string(nname) == actionTextAttachmentTag {
								depth++
							}
						case nethtml.EndTagToken:
							nname, _ := z.TagName()
							if string(nname) == actionTextAttachmentTag {
								depth--
							}
						default:
						}
					}
					if depth == 0 {
						elemHTML += inner.String()
					} else {
						unclosedTail.WriteString(inner.String())
					}
				}

				var byteSize int64
				if rawSize, ok := attrs["filesize"]; ok {
					if parsed, err := strconv.ParseInt(strings.TrimSpace(rawSize), 10, 64); err == nil {
						byteSize = parsed
					}
				} else if rawSize, ok := attrs["byte-size"]; ok {
					if parsed, err := strconv.ParseInt(strings.TrimSpace(rawSize), 10, 64); err == nil {
						byteSize = parsed
					}
				}

				attachments = append(attachments, DraftAttachment{
					RawHTML:     elemHTML,
					SGID:        attrs["sgid"],
					Filename:    attrs["filename"],
					ContentType: attrs["content-type"],
					ByteSize:    byteSize,
				})
				if unclosedTail.Len() > 0 {
					out.WriteString(unclosedTail.String())
				}
				continue
			}
			out.WriteString(raw)
			continue
		}
		out.Write(z.Raw())
	}
	if len(attachments) == 0 {
		return content, nil
	}
	return out.String(), attachments
}

// StripDraftAttachments removes all <action-text-attachment ...> elements from
// Trix / ActionText HTML content while leaving the rest of the HTML intact.
func StripDraftAttachments(content string) string {
	stripped, _ := ExtractDraftAttachments(content)
	return stripped
}

// BuildAttachmentTag returns an ActionText attachment tag for a completed direct
// upload. Returns empty string when upload is nil or has an empty AttachableSgid.
func BuildAttachmentTag(upload *generated.DirectUpload) string {
	if upload == nil || upload.AttachableSgid == "" {
		return ""
	}
	return `<action-text-attachment sgid="` + html.EscapeString(upload.AttachableSgid) + `"></action-text-attachment>`
}

// AppendAttachmentTags appends non-empty <action-text-attachment> HTML tags to content.
func AppendAttachmentTags(content string, tags ...string) string {
	var extra strings.Builder
	for _, tag := range tags {
		if tag != "" {
			extra.WriteString(tag)
		}
	}
	if extra.Len() == 0 {
		return content
	}
	return content + extra.String()
}

// AppendAttachments builds ActionText attachment tags for each non-nil direct upload
// and appends them to content.
func AppendAttachments(content string, uploads ...*generated.DirectUpload) string {
	if len(uploads) == 0 {
		return content
	}
	tags := make([]string, 0, len(uploads))
	for _, upload := range uploads {
		if tag := BuildAttachmentTag(upload); tag != "" {
			tags = append(tags, tag)
		}
	}
	return AppendAttachmentTags(content, tags...)
}

// PreserveAttachmentTags re-appends previously extracted attachment tags whose SGID
// (or raw HTML when no SGID is set) is missing from content.
func PreserveAttachmentTags(content string, attachments []DraftAttachment) string {
	if len(attachments) == 0 {
		return content
	}
	_, existing := ExtractDraftAttachments(content)
	seenSGIDs := make(map[string]struct{}, len(existing))
	seenRaw := make(map[string]struct{}, len(existing))
	for _, att := range existing {
		if att.SGID != "" {
			seenSGIDs[att.SGID] = struct{}{}
		}
		seenRaw[att.RawHTML] = struct{}{}
	}

	var missing []string
	for _, att := range attachments {
		if att.RawHTML == "" {
			continue
		}
		if att.SGID != "" {
			if _, ok := seenSGIDs[att.SGID]; ok {
				continue
			}
			seenSGIDs[att.SGID] = struct{}{}
		} else {
			if _, ok := seenRaw[att.RawHTML]; ok {
				continue
			}
		}
		seenRaw[att.RawHTML] = struct{}{}
		missing = append(missing, att.RawHTML)
	}
	return AppendAttachmentTags(content, missing...)
}

package hey

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// newTwoPageTestClient serves path as two pages: the first links to page 2, the second links
// nowhere. It records the page parameter of every request.
func newTwoPageTestClient(t *testing.T, path, first, last string) (*Client, *[]string) {
	t.Helper()
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != path {
			t.Errorf("request = %s %s, want GET %s", r.Method, r.URL.Path, path)
		}
		page := r.URL.Query().Get("page")
		pages = append(pages, page)
		w.Header().Set("Content-Type", "application/json")
		if page == "" {
			w.Header().Set("Link", `<https://app.hey.com`+path+`?page=2>; rel="next"`)
			w.Write([]byte(first))
		} else {
			w.Write([]byte(last))
		}
	}))
	t.Cleanup(srv.Close)
	return NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0)), &pages
}

const autoResponderJSON = `{"user_id":3,"account_id":5,"email_address":"jason@example.com","active":true,"audience":"screened_only","content":"<div>Away until Monday</div>"}`

func TestIdentityService_AutoResponders(t *testing.T) {
	client, pages := newTwoPageTestClient(t, "/my/auto_responders.json",
		`{"auto_responders":[`+autoResponderJSON+`]}`, `{"auto_responders":[]}`)

	first, err := client.Identity().ListAutoResponders(context.Background(), "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	last, err := client.Identity().ListAutoResponders(context.Background(), first.NextPage)
	if err != nil {
		t.Fatalf("last page: %v", err)
	}

	want := generated.AutoResponder{
		UserId: 3, AccountId: 5, EmailAddress: "jason@example.com", Active: true,
		Audience: generated.AutoResponderAudienceScreenedOnly, Content: "<div>Away until Monday</div>",
	}
	if !reflect.DeepEqual(*first, AutoRespondersPage{AutoResponders: []generated.AutoResponder{want}, NextPage: "2"}) {
		t.Errorf("first page = %#v", *first)
	}
	if len(last.AutoResponders) != 0 || last.NextPage != "" {
		t.Errorf("last page = %#v", *last)
	}
	if !reflect.DeepEqual(*pages, []string{"", "2"}) {
		t.Errorf("pages requested = %q", *pages)
	}

	client = newServiceTestClient(t, map[string]string{"/my/users/3/auto_responder.json": autoResponderJSON})
	responder, err := client.Identity().GetAutoResponder(context.Background(), 3)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !reflect.DeepEqual(*responder, want) {
		t.Errorf("get = %#v, want %#v", *responder, want)
	}
}
func TestIdentityService_UpdateAutoResponder(t *testing.T) {
	active := false
	client := newMutationTestClientWithValidation(t, "PUT", "/my/users/3/auto_responder.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			want := map[string]any{"auto_responder": map[string]any{"active": false, "audience": "screened_and_new_contacts"}}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want only the fields set: %#v", body, want)
			}
		}, "")

	err := client.Identity().UpdateAutoResponder(context.Background(), 3, generated.AutoResponderParams{
		Active: &active, Audience: "screened_and_new_contacts",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIdentityService_UpdateAutoResponderClearsContent(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "PUT", "/my/users/3/auto_responder.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			want := map[string]any{"auto_responder": map[string]any{"content": ""}}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want an empty content sent: %#v", body, want)
			}
		}, "")

	empty := ""
	if err := client.Identity().UpdateAutoResponder(context.Background(), 3, generated.AutoResponderParams{Content: &empty}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIdentityService_ListNotificationBells(t *testing.T) {
	imbox := `"imbox":{"notifiable_sgid":"imbox-sgid","notifying":true}`
	client, pages := newTwoPageTestClient(t, "/my/notification_bells.json",
		`{`+imbox+`,"notification_bells":[{"id":8,"account_id":5,"notifiable_type":"Topic","notifiable_id":13,"notifiable_sgid":"topic-sgid","kind":"topic","name":"Kitchen renovation"}]}`,
		`{`+imbox+`,"notification_bells":[]}`)

	first, err := client.Identity().ListNotificationBells(context.Background(), "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	last, err := client.Identity().ListNotificationBells(context.Background(), first.NextPage)
	if err != nil {
		t.Fatalf("last page: %v", err)
	}

	wantImbox := generated.ImboxNotificationBell{NotifiableSgid: "imbox-sgid", Notifying: true}
	want := NotificationBellsPage{
		Imbox: wantImbox,
		NotificationBells: []generated.NotificationBell{{
			Id: 8, AccountId: 5, NotifiableType: "Topic", NotifiableId: 13, NotifiableSgid: "topic-sgid",
			Kind: "topic", Name: "Kitchen renovation",
		}},
		NextPage: "2",
	}
	if !reflect.DeepEqual(*first, want) {
		t.Errorf("first page = %#v, want %#v", *first, want)
	}
	if last.Imbox != wantImbox || len(last.NotificationBells) != 0 || last.NextPage != "" {
		t.Errorf("last page = %#v, want the Imbox again and no bells", *last)
	}
	if !reflect.DeepEqual(*pages, []string{"", "2"}) {
		t.Errorf("pages requested = %q", *pages)
	}
}
func TestIdentityService_NotificationBellWrites(t *testing.T) {
	sgid := "BAh7CEkiCGdpZAY6BkVU-Ii_==--0123abcd"
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.EscapedPath())
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	if err := client.Identity().EnableNotificationBell(context.Background(), sgid); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if err := client.Identity().DisableNotificationBell(context.Background(), sgid); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if err := client.Identity().ToggleNotificationBell(context.Background(), sgid); err != nil {
		t.Fatalf("toggle: %v", err)
	}

	want := []string{
		"PUT /my/notification_bells/" + sgid + ".json",
		"DELETE /my/notification_bells/" + sgid + ".json",
		"POST /my/notification_bells/" + sgid + "/toggle.json",
	}
	if !reflect.DeepEqual(requests, want) {
		t.Errorf("requests = %q, want %q", requests, want)
	}
}

func TestIdentityService_DeleteInboundRedelivery(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "DELETE", "/my/inbound_redeliveries/21.json", nil, "")

	if err := client.Identity().DeleteInboundRedelivery(context.Background(), 21); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestIdentityService_ListInboundRedeliveries(t *testing.T) {
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/my/inbound_redeliveries.json" {
			t.Errorf("path = %s", r.URL.Path)
		}
		pages = append(pages, r.URL.Query().Get("page"))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", `<https://app.hey.com/my/inbound_redeliveries.json?page=2>; rel="next"`)
		}
		w.Write([]byte(`{"inbound_redeliveries":[{"id":21,"created_at":"2026-12-01T10:00:00Z","user_id":3,"recipient_id":6,` +
			`"sender":{"id":9,"name":"Newsletter","email_address":"news@example.com"},` +
			`"user":{"id":42,"name":"Jason","email_address":"jason@example.com"},` +
			`"recipient":{"id":43,"name":"Jason","email_address":"jason@example.org"}}]}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	first, err := client.Identity().ListInboundRedeliveries(context.Background(), "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if first.NextPage != "2" || len(first.InboundRedeliveries) != 1 {
		t.Fatalf("first page = %#v", first)
	}
	redelivery := first.InboundRedeliveries[0]
	if redelivery.Id != 21 || redelivery.UserId != 3 || redelivery.RecipientId != 6 ||
		redelivery.Sender.EmailAddress != "news@example.com" || redelivery.Recipient.EmailAddress != "jason@example.org" {
		t.Errorf("redelivery = %#v", redelivery)
	}

	last, err := client.Identity().ListInboundRedeliveries(context.Background(), first.NextPage)
	if err != nil {
		t.Fatalf("last page: %v", err)
	}
	if last.NextPage != "" {
		t.Errorf("last page next = %q, want none", last.NextPage)
	}
	if !reflect.DeepEqual(pages, []string{"", "2"}) {
		t.Errorf("pages requested = %q", pages)
	}
}

func TestIdentityService_ListRecyclables(t *testing.T) {
	feedbox := `"feedbox":{"recyclable_sgid":"feed-sgid","recyclable_type":"Box","recyclable_id":2,"name":"The Feed","period":"30_days"}`
	client, pages := newTwoPageTestClient(t, "/my/accounts/5/recyclables.json",
		`{`+feedbox+`,`+
			`"recyclers":[{"recyclable_sgid":"contact-sgid","recyclable_type":"Contact","recyclable_id":9,"name":"Newsletter","email_address":"news@example.com","period":"1_day"}],`+
			`"suggested_contacts":[{"recyclable_sgid":"heavy-sgid","recyclable_type":"Contact","recyclable_id":10,"name":"Deals","email_address":"deals@example.com","period":null}]}`,
		`{`+feedbox+`,"recyclers":[{"recyclable_sgid":"domain-sgid","recyclable_type":"Domain","recyclable_id":11,"name":"example.org","period":"2_years"}]}`)

	first, err := client.Identity().ListRecyclables(context.Background(), 5, "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	last, err := client.Identity().ListRecyclables(context.Background(), 5, first.NextPage)
	if err != nil {
		t.Fatalf("last page: %v", err)
	}

	if first.Feedbox.Period != generated.RecyclerPeriodN30Days || first.Feedbox.RecyclableType != "Box" || last.Feedbox != first.Feedbox {
		t.Errorf("feedbox = %#v then %#v, want the Feed on both pages", first.Feedbox, last.Feedbox)
	}
	if len(first.Recyclers) != 1 || first.Recyclers[0].EmailAddress != "news@example.com" ||
		first.Recyclers[0].Period != generated.RecyclerPeriodN1Day || first.NextPage != "2" {
		t.Errorf("first page = %#v", *first)
	}
	if len(first.SuggestedContacts) != 1 || first.SuggestedContacts[0].Period != "" {
		t.Errorf("suggested contacts = %#v, want one without a period", first.SuggestedContacts)
	}
	if len(last.Recyclers) != 1 || last.Recyclers[0].RecyclableType != "Domain" || last.SuggestedContacts != nil || last.NextPage != "" {
		t.Errorf("last page = %#v, want the domain and no suggestions", *last)
	}
	if !reflect.DeepEqual(*pages, []string{"", "2"}) {
		t.Errorf("pages requested = %q", *pages)
	}
}
func TestIdentityService_RecyclerWrites(t *testing.T) {
	updating := newMutationTestClientWithValidation(t, "PUT", "/my/accounts/5/recyclables/contact-sgid.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			if !reflect.DeepEqual(body, map[string]any{"period": "90_days"}) {
				t.Errorf("body = %#v, want period 90_days", body)
			}
		}, "")
	if err := updating.Identity().UpdateRecycler(context.Background(), 5, "contact-sgid", generated.RecyclerPeriodN90Days); err != nil {
		t.Fatalf("update: %v", err)
	}

	deleting := newMutationTestClientWithValidation(t, "DELETE", "/my/accounts/5/recyclables/contact-sgid.json", nil, "")
	if err := deleting.Identity().DeleteRecycler(context.Background(), 5, "contact-sgid"); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestIdentityService_UpdateRecycler_UnknownPeriod(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		w.Write([]byte(`{"error":"unknown period"}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	err := client.Identity().UpdateRecycler(context.Background(), 5, "contact-sgid", "3_weeks")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusUnprocessableEntity {
		t.Fatalf("err = %v, want a 422", err)
	}
}

const contactGroupJSON = `{"id":4,"name":"Family","contacts_count":1}`

func TestContactsService_ListGroups(t *testing.T) {
	client, pages := newTwoPageTestClient(t, "/my/accounts/5/contact_groups.json",
		`{"contact_groups":[`+contactGroupJSON+`]}`, `{"contact_groups":[{"id":7,"name":"Work","contacts_count":0}]}`)

	first, err := client.Contacts().ListGroups(context.Background(), 5, "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	last, err := client.Contacts().ListGroups(context.Background(), 5, first.NextPage)
	if err != nil {
		t.Fatalf("last page: %v", err)
	}

	want := ContactGroupsPage{ContactGroups: []generated.ContactGroup{{Id: 4, Name: "Family", ContactsCount: 1}}, NextPage: "2"}
	if !reflect.DeepEqual(*first, want) {
		t.Errorf("first page = %#v, want %#v", *first, want)
	}
	if !reflect.DeepEqual(*last, ContactGroupsPage{ContactGroups: []generated.ContactGroup{{Id: 7, Name: "Work"}}}) {
		t.Errorf("last page = %#v", *last)
	}
	if !reflect.DeepEqual(*pages, []string{"", "2"}) {
		t.Errorf("pages requested = %q", *pages)
	}
}

func TestContactsService_GetGroup(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/my/accounts/5/contact_groups/4.json": `{"contact_group":` + contactGroupJSON + `}`,
	})

	group, err := client.Contacts().GetGroup(context.Background(), 5, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *group != (generated.ContactGroup{Id: 4, Name: "Family", ContactsCount: 1}) {
		t.Errorf("group = %#v", *group)
	}
}

func TestContactsService_ListGroupContacts(t *testing.T) {
	client, pages := newTwoPageTestClient(t, "/my/accounts/5/contact_groups/4/contacts.json",
		`{"contacts":[{"id":42,"name":"Jason","email_address":"jason@example.com"}]}`,
		`{"contacts":[{"id":43,"name":"David","email_address":"david@example.com"}]}`)

	first, err := client.Contacts().ListGroupContacts(context.Background(), 5, 4, "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	last, err := client.Contacts().ListGroupContacts(context.Background(), 5, 4, first.NextPage)
	if err != nil {
		t.Fatalf("last page: %v", err)
	}

	if len(first.Contacts) != 1 || first.Contacts[0].EmailAddress != "jason@example.com" || first.NextPage != "2" {
		t.Errorf("first page = %#v", *first)
	}
	if len(last.Contacts) != 1 || last.Contacts[0].EmailAddress != "david@example.com" || last.NextPage != "" {
		t.Errorf("last page = %#v", *last)
	}
	if !reflect.DeepEqual(*pages, []string{"", "2"}) {
		t.Errorf("pages requested = %q", *pages)
	}
}
func TestContactsService_CreateGroup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/my/accounts/5/contact_groups.json" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"contact_group":` + contactGroupJSON + `}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	group, err := client.Contacts().CreateGroup(context.Background(), 5, generated.ContactGroupParams{
		Name: "Family", Contacts: &[]string{"jason@example.com"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if *group != (generated.ContactGroup{Id: 4, Name: "Family", ContactsCount: 1}) {
		t.Errorf("group = %#v", *group)
	}
}

func TestContactsService_GroupWrites(t *testing.T) {
	updating := newMutationTestClientWithValidation(t, "PUT", "/my/accounts/5/contact_groups/4.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			want := map[string]any{"contact_group": map[string]any{"name": "Close family"}}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want only the name: %#v", body, want)
			}
		}, "")
	if err := updating.Contacts().UpdateGroup(context.Background(), 5, 4, generated.ContactGroupParams{Name: "Close family"}); err != nil {
		t.Fatalf("update: %v", err)
	}

	emptying := newMutationTestClientWithValidation(t, "PUT", "/my/accounts/5/contact_groups/4.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			want := map[string]any{"contact_group": map[string]any{"contacts": []any{}}}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want an explicit empty contacts list: %#v", body, want)
			}
		}, "")
	if err := emptying.Contacts().UpdateGroup(context.Background(), 5, 4, generated.ContactGroupParams{Contacts: &[]string{}}); err != nil {
		t.Fatalf("empty: %v", err)
	}

	deleting := newMutationTestClientWithValidation(t, "DELETE", "/my/accounts/5/contact_groups/4.json", nil, "")
	if err := deleting.Contacts().DeleteGroup(context.Background(), 5, 4); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestContactsService_GetUser(t *testing.T) {
	client := newServiceTestClient(t, map[string]string{
		"/contacts/42/user.json": `{"contact":{"id":42,"name":"Jason","email_address":"jason@example.com"},` +
			`"name_tag":{"enabled":true,"content":"<div>Founder</div>","limit":60}}`,
	})

	user, err := client.Contacts().GetUser(context.Background(), 42)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.Contact.Id != 42 || user.Contact.Name != "Jason" {
		t.Errorf("contact = %#v", user.Contact)
	}
	if user.NameTag != (generated.NameTag{Enabled: true, Content: "<div>Founder</div>", Limit: 60}) {
		t.Errorf("name tag = %#v", user.NameTag)
	}
}

func TestContactsService_UpdateUser(t *testing.T) {
	enabled := false
	nameTag := ""
	client := newMutationTestClientWithValidation(t, "PUT", "/contacts/42/user.json",
		func(t *testing.T, body map[string]any) {
			t.Helper()
			want := map[string]any{"user": map[string]any{
				"contact_attributes":  map[string]any{"name": "Jason Fried"},
				"name_tag_attributes": map[string]any{"enabled": false, "content": ""},
			}}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %#v, want %#v", body, want)
			}
		}, "")

	err := client.Contacts().UpdateUser(context.Background(), 42, generated.ContactUserParams{
		ContactAttributes: &generated.ContactUserNameParams{Name: "Jason Fried"},
		NameTagAttributes: &generated.NameTagParams{Enabled: &enabled, Content: &nameTag},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestPublicationsService_List(t *testing.T) {
	var pages []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/my/accounts/5/publications.json" {
			t.Errorf("path = %s", r.URL.Path)
		}
		pages = append(pages, r.URL.Query().Get("page"))
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", `<https://app.hey.com/my/accounts/5/publications.json?page=2>; rel="next"`)
		}
		w.Write([]byte(`{"publications":[{"id":7,"topic_id":13,"subject":"Kitchen renovation","url":"https://hey.com/p/abc","created_at":"2026-12-01T10:00:00Z"}]}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	first, err := client.Publications().List(context.Background(), 5, "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if len(first.Publications) != 1 || first.Publications[0].Url != "https://hey.com/p/abc" || first.NextPage != "2" {
		t.Errorf("first page = %#v", first)
	}

	last, err := client.Publications().List(context.Background(), 5, first.NextPage)
	if err != nil {
		t.Fatalf("last page: %v", err)
	}
	if last.NextPage != "" {
		t.Errorf("last page next = %q, want none", last.NextPage)
	}
	if !reflect.DeepEqual(pages, []string{"", "2"}) {
		t.Errorf("pages requested = %q", pages)
	}
}

func TestPublicationsService_DeleteByID(t *testing.T) {
	client := newMutationTestClientWithValidation(t, "DELETE", "/my/accounts/5/publications/7.json", nil, "")

	if err := client.Publications().DeleteByID(context.Background(), 5, 7); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

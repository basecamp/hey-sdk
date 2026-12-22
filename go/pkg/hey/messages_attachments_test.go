package hey

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestMessagesService_ListAttachments(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if want := "/messages/42/attachments.json"; r.Method != http.MethodGet || r.URL.Path != want {
			t.Errorf("request = %s %s, want GET %s", r.Method, r.URL.Path, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"attachment":1,"filename":"invoice.pdf","content_type":"application/pdf","byte_size":52000},{"attachment":2,"filename":"notes.txt","content_type":"text/plain","byte_size":300}]`))
	}))
	t.Cleanup(srv.Close)
	hooks := &recordingHook{}
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0), WithHooks(hooks))

	got, err := client.Messages().ListAttachments(context.Background(), 42)
	if err != nil {
		t.Fatalf("ListAttachments: %v", err)
	}
	if len(got) != 2 || got[0].Attachment != 1 || got[0].Filename != "invoice.pdf" || got[1].Attachment != 2 || got[1].ByteSize != 300 {
		t.Errorf("attachments = %+v", got)
	}
	want := []string{"Messages.ListMessageAttachments"}
	if !reflect.DeepEqual(hooks.starts, want) || !reflect.DeepEqual(hooks.ends, want) {
		t.Errorf("hooks = %v / %v, want %v", hooks.starts, hooks.ends, want)
	}
}

func TestMessagesService_GetAttachment(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := "/messages/42/attachments/2.json"
		if r.Method != http.MethodGet || r.URL.Path != want {
			t.Errorf("request = %s %s, want GET %s", r.Method, r.URL.Path, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"filename":"notes.txt","content_type":"text/plain","byte_size":300000,"page_count":null,"text":"Hello","text_truncated":true}`))
	}))
	t.Cleanup(srv.Close)
	hooks := &recordingHook{}
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0), WithHooks(hooks))

	got, err := client.Messages().GetAttachment(context.Background(), 42, 2)
	if err != nil {
		t.Fatalf("GetAttachment: %v", err)
	}
	if got.Filename != "notes.txt" || got.ContentType != "text/plain" || got.ByteSize != 300000 {
		t.Errorf("attachment = %+v", got)
	}
	if got.PageCount != nil {
		t.Errorf("PageCount = %d, want nil for a text file", *got.PageCount)
	}
	if got.Text != "Hello" || !got.TextTruncated {
		t.Errorf("text = %q truncated %v", got.Text, got.TextTruncated)
	}
	want := []string{"Messages.GetMessageAttachment"}
	if !reflect.DeepEqual(hooks.starts, want) || !reflect.DeepEqual(hooks.ends, want) {
		t.Errorf("hooks = %v / %v, want %v", hooks.starts, hooks.ends, want)
	}
}

func TestMessagesService_GetAttachmentOfAPDFCountsItsPages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"filename":"invoice.pdf","content_type":"application/pdf","byte_size":52000,"page_count":3}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	got, err := client.Messages().GetAttachment(context.Background(), 42, 1)
	if err != nil {
		t.Fatalf("GetAttachment: %v", err)
	}
	if got.PageCount == nil || *got.PageCount != 3 || got.Text != "" || got.TextTruncated {
		t.Errorf("attachment = %+v", got)
	}
}

func TestMessagesService_GetAttachmentPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := "/messages/42/attachments/1/pages/2.json"
		if r.Method != http.MethodGet || r.URL.Path != want {
			t.Errorf("request = %s %s, want GET %s", r.Method, r.URL.Path, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":2,"page_count":3,"content_type":"image/jpeg","image":"/9j/4AAQSkZJRg=="}`))
	}))
	t.Cleanup(srv.Close)
	hooks := &recordingHook{}
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0), WithHooks(hooks))

	got, err := client.Messages().GetAttachmentPage(context.Background(), 42, 1, 2)
	if err != nil {
		t.Fatalf("GetAttachmentPage: %v", err)
	}
	if got.Page != 2 || got.PageCount != 3 || got.ContentType != "image/jpeg" || got.Image != "/9j/4AAQSkZJRg==" {
		t.Errorf("page = %+v", got)
	}
	want := []string{"Messages.GetMessageAttachmentPage"}
	if !reflect.DeepEqual(hooks.starts, want) || !reflect.DeepEqual(hooks.ends, want) {
		t.Errorf("hooks = %v / %v, want %v", hooks.starts, hooks.ends, want)
	}
}

func TestMessagesService_GetAttachmentPageHEYCannotRenderSaysWhy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":"password_protected"}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	_, err := client.Messages().GetAttachmentPage(context.Background(), 42, 1, 1)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeValidation || apiErr.HTTPStatus != http.StatusUnprocessableEntity {
		t.Fatalf("err = %v, want a validation error", err)
	}
	if reasons := apiErr.FieldErrors(); len(reasons) != 1 || reasons[0].Message != "password_protected" {
		t.Errorf("reasons = %+v, want password_protected", reasons)
	}
}

func TestMessagesService_GetAttachmentOfAnUnscreenedMessageIsForbidden(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"not_screened_in"}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	_, err := client.Messages().GetAttachment(context.Background(), 42, 1)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeForbidden {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestMessagesService_GetAttachmentPageRefusesBeforeSending(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	for _, tc := range []struct {
		name       string
		attachment int32
		page       int32
	}{
		{"attachment zero", 0, 1},
		{"page zero", 1, 0},
		{"negative page", 1, -1},
	} {
		_, err := client.Messages().GetAttachmentPage(context.Background(), 42, tc.attachment, tc.page)
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Code != CodeUsage {
			t.Errorf("%s: err = %v, want a usage error", tc.name, err)
		}
	}
	if _, err := client.Messages().GetAttachment(context.Background(), 42, 0); err == nil {
		t.Error("GetAttachment of attachment zero: no error")
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("requests = %d, want none", got)
	}
}

package hey

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTopicsService_NotificationBell(t *testing.T) {
	notifying := false
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.URL.Path != "/topics/42/notification_bell.json" {
			t.Errorf("path = %s, want /topics/42/notification_bell.json", r.URL.Path)
		}
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			if notifying {
				_, _ = w.Write([]byte(`{"notifying":true}`))
			} else {
				_, _ = w.Write([]byte(`{"notifying":false}`))
			}
		case http.MethodPost:
			notifying = true
			w.WriteHeader(http.StatusNoContent)
		case http.MethodDelete:
			notifying = false
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))
	ctx := context.Background()

	if got, err := client.Topics().GetNotificationBell(ctx, 42); err != nil || got {
		t.Fatalf("bell before = %v, %v; want false, nil", got, err)
	}
	if err := client.Topics().EnableNotificationBell(ctx, 42); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if got, err := client.Topics().GetNotificationBell(ctx, 42); err != nil || !got {
		t.Fatalf("bell after enable = %v, %v; want true, nil", got, err)
	}
	if err := client.Topics().DisableNotificationBell(ctx, 42); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if got, err := client.Topics().GetNotificationBell(ctx, 42); err != nil || got {
		t.Fatalf("bell after disable = %v, %v; want false, nil", got, err)
	}

	want := []string{
		"GET /topics/42/notification_bell.json",
		"POST /topics/42/notification_bell.json",
		"GET /topics/42/notification_bell.json",
		"DELETE /topics/42/notification_bell.json",
		"GET /topics/42/notification_bell.json",
	}
	if len(requests) != len(want) {
		t.Fatalf("requests = %v, want %v", requests, want)
	}
	for i := range want {
		if requests[i] != want[i] {
			t.Errorf("request %d = %s, want %s", i, requests[i], want[i])
		}
	}
}

func TestTopicsService_NotificationBellOfATopicTheCallerIsNotOn(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	_, err := client.Topics().GetNotificationBell(context.Background(), 42)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusNotFound {
		t.Fatalf("get err = %v, want a 404 error", err)
	}
	err = client.Topics().EnableNotificationBell(context.Background(), 42)
	if !errors.As(err, &apiErr) || apiErr.HTTPStatus != http.StatusNotFound {
		t.Fatalf("enable err = %v, want a 404 error", err)
	}
}

func TestTopicsService_GetCarriesNotifying(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":42,"name":"Kitchen renovation","notifying":true}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(&Config{BaseURL: srv.URL}, &StaticTokenProvider{Token: "t"}, WithMaxRetries(0))

	topic, err := client.Topics().Get(context.Background(), 42)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !topic.Notifying {
		t.Errorf("Notifying = %v, want true", topic.Notifying)
	}
}

package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"campusflow/services/api/internal/store/pgtest"
)

func TestCalendarFeed(t *testing.T) {
	c := newClientWith(t, pgtest.EmptyURL(t))
	root := c.login("root@example.com", "root-password")

	code, body := c.do(http.MethodPost, "/api/v1/facilities", root, `{"code":"A-101","name":"Room A","capacity":40}`)
	if code != http.StatusCreated {
		t.Fatalf("create room: %d %v", code, body)
	}
	room := itoa(int(body["data"].(map[string]any)["id"].(float64)))
	start := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Hour)
	booking := `{"starts_at":"` + start.Format(time.RFC3339) + `","ends_at":"` + start.Add(time.Hour).Format(time.RFC3339) + `","purpose":"Board meeting, quarterly"}`
	if code, body := c.do(http.MethodPost, "/api/v1/facilities/"+room+"/reservations", root, booking); code != http.StatusCreated {
		t.Fatalf("book room: %d %v", code, body)
	}

	if _, body := c.do(http.MethodGet, "/api/v1/calendar/feed", root, ""); body["data"].(map[string]any)["active"] != false {
		t.Fatalf("no link should exist yet: %v", body)
	}
	code, body = c.do(http.MethodPost, "/api/v1/calendar/feed", root, "")
	if code != http.StatusCreated {
		t.Fatalf("create link: %d %v", code, body)
	}
	token := body["data"].(map[string]any)["token"].(string)

	fetch := func(token string) (int, string) {
		response := httptest.NewRecorder()
		c.router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/calendar/"+token+".ics", nil))
		return response.Code, response.Body.String()
	}
	code, feed := fetch(token)
	if code != http.StatusOK || !strings.HasPrefix(feed, "BEGIN:VCALENDAR\r\n") {
		t.Fatalf("feed: %d %q", code, feed)
	}
	for _, want := range []string{"SUMMARY:Board meeting\\, quarterly", "LOCATION:Room A", "DTSTART:" + start.Format("20060102T150405Z")} {
		if !strings.Contains(feed, want) {
			t.Errorf("feed is missing %q:\n%s", want, feed)
		}
	}

	// The token itself is never shown again.
	if _, body := c.do(http.MethodGet, "/api/v1/calendar/feed", root, ""); body["data"].(map[string]any)["token"] != nil || body["data"].(map[string]any)["last_used_at"] == nil {
		t.Fatalf("status should show use but not the token: %v", body)
	}

	// Resetting the link revokes the old one; removing it revokes the new one.
	_, body = c.do(http.MethodPost, "/api/v1/calendar/feed", root, "")
	replacement := body["data"].(map[string]any)["token"].(string)
	if code, _ := fetch(token); code != http.StatusNotFound {
		t.Fatalf("old link after reset: expected 404, got %d", code)
	}
	if code, _ := fetch(replacement); code != http.StatusOK {
		t.Fatalf("new link: expected 200, got %d", code)
	}
	if code, _ := c.do(http.MethodDelete, "/api/v1/calendar/feed", root, ""); code != http.StatusNoContent {
		t.Fatalf("remove link: %d", code)
	}
	if code, _ := fetch(replacement); code != http.StatusNotFound {
		t.Fatalf("removed link: expected 404, got %d", code)
	}
	for _, bad := range []string{"short", strings.Repeat("a", 43), strings.Repeat("a", 43) + ".txt"} {
		response := httptest.NewRecorder()
		c.router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/calendar/"+bad, nil))
		if response.Code != http.StatusNotFound {
			t.Errorf("%q: expected 404, got %d", bad, response.Code)
		}
	}
}

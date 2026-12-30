package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type planAnswer struct {
	SessionID string `json:"session_id"`
	Plan      struct {
		PlanID         string `json:"plan_id"`
		SessionID      string `json:"session_id"`
		MediaTransport string `json:"media_transport"`
		Stream         struct {
			URL      string `json:"url"`
			Protocol string `json:"protocol"`
		} `json:"stream"`
	} `json:"playback_plan"`
}

func post(t *testing.T, h http.HandlerFunc, session, body string) (int, planAnswer) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.SetPathValue("session", session)
	w := httptest.NewRecorder()
	h(w, r)
	var got planAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("answer %q: %v", w.Body, err)
	}
	return w.Code, got
}

func TestReplanAnswersTheSessionsNextPlan(t *testing.T) {
	a := &api{item: "demo"}
	for item, protocol := range map[string]string{"demo": "http_progressive", "demo-hls": "hls"} {
		code, first := post(t, a.start, "", `{"item_id":"`+item+`","media_transport":"direct"}`)
		if code != http.StatusOK || first.Plan.MediaTransport != "direct" {
			t.Fatalf("start %s: %d %+v", item, code, first)
		}
		code, next := post(t, a.replan, first.SessionID,
			`{"operation":"failure_recovery","failed_plan_id":"`+first.Plan.PlanID+`","media_transport":"regular","failure":{"classification":"network"}}`)
		if code != http.StatusOK {
			t.Fatalf("replan %s: %d", item, code)
		}
		if next.SessionID != first.SessionID || next.Plan.SessionID != first.SessionID {
			t.Errorf("replan %s left the session: %+v", item, next)
		}
		if next.Plan.PlanID == "" || next.Plan.PlanID == first.Plan.PlanID {
			t.Errorf("replan %s: plan ID %q after %q, want a new one", item, next.Plan.PlanID, first.Plan.PlanID)
		}
		if next.Plan.MediaTransport != "regular" || next.Plan.Stream.Protocol != protocol || next.Plan.Stream.URL != first.Plan.Stream.URL {
			t.Errorf("replan %s: %+v after %+v", item, next.Plan, first.Plan)
		}
	}
}

func TestReplanRefusesWhatItCannotAnswer(t *testing.T) {
	a := &api{item: "demo"}
	_, first := post(t, a.start, "", `{"item_id":"demo","media_transport":"direct"}`)
	for name, c := range map[string]struct {
		session, body string
		want          int
	}{
		"unknown session": {"nope", `{"operation":"failure_recovery","failed_plan_id":"plan:x","media_transport":"regular"}`, http.StatusNotFound},
		"other operation": {first.SessionID, `{"operation":"seek","failed_plan_id":"plan:x","media_transport":"regular"}`, http.StatusBadRequest},
		"no failed plan":  {first.SessionID, `{"operation":"failure_recovery","media_transport":"regular"}`, http.StatusBadRequest},
		"no transport":    {first.SessionID, `{"operation":"failure_recovery","failed_plan_id":"plan:x"}`, http.StatusBadRequest},
	} {
		if code, _ := post(t, a.replan, c.session, c.body); code != c.want {
			t.Errorf("%s: %d, want %d", name, code, c.want)
		}
	}
}

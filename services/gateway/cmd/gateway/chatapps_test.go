package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const slackSecret = "fixture-slack-signing-value"

type appEnv struct {
	*pubEnv
	apps    *chatApps
	slack   *httptest.Server // stands in for hooks.slack.com and slack.com/api
	mu2     sync.Mutex
	posts   []map[string]any
	postHdr []http.Header
	posted  chan struct{}
}

func newAppEnv(t *testing.T) *appEnv {
	t.Helper()
	e := &appEnv{pubEnv: newPubEnv(t), posted: make(chan struct{}, 10)}
	e.keys["rop_chat"] = principal("")
	e.slack = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		e.mu2.Lock()
		e.posts, e.postHdr = append(e.posts, b), append(e.postHdr, r.Header.Clone())
		e.mu2.Unlock()
		e.posted <- struct{}{}
		w.WriteHeader(200)
	}))
	t.Cleanup(e.slack.Close)
	teamsToken := base64.StdEncoding.EncodeToString([]byte("fixture-teams-security-value"))
	e.apps = newChatApps(e.api, "rop_chat", slackSecret, "xoxb-fixture", teamsToken)
	e.apps.slackAPI = e.slack.URL
	e.apps.allowedRespHost = strings.TrimPrefix(e.slack.URL, "http://")
	e.h = e.api.Middleware(e.apps.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })))
	return e
}

func (e *appEnv) waitPost(t *testing.T) map[string]any {
	t.Helper()
	select {
	case <-e.posted:
	case <-time.After(3 * time.Second):
		t.Fatal("nothing was posted back to Slack")
	}
	e.mu2.Lock()
	defer e.mu2.Unlock()
	return e.posts[len(e.posts)-1]
}

func (e *appEnv) noPost(t *testing.T) {
	t.Helper()
	select {
	case <-e.posted:
		t.Fatal("something was posted back to Slack")
	case <-time.After(150 * time.Millisecond):
	}
}

func slackSign(secret, ts string, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("v0:" + ts + ":" + body))
	return "v0=" + hex.EncodeToString(m.Sum(nil))
}

func (e *appEnv) slackPost(path, body, contentType string, mutate func(ts *string, sig *string, hdr http.Header)) *httptest.ResponseRecorder {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := ""
	hdr := http.Header{}
	if mutate != nil {
		mutate(&ts, &sig, hdr)
	}
	if sig == "" {
		sig = slackSign(slackSecret, ts, body)
	}
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("X-Slack-Request-Timestamp", ts)
	r.Header.Set("X-Slack-Signature", sig)
	for k, v := range hdr {
		r.Header[k] = v
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e *appEnv) command(text string) string {
	return url.Values{"command": {"/rippleops"}, "text": {text}, "team_id": {"T1"}, "user_id": {"U1"}, "response_url": {e.slack.URL + "/reply"}}.Encode()
}

func TestSlackCommandIsVerifiedAnsweredLaterAndReadOnly(t *testing.T) {
	e := newAppEnv(t)
	w := e.slackPost("/v1/integrations/slack/commands", e.command("What fixed the compressor?"), "application/x-www-form-urlencoded", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Looking that up") || !strings.Contains(w.Body.String(), "ephemeral") {
		t.Fatalf("immediate acknowledgement: %d %s", w.Code, w.Body.String())
	}
	got := e.waitPost(t)
	text, _ := got["text"].(string)
	if !strings.Contains(text, "Replace the seal.") || !strings.Contains(text, "sop-1 (p.4)") || got["response_type"] != "ephemeral" {
		t.Fatalf("%v", got)
	}
	h, body, _ := e.voice.last()
	if h.Get("X-RippleOps-Read-Only") != "1" || !strings.Contains(body, "What fixed the compressor?") {
		t.Fatalf("the question must run read-only as the chat key: %v %s", h, body)
	}
}

func TestSlackRequestsNeedAFreshValidSignature(t *testing.T) {
	e := newAppEnv(t)
	body := e.command("hi")
	cases := map[string]func(ts, sig *string, h http.Header){
		"wrong signature": func(ts, sig *string, h http.Header) { *sig = slackSign("someone-elses-secret", *ts, body) },
		"stale": func(ts, sig *string, h http.Header) {
			*ts = strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
		},
		"future": func(ts, sig *string, h http.Header) {
			*ts = strconv.FormatInt(time.Now().Add(10*time.Minute).Unix(), 10)
		},
		"bad timestamp": func(ts, sig *string, h http.Header) { *ts = "yesterday"; *sig = "v0=00" },
	}
	for name, m := range cases {
		if c := e.slackPost("/v1/integrations/slack/commands", body, "application/x-www-form-urlencoded", m).Code; c != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, c)
		}
	}
	// a body changed after signing
	r := httptest.NewRequest("POST", "/v1/integrations/slack/commands", strings.NewReader(body+"&x=1"))
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	r.Header.Set("X-Slack-Request-Timestamp", ts)
	r.Header.Set("X-Slack-Signature", slackSign(slackSecret, ts, body))
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("tampered body: %d", w.Code)
	}
	// no signing secret configured: everything is refused
	e.apps.slackSigningSecret = ""
	if c := e.slackPost("/v1/integrations/slack/commands", body, "application/x-www-form-urlencoded", nil).Code; c != 401 {
		t.Fatalf("unconfigured: %d", c)
	}
	if e.voice.count() != 0 {
		t.Fatal("an unverified request must not reach a service")
	}
}

func TestSlackResponseURLCannotPointAnywhereElse(t *testing.T) {
	e := newAppEnv(t)
	e.apps.allowedRespHost = "hooks.slack.com" // production setting
	for _, bad := range []string{e.slack.URL + "/reply", "https://evil.example/x", "http://hooks.slack.com/x", "https://hooks.slack.com@evil.example/x", "file:///etc/passwd", ""} {
		body := url.Values{"text": {"hi"}, "response_url": {bad}}.Encode()
		e.slackPost("/v1/integrations/slack/commands", body, "application/x-www-form-urlencoded", nil)
	}
	e.noPost(t)
	if e.voice.count() != 0 {
		t.Fatal("a refused response_url must not even run the question")
	}
	if !e.apps.responseURLAllowed("https://hooks.slack.com/commands/T1/B1/xyz") {
		t.Fatal("Slack's own response URL must be allowed")
	}
}

func mention(id, user, text string, extra string) string {
	return `{"type":"event_callback","event_id":"` + id + `","event":{"type":"app_mention","user":"` + user + `","text":"` + text + `","channel":"C1","ts":"111.1"` + extra + `}}`
}

func TestSlackMentionsAreAnsweredInThreadOnce(t *testing.T) {
	e := newAppEnv(t)
	if w := e.slackPost("/v1/integrations/slack/events", `{"type":"url_verification","challenge":"abc123"}`, "application/json", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "abc123") {
		t.Fatalf("challenge: %d %s", w.Code, w.Body.String())
	}
	body := mention("Ev1", "U1", "<@UBOT> what fixed the compressor?", "")
	if w := e.slackPost("/v1/integrations/slack/events", body, "application/json", nil); w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
	got := e.waitPost(t)
	if got["channel"] != "C1" || got["thread_ts"] != "111.1" || !strings.Contains(got["text"].(string), "Replace the seal.") {
		t.Fatalf("%v", got)
	}
	e.mu2.Lock()
	auth := e.postHdr[len(e.postHdr)-1].Get("Authorization")
	e.mu2.Unlock()
	if auth != "Bearer xoxb-fixture" {
		t.Fatalf("bot token: %q", auth)
	}
	if _, sent, _ := e.voice.last(); strings.Contains(sent, "UBOT") || !strings.Contains(sent, "what fixed the compressor?") {
		t.Fatalf("the mention must be removed from the question: %s", sent)
	}
	// the same event delivered again, and a Slack retry, are not answered again
	e.slackPost("/v1/integrations/slack/events", body, "application/json", nil)
	e.slackPost("/v1/integrations/slack/events", mention("Ev2", "U1", "<@UBOT> again", ""), "application/json", func(ts, sig *string, h http.Header) { h.Set("X-Slack-Retry-Num", "1") })
	e.noPost(t)
}

func TestSlackIgnoresBotsEditsAndOtherEvents(t *testing.T) {
	e := newAppEnv(t)
	for _, b := range []string{
		mention("E3", "U1", "<@UBOT> hi", `,"bot_id":"B9"`),
		mention("E4", "U1", "<@UBOT> hi", `,"subtype":"message_changed"`),
		`{"type":"event_callback","event_id":"E5","event":{"type":"message","text":"hello","channel":"C1","ts":"1.1"}}`,
	} {
		if w := e.slackPost("/v1/integrations/slack/events", b, "application/json", nil); w.Code != 200 {
			t.Fatalf("%d", w.Code)
		}
	}
	e.noPost(t)
	if e.voice.count() != 0 {
		t.Fatal("ignored events must not run a question (a bot answering itself would loop)")
	}
}

func teamsSign(secret []byte, body string) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(body))
	return "HMAC " + base64.StdEncoding.EncodeToString(m.Sum(nil))
}

func (e *appEnv) teams(body, auth string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/v1/integrations/teams/webhook", strings.NewReader(body))
	r.Header.Set("Authorization", auth)
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func TestTeamsWebhookIsSignedAnsweredInTimeAndReadOnly(t *testing.T) {
	e := newAppEnv(t)
	secret := []byte("fixture-teams-security-value")
	body := `{"type":"message","text":"<at>RippleOps</at> What fixed the compressor?"}`
	w := e.teams(body, teamsSign(secret, body))
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 200 || out["type"] != "message" || !strings.Contains(out["text"].(string), "Replace the seal.") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if h, sent, _ := e.voice.last(); h.Get("X-RippleOps-Read-Only") != "1" || strings.Contains(sent, "RippleOps</at>") || strings.Contains(sent, "<at>") || !strings.Contains(sent, "What fixed the compressor?") {
		t.Fatalf("%v %s", h, sent)
	}
	for name, auth := range map[string]string{"none": "", "wrong secret": teamsSign([]byte("other"), body), "not base64": "HMAC !!!", "other scheme": "Bearer x"} {
		if c := e.teams(body, auth).Code; c != 401 {
			t.Errorf("%s: %d", name, c)
		}
	}
	if c := e.teams(body+" ", teamsSign(secret, body)).Code; c != 401 {
		t.Fatalf("tampered: %d", c)
	}
	if c := e.teams(`{"type":"conversationUpdate"}`, teamsSign(secret, `{"type":"conversationUpdate"}`)).Code; c != 400 {
		t.Fatalf("not a message: %d", c)
	}
}

func TestTeamsRepliesBeforeItsDeadlineEvenWhenTheAnswerIsSlow(t *testing.T) {
	e := newAppEnv(t)
	e.voiceDelay = 400 * time.Millisecond
	e.apps.teamsDeadline = 100 * time.Millisecond
	body := `{"type":"message","text":"<at>RippleOps</at> slow one"}`
	start := time.Now()
	w := e.teams(body, teamsSign([]byte("fixture-teams-security-value"), body))
	if time.Since(start) > 350*time.Millisecond || !strings.Contains(w.Body.String(), "taking longer") {
		t.Fatalf("%v %s", time.Since(start), w.Body.String())
	}
}

func TestChatAppsWithoutAUsableKeyAnswerGenerically(t *testing.T) {
	e := newAppEnv(t)
	body := `{"type":"message","text":"hi there"}`
	sign := teamsSign([]byte("fixture-teams-security-value"), body)
	check := func(label string) {
		w := e.teams(body, sign)
		if !strings.Contains(w.Body.String(), "not set up") {
			t.Errorf("%s: %s", label, w.Body.String())
		}
	}
	e.apps.chatKey = ""
	check("no key")
	e.apps.chatKey = "rop_missing"
	check("unknown key")
	e.apps.chatKey = "rop_chat"
	e.keys["rop_chat"] = strings.Replace(principal(""), `"scopes":["search","chat","mcp"]`, `"scopes":["search"]`, 1)
	e.api.keys.cache = map[string]cachedKey{}
	check("no chat scope")
	if e.voice.count() != 0 {
		t.Fatal("must not reach the voice service")
	}
}

func TestEmptyQuestionGetsAHintNotAModelCall(t *testing.T) {
	e := newAppEnv(t)
	body := url.Values{"text": {"   "}, "response_url": {e.slack.URL + "/r"}}.Encode()
	e.slackPost("/v1/integrations/slack/commands", body, "application/x-www-form-urlencoded", nil)
	got := e.waitPost(t)
	if !strings.Contains(got["text"].(string), "Ask me a question") || e.voice.count() != 0 {
		t.Fatalf("%v", got)
	}
}

package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RippleOps inside Slack and Microsoft Teams. People ask in a channel and get the same grounded, cited, read-only
// answer as in the console. Each call is verified with the platform's own signature, so these paths need no
// RippleOps sign-in, and they answer as the chat API key set in RIPPLEOPS_CHAT_KEY (a key with the chat scope, so an
// admin controls which graph and agent they use, and can revoke it).
//
//	POST /v1/integrations/slack/commands   slash command, e.g. /rippleops What fixed the Line 3 compressor?
//	POST /v1/integrations/slack/events     @mentions (needs RIPPLEOPS_SLACK_BOT_TOKEN to reply)
//	POST /v1/integrations/teams/webhook    Teams outgoing webhook (a team member @mentions the bot)
//
// One workspace or team per deployment. Nothing here can change data; there is no confirm in a chat message.
const integrationsPrefix = "/v1/integrations/"

type chatApps struct {
	api *publicAPI

	chatKey            string
	slackSigningSecret string
	slackBotToken      string
	teamsSecret        []byte // decoded from the base64 security token Teams shows when the webhook is made

	slackAPI        string // https://slack.com/api, overridable in tests
	allowedRespHost string // where a slash command's response_url may point
	now             func() time.Time
	client          *http.Client
	teamsDeadline   time.Duration

	mu   sync.Mutex
	seen map[string]time.Time // Slack event ids already handled
}

func newChatApps(api *publicAPI, chatKey, slackSecret, slackBotToken, teamsToken string) *chatApps {
	c := &chatApps{api: api, chatKey: chatKey, slackSigningSecret: slackSecret, slackBotToken: slackBotToken, slackAPI: "https://slack.com/api",
		allowedRespHost: "hooks.slack.com", now: time.Now, client: &http.Client{Timeout: 10 * time.Second}, teamsDeadline: 4 * time.Second, seen: map[string]time.Time{}}
	if b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(teamsToken)); err == nil && len(b) > 0 {
		c.teamsSecret = b
	}
	return c
}

func (c *chatApps) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, integrationsPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost {
			plain(w, http.StatusMethodNotAllowed, "POST only")
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil {
			plain(w, http.StatusRequestEntityTooLarge, "too large")
			return
		}
		switch r.URL.Path {
		case integrationsPrefix + "slack/commands":
			c.slackCommand(w, r, raw)
		case integrationsPrefix + "slack/events":
			c.slackEvent(w, r, raw)
		case integrationsPrefix + "teams/webhook":
			c.teamsWebhook(w, r, raw)
		default:
			plain(w, http.StatusNotFound, "unknown endpoint")
		}
	})
}

// answer runs one read-only question and returns text for a chat message. ok is false when the integration is not
// set up (no key, revoked key, no chat scope); callers show a generic message so nothing about the setup leaks.
func (c *chatApps) answer(question string) (text string, ok bool) {
	question = strings.TrimSpace(question)
	if question == "" {
		return "Ask me a question about your plant, for example: what fixed the Line 3 compressor pressure drop?", true
	}
	if len([]rune(question)) > 2000 {
		question = string([]rune(question)[:2000])
	}
	if c.chatKey == "" {
		return "", false
	}
	p, err := c.api.keys.resolve(c.chatKey)
	if err != nil || p == nil || !p.has("chat") || (p.Agent == nil && !p.AgentOK) {
		return "", false
	}
	if c.api.limiter != nil {
		if allowed, _ := c.api.limiter.Allow(p.ClientID, c.now()); !allowed {
			return "That is a lot of questions at once. Try again in a minute.", true
		}
	}
	code, out, err := c.api.turn(p, question, "en-IN")
	if err != nil || code != http.StatusOK {
		return "I could not reach the knowledge base just now. Try again shortly.", true
	}
	return formatAnswer(out), true
}

const notSetUp = "RippleOps is not set up for this workspace yet. Ask an admin to check the chat key."

// --- Slack ---

func (c *chatApps) slackVerified(r *http.Request, raw []byte) bool {
	if c.slackSigningSecret == "" {
		return false
	}
	ts := r.Header.Get("X-Slack-Request-Timestamp")
	n, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return false
	}
	if d := c.now().Sub(time.Unix(n, 0)); d > 5*time.Minute || d < -5*time.Minute {
		return false // a captured request cannot be replayed later
	}
	mac := hmac.New(sha256.New, []byte(c.slackSigningSecret))
	mac.Write([]byte("v0:" + ts + ":"))
	mac.Write(raw)
	want := "v0=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(want), []byte(r.Header.Get("X-Slack-Signature")))
}

func (c *chatApps) slackCommand(w http.ResponseWriter, r *http.Request, raw []byte) {
	if !c.slackVerified(r, raw) {
		plain(w, http.StatusUnauthorized, "bad signature")
		return
	}
	form, err := url.ParseQuery(string(raw))
	if err != nil {
		plain(w, http.StatusBadRequest, "bad form")
		return
	}
	text, respURL := form.Get("text"), form.Get("response_url")
	// Slack wants an answer within 3 seconds. Say so now and post the real answer to response_url when ready.
	writeJSON(w, map[string]any{"response_type": "ephemeral", "text": "Looking that up…"})
	if !c.responseURLAllowed(respURL) {
		slog.Warn("slack response_url refused", "host", hostOf(respURL))
		return
	}
	go func() {
		ans, ok := c.answer(text)
		if !ok {
			ans = notSetUp
		}
		body, _ := json.Marshal(map[string]any{"response_type": "ephemeral", "replace_original": true, "text": ans})
		resp, err := c.client.Post(respURL, "application/json", strings.NewReader(string(body)))
		if err != nil {
			slog.Warn("slack response_url post failed", "error", err)
			return
		}
		resp.Body.Close()
	}()
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host
}

// responseURLAllowed stops a forged or buggy request from making the gateway call an arbitrary address (SSRF):
// the reply may only go to Slack's own host over HTTPS.
func (c *chatApps) responseURLAllowed(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if c.allowedRespHost == "hooks.slack.com" {
		return u.Scheme == "https" && u.Host == "hooks.slack.com" && u.User == nil
	}
	return u.Host == c.allowedRespHost // tests point this at a local server
}

var mentionRe = regexp.MustCompile(`<@[A-Z0-9]+(\|[^>]*)?>`)

func (c *chatApps) slackEvent(w http.ResponseWriter, r *http.Request, raw []byte) {
	if !c.slackVerified(r, raw) {
		plain(w, http.StatusUnauthorized, "bad signature")
		return
	}
	var env struct {
		Type      string `json:"type"`
		Challenge string `json:"challenge"`
		EventID   string `json:"event_id"`
		Event     struct {
			Type     string `json:"type"`
			Subtype  string `json:"subtype"`
			BotID    string `json:"bot_id"`
			Text     string `json:"text"`
			Channel  string `json:"channel"`
			TS       string `json:"ts"`
			ThreadTS string `json:"thread_ts"`
		} `json:"event"`
	}
	if json.Unmarshal(raw, &env) != nil {
		plain(w, http.StatusBadRequest, "bad json")
		return
	}
	if env.Type == "url_verification" {
		writeJSON(w, map[string]string{"challenge": env.Challenge})
		return
	}
	w.WriteHeader(http.StatusOK) // acknowledge at once; Slack retries slow replies, which would answer twice
	e := env.Event
	if env.Type != "event_callback" || e.Type != "app_mention" || e.BotID != "" || e.Subtype != "" || e.Channel == "" {
		return
	}
	if r.Header.Get("X-Slack-Retry-Num") != "" || c.alreadySeen(env.EventID) {
		return
	}
	go func() {
		ans, ok := c.answer(mentionRe.ReplaceAllString(e.Text, ""))
		if !ok {
			ans = notSetUp
		}
		if c.slackBotToken == "" {
			slog.Warn("slack mention not answered: RIPPLEOPS_SLACK_BOT_TOKEN is not set")
			return
		}
		thread := e.ThreadTS
		if thread == "" {
			thread = e.TS
		}
		body, _ := json.Marshal(map[string]any{"channel": e.Channel, "thread_ts": thread, "text": ans})
		req, err := http.NewRequest(http.MethodPost, c.slackAPI+"/chat.postMessage", strings.NewReader(string(body)))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("Authorization", "Bearer "+c.slackBotToken)
		resp, err := c.client.Do(req)
		if err != nil {
			slog.Warn("slack postMessage failed", "error", err)
			return
		}
		resp.Body.Close()
	}()
}

// alreadySeen remembers event ids for ten minutes so a redelivered event is not answered twice.
func (c *chatApps) alreadySeen(id string) bool {
	if id == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	for k, t := range c.seen {
		if now.Sub(t) > 10*time.Minute {
			delete(c.seen, k)
		}
	}
	if _, ok := c.seen[id]; ok {
		return true
	}
	if len(c.seen) < 10000 {
		c.seen[id] = now
	}
	return false
}

// --- Microsoft Teams (outgoing webhook) ---

var atTagRe = regexp.MustCompile(`(?is)<at>.*?</at>`)
var htmlTagRe = regexp.MustCompile(`<[^>]+>`)

func (c *chatApps) teamsVerified(r *http.Request, raw []byte) bool {
	if len(c.teamsSecret) == 0 {
		return false
	}
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "HMAC "
	if !strings.HasPrefix(h, prefix) {
		return false
	}
	got, err := base64.StdEncoding.DecodeString(strings.TrimSpace(h[len(prefix):]))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, c.teamsSecret)
	mac.Write(raw)
	return hmac.Equal(got, mac.Sum(nil))
}

func (c *chatApps) teamsWebhook(w http.ResponseWriter, r *http.Request, raw []byte) {
	if !c.teamsVerified(r, raw) {
		plain(w, http.StatusUnauthorized, "bad signature")
		return
	}
	var msg struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &msg) != nil || msg.Type != "message" {
		plain(w, http.StatusBadRequest, "not a message")
		return
	}
	question := strings.TrimSpace(htmlTagRe.ReplaceAllString(atTagRe.ReplaceAllString(msg.Text, ""), ""))
	// Teams waits only a few seconds for a reply to an outgoing webhook, so answer in time or say it is slow.
	type result struct {
		text string
		ok   bool
	}
	ch := make(chan result, 1)
	go func() {
		t, ok := c.answer(question)
		ch <- result{t, ok}
	}()
	var text string
	select {
	case res := <-ch:
		text = res.text
		if !res.ok {
			text = notSetUp
		}
	case <-time.After(c.teamsDeadline):
		text = "That is taking longer than Teams allows. Try the RippleOps console for this one."
	}
	writeJSON(w, map[string]any{"type": "message", "text": text})
}

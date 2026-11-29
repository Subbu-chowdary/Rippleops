// Package fakelive is a protocol-level simulator of the Gemini Live WebSocket API for tests and
// offline demos. It checks the client's setup, counts audio frames, runs scripted tool calls,
// streams synthetic audio and reports barge-in with serverContent.interrupted.
//
// It is NOT evidence about Google's service: it only proves that our client and bridge follow
// the documented message shapes.
package fakelive

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Call is one scripted function call. An Arg value of "$last_proposal_id" is replaced by the
// proposal_id from the most recent tool response.
type Call struct {
	Name string
	Args map[string]any
}

// Turn is the scripted reaction to one user utterance.
type Turn struct {
	Transcript string // what the model "heard"
	Calls      []Call
	Reply      string // spoken reply transcript
	AudioMS    int    // milliseconds of synthetic audio to stream (default 600)
}

// Server simulates the upstream. Turns are consumed in order, one per user utterance.
type Server struct {
	Turns          []Turn
	UtteranceAfter int // audio frames that count as one spoken utterance (default 8)
	ChunkEvery     time.Duration

	mu        sync.Mutex
	setups    []map[string]any
	frames    int
	responses []map[string]any
	texts     []string
	next      int
	speaking  bool
	cancel    chan struct{}
}

func New(turns ...Turn) *Server {
	return &Server{Turns: turns, UtteranceAfter: 8, ChunkEvery: 20 * time.Millisecond}
}

func (s *Server) Setups() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.setups...)
}

func (s *Server) Frames() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.frames
}

func (s *Server) ToolResponses() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), s.responses...)
}

func (s *Server) Texts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.texts...)
}

var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

// Handler serves the WebSocket endpoint (any path, key query param required).
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") == "" {
			http.Error(w, "missing key", http.StatusUnauthorized)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		s.serve(conn)
	})
}

func (s *Server) serve(conn *websocket.Conn) {
	var wmu sync.Mutex
	send := func(v any) {
		wmu.Lock()
		defer wmu.Unlock()
		_ = conn.WriteJSON(v)
	}
	// Setup must be the first and only first message.
	var first map[string]any
	if err := conn.ReadJSON(&first); err != nil {
		return
	}
	setup, ok := first["setup"].(map[string]any)
	if !ok {
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1007, "setup must be first"), time.Now().Add(time.Second))
		return
	}
	s.mu.Lock()
	s.setups = append(s.setups, setup)
	s.mu.Unlock()
	send(map[string]any{"setupComplete": map[string]any{}})

	utterance := 0
	for {
		var msg map[string]json.RawMessage
		if err := conn.ReadJSON(&msg); err != nil {
			s.stopSpeaking()
			return
		}
		switch {
		case msg["realtimeInput"] != nil:
			var ri struct {
				Audio *struct {
					Data     string `json:"data"`
					MimeType string `json:"mimeType"`
				} `json:"audio"`
				Text string `json:"text"`
			}
			_ = json.Unmarshal(msg["realtimeInput"], &ri)
			if ri.Text != "" {
				s.mu.Lock()
				s.texts = append(s.texts, ri.Text)
				s.mu.Unlock()
				s.respond(send, ri.Text)
				continue
			}
			if ri.Audio == nil || !strings.HasPrefix(ri.Audio.MimeType, "audio/pcm;rate=16000") {
				continue
			}
			s.mu.Lock()
			s.frames++
			speaking := s.speaking
			s.mu.Unlock()
			if speaking {
				s.stopSpeaking()
				send(map[string]any{"serverContent": map[string]any{"interrupted": true}})
				utterance = 0
				continue
			}
			utterance++
			if utterance >= s.UtteranceAfter {
				utterance = 0
				s.respond(send, "")
			}
		case msg["toolResponse"] != nil:
			var tr struct {
				FunctionResponses []map[string]any `json:"functionResponses"`
			}
			_ = json.Unmarshal(msg["toolResponse"], &tr)
			s.mu.Lock()
			s.responses = append(s.responses, tr.FunctionResponses...)
			s.mu.Unlock()
			s.speak(send)
		}
	}
}

func (s *Server) currentTurn() (Turn, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.next >= len(s.Turns) {
		return Turn{}, false
	}
	return s.Turns[s.next], true
}

func (s *Server) respond(send func(any), typed string) {
	t, ok := s.currentTurn()
	if !ok {
		return
	}
	transcript := t.Transcript
	if typed != "" {
		transcript = typed
	}
	send(map[string]any{"serverContent": map[string]any{"inputTranscription": map[string]any{"text": transcript}}})
	if len(t.Calls) == 0 {
		s.speak(send)
		return
	}
	var calls []map[string]any
	for i, c := range t.Calls {
		args := map[string]any{}
		for k, v := range c.Args {
			if v == "$last_proposal_id" {
				v = s.lastProposalID()
			}
			args[k] = v
		}
		calls = append(calls, map[string]any{"id": "call-" + time.Now().Format("150405.000") + string(rune('a'+i)), "name": c.Name, "args": args})
	}
	send(map[string]any{"toolCall": map[string]any{"functionCalls": calls}})
}

func (s *Server) lastProposalID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.responses) - 1; i >= 0; i-- {
		if resp, ok := s.responses[i]["response"].(map[string]any); ok {
			if id, ok := resp["proposal_id"].(string); ok && id != "" {
				return id
			}
		}
	}
	return ""
}

// speak streams the scripted reply: transcript, synthetic 24 kHz PCM, then turnComplete.
func (s *Server) speak(send func(any)) {
	s.mu.Lock()
	t := Turn{}
	if s.next < len(s.Turns) {
		t = s.Turns[s.next]
		s.next++
	}
	s.speaking = true
	cancel := make(chan struct{})
	s.cancel = cancel
	every := s.ChunkEvery
	s.mu.Unlock()

	ms := t.AudioMS
	if ms <= 0 {
		ms = 600
	}
	go func() {
		if t.Reply != "" {
			send(map[string]any{"serverContent": map[string]any{"outputTranscription": map[string]any{"text": t.Reply}}})
		}
		const rate, frameMS = 24000, 20
		samples := rate * frameMS / 1000
		phase := 0.0
		for sent := 0; sent < ms; sent += frameMS {
			select {
			case <-cancel:
				return
			default:
			}
			buf := make([]byte, samples*2)
			for i := 0; i < samples; i++ {
				v := int16(math.Sin(phase) * 6000)
				binary.LittleEndian.PutUint16(buf[i*2:], uint16(v))
				phase += 2 * math.Pi * 440 / rate
			}
			send(map[string]any{"serverContent": map[string]any{"modelTurn": map[string]any{"parts": []map[string]any{
				{"inlineData": map[string]any{"mimeType": "audio/pcm;rate=24000", "data": base64.StdEncoding.EncodeToString(buf)}},
			}}}})
			time.Sleep(every)
		}
		s.mu.Lock()
		s.speaking = false
		s.mu.Unlock()
		send(map[string]any{"serverContent": map[string]any{"generationComplete": true}})
		send(map[string]any{"serverContent": map[string]any{"turnComplete": true}})
	}()
}

func (s *Server) stopSpeaking() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.speaking && s.cancel != nil {
		close(s.cancel)
		s.cancel = nil
	}
	s.speaking = false
}

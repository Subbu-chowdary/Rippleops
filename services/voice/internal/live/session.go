// Package live wraps Gemini Live (BidiGenerateContent) for native audio sessions.
package live

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Session is a Gemini Live bidirectional stream.
type Session struct {
	conn   *websocket.Conn
	mu     sync.Mutex
	model  string
	apiKey string
}

type SetupMessage struct {
	Setup Setup `json:"setup"`
}

type Setup struct {
	Model             string         `json:"model"`
	GenerationConfig  map[string]any `json:"generationConfig,omitempty"`
	SystemInstruction map[string]any `json:"systemInstruction,omitempty"`
	Tools             []map[string]any `json:"tools,omitempty"`
}

// Dial opens a Live WebSocket session when GEMINI_API_KEY is configured.
func Dial(ctx context.Context) (*Session, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY not set")
	}
	model := os.Getenv("GEMINI_LIVE_MODEL")
	if model == "" {
		model = "gemini-2.5-flash-native-audio-preview-09-2025"
	}
	base := os.Getenv("GEMINI_LIVE_WS_URL")
	if base == "" {
		base = "wss://generativelanguage.googleapis.com/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContent"
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("key", apiKey)
	u.RawQuery = q.Encode()

	d := websocket.Dialer{}
	conn, _, err := d.DialContext(ctx, u.String(), http.Header{})
	if err != nil {
		return nil, fmt.Errorf("live dial: %w", err)
	}
	s := &Session{conn: conn, model: model, apiKey: apiKey}
	if err := s.sendSetup(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

func (s *Session) sendSetup() error {
	sys := "You are RippleOps, a plant-floor voice knowledge & decision agent. " +
		"Prefer the user's language (Telugu/Hindi/English/code-switch). " +
		"Ground answers in tool results. For writes, propose then confirm."
	msg := SetupMessage{Setup: Setup{
		Model: "models/" + s.model,
		GenerationConfig: map[string]any{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]any{
				"voiceConfig": map[string]any{
					"prebuiltVoiceConfig": map[string]any{"voiceName": "Puck"},
				},
			},
		},
		SystemInstruction: map[string]any{
			"parts": []map[string]any{{"text": sys}},
		},
		Tools: []map[string]any{{
			"functionDeclarations": []map[string]any{
				{"name": "search_knowledge", "description": "Hybrid retrieval over plant knowledge graph", "parameters": map[string]any{
					"type": "object", "properties": map[string]any{"query": map[string]any{"type": "string"}}, "required": []string{"query"},
				}},
				{"name": "check_inventory", "description": "Check spare part stock", "parameters": map[string]any{
					"type": "object", "properties": map[string]any{"part_code": map[string]any{"type": "string"}},
				}},
				{"name": "propose_action", "description": "Propose work order without side effects", "parameters": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "confirm_and_execute", "description": "Execute confirmed work order", "parameters": map[string]any{
					"type": "object", "properties": map[string]any{"proposal_id": map[string]any{"type": "string"}, "confirm": map[string]any{"type": "boolean"}},
				}},
			},
		}},
	}}
	return s.writeJSON(msg)
}

func (s *Session) writeJSON(v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.WriteJSON(v)
}

// SendRealtimeInput ships base64 PCM/audio chunks from the browser.
func (s *Session) SendRealtimeInput(audioBase64 string, mime string) error {
	if mime == "" {
		mime = "audio/pcm;rate=16000"
	}
	msg := map[string]any{
		"realtimeInput": map[string]any{
			"mediaChunks": []map[string]any{{
				"mimeType": mime,
				"data":     audioBase64,
			}},
		},
	}
	return s.writeJSON(msg)
}

// SendClientContent sends a text turn (useful for tests / fallback into Live).
func (s *Session) SendClientContent(text string) error {
	msg := map[string]any{
		"clientContent": map[string]any{
			"turns": []map[string]any{{
				"role": "user",
				"parts": []map[string]any{{"text": text}},
			}},
			"turnComplete": true,
		},
	}
	return s.writeJSON(msg)
}

// SetReadDeadline sets the websocket read deadline.
func (s *Session) SetReadDeadline(t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return fmt.Errorf("session closed")
	}
	return s.conn.SetReadDeadline(t)
}

// ReadMessage reads the next server event.
func (s *Session) ReadMessage() (map[string]any, error) {
	_, data, err := s.conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return nil
	}
	err := s.conn.Close()
	s.conn = nil
	return err
}

// Configured reports whether Live can be dialed.
func Configured() bool {
	return os.Getenv("GEMINI_API_KEY") != "" && os.Getenv("RIPPLEOPS_VOICE_MODE") == "live_audio"
}

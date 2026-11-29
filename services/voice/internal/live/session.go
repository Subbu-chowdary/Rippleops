// Package live is a client for the Gemini Live API (BidiGenerateContent over WebSocket).
//
// Wire format follows the Gemini API reference: one JSON object per message, exactly one top-level
// field per client message (setup, realtimeInput, toolResponse), and audio as raw 16-bit little-endian PCM.
// Anything that differs between models or API versions can be adjusted without a code change through
// GEMINI_LIVE_SETUP_JSON (see Config).
package live

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// InputMIME is the microphone format the browser sends: 16 kHz mono PCM16.
	InputMIME = "audio/pcm;rate=16000"
	// DefaultOutputRate is used when the model's audio mime type carries no rate.
	DefaultOutputRate = 24000
)

// FunctionDecl declares one tool the model may call.
type FunctionDecl struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

// SetupOptions are the per-session parts of the setup message.
type SetupOptions struct {
	SystemInstruction string
	Functions         []FunctionDecl
}

// Session is one Gemini Live bidirectional stream. Writes are serialised; reads must come from one goroutine.
type Session struct {
	conn   *websocket.Conn
	wmu    sync.Mutex
	closed atomic.Bool
}

// ToolResponse answers one function call, matched by ID.
type ToolResponse struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

// FunctionCall is a tool invocation requested by the model.
type FunctionCall struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type Transcription struct {
	Text string `json:"text"`
}

type Part struct {
	Text       string `json:"text,omitempty"`
	InlineData *struct {
		MimeType string `json:"mimeType"`
		Data     string `json:"data"`
	} `json:"inlineData,omitempty"`
}

type ServerContent struct {
	ModelTurn *struct {
		Parts []Part `json:"parts"`
	} `json:"modelTurn,omitempty"`
	InputTranscription  *Transcription `json:"inputTranscription,omitempty"`
	OutputTranscription *Transcription `json:"outputTranscription,omitempty"`
	Interrupted         bool           `json:"interrupted,omitempty"`
	GenerationComplete  bool           `json:"generationComplete,omitempty"`
	TurnComplete        bool           `json:"turnComplete,omitempty"`
}

// ServerMessage is one event from the model. Exactly one top-level field is set per message
// (transcriptions may also arrive at the top level on some API versions).
type ServerMessage struct {
	SetupComplete       *struct{}      `json:"setupComplete,omitempty"`
	ServerContent       *ServerContent `json:"serverContent,omitempty"`
	InputTranscription  *Transcription `json:"inputTranscription,omitempty"`
	OutputTranscription *Transcription `json:"outputTranscription,omitempty"`
	ToolCall            *struct {
		FunctionCalls []FunctionCall `json:"functionCalls"`
	} `json:"toolCall,omitempty"`
	ToolCallCancellation *struct {
		IDs []string `json:"ids"`
	} `json:"toolCallCancellation,omitempty"`
	GoAway *struct {
		TimeLeft string `json:"timeLeft"`
	} `json:"goAway,omitempty"`
}

var keyParam = regexp.MustCompile(`key=[^&\s"]+`)

// redact removes the API key from any error text that might embed the dial URL.
func redact(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s", keyParam.ReplaceAllString(err.Error(), "key=REDACTED"))
}

// Dial opens a Live session and sends the setup message. It returns once the setup is written;
// the caller should wait for ServerMessage.SetupComplete before streaming audio.
func Dial(ctx context.Context, cfg Config, opts SetupOptions) (*Session, error) {
	if missing := cfg.Missing(); len(missing) > 0 {
		return nil, fmt.Errorf("live not configured: set %s", strings.Join(missing, ", "))
	}
	u, err := url.Parse(cfg.WSURL)
	if err != nil {
		return nil, fmt.Errorf("invalid GEMINI_LIVE_WS_URL: %w", err)
	}
	q := u.Query()
	q.Set("key", cfg.APIKey)
	u.RawQuery = q.Encode()

	d := websocket.Dialer{HandshakeTimeout: 10 * time.Second, ReadBufferSize: 64 * 1024, WriteBufferSize: 64 * 1024}
	conn, _, err := d.DialContext(ctx, u.String(), http.Header{})
	if err != nil {
		return nil, fmt.Errorf("live dial: %w", redact(err))
	}
	s := &Session{conn: conn}
	setup, err := cfg.BuildSetup(opts)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := s.writeJSON(map[string]any{"setup": setup}); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("live setup: %w", redact(err))
	}
	return s, nil
}

func (s *Session) writeJSON(v any) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if s.closed.Load() {
		return fmt.Errorf("session closed")
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return s.conn.WriteJSON(v)
}

// SendAudio streams one chunk of 16 kHz mono PCM16 microphone audio.
func (s *Session) SendAudio(pcm []byte) error {
	return s.writeJSON(map[string]any{"realtimeInput": map[string]any{
		"audio": map[string]any{"data": base64.StdEncoding.EncodeToString(pcm), "mimeType": InputMIME},
	}})
}

// AudioStreamEnd tells the server the microphone stream paused (server-side VAD stays on).
func (s *Session) AudioStreamEnd() error {
	return s.writeJSON(map[string]any{"realtimeInput": map[string]any{"audioStreamEnd": true}})
}

// SendText injects a typed user turn into the live conversation.
func (s *Session) SendText(text string) error {
	return s.writeJSON(map[string]any{"realtimeInput": map[string]any{"text": text}})
}

// SendToolResponse returns tool results to the model.
func (s *Session) SendToolResponse(rs []ToolResponse) error {
	return s.writeJSON(map[string]any{"toolResponse": map[string]any{"functionResponses": rs}})
}

// SetReadDeadline bounds the next Read (zero clears it).
func (s *Session) SetReadDeadline(t time.Time) error { return s.conn.SetReadDeadline(t) }

// Read blocks for the next server event.
func (s *Session) Read() (*ServerMessage, error) {
	_, data, err := s.conn.ReadMessage()
	if err != nil {
		return nil, redact(err)
	}
	var m ServerMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("live: undecodable server message: %w", err)
	}
	return &m, nil
}

// Close ends the session. It is safe to call concurrently with Read and more than once; the connection
// is never set to nil, so a reader blocked in Read just receives an error.
func (s *Session) Close() error {
	if !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = s.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	return s.conn.Close()
}

var rateParam = regexp.MustCompile(`rate=(\d+)`)

// OutputRate extracts the sample rate from a model audio mime type such as "audio/pcm;rate=24000".
func OutputRate(mime string) int {
	if m := rateParam.FindStringSubmatch(mime); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 8000 && n <= 48000 {
			return n
		}
	}
	return DefaultOutputRate
}

package live

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const defaultWSURL = "wss://generativelanguage.googleapis.com/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContent"

// Config is read from the environment so the key, model, voice and endpoint can be set per deployment.
//
//	GEMINI_API_KEY          required
//	GEMINI_LIVE_MODEL       required, e.g. gemini-3.8-live (no default: model ids change; confirm with your project)
//	GEMINI_LIVE_VOICE       optional prebuilt voice name, e.g. Puck
//	GEMINI_LIVE_WS_URL      optional endpoint override (default: Gemini Developer API v1beta)
//	GEMINI_LIVE_SETUP_JSON  optional JSON merge-patch applied to the setup message (null deletes a key)
//	RIPPLEOPS_VOICE_MODE    must be live_audio to enable Live
type Config struct {
	APIKey        string
	Model         string
	Voice         string
	WSURL         string
	SetupOverride string
	Mode          string
}

func ConfigFromEnv() Config {
	ws := strings.TrimSpace(os.Getenv("GEMINI_LIVE_WS_URL"))
	if ws == "" {
		ws = defaultWSURL
	}
	return Config{
		APIKey:        strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		Model:         strings.TrimSpace(os.Getenv("GEMINI_LIVE_MODEL")),
		Voice:         strings.TrimSpace(os.Getenv("GEMINI_LIVE_VOICE")),
		WSURL:         ws,
		SetupOverride: strings.TrimSpace(os.Getenv("GEMINI_LIVE_SETUP_JSON")),
		Mode:          strings.TrimSpace(os.Getenv("RIPPLEOPS_VOICE_MODE")),
	}
}

// Missing lists what still has to be configured, so the console can say exactly what is wrong.
func (c Config) Missing() []string {
	m := []string{} // never nil: the status endpoint serialises it as [] not null
	if c.APIKey == "" {
		m = append(m, "GEMINI_API_KEY")
	}
	if c.Model == "" {
		m = append(m, "GEMINI_LIVE_MODEL")
	}
	if c.Mode != "live_audio" {
		m = append(m, "RIPPLEOPS_VOICE_MODE=live_audio")
	}
	return m
}

func (c Config) Ready() bool { return len(c.Missing()) == 0 }

// BuildSetup assembles the first message of a session.
func (c Config) BuildSetup(o SetupOptions) (map[string]any, error) {
	model := c.Model
	if !strings.HasPrefix(model, "models/") {
		model = "models/" + model
	}
	gen := map[string]any{"responseModalities": []string{"AUDIO"}}
	if c.Voice != "" {
		gen["speechConfig"] = map[string]any{"voiceConfig": map[string]any{"prebuiltVoiceConfig": map[string]any{"voiceName": c.Voice}}}
	}
	setup := map[string]any{
		"model":                    model,
		"generationConfig":         gen,
		"inputAudioTranscription":  map[string]any{},
		"outputAudioTranscription": map[string]any{},
	}
	if o.SystemInstruction != "" {
		setup["systemInstruction"] = map[string]any{"parts": []map[string]any{{"text": o.SystemInstruction}}}
	}
	if len(o.Functions) > 0 {
		setup["tools"] = []map[string]any{{"functionDeclarations": o.Functions}}
	}
	if c.SetupOverride != "" {
		var patch map[string]any
		if err := json.Unmarshal([]byte(c.SetupOverride), &patch); err != nil {
			return nil, fmt.Errorf("GEMINI_LIVE_SETUP_JSON is not valid JSON: %w", err)
		}
		mergePatch(setup, patch)
	}
	return setup, nil
}

// mergePatch applies an RFC 7386 JSON merge patch: objects merge, null deletes, anything else replaces.
func mergePatch(dst, patch map[string]any) {
	for k, v := range patch {
		if v == nil {
			delete(dst, k)
			continue
		}
		pv, pIsObj := v.(map[string]any)
		dv, dIsObj := dst[k].(map[string]any)
		if pIsObj && dIsObj {
			mergePatch(dv, pv)
			continue
		}
		dst[k] = v
	}
}

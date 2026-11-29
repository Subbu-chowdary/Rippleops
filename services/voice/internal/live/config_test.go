package live

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMissingNamesEverythingNeeded(t *testing.T) {
	got := strings.Join((Config{}).Missing(), ",")
	for _, want := range []string{"GEMINI_API_KEY", "GEMINI_LIVE_MODEL", "RIPPLEOPS_VOICE_MODE=live_audio"} {
		if !strings.Contains(got, want) {
			t.Fatalf("Missing() must mention %s, got %s", want, got)
		}
	}
	ok := Config{APIKey: "k", Model: "m", Mode: "live_audio"}
	if !ok.Ready() || len(ok.Missing()) != 0 {
		t.Fatalf("a fully configured Live must be ready: %v", ok.Missing())
	}
}

func TestBuildSetupDefaultsAndModelPrefix(t *testing.T) {
	s, err := (Config{Model: "gemini-3.8-live", Voice: "Puck"}).BuildSetup(SetupOptions{SystemInstruction: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if s["model"] != "models/gemini-3.8-live" {
		t.Fatalf("model: %v", s["model"])
	}
	if s2, _ := (Config{Model: "models/x"}).BuildSetup(SetupOptions{}); s2["model"] != "models/x" {
		t.Fatalf("an existing models/ prefix must not be doubled: %v", s2["model"])
	}
	voice := s["generationConfig"].(map[string]any)["speechConfig"].(map[string]any)["voiceConfig"].(map[string]any)["prebuiltVoiceConfig"].(map[string]any)["voiceName"]
	if voice != "Puck" {
		t.Fatalf("voice: %v", voice)
	}
}

func TestSetupOverrideMergePatch(t *testing.T) {
	override := `{"generationConfig":{"responseModalities":null,"temperature":0.2},"responseModalities":["AUDIO"],"realtimeInputConfig":{"activityHandling":"NO_INTERRUPTION"},"inputAudioTranscription":null}`
	s, err := Config{Model: "m", Voice: "Puck", SetupOverride: override}.BuildSetup(SetupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	gen := s["generationConfig"].(map[string]any)
	if _, ok := gen["responseModalities"]; ok {
		t.Fatal("null in the patch must delete the key")
	}
	if gen["temperature"] != 0.2 {
		t.Fatalf("patch must add keys: %v", gen)
	}
	if _, ok := gen["speechConfig"]; !ok {
		t.Fatal("untouched sibling keys must survive the merge")
	}
	if mods, _ := json.Marshal(s["responseModalities"]); string(mods) != `["AUDIO"]` {
		t.Fatalf("top-level responseModalities: %s", mods)
	}
	if _, ok := s["inputAudioTranscription"]; ok {
		t.Fatal("null must delete inputAudioTranscription")
	}
	if s["realtimeInputConfig"].(map[string]any)["activityHandling"] != "NO_INTERRUPTION" {
		t.Fatalf("realtimeInputConfig: %v", s["realtimeInputConfig"])
	}
}

func TestSetupOverrideRejectsInvalidJSON(t *testing.T) {
	if _, err := (Config{Model: "m", SetupOverride: "{not json"}).BuildSetup(SetupOptions{}); err == nil || !strings.Contains(err.Error(), "GEMINI_LIVE_SETUP_JSON") {
		t.Fatalf("a bad override must be reported by name: %v", err)
	}
}

func TestOutputRate(t *testing.T) {
	cases := map[string]int{"audio/pcm;rate=24000": 24000, "audio/pcm;rate=16000": 16000, "audio/pcm": DefaultOutputRate, "audio/pcm;rate=99": DefaultOutputRate, "audio/pcm;rate=abc": DefaultOutputRate}
	for in, want := range cases {
		if got := OutputRate(in); got != want {
			t.Errorf("OutputRate(%q)=%d want %d", in, got, want)
		}
	}
}

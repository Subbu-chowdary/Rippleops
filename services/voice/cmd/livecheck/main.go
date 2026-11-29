// livecheck verifies a real Gemini Live configuration end to end, so the first run with a new key or model
// gives a precise diagnosis instead of a silent failure:
//
//	make live-check
//
// It checks: (1) the session setup is accepted, (2) the model answers a text prompt with audio and a
// transcript, and reports time to first audio and the sample rate, (3) the model calls a tool we declared.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rippleops/rippleops/services/voice/internal/live"
	"github.com/rippleops/rippleops/services/voice/internal/livebridge"
)

func fail(format string, a ...any) {
	fmt.Printf("  FAIL  "+format+"\n", a...)
	os.Exit(1)
}

func ok(format string, a ...any) { fmt.Printf("  ok    "+format+"\n", a...) }

func main() {
	cfg := live.ConfigFromEnv()
	fmt.Printf("Gemini Live check: model=%q voice=%q endpoint=%s\n", cfg.Model, cfg.Voice, host(cfg.WSURL))
	if missing := cfg.Missing(); len(missing) > 0 {
		fmt.Println("  FAIL  not configured. Set in .env:", strings.Join(missing, ", "))
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	s, err := live.Dial(ctx, cfg, live.SetupOptions{SystemInstruction: livebridge.SystemInstruction(""), Functions: livebridge.Declarations()})
	if err != nil {
		fail("could not open the session: %v\n        Check GEMINI_API_KEY, network access and GEMINI_LIVE_WS_URL.", err)
	}
	defer s.Close()

	// 1. setup
	_ = s.SetReadDeadline(time.Now().Add(15 * time.Second))
	for {
		m, err := s.Read()
		if err != nil {
			hint := "Usually the model id is wrong or not enabled for this key (GEMINI_LIVE_MODEL),\n        or the API expects different setup fields: adjust them with GEMINI_LIVE_SETUP_JSON."
			if strings.Contains(err.Error(), "API key not valid") || strings.Contains(err.Error(), "API_KEY_INVALID") {
				hint = "Google reached us and rejected the key itself. Check GEMINI_API_KEY (create one in Google AI Studio)."
			}
			fail("setup was rejected: %v\n        %s", err, hint)
		}
		if m.SetupComplete != nil {
			ok("setup accepted")
			break
		}
	}

	// 2. a spoken reply
	if err := s.SendText("In one short sentence, say hello to the plant maintenance team."); err != nil {
		fail("could not send text: %v", err)
	}
	start := time.Now()
	var firstAudio time.Duration
	var audioBytes, rate int
	var transcript strings.Builder
	_ = s.SetReadDeadline(time.Now().Add(30 * time.Second))
	for done := false; !done; {
		m, err := s.Read()
		if err != nil {
			fail("no reply: %v", err)
		}
		if c := m.ServerContent; c != nil {
			if c.ModelTurn != nil {
				for _, p := range c.ModelTurn.Parts {
					if p.InlineData != nil && strings.HasPrefix(p.InlineData.MimeType, "audio/") {
						if firstAudio == 0 {
							firstAudio = time.Since(start)
							rate = live.OutputRate(p.InlineData.MimeType)
						}
						audioBytes += len(p.InlineData.Data) * 3 / 4
					}
				}
			}
			if c.OutputTranscription != nil {
				transcript.WriteString(c.OutputTranscription.Text)
			}
			done = c.TurnComplete
		}
		if m.OutputTranscription != nil {
			transcript.WriteString(m.OutputTranscription.Text)
		}
	}
	if audioBytes == 0 {
		fail("the model answered without audio. Check responseModalities (GEMINI_LIVE_SETUP_JSON) and that the model supports audio output.")
	}
	ok("spoken reply: first audio after %d ms, %d bytes of PCM at %d Hz", firstAudio.Milliseconds(), audioBytes, rate)
	if t := strings.TrimSpace(transcript.String()); t != "" {
		ok("output transcript: %q", t)
	} else {
		fmt.Println("  warn  no output transcript received (outputAudioTranscription may sit elsewhere for this model)")
	}

	// 3. function calling
	if err := s.SendText("What do we know about the Line 3 compressor pressure drop? Use your tools to find out."); err != nil {
		fail("could not send text: %v", err)
	}
	_ = s.SetReadDeadline(time.Now().Add(30 * time.Second))
	called := ""
	for done := false; !done; {
		m, err := s.Read()
		if err != nil {
			fail("no tool call: %v", err)
		}
		if m.ToolCall != nil && called == "" {
			fc := m.ToolCall.FunctionCalls[0]
			called = fc.Name
			ok("the model called %s with %v", fc.Name, fc.Args)
			err := s.SendToolResponse([]live.ToolResponse{{ID: fc.ID, Name: fc.Name, Response: map[string]any{
				"found": true, "summary": "Ticket MT-1042 was fixed by replacing the discharge valve seal.",
				"citations": []any{map[string]any{"n": 1, "doc_id": "doc-ticket-log", "text": "Resolved by replacing the discharge valve seal."}},
			}}})
			if err != nil {
				fail("could not return the tool result: %v", err)
			}
		}
		if c := m.ServerContent; c != nil && c.TurnComplete {
			done = true
		}
	}
	if called == "" {
		fail("the model never called a tool. Check that tools are accepted for this model.")
	}
	ok("tool round trip completed")
	fmt.Println("All checks passed. Start the stack with RIPPLEOPS_VOICE_MODE=live_audio and use Gemini Live in the console.")
}

func host(u string) string {
	if i := strings.Index(u, "?"); i >= 0 {
		u = u[:i]
	}
	return u
}

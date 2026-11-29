// fakelive runs the Gemini Live protocol simulator on its own port, for developing and testing the
// console's audio path without an API key:
//
//	go run ./cmd/fakelive -addr 127.0.0.1:18700
//	GEMINI_API_KEY=fake GEMINI_LIVE_MODEL=fake-live GEMINI_LIVE_WS_URL=ws://127.0.0.1:18700/ws \
//	  RIPPLEOPS_VOICE_MODE=live_audio <start the voice service>
//
// It is a simulator of the protocol, not of Gemini's behaviour or latency.
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/rippleops/rippleops/services/voice/internal/fakelive"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18700", "listen address")
	flag.Parse()
	srv := fakelive.New(
		fakelive.Turn{
			Transcript: "Line 3 compressor lo pressure drop vastundi, last time em chesaru?",
			Calls:      []fakelive.Call{{Name: "search_knowledge", Args: map[string]any{"query": "Line 3 compressor pressure drop previous fix"}}},
			Reply:      "Last time ticket MT-1042 was fixed by replacing the discharge valve seal, SOP step 4.",
			AudioMS:    1500,
		},
		fakelive.Turn{
			Transcript: "Create a work order for Ravi to replace the seal, due today",
			Calls:      []fakelive.Call{{Name: "propose_action", Args: map[string]any{"machine_code": "LINE3-COMP", "assignee": "Ravi", "due": "today", "description": "Replace discharge valve seal"}}},
			Reply:      "I will create a work order for LINE3-COMP assigned to Ravi, due today. Please confirm.",
			AudioMS:    1200,
		},
		fakelive.Turn{
			Transcript: "Yes, confirm",
			Calls:      []fakelive.Call{{Name: "confirm_and_execute", Args: map[string]any{"proposal_id": "$last_proposal_id"}}},
			Reply:      "Done. The work order has been created.",
			AudioMS:    800,
		},
	)
	log.Printf("fake Gemini Live listening on ws://%s/ws", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}

package main

import (
	"net/http"
	"testing"
)

func TestAuthorizeConfirmRequiresProposal(t *testing.T) {
	proposals := map[string]proposal{
		"prop-1": {ID: "prop-1", OrgID: "org-a", MachineCode: "LINE3-COMP", Assignee: "Ravi", Due: "today"},
	}

	_, status, err := authorizeConfirm(workOrderReq{Confirm: true}, proposals, "org-a")
	if status != http.StatusBadRequest || err != "proposal_id required" {
		t.Fatalf("missing proposal: %d %q", status, err)
	}

	_, status, err = authorizeConfirm(workOrderReq{Confirm: true, ProposalID: "nope"}, proposals, "org-a")
	if status != http.StatusBadRequest || err != "unknown proposal_id" {
		t.Fatalf("unknown: %d %q", status, err)
	}

	merged, status, err := authorizeConfirm(workOrderReq{Confirm: true, ProposalID: "prop-1"}, proposals, "org-a")
	if status != 0 || err != "" || merged.MachineCode != "LINE3-COMP" {
		t.Fatalf("ok case: %#v %d %q", merged, status, err)
	}

	_, status, err = authorizeConfirm(workOrderReq{Confirm: true, ProposalID: "prop-1"}, proposals, "org-b")
	if status != http.StatusForbidden {
		t.Fatalf("org mismatch: %d %q", status, err)
	}

	proposals["prop-1"] = proposal{ID: "prop-1", OrgID: "org-a", Confirmed: true}
	_, status, err = authorizeConfirm(workOrderReq{Confirm: true, ProposalID: "prop-1"}, proposals, "org-a")
	if status != http.StatusConflict {
		t.Fatalf("reuse: %d %q", status, err)
	}
}

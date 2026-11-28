package main

import (
	"net/http"
	"testing"
)

func TestAuthorizeConfirm(t *testing.T) {
	proposals := map[string]proposal{
		"prop-1": {ID: "prop-1", OrgID: "demo", MachineCode: "LINE3-COMP", Assignee: "Ravi", Due: "today", Description: "seal"},
	}
	_, status, errMsg := authorizeConfirm(workOrderReq{Confirm: false, ProposalID: "prop-1"}, proposals, "demo")
	if status != http.StatusBadRequest || errMsg == "" {
		t.Fatalf("confirm required: %d %s", status, errMsg)
	}
	_, status, errMsg = authorizeConfirm(workOrderReq{Confirm: true}, proposals, "demo")
	if status != http.StatusBadRequest {
		t.Fatalf("proposal_id required: %d %s", status, errMsg)
	}
	merged, status, errMsg := authorizeConfirm(workOrderReq{Confirm: true, ProposalID: "prop-1"}, proposals, "demo")
	if status != 0 || errMsg != "" || merged.MachineCode != "LINE3-COMP" {
		t.Fatalf("ok confirm: %#v %d %s", merged, status, errMsg)
	}
}

package authz

import (
	"errors"
	"regexp"
	"strings"
)

// DefaultGraphID names the graph every organisation has. It lives at the organisation's own store key, so data
// that existed before graphs were introduced is the default graph and nothing needs to move.
const DefaultGraphID = "default"

// graphIDPattern is deliberately narrow: a graph id becomes part of a directory name.
var graphIDPattern = regexp.MustCompile(`^g[0-9a-f]{12}$`)

// maxStoreKeyLen matches the graph service's limit on directory names.
const maxStoreKeyLen = 64

var ErrBadGraphID = errors.New("invalid graph id")

// ValidGraphID reports whether id is the default graph or a well-formed graph id.
func ValidGraphID(id string) bool {
	return id == DefaultGraphID || graphIDPattern.MatchString(id)
}

// GraphStoreKey returns the store key for one graph of an organisation.
//
// The default graph uses the organisation's own key. Any other graph is a sibling directory named
// "{orgKey}--{graphID}". It is a sibling and never a child, because an embedded Relate store cannot be opened
// inside a directory that is itself a store.
func GraphStoreKey(orgStoreKey, graphID string) (string, error) {
	orgStoreKey = strings.TrimSpace(orgStoreKey)
	if orgStoreKey == "" || !ValidGraphID(graphID) {
		return "", ErrBadGraphID
	}
	if graphID == DefaultGraphID {
		return orgStoreKey, nil
	}
	if strings.Contains(orgStoreKey, "--") {
		return "", ErrBadGraphID // would make "a--g1--g2" ambiguous with another organisation's key
	}
	key := orgStoreKey + "--" + graphID
	if len(key) > maxStoreKeyLen {
		return "", ErrBadGraphID
	}
	return key, nil
}

// GraphRole is what a user may do in one graph.
type GraphRole string

const (
	GraphNone   GraphRole = ""
	GraphViewer GraphRole = "viewer" // read
	GraphEditor GraphRole = "editor" // read and write (ingest, push documents)
	GraphAdmin  GraphRole = "admin"  // read, write, manage members, delete
)

func (r GraphRole) Valid() bool { return r == GraphViewer || r == GraphEditor || r == GraphAdmin }

// CanRead and CanWrite are the only questions callers should ask of a role.
func (r GraphRole) CanRead() bool  { return r.Valid() }
func (r GraphRole) CanWrite() bool { return r == GraphEditor || r == GraphAdmin }

// GraphAccess decides a user's role in a graph. It is a pure function so the whole matrix can be tested.
//
//   - A graph of another organisation is never accessible, whatever the roles are.
//   - Organisation admins administer every graph of their organisation.
//   - Everyone in the organisation can read the default graph; writing there needs the organisation role operator or admin.
//   - Any other graph is accessible only to members, with the role they were given.
func GraphAccess(userOrgID, userOrgRole, graphOrgID, graphID string, member GraphRole) GraphRole {
	if userOrgID == "" || userOrgID != graphOrgID {
		return GraphNone
	}
	if userOrgRole == "admin" {
		return GraphAdmin
	}
	if graphID == DefaultGraphID {
		if userOrgRole == "operator" {
			return GraphEditor
		}
		return GraphViewer
	}
	if member.Valid() {
		return member
	}
	return GraphNone
}

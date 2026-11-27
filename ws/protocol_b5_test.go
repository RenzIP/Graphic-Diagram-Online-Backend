package ws

import (
	"encoding/json"
	"strings"
	"testing"
)

// B5 adds a wire type without changing any legacy type's value or meaning.
func TestB5ProtocolLegacyTypesPreserved(t *testing.T) {
	legacy := map[string]string{
		"join_room":        TypeJoinRoom,
		"lock_node":        TypeLockNode,
		"unlock_node":      TypeUnlockNode,
		"update_node":      TypeUpdateNode,
		"add_node":         TypeAddNode,
		"delete_node":      TypeDeleteNode,
		"add_edge":         TypeAddEdge,
		"update_edge":      TypeUpdateEdge,
		"delete_edge":      TypeDeleteEdge,
		"replace_document": TypeReplaceDocument,
		"cursor_move":      TypeCursorMove,
		"room_state":       TypeRoomState,
		"user_joined":      TypeUserJoined,
		"user_left":        TypeUserLeft,
		"node_locked":      TypeNodeLocked,
		"node_unlocked":    TypeNodeUnlocked,
		"node_updated":     TypeNodeUpdated,
		"node_added":       TypeNodeAdded,
		"node_deleted":     TypeNodeDeleted,
		"edge_added":       TypeEdgeAdded,
		"edge_updated":     TypeEdgeUpdated,
		"edge_deleted":     TypeEdgeDeleted,
		"cursor_update":    TypeCursorUpdate,
		"error":            TypeError,
	}
	for want, got := range legacy {
		if got != want {
			t.Fatalf("legacy type changed: got %q, want %q", got, want)
		}
	}
	if TypeMoveNodeOrder != "move_node_order" {
		t.Fatalf("unexpected B5 type: %q", TypeMoveNodeOrder)
	}
}

func TestB5MutationGate(t *testing.T) {
	if !isMutation(TypeMoveNodeOrder) {
		t.Fatal("move_node_order must be gated for viewers")
	}
	for _, typ := range []string{TypeJoinRoom, TypeCursorMove, TypeRoomState} {
		if isMutation(typ) {
			t.Fatalf("%q must remain non-mutating", typ)
		}
	}
	for _, typ := range []string{TypeUpdateNode, TypeReplaceDocument} {
		if !isMutation(typ) {
			t.Fatalf("legacy mutation %q lost its gate", typ)
		}
	}
}

func TestB5MessageJSONRoundTrip(t *testing.T) {
	in := Message{
		Type:     TypeMoveNodeOrder,
		NodeIDs:  []string{"n2", "n1", "n3"},
		UserID:   "user-real",
		ClientID: "conn-1",
		By:       "conn-1",
	}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"node_ids", "user_id", "client_id", "by"} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("missing %q in %s", key, data)
		}
	}
	var out Message
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out.Type != in.Type || out.UserID != in.UserID || out.ClientID != in.ClientID || out.By != in.By {
		t.Fatalf("identity fields lost: %+v", out)
	}
	if len(out.NodeIDs) != 3 || out.NodeIDs[0] != "n2" || out.NodeIDs[2] != "n3" {
		t.Fatalf("node order lost: %+v", out.NodeIDs)
	}
}

func TestB5ValidateMoveNodeOrder(t *testing.T) {
	if err := validateMessage(&Message{Type: TypeMoveNodeOrder, NodeIDs: []string{"n1"}}); err != nil {
		t.Fatalf("valid order rejected: %v", err)
	}
	if err := validateMessage(&Message{Type: TypeMoveNodeOrder}); err == nil {
		t.Fatal("missing node_ids must be rejected")
	}
}

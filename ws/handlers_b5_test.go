package ws

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fasthttp/websocket"
)

type b5ConnResult struct {
	conn *websocket.Conn
	err  error
}

func newTestWSConnPair(t *testing.T) (*websocket.Conn, *websocket.Conn) {
	t.Helper()
	ch := make(chan b5ConnResult, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		ch <- b5ConnResult{conn: conn, err: err}
	}))
	t.Cleanup(srv.Close)

	peer, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial test websocket: %v", err)
	}
	res := <-ch
	if res.err != nil {
		t.Fatalf("upgrade test websocket: %v", res.err)
	}
	t.Cleanup(func() {
		_ = peer.Close()
		_ = res.conn.Close()
	})
	return res.conn, peer
}

func readB5Message(t *testing.T, conn *websocket.Conn) Message {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read websocket frame: %v", err)
	}
	var msg Message
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatalf("decode websocket frame: %v", err)
	}
	return msg
}

func expectB5Silence(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("unexpected frame on a connection that should be silent")
	}
}

func TestB5JoinRoomIsValidNoOp(t *testing.T) {
	serverConn, peer := newTestWSConnPair(t)
	client := &Client{ID: "conn-1", UserID: "user-real", WsRole: "editor", Conn: serverConn}
	room := NewRoom("doc-1")
	room.AddClient(client)

	handleMessage(client, room, NewHub(), Message{Type: TypeJoinRoom, RoomID: "doc-1"})
	expectB5Silence(t, peer)
}

func TestB5RoomStateCarriesRealIdentity(t *testing.T) {
	serverConn, peer := newTestWSConnPair(t)
	client := &Client{ID: "conn-1", UserID: "user-real", Name: "Diri", WsRole: "editor", Conn: serverConn}
	room := NewRoom("doc-1")
	room.AddClient(client)
	room.AddClient(&Client{ID: "conn-2", UserID: "user-other", Name: "Rekan", WsRole: "editor"})

	sendRoomState(client, room, NewHub())
	msg := readB5Message(t, peer)
	if msg.Type != TypeRoomState {
		t.Fatalf("unexpected type %q", msg.Type)
	}
	if msg.UserID != "user-real" || msg.ClientID != "conn-1" {
		t.Fatalf("identity missing from room_state: %+v", msg)
	}
	if msg.User == nil || msg.User["user_id"] != "user-real" || msg.User["id"] != "conn-1" {
		t.Fatalf("self identity missing from room_state: %+v", msg.User)
	}
	if len(msg.Users) != 1 {
		t.Fatalf("legacy users list changed: %+v", msg.Users)
	}
	other, ok := msg.Users[0].(map[string]interface{})
	if !ok || other["id"] != "conn-2" || other["name"] != "Rekan" {
		t.Fatalf("legacy peer entry changed: %+v", msg.Users[0])
	}
}

func TestB5MoveNodeOrderRelaysToPeersOnly(t *testing.T) {
	senderServer, senderPeer := newTestWSConnPair(t)
	peerServer, peerClient := newTestWSConnPair(t)
	sender := &Client{ID: "conn-1", UserID: "user-real", WsRole: "editor", Conn: senderServer}
	receiver := &Client{ID: "conn-2", UserID: "user-other", WsRole: "editor", Conn: peerServer}
	room := NewRoom("doc-1")
	room.AddClient(sender)
	room.AddClient(receiver)

	handleMessage(sender, room, NewHub(), Message{
		Type:    TypeMoveNodeOrder,
		NodeIDs: []string{"n2", "n1", "n3"},
	})
	msg := readB5Message(t, peerClient)
	if msg.Type != TypeMoveNodeOrder {
		t.Fatalf("unexpected type %q", msg.Type)
	}
	if len(msg.NodeIDs) != 3 || msg.NodeIDs[0] != "n2" {
		t.Fatalf("order not relayed: %+v", msg.NodeIDs)
	}
	if msg.By != sender.ID || msg.UserID != sender.UserID {
		t.Fatalf("sender identity not relayed: by=%q user_id=%q", msg.By, msg.UserID)
	}
	expectB5Silence(t, senderPeer)
}

func TestB5MoveNodeOrderRejectsInvalidAndViewer(t *testing.T) {
	serverConn, peer := newTestWSConnPair(t)
	client := &Client{ID: "conn-1", UserID: "user-real", WsRole: "editor", Conn: serverConn}
	room := NewRoom("doc-1")
	room.AddClient(client)
	hub := NewHub()

	handleMessage(client, room, hub, Message{Type: TypeMoveNodeOrder})
	if msg := readB5Message(t, peer); msg.Type != TypeError || !strings.Contains(msg.MessageText, "node_ids") {
		t.Fatalf("unexpected validation response: %+v", msg)
	}

	client.WsRole = "viewer"
	handleMessage(client, room, hub, Message{Type: TypeMoveNodeOrder, NodeIDs: []string{"n1"}})
	if msg := readB5Message(t, peer); msg.Type != TypeError || !strings.Contains(msg.MessageText, "viewers") {
		t.Fatalf("unexpected viewer response: %+v", msg)
	}
}

func TestB5LegacyUpdateNodeStillRelays(t *testing.T) {
	senderServer, senderPeer := newTestWSConnPair(t)
	peerServer, peerClient := newTestWSConnPair(t)
	sender := &Client{ID: "conn-1", UserID: "user-real", WsRole: "editor", Conn: senderServer}
	receiver := &Client{ID: "conn-2", UserID: "user-other", WsRole: "editor", Conn: peerServer}
	room := NewRoom("doc-1")
	room.AddClient(sender)
	room.AddClient(receiver)

	handleMessage(sender, room, NewHub(), Message{
		Type:    TypeUpdateNode,
		NodeID:  "n1",
		Changes: map[string]interface{}{"x": 1.0},
	})
	if msg := readB5Message(t, peerClient); msg.Type != TypeNodeUpdated || msg.NodeID != "n1" {
		t.Fatalf("legacy relay broken: %+v", msg)
	}
	expectB5Silence(t, senderPeer)
}

//go:build whatsapp

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestSelfChatFilter(t *testing.T) {
	own := types.NewJID("123", types.DefaultUserServer)
	lid := types.NewJID("456", types.HiddenUserServer)
	other := types.NewJID("789", types.DefaultUserServer)
	cases := []struct {
		chat, sender        types.JID
		fromMe, group, want bool
	}{
		{own, own, true, false, true},
		{lid, own, true, false, true},
		{own, lid, true, false, true},
		{other, own, true, false, false},
		{own, other, true, false, false},
		{own, own, false, false, false},
		{own, own, true, true, false},
		{types.EmptyJID, own, true, false, false},
	}
	for _, c := range cases {
		source := types.MessageSource{Chat: c.chat, Sender: c.sender, IsFromMe: c.fromMe, IsGroup: c.group}
		if got := isSelfChat(source, own, lid); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
	source := types.MessageSource{Chat: lid, RecipientAlt: own, Sender: own, IsFromMe: true}
	if !isSelfChat(source, own, types.EmptyJID) {
		t.Fatal("self-chat should accept the account's alternate recipient address")
	}
	source.Chat, source.RecipientAlt = other, types.EmptyJID
	if isSelfChat(source, own, lid) {
		t.Fatal("a message sent to another chat must be ignored")
	}
}

func TestSessionStoreReopens(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "private", "session.db")
	container, err := sessionStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err = container.Close(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() == 0 {
		t.Fatal("missing session database", err)
	}
	container, err = sessionStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer container.Close()
	device, err := container.GetFirstDevice(ctx)
	if err != nil || device.ID != nil {
		t.Fatal("expected empty local session", err)
	}
}

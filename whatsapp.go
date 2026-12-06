//go:build whatsapp

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"
)

type whatsappClient struct {
	client *whatsmeow.Client
	store  *sqlstore.Container
}

func sessionStore(ctx context.Context, path string) (*sqlstore.Container, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return nil, errors.New("WhatsApp session requires a private directory (0700)")
	}
	if info, err = os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
			return nil, errors.New("WhatsApp session requires a private regular database file (0600)")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"}
	if runtime.GOOS == "windows" {
		uri.Path = "/" + uri.Path
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	container := sqlstore.NewWithDB(db, "sqlite3", nil)
	if err := container.Upgrade(ctx); err != nil {
		_ = container.Close()
		return nil, err
	}
	return container, nil
}

func openWhatsApp(ctx context.Context, c WhatsAppConfig, pair bool, status func() string) (messenger, error) {
	container, err := sessionStore(ctx, c.SessionDB)
	if err != nil {
		return nil, err
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		_ = container.Close()
		return nil, err
	}
	wa := &whatsappClient{whatsmeow.NewClient(device, nil), container}
	if pair {
		defer wa.close()
		if device.ID != nil {
			return nil, errors.New("WhatsApp session is already paired")
		}
		return nil, wa.pair(ctx)
	}
	if device.ID == nil {
		wa.close()
		return nil, errors.New("WhatsApp session needs -pair-whatsapp")
	}
	started := time.Now().Truncate(time.Second)
	diagnostics := os.Getenv("PERSONALSOLAR_WHATSAPP_DIAGNOSTICS") == "1"
	commands := make(chan types.JID, 1)
	wa.client.AddEventHandler(func(raw any) {
		switch event := raw.(type) {
		case *events.Connected:
			log.Print("WhatsApp connected")
		case *events.LoggedOut:
			log.Print("WhatsApp session logged out; pair again from a private terminal")
		case *events.UndecryptableMessage:
			if diagnostics {
				log.Printf("WhatsApp delivery could not be decrypted (from own account: %t)", event.Info.IsFromMe)
			}
		case *events.Message:
			command := event.Message.GetConversation()
			if command == "" {
				command = event.Message.GetExtendedTextMessage().GetText()
			}
			matches := strings.EqualFold(strings.TrimSpace(command), "!solar")
			self := isSelfChat(event.Info.MessageSource, device.GetJID(), device.GetLID())
			fresh := !event.Info.Timestamp.Before(started)
			if diagnostics && (matches || event.Info.IsFromMe) {
				log.Printf("WhatsApp delivery received (command: %t, from own account: %t, verified self-chat: %t, fresh: %t)", matches, event.Info.IsFromMe, self, fresh)
			}
			if matches {
				if !self || !fresh {
					return
				}
				log.Print("WhatsApp self-chat status requested")
				select {
				case commands <- event.Info.Chat.ToNonAD():
				default:
				}
			}
		}
	})
	wa.client.InitialAutoReconnect = true
	if err := wa.client.ConnectContext(ctx); err != nil {
		wa.close()
		return nil, errors.New("WhatsApp initial connection failed")
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case chat := <-commands:
				attempt, cancel := context.WithTimeout(ctx, 30*time.Second)
				if err := wa.sendTo(attempt, chat, status()); err != nil && ctx.Err() == nil {
					log.Print("WhatsApp status reply failed")
				}
				cancel()
			}
		}
	}()
	return wa, nil
}

func isSelfChat(source types.MessageSource, ownJID, ownLID types.JID) bool {
	own := func(jid types.JID) bool {
		jid = jid.ToNonAD()
		return !jid.IsEmpty() && (jid == ownJID.ToNonAD() || jid == ownLID.ToNonAD())
	}
	return source.IsFromMe && !source.IsGroup &&
		(own(source.Chat) || own(source.RecipientAlt)) &&
		(own(source.Sender) || own(source.SenderAlt))
}

func (wa *whatsappClient) pair(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	ch, err := wa.client.GetQRChannel(ctx)
	if err != nil {
		return err
	}
	if err := wa.client.ConnectContext(ctx); err != nil {
		return err
	}
	for item := range ch {
		switch item.Event {
		case "code":
			qr, err := qrcode.New(item.Code, qrcode.Low)
			if err != nil {
				return errors.New("could not render pairing QR")
			}
			fmt.Println(qr.ToSmallString(false))
		case "success":
			fmt.Println("WhatsApp session saved.")
			return nil
		case "error":
			return errors.New("WhatsApp pairing failed")
		}
	}
	return errors.New("WhatsApp pairing ended before success")
}

func (wa *whatsappClient) send(ctx context.Context, id, text string) error {
	to := wa.client.Store.GetLID().ToNonAD()
	if to.IsEmpty() {
		to = wa.client.Store.GetJID().ToNonAD()
	}
	return wa.sendTo(ctx, to, text, whatsmeow.SendRequestExtra{ID: id})
}

func (wa *whatsappClient) sendTo(ctx context.Context, to types.JID, text string, extra ...whatsmeow.SendRequestExtra) error {
	if !wa.client.IsLoggedIn() {
		return errors.New("WhatsApp disconnected")
	}
	if to.IsEmpty() {
		return errors.New("WhatsApp self-chat address unavailable")
	}
	response, err := wa.client.SendMessage(ctx, to, &waE2E.Message{Conversation: proto.String(text)}, extra...)
	if os.Getenv("PERSONALSOLAR_WHATSAPP_DIAGNOSTICS") == "1" {
		log.Printf("WhatsApp send finished (accepted: %t, deadline exceeded: %t, timings: %+v)", err == nil, errors.Is(err, context.DeadlineExceeded), response.DebugTimings)
	}
	return err
}

func (wa *whatsappClient) close() {
	wa.client.Disconnect()
	_ = wa.store.Close()
}

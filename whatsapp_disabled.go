//go:build !whatsapp

package main

import (
	"context"
	"errors"
)

func openWhatsApp(context.Context, WhatsAppConfig, bool, func() string) (messenger, error) {
	return nil, errors.New("binary was built without the whatsapp tag")
}

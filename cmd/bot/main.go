package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"telegram-assistant/internal/bot"
	"telegram-assistant/internal/config"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}

	log.Printf("Đang khởi động telegram-assistant Go (provider=%s)...", cfg.AIProvider)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	b := bot.New(cfg)
	if err := b.Run(ctx); err != nil {
		log.Fatal(err)
	}
}

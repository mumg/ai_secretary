package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mumg/ai_secretary/backend/internal/config"
	"github.com/mumg/ai_secretary/backend/internal/selfdiag"
	"github.com/mumg/ai_secretary/backend/internal/server"
)

func runLocalDiagnostics(version string, stdio bool) error {
	cfg, err := config.Load()
	if err != nil {
		return errors.New("diagnostic configuration unavailable")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return errors.New("diagnostic database configuration unavailable")
	}
	poolConfig.ConnConfig.ConnectTimeout = 3 * time.Second
	poolConfig.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return errors.New("diagnostic database configuration unavailable")
	}
	defer pool.Close()
	s := server.New(pool, cfg, version)
	defer s.CloseSystemDiagnostics()
	return localDiagnosticProtocol(ctx, os.Stdin, os.Stdout, stdio, func(key string, args selfdiag.Request) selfdiag.Reply { return s.DiagnoseLocal(ctx, key, args) })
}
func localDiagnosticProtocol(ctx context.Context, input io.Reader, output io.Writer, stdio bool, execute func(string, selfdiag.Request) selfdiag.Reply) error {
	encoder := json.NewEncoder(output)
	if stdio {
		scanner := bufio.NewScanner(input)
		scanner.Buffer(make([]byte, 4096), 8193)
		sequence := 0
		for scanner.Scan() {
			sequence++
			args, err := selfdiag.Parse(scanner.Bytes())
			if err != nil {
				if err := encoder.Encode(selfdiag.Reply{Version: 1, Status: "invalid_request", Reason: "invalid_arguments"}); err != nil {
					return err
				}
				continue
			}
			if err := encoder.Encode(execute(strconv.Itoa(sequence), args)); err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
		}
		return scanner.Err()
	}
	reply := execute("snapshot", selfdiag.Request{Action: "snapshot"})
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for reply.State == "queued" || reply.State == "running" {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			reply = execute("", selfdiag.Request{Action: "poll", JobID: reply.JobID})
		}
	}
	return encoder.Encode(reply)
}

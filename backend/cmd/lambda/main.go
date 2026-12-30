// Command lambda runs the same Utsushi API as cmd/api, on AWS Lambda behind a
// function URL. See docs/DEPLOY_AWS.md.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"

	"github.com/Ash-0002/utsushi/backend/internal/background"
	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/lambdahttp"
	"github.com/Ash-0002/utsushi/backend/internal/router"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fatal(err)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// Lambda allows ten seconds to start.
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	database, err := db.Connect(ctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		fatal(fmt.Errorf("database: %w", err))
	}

	lambda.Start(lambdahttp.Wrap(router.New(cfg, database, log), background.Wait))
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
	os.Exit(1)
}

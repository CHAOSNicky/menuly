// Command uptime is the 5-minute uptime check Lambda function (D-92 item 2,
// kept by D-95; doc 09 §5.5). arm64, provided.al2023, outside any VPC.
package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/chaosnicky/menuly/infra/ops/internal/uptime"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("function", "uptime"))
	lambda.Start(func(ctx context.Context, _ json.RawMessage) error {
		if err := run(ctx); err != nil {
			slog.Error("run failed", "error", err)
			return err
		}
		return nil
	})
}

func run(ctx context.Context) error {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return err
	}
	c := &uptime.Checker{Cfg: uptime.Config{
		TargetsParam:    must("TARGETS_PARAM"),
		MetricNamespace: must("METRIC_NAMESPACE"),
		ApexHost:        must("APEX_HOST"),
		EnvDomain:       must("ENV_DOMAIN"),
		UserAgent:       must("USER_AGENT"),
		RetryDelay:      10 * time.Second,
		Scheme:          "https",
	}, Client: uptime.NewClient()}
	return uptime.Run(ctx, c, ssm.NewFromConfig(cfg), cloudwatch.NewFromConfig(cfg))
}

func must(name string) string {
	v := os.Getenv(name)
	if v == "" {
		panic("missing environment variable " + name)
	}
	return v
}

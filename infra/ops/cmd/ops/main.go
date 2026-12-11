// Command ops is the single binary of the Menuly operations functions
// (infra/modules/environment/lambda.tf). MENULY_FUNCTION selects the handler:
//
//	origincert  origin certificate renewal (design §2.3)
//	logexport   daily CloudWatch Logs export to S3 (doc 09 §5.2)
//	runwatch    replacement run-record age metric (design §3.8.4)
//	uptime      5-minute uptime check (D-92, doc 09 §5.5)
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/chaosnicky/menuly/infra/ops/internal/logexport"
	"github.com/chaosnicky/menuly/infra/ops/internal/origincert"
	"github.com/chaosnicky/menuly/infra/ops/internal/runwatch"
	"github.com/chaosnicky/menuly/infra/ops/internal/uptime"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With(
		"function", os.Getenv("MENULY_FUNCTION"), "env", os.Getenv("MENULY_ENV")))
	lambda.Start(func(ctx context.Context, _ json.RawMessage) error {
		if err := handle(ctx, os.Getenv("MENULY_FUNCTION")); err != nil {
			slog.Error("run failed", "error", err)
			return err
		}
		return nil
	})
}

func handle(ctx context.Context, fn string) error {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return err
	}
	switch fn {
	case "runwatch":
		return runwatch.Run(ctx, runwatch.Config{
			RunRecordParam:  must("RUN_RECORD_PARAM"),
			MetricNamespace: must("METRIC_NAMESPACE"),
		}, ssm.NewFromConfig(cfg), cloudwatch.NewFromConfig(cfg), time.Now())
	case "uptime":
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
	case "logexport":
		zone, err := time.LoadLocation(must("DAY_ZONE"))
		if err != nil {
			return err
		}
		var groups []string
		if err := json.Unmarshal([]byte(must("LOG_GROUPS")), &groups); err != nil {
			return fmt.Errorf("LOG_GROUPS: %w", err)
		}
		return logexport.Run(ctx, logexport.Config{
			LogGroups: groups, Bucket: must("BUCKET"), Prefix: must("PREFIX"), Zone: zone, Poll: 5 * time.Second,
		}, cloudwatchlogs.NewFromConfig(cfg), time.Now())
	case "origincert":
		days, err := strconv.Atoi(must("RENEW_BEFORE_DAYS"))
		if err != nil {
			return fmt.Errorf("RENEW_BEFORE_DAYS: %w", err)
		}
		return origincert.Run(ctx, origincert.Config{
			SecretID: must("SECRET_ID"), OriginHost: must("ORIGIN_HOST"), RenewBeforeDays: days,
		}, secretsmanager.NewFromConfig(cfg), origincert.ACME{
			DirectoryURL: must("ACME_DIRECTORY_URL"), HostedZoneID: must("HOSTED_ZONE_ID"),
		}, time.Now())
	default:
		return fmt.Errorf("unknown MENULY_FUNCTION %q", fn)
	}
}

func must(name string) string {
	v := os.Getenv(name)
	if v == "" {
		panic("missing environment variable " + name)
	}
	return v
}

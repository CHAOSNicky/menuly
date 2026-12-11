// Package logexport exports the previous IST day of every log group to the
// environment's logs bucket (D-91 item 8; doc 09 §5.2): 30 days stay in
// CloudWatch Logs, the S3 copy is kept 180 days. CloudWatch Logs runs one
// export task per account at a time, so the groups are exported one after
// another and the function waits for each.
package logexport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

// Client is the part of the CloudWatch Logs client the function uses.
type Client interface {
	CreateExportTask(ctx context.Context, in *cloudwatchlogs.CreateExportTaskInput, opts ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.CreateExportTaskOutput, error)
	DescribeExportTasks(ctx context.Context, in *cloudwatchlogs.DescribeExportTasksInput, opts ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DescribeExportTasksOutput, error)
}

// Config comes from the function's environment.
type Config struct {
	LogGroups []string
	Bucket    string
	Prefix    string // cloudwatch
	Zone      *time.Location
	Poll      time.Duration
}

// Day returns the previous calendar day in zone, as [from, to) and its date.
func Day(now time.Time, zone *time.Location) (from, to time.Time, date string) {
	local := now.In(zone)
	to = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone)
	from = to.AddDate(0, 0, -1)
	return from, to, from.Format("2006-01-02")
}

// DestinationPrefix is cloudwatch/<log group without its leading slash>/<date>.
func DestinationPrefix(prefix, group, date string) string {
	return prefix + "/" + strings.TrimPrefix(group, "/") + "/" + date
}

// Run exports every group and returns an error naming each group that
// failed, so the asynchronous invocation's failure destination emails it.
func Run(ctx context.Context, cfg Config, c Client, now time.Time) error {
	from, to, date := Day(now, cfg.Zone)
	var failed []string
	for _, g := range cfg.LogGroups {
		if err := exportOne(ctx, cfg, c, g, from, to, date); err != nil {
			slog.Error("log export failed", "log_group", g, "date", date, "error", err)
			failed = append(failed, g)
			continue
		}
		slog.Info("log export completed", "log_group", g, "date", date)
	}
	if len(failed) > 0 {
		return fmt.Errorf("log export for %s failed for: %s", date, strings.Join(failed, ", "))
	}
	return nil
}

func exportOne(ctx context.Context, cfg Config, c Client, group string, from, to time.Time, date string) error {
	in := &cloudwatchlogs.CreateExportTaskInput{
		TaskName:          aws.String(fmt.Sprintf("menuly-%s-%s", strings.ReplaceAll(strings.Trim(group, "/"), "/", "-"), date)),
		LogGroupName:      aws.String(group),
		From:              aws.Int64(from.UnixMilli()),
		To:                aws.Int64(to.UnixMilli() - 1),
		Destination:       aws.String(cfg.Bucket),
		DestinationPrefix: aws.String(DestinationPrefix(cfg.Prefix, group, date)),
	}
	var taskID string
	for {
		out, err := c.CreateExportTask(ctx, in)
		var busy *types.LimitExceededException
		if errors.As(err, &busy) { // another export (the other environment) is running
			if err := wait(ctx, cfg.Poll); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		taskID = aws.ToString(out.TaskId)
		break
	}
	for {
		if err := wait(ctx, cfg.Poll); err != nil {
			return fmt.Errorf("task %s: %w", taskID, err)
		}
		out, err := c.DescribeExportTasks(ctx, &cloudwatchlogs.DescribeExportTasksInput{TaskId: aws.String(taskID)})
		if err != nil {
			return err
		}
		if len(out.ExportTasks) == 0 || out.ExportTasks[0].Status == nil {
			continue
		}
		switch out.ExportTasks[0].Status.Code {
		case types.ExportTaskStatusCodeCompleted:
			return nil
		case types.ExportTaskStatusCodeCancelled, types.ExportTaskStatusCodeFailed:
			return fmt.Errorf("task %s ended %s: %s", taskID, out.ExportTasks[0].Status.Code, aws.ToString(out.ExportTasks[0].Status.Message))
		}
	}
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

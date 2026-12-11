package logexport

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

func TestDay(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	// 2026-12-11 02:00 IST = 2026-12-10 20:30 UTC
	from, to, date := Day(time.Date(2026, 12, 10, 20, 30, 0, 0, time.UTC), ist)
	if date != "2026-12-10" {
		t.Fatalf("date %s", date)
	}
	if !from.Equal(time.Date(2026, 12, 9, 18, 30, 0, 0, time.UTC)) || !to.Equal(time.Date(2026, 12, 10, 18, 30, 0, 0, time.UTC)) {
		t.Fatalf("range %s - %s", from.UTC(), to.UTC())
	}
}

func TestDestinationPrefix(t *testing.T) {
	if got := DestinationPrefix("cloudwatch", "/menuly/staging/api", "2026-12-10"); got != "cloudwatch/menuly/staging/api/2026-12-10" {
		t.Fatal(got)
	}
}

type fakeLogs struct {
	busy    int
	created []string
	status  types.ExportTaskStatusCode
}

func (f *fakeLogs) CreateExportTask(_ context.Context, in *cloudwatchlogs.CreateExportTaskInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.CreateExportTaskOutput, error) {
	if f.busy > 0 {
		f.busy--
		return nil, &types.LimitExceededException{Message: aws.String("one at a time")}
	}
	f.created = append(f.created, aws.ToString(in.LogGroupName))
	return &cloudwatchlogs.CreateExportTaskOutput{TaskId: aws.String("t")}, nil
}

func (f *fakeLogs) DescribeExportTasks(context.Context, *cloudwatchlogs.DescribeExportTasksInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DescribeExportTasksOutput, error) {
	return &cloudwatchlogs.DescribeExportTasksOutput{ExportTasks: []types.ExportTask{{Status: &types.ExportTaskStatus{Code: f.status}}}}, nil
}

func TestRun(t *testing.T) {
	cfg := Config{LogGroups: []string{"/menuly/staging/api", "/menuly/staging/worker"}, Bucket: "b", Prefix: "cloudwatch", Zone: time.UTC, Poll: time.Millisecond}
	f := &fakeLogs{busy: 2, status: types.ExportTaskStatusCodeCompleted}
	if err := Run(context.Background(), cfg, f, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 2 {
		t.Fatalf("created %v", f.created)
	}
	f = &fakeLogs{status: types.ExportTaskStatusCodeFailed}
	if err := Run(context.Background(), cfg, f, time.Now()); err == nil {
		t.Fatal("failed export not reported")
	}
}

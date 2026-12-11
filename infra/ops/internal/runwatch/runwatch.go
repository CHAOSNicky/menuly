// Package runwatch publishes the age of the planned-replacement run record
// (/menuly/<env>/replacement/run) as ReplacementRunAgeMinutes, 0 when no run
// is in progress. Alarm 11 (doc 09 §7.2, design §3.8.4) fires above 60 min,
// so an interrupted replace-instance workflow always alerts.
package runwatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	cwtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"

	"github.com/chaosnicky/menuly/infra/ops/internal/metrics"
)

// MetricName is the alarm's metric (infra/modules/runtime/alarms.tf).
const MetricName = "ReplacementRunAgeMinutes"

// RunRecord is the part of the run record this function reads. The
// replace-instance workflow writes started_at once, at step 0.
type RunRecord struct {
	RunID     string    `json:"run_id"`
	Phase     string    `json:"phase"`
	StartedAt time.Time `json:"started_at"`
}

// ParamGetter is the part of the SSM client the function uses.
type ParamGetter interface {
	GetParameter(ctx context.Context, in *ssm.GetParameterInput, opts ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

// Config comes from the function's environment.
type Config struct {
	RunRecordParam  string
	MetricNamespace string
}

// AgeMinutes returns the run's age. A record without a valid started_at
// (hand-written or corrupt) falls back to the parameter's last change, so
// it still ages and alerts.
func AgeMinutes(now time.Time, value string, lastModified time.Time) float64 {
	var r RunRecord
	start := lastModified
	if err := json.Unmarshal([]byte(value), &r); err == nil && !r.StartedAt.IsZero() && !r.StartedAt.After(now) {
		start = r.StartedAt
	}
	age := now.Sub(start).Minutes()
	if age < 0 {
		return 0
	}
	return age
}

// Run reads the record and publishes its age.
func Run(ctx context.Context, cfg Config, p ParamGetter, m metrics.Putter, now time.Time) error {
	age := 0.0
	out, err := p.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(cfg.RunRecordParam)})
	var notFound *ssmtypes.ParameterNotFound
	switch {
	case errors.As(err, &notFound):
	case err != nil:
		return fmt.Errorf("read run record: %w", err)
	default:
		age = AgeMinutes(now, aws.ToString(out.Parameter.Value), aws.ToTime(out.Parameter.LastModifiedDate))
		slog.Info("replacement run in progress", "age_minutes", age)
	}
	return metrics.Put(ctx, m, cfg.MetricNamespace, MetricName, age, cwtypes.StandardUnitNone, now)
}

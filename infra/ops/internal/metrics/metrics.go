// Package metrics publishes the operations functions' custom metrics. Each
// metric is one series in the Menuly/<env> namespace without dimensions
// (V1 inputs §2d), so it costs one custom metric per environment.
package metrics

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
)

// Putter is the part of the CloudWatch client the functions use.
type Putter interface {
	PutMetricData(ctx context.Context, in *cloudwatch.PutMetricDataInput, opts ...func(*cloudwatch.Options)) (*cloudwatch.PutMetricDataOutput, error)
}

// Put publishes one value of one metric.
func Put(ctx context.Context, c Putter, namespace, name string, value float64, unit types.StandardUnit, at time.Time) error {
	_, err := c.PutMetricData(ctx, &cloudwatch.PutMetricDataInput{
		Namespace: aws.String(namespace),
		MetricData: []types.MetricDatum{{
			MetricName: aws.String(name),
			Value:      aws.Float64(value),
			Unit:       unit,
			Timestamp:  aws.Time(at),
		}},
	})
	return err
}

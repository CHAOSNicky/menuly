package notify

import (
	"context"
	"errors"
	"fmt"
	"net/mail"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
	"github.com/aws/smithy-go"
)

// sesClient is the part of the SES v2 client SES uses; tests replace it.
type sesClient interface {
	SendEmail(ctx context.Context, in *sesv2.SendEmailInput, opts ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error)
}

// SES sends through Amazon SES v2 with the default credential chain (the
// instance role, which holds ses:SendEmail; doc 10).
type SES struct {
	client sesClient
	from   string
}

// NewSES returns an SES sender in region. It loads the AWS configuration but
// calls no AWS API; credentials are resolved at the first send.
func NewSES(ctx context.Context, region, from string) (*SES, error) {
	if region == "" {
		return nil, errors.New("notify: AWS_REGION is not set (needed by the ses transport)")
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return nil, fmt.Errorf("notify: from address: %w", err)
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("notify: aws config: %w", err)
	}
	return &SES{client: sesv2.NewFromConfig(cfg), from: from}, nil
}

// Send delivers m as a simple text email and returns the SES message ID. An
// error names the SES error code only: the message may hold the address.
func (s *SES) Send(ctx context.Context, m Message) (string, error) {
	to, err := m.check()
	if err != nil {
		return "", err
	}
	utf8 := aws.String("UTF-8")
	out, err := s.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(s.from),
		Destination:      &types.Destination{ToAddresses: []string{to}},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject: &types.Content{Data: aws.String(m.Subject), Charset: utf8},
			Body:    &types.Body{Text: &types.Content{Data: aws.String(m.Text), Charset: utf8}},
		}},
	})
	if err != nil {
		var ae smithy.APIError
		if errors.As(err, &ae) {
			return "", fmt.Errorf("notify: ses: %s", ae.ErrorCode())
		}
		// Transport and credential errors name no recipient.
		return "", fmt.Errorf("notify: ses: %w", err)
	}
	return aws.ToString(out.MessageId), nil
}

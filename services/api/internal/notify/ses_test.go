package notify

import (
	"context"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/smithy-go"
)

type fakeSESClient struct {
	in  *sesv2.SendEmailInput
	err error
}

func (f *fakeSESClient) SendEmail(_ context.Context, in *sesv2.SendEmailInput, _ ...func(*sesv2.Options)) (*sesv2.SendEmailOutput, error) {
	f.in = in
	if f.err != nil {
		return nil, f.err
	}
	return &sesv2.SendEmailOutput{MessageId: aws.String("0100-CHANGE-ME")}, nil
}

// NewSES builds a client from the default credential chain without calling
// AWS; no test sends through SES.
func TestNewSESMakesNoCall(t *testing.T) {
	s, err := NewSES(context.Background(), "ap-south-1", "Menuly <noreply@menuly.co.in>")
	if err != nil || s == nil {
		t.Fatalf("NewSES: %v", err)
	}
	if _, err := NewSES(context.Background(), "", "Menuly <noreply@menuly.co.in>"); err == nil {
		t.Error("an empty region was accepted")
	}
	if _, err := NewSES(context.Background(), "ap-south-1", "not an address"); err == nil {
		t.Error("a bad from was accepted")
	}
}

func TestSESSendsPlainText(t *testing.T) {
	f := &fakeSESClient{}
	s := &SES{client: f, from: "Menuly <noreply@menuly.co.in>"}
	id, err := s.Send(context.Background(), Message{To: "owner@example.test", Subject: "Reset", Text: "Body ಕನ್ನಡ"})
	if err != nil || id != "0100-CHANGE-ME" {
		t.Fatalf("Send: %q %v", id, err)
	}
	in := f.in
	if aws.ToString(in.FromEmailAddress) != "Menuly <noreply@menuly.co.in>" ||
		len(in.Destination.ToAddresses) != 1 || in.Destination.ToAddresses[0] != "owner@example.test" ||
		len(in.Destination.CcAddresses)+len(in.Destination.BccAddresses) != 0 {
		t.Fatalf("addresses: %+v", in)
	}
	simple := in.Content.Simple
	if aws.ToString(simple.Subject.Data) != "Reset" || aws.ToString(simple.Subject.Charset) != "UTF-8" ||
		aws.ToString(simple.Body.Text.Data) != "Body ಕನ್ನಡ" || simple.Body.Html != nil {
		t.Fatalf("content: %+v", simple)
	}
}

func TestSESErrorHoldsCodeOnly(t *testing.T) {
	f := &fakeSESClient{err: &smithy.GenericAPIError{Code: "MessageRejected", Message: "Email address is not verified: owner@example.test"}}
	s := &SES{client: f, from: "Menuly <noreply@menuly.co.in>"}
	_, err := s.Send(context.Background(), Message{To: "owner@example.test", Subject: "x", Text: "x"})
	if err == nil || !strings.Contains(err.Error(), "MessageRejected") || strings.Contains(err.Error(), "example.test") {
		t.Fatalf("err = %v", err)
	}
	if _, err := s.Send(context.Background(), Message{To: "a@example.test\nb@example.test", Subject: "x", Text: "x"}); err == nil {
		t.Fatal("a header injection was sent")
	}
}

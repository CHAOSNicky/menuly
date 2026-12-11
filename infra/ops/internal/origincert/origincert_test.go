package origincert

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	smtypes "github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
)

func TestNeedsRenewal(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if !NeedsRenewal(now, "", 30) || !NeedsRenewal(now, "garbage", 30) {
		t.Fatal("missing or bad tag must renew")
	}
	if !NeedsRenewal(now, now.Add(29*24*time.Hour).Format(time.RFC3339), 30) {
		t.Fatal("29 days left must renew")
	}
	if NeedsRenewal(now, now.Add(31*24*time.Hour).Format(time.RFC3339), 30) {
		t.Fatal("31 days left must not renew")
	}
}

type fakeSM struct {
	notAfter string
	put      string
	tagged   string
}

func (f *fakeSM) DescribeSecret(context.Context, *secretsmanager.DescribeSecretInput, ...func(*secretsmanager.Options)) (*secretsmanager.DescribeSecretOutput, error) {
	out := &secretsmanager.DescribeSecretOutput{}
	if f.notAfter != "" {
		out.Tags = []smtypes.Tag{{Key: aws.String(NotAfterTag), Value: aws.String(f.notAfter)}}
	}
	return out, nil
}

func (f *fakeSM) PutSecretValue(_ context.Context, in *secretsmanager.PutSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error) {
	f.put = aws.ToString(in.SecretString)
	return &secretsmanager.PutSecretValueOutput{}, nil
}

func (f *fakeSM) TagResource(_ context.Context, in *secretsmanager.TagResourceInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.TagResourceOutput, error) {
	f.tagged = aws.ToString(in.Tags[0].Value)
	return &secretsmanager.TagResourceOutput{}, nil
}

// selfSigned issues a certificate for host with key, as the ACME server would.
type selfSigned struct{ host string }

func (s selfSigned) Obtain(_ context.Context, host string, key crypto.Signer) ([]byte, error) {
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: s.host},
		DNSNames:     []string{s.host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Date(2027, 3, 11, 0, 0, 0, 0, time.UTC),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

func TestRunRenewsAndTags(t *testing.T) {
	cfg := Config{SecretID: "s", OriginHost: "origin.staging.menuly.co.in", RenewBeforeDays: 30}
	sm := &fakeSM{}
	if err := Run(context.Background(), cfg, sm, selfSigned{host: cfg.OriginHost}, time.Now()); err != nil {
		t.Fatal(err)
	}
	var s Secret
	if err := json.Unmarshal([]byte(sm.put), &s); err != nil || s.CertificateChain == "" || s.PrivateKey == "" {
		t.Fatalf("secret not written: %v", err)
	}
	if sm.tagged != "2027-03-11T00:00:00Z" {
		t.Fatalf("tag %q", sm.tagged)
	}
}

func TestRunRejectsWrongHost(t *testing.T) {
	cfg := Config{SecretID: "s", OriginHost: "origin.staging.menuly.co.in", RenewBeforeDays: 30}
	sm := &fakeSM{}
	if err := Run(context.Background(), cfg, sm, selfSigned{host: "evil.example"}, time.Now()); err == nil || sm.put != "" {
		t.Fatal("certificate for another host was stored")
	}
}

func TestRunSkipsValid(t *testing.T) {
	cfg := Config{SecretID: "s", OriginHost: "origin.staging.menuly.co.in", RenewBeforeDays: 30}
	sm := &fakeSM{notAfter: time.Now().Add(60 * 24 * time.Hour).Format(time.RFC3339)}
	if err := Run(context.Background(), cfg, sm, nil, time.Now()); err != nil || sm.put != "" {
		t.Fatalf("renewed a valid certificate: %v", err)
	}
}

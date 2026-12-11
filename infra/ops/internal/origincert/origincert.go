// Package origincert renews the origin TLS certificate (D-24b, D-24c; design
// §2.3). It runs daily. The function can describe and write the secret but
// not read it: the certificate's expiry is kept in the secret's tag
// menuly:not-after, written with every new version. It renews by ACME DNS-01
// through Route 53 (TXT _acme-challenge.<origin host> only) when the tag is
// missing or fewer than RENEW_BEFORE_DAYS remain, with a new ECDSA P-256 key
// each time. The private key exists only in memory and in Secrets Manager.
package origincert

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	smtypes "github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
)

// NotAfterTag holds the current certificate's expiry (RFC 3339).
const NotAfterTag = "menuly:not-after"

// SecretClient is the part of the Secrets Manager client the function uses.
type SecretClient interface {
	DescribeSecret(ctx context.Context, in *secretsmanager.DescribeSecretInput, opts ...func(*secretsmanager.Options)) (*secretsmanager.DescribeSecretOutput, error)
	PutSecretValue(ctx context.Context, in *secretsmanager.PutSecretValueInput, opts ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error)
	TagResource(ctx context.Context, in *secretsmanager.TagResourceInput, opts ...func(*secretsmanager.Options)) (*secretsmanager.TagResourceOutput, error)
}

// Issuer obtains a certificate chain (PEM) for host with key.
type Issuer interface {
	Obtain(ctx context.Context, host string, key crypto.Signer) (chainPEM []byte, err error)
}

// Config comes from the function's environment.
type Config struct {
	SecretID        string
	OriginHost      string
	RenewBeforeDays int
}

// Secret is the stored value (design §2.3 item 1).
type Secret struct {
	CertificateChain string `json:"certificate_chain"`
	PrivateKey       string `json:"private_key"`
}

// NeedsRenewal decides from the tag value.
func NeedsRenewal(now time.Time, notAfter string, renewBeforeDays int) bool {
	t, err := time.Parse(time.RFC3339, notAfter)
	if err != nil {
		return true
	}
	return t.Sub(now) < time.Duration(renewBeforeDays)*24*time.Hour
}

// Run renews when needed.
func Run(ctx context.Context, cfg Config, sm SecretClient, iss Issuer, now time.Time) error {
	desc, err := sm.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: aws.String(cfg.SecretID)})
	if err != nil {
		return fmt.Errorf("describe secret: %w", err)
	}
	current := ""
	for _, t := range desc.Tags {
		if aws.ToString(t.Key) == NotAfterTag {
			current = aws.ToString(t.Value)
		}
	}
	if !NeedsRenewal(now, current, cfg.RenewBeforeDays) {
		slog.Info("origin certificate valid, no renewal", "not_after", current)
		return nil
	}
	slog.Info("renewing origin certificate", "host", cfg.OriginHost, "previous_not_after", current)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	chain, err := iss.Obtain(ctx, cfg.OriginHost, key)
	if err != nil {
		return fmt.Errorf("obtain certificate: %w", err)
	}
	leaf, err := Leaf(chain, cfg.OriginHost, &key.PublicKey)
	if err != nil {
		return err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	value, err := json.Marshal(Secret{
		CertificateChain: string(chain),
		PrivateKey:       string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})),
	})
	if err != nil {
		return err
	}
	if _, err := sm.PutSecretValue(ctx, &secretsmanager.PutSecretValueInput{
		SecretId:     aws.String(cfg.SecretID),
		SecretString: aws.String(string(value)),
	}); err != nil {
		return fmt.Errorf("write secret: %w", err)
	}
	notAfter := leaf.NotAfter.UTC().Format(time.RFC3339)
	if _, err := sm.TagResource(ctx, &secretsmanager.TagResourceInput{
		SecretId: aws.String(cfg.SecretID),
		Tags:     []smtypes.Tag{{Key: aws.String(NotAfterTag), Value: aws.String(notAfter)}},
	}); err != nil {
		// The new version is live; a missing tag only causes an early renewal.
		return fmt.Errorf("tag secret (certificate written, not_after %s): %w", notAfter, err)
	}
	slog.Info("origin certificate renewed", "not_after", notAfter)
	return nil
}

// Leaf parses the first certificate of the chain and checks that it is for
// host and matches the key, so a wrong certificate is never stored.
func Leaf(chain []byte, host string, pub *ecdsa.PublicKey) (*x509.Certificate, error) {
	block, _ := pem.Decode(chain)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("certificate chain has no PEM certificate")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	if err := leaf.VerifyHostname(host); err != nil {
		return nil, err
	}
	lp, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || !lp.Equal(pub) {
		return nil, errors.New("certificate does not match the generated key")
	}
	return leaf, nil
}

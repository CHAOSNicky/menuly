package origincert

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"time"

	"github.com/go-acme/lego/v4/certcrypto"
	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/providers/dns/route53"
	"github.com/go-acme/lego/v4/registration"
)

// ACME issues through an ACME directory (Let's Encrypt) with DNS-01 on
// Route 53. A new ACME account is registered for each renewal (no account
// key to store); renewals are about every 60 days per environment.
type ACME struct {
	DirectoryURL string
	HostedZoneID string
}

type acmeUser struct {
	key crypto.PrivateKey
	reg *registration.Resource
}

func (u *acmeUser) GetEmail() string                        { return "" }
func (u *acmeUser) GetRegistration() *registration.Resource { return u.reg }
func (u *acmeUser) GetPrivateKey() crypto.PrivateKey        { return u.key }

// Obtain implements Issuer.
func (a ACME) Obtain(_ context.Context, host string, key crypto.Signer) ([]byte, error) {
	accountKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	user := &acmeUser{key: accountKey}
	cfg := lego.NewConfig(user)
	cfg.CADirURL = a.DirectoryURL
	cfg.Certificate.KeyType = certcrypto.EC256
	client, err := lego.NewClient(cfg)
	if err != nil {
		return nil, err
	}

	dnsCfg := route53.NewDefaultConfig()
	dnsCfg.HostedZoneID = a.HostedZoneID
	dnsCfg.Region = "us-east-1" // Route 53 is a global service
	dnsCfg.PropagationTimeout = 5 * time.Minute
	dnsCfg.PollingInterval = 10 * time.Second
	provider, err := route53.NewDNSProviderConfig(dnsCfg)
	if err != nil {
		return nil, err
	}
	if err := client.Challenge.SetDNS01Provider(provider); err != nil {
		return nil, err
	}

	reg, err := client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
	if err != nil {
		return nil, err
	}
	user.reg = reg

	res, err := client.Certificate.Obtain(certificate.ObtainRequest{
		Domains:    []string{host},
		Bundle:     true,
		PrivateKey: key,
	})
	if err != nil {
		return nil, err
	}
	return res.Certificate, nil
}

package bus

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"

	"github.com/twmb/franz-go/pkg/sasl"
	"github.com/twmb/franz-go/pkg/sasl/plain"
	"github.com/twmb/franz-go/pkg/sasl/scram"
)

// KafkaSecurity is the transport and authentication half of the Kafka
// settings, as read from the environment.
type KafkaSecurity struct {
	TLS bool
	// CAFile verifies the brokers; empty uses the system roots.
	CAFile string
	// CertFile and KeyFile present a client certificate (mutual TLS).
	CertFile   string
	KeyFile    string
	ServerName string

	// SASLMechanism: "" (none), "plain", "scram-sha-256" or "scram-sha-512".
	SASLMechanism string
	Username      string
	Password      string
}

// Build returns the TLS config and SASL mechanism, or nil for each that is off.
func (s KafkaSecurity) Build() (*tls.Config, sasl.Mechanism, error) {
	var tlsConfig *tls.Config
	if s.TLS {
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: s.ServerName}
		if s.CAFile != "" {
			pem, err := os.ReadFile(s.CAFile)
			if err != nil {
				return nil, nil, fmt.Errorf("bus: kafka CA file: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return nil, nil, fmt.Errorf("bus: kafka CA file %s holds no PEM certificate", s.CAFile)
			}
			tlsConfig.RootCAs = pool
		}
		if (s.CertFile == "") != (s.KeyFile == "") {
			return nil, nil, errors.New("bus: kafka client certificate needs both a cert and a key file")
		}
		if s.CertFile != "" {
			cert, err := tls.LoadX509KeyPair(s.CertFile, s.KeyFile)
			if err != nil {
				return nil, nil, fmt.Errorf("bus: kafka client certificate: %w", err)
			}
			tlsConfig.Certificates = []tls.Certificate{cert}
		}
	}
	var mechanism sasl.Mechanism
	switch s.SASLMechanism {
	case "":
	case "plain":
		mechanism = plain.Auth{User: s.Username, Pass: s.Password}.AsMechanism()
	case "scram-sha-256":
		mechanism = scram.Auth{User: s.Username, Pass: s.Password}.AsSha256Mechanism()
	case "scram-sha-512":
		mechanism = scram.Auth{User: s.Username, Pass: s.Password}.AsSha512Mechanism()
	default:
		return nil, nil, fmt.Errorf("bus: kafka SASL mechanism %q is not plain, scram-sha-256 or scram-sha-512", s.SASLMechanism)
	}
	return tlsConfig, mechanism, nil
}

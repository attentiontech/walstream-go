package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/segmentio/kafka-go/sasl"
	"github.com/segmentio/kafka-go/sasl/scram"
)

const (
	SASLMechanismScramSHA256 = "SCRAM-SHA-256"
	SASLMechanismScramSHA512 = "SCRAM-SHA-512"
)

// SASLConfig holds SASL credentials for a Kafka connection. An empty
// mechanism disables SASL.
type SASLConfig struct {
	Mechanism string
	Username  string
	Password  string
}

func (s SASLConfig) String() string {
	return fmt.Sprintf("{Mechanism:%s Username:%s Password:[REDACTED]}", s.Mechanism, s.Username)
}

func (s SASLConfig) GoString() string { return s.String() }

func (s SASLConfig) MarshalJSON() ([]byte, error) {
	type plain SASLConfig
	if s.Password != "" {
		s.Password = "[REDACTED]"
	}
	return json.Marshal(plain(s))
}

func (s *SASLConfig) enabled() bool {
	return s != nil && s.Mechanism != ""
}

func (s *SASLConfig) validate(useTLS bool) error {
	if s == nil {
		return nil
	}
	if s.Mechanism == "" {
		if s.Username != "" || s.Password != "" {
			return errors.New("sasl mechanism is required when sasl credentials are set")
		}
		return nil
	}
	if !useTLS {
		return errors.New("sasl requires UseTLS")
	}
	if s.Username == "" || s.Password == "" {
		return errors.New("sasl username and password are required")
	}
	_, err := s.mechanism()
	return err
}

func (s *SASLConfig) mechanism() (sasl.Mechanism, error) {
	var algo scram.Algorithm
	switch strings.ToUpper(s.Mechanism) {
	case SASLMechanismScramSHA256:
		algo = scram.SHA256
	case SASLMechanismScramSHA512:
		algo = scram.SHA512
	default:
		return nil, fmt.Errorf("unsupported sasl mechanism %q (supported: %s, %s)",
			s.Mechanism, SASLMechanismScramSHA256, SASLMechanismScramSHA512)
	}
	m, err := scram.Mechanism(algo, s.Username, s.Password)
	if err != nil {
		// The library error embeds the raw username and password.
		return nil, errors.New("sasl: username or password is not valid SASLprep")
	}
	return m, nil
}

// saslMechanism returns nil when SASL is disabled. An invalid config yields a
// mechanism that fails the handshake, so an unvalidated config never falls
// back to an unauthenticated connection.
func (c *KafkaConfig) saslMechanism() sasl.Mechanism {
	if !c.SASL.enabled() {
		return nil
	}
	m, err := c.SASL.mechanism()
	if err != nil {
		return failedMechanism{err: err}
	}
	return m
}

type failedMechanism struct{ err error }

func (f failedMechanism) Name() string { return "invalid" }

func (f failedMechanism) Start(context.Context) (sasl.StateMachine, []byte, error) {
	return nil, nil, f.err
}

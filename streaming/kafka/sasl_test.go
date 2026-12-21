package kafka

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKafkaConfig_Validate_SASL(t *testing.T) {
	brokers := []string{"b-1:9096"}
	tests := []struct {
		name    string
		cfg     KafkaConfig
		wantErr string
	}{
		{name: "no sasl", cfg: KafkaConfig{Brokers: brokers}},
		{name: "empty sasl", cfg: KafkaConfig{Brokers: brokers, SASL: &SASLConfig{}}},
		{name: "scram-sha-512", cfg: KafkaConfig{Brokers: brokers, UseTLS: true,
			SASL: &SASLConfig{Mechanism: "SCRAM-SHA-512", Username: "u", Password: "p"}}},
		{name: "scram-sha-256 lowercase", cfg: KafkaConfig{Brokers: brokers, UseTLS: true,
			SASL: &SASLConfig{Mechanism: "scram-sha-256", Username: "u", Password: "p"}}},
		{name: "unsupported mechanism", wantErr: `unsupported sasl mechanism "PLAIN"`,
			cfg: KafkaConfig{Brokers: brokers, UseTLS: true,
				SASL: &SASLConfig{Mechanism: "PLAIN", Username: "u", Password: "p"}}},
		{name: "credentials without mechanism", wantErr: "sasl mechanism is required",
			cfg: KafkaConfig{Brokers: brokers, UseTLS: true, SASL: &SASLConfig{Username: "u", Password: "p"}}},
		{name: "missing username", wantErr: "sasl username and password are required",
			cfg: KafkaConfig{Brokers: brokers, UseTLS: true,
				SASL: &SASLConfig{Mechanism: "SCRAM-SHA-512", Password: "p"}}},
		{name: "without tls", wantErr: "sasl requires UseTLS",
			cfg: KafkaConfig{Brokers: brokers,
				SASL: &SASLConfig{Mechanism: "SCRAM-SHA-512", Username: "u", Password: "p"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestKafkaConfig_Dialer_SASL(t *testing.T) {
	plain := KafkaConfig{Brokers: []string{"b:9094"}, UseTLS: true}
	assert.Nil(t, plain.Dialer().SASLMechanism)

	cfg := KafkaConfig{Brokers: []string{"b:9096"}, UseTLS: true,
		SASL: &SASLConfig{Mechanism: "SCRAM-SHA-512", Username: "u", Password: "p"}}
	d := cfg.Dialer()
	require.NotNil(t, d.SASLMechanism)
	assert.Equal(t, SASLMechanismScramSHA512, d.SASLMechanism.Name())
	assert.NotNil(t, d.TLS)
}

func TestKafkaConfig_InvalidMechanismNeverDialsUnauthenticated(t *testing.T) {
	cfg := KafkaConfig{Brokers: []string{"b:9096"}, UseTLS: true,
		SASL: &SASLConfig{Mechanism: "BOGUS", Username: "u", Password: "p"}}
	_, _, err := cfg.Dialer().SASLMechanism.Start(t.Context())
	assert.Error(t, err)
}

func TestSASLConfig_StringRedactsPassword(t *testing.T) {
	s := &SASLConfig{Mechanism: "SCRAM-SHA-512", Username: "u", Password: "hunter2"}
	for _, out := range []string{fmt.Sprint(s), fmt.Sprintf("%v", *s), fmt.Sprintf("%+v", s), fmt.Sprintf("%#v", s)} {
		assert.NotContains(t, out, "hunter2")
	}
}

func TestNewKafkaTopicSource_InvalidSASL(t *testing.T) {
	_, err := NewKafkaTopicSource(KafkaTopicSourceConfig{
		KafkaConfig: &KafkaConfig{Brokers: []string{"b:9096"}, UseTLS: true,
			SASL: &SASLConfig{Mechanism: "SCRAM-SHA-1", Username: "u", Password: "p"}},
		Topics:  []string{"t"},
		Group:   "g",
		Handler: nil,
	})
	require.ErrorContains(t, err, "unsupported sasl mechanism")
}

func TestSASLConfig_InvalidSASLprepDoesNotLeakCredentials(t *testing.T) {
	cfg := KafkaConfig{Brokers: []string{"b:9096"}, UseTLS: true,
		SASL: &SASLConfig{Mechanism: "SCRAM-SHA-512", Username: "orgtree", Password: "hunter2\u0007"}}
	err := cfg.Validate()
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "hunter2")
	assert.NotContains(t, err.Error(), "orgtree")
}

func TestKafkaConfig_TLSVerification(t *testing.T) {
	assert.Nil(t, (&KafkaConfig{Brokers: []string{"b:9092"}}).Dialer().TLS)

	tlsOnly := KafkaConfig{Brokers: []string{"b:9094"}, UseTLS: true}
	assert.True(t, tlsOnly.Dialer().TLS.InsecureSkipVerify)

	withSASL := KafkaConfig{Brokers: []string{"b:9096"}, UseTLS: true,
		SASL: &SASLConfig{Mechanism: "SCRAM-SHA-512", Username: "u", Password: "p"}}
	c := withSASL.Dialer().TLS
	require.NotNil(t, c)
	assert.False(t, c.InsecureSkipVerify)
	assert.Nil(t, c.RootCAs)
	assert.Equal(t, uint16(tls.VersionTLS12), c.MinVersion)
}

func TestSASLConfig_MarshalJSONRedactsPassword(t *testing.T) {
	out, err := json.Marshal(KafkaConfig{Brokers: []string{"b:9096"}, UseTLS: true,
		SASL: &SASLConfig{Mechanism: "SCRAM-SHA-512", Username: "u", Password: "hunter2"}})
	require.NoError(t, err)
	assert.NotContains(t, string(out), "hunter2")
	assert.Contains(t, string(out), `"Username":"u"`)
}

package kafka

import (
	"crypto/tls"
	"errors"
	"fmt"
	"time"

	segkafka "github.com/segmentio/kafka-go"
)

// KafkaConfig holds Kafka connection settings.
type KafkaConfig struct {
	Brokers []string
	UseTLS  bool
	SASL    *SASLConfig // nil or empty Mechanism disables SASL
}

// Validate checks that the config has all required fields.
func (c *KafkaConfig) Validate() error {
	if c == nil {
		return errors.New("kafka config is required")
	}
	if len(c.Brokers) == 0 {
		return errors.New("brokers are required")
	}
	return c.SASL.validate(c.UseTLS)
}

// Dialer returns a kafka.Dialer configured for this connection.
func (c *KafkaConfig) Dialer() *segkafka.Dialer {
	return &segkafka.Dialer{Timeout: 10 * time.Second, TLS: c.tlsConfig(), SASLMechanism: c.saslMechanism()}
}

func (c *KafkaConfig) tlsConfig() *tls.Config {
	if !c.UseTLS {
		return nil
	}
	if c.SASL.enabled() {
		// Credentials go over this connection, so the broker must be verified.
		// kafka-go fills ServerName from the broker address.
		return &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return &tls.Config{InsecureSkipVerify: true} //nolint:gosec // G402: TLS verification not available in managed Kafka
}

// prefixTopic prepends the prefix to the topic name with a dot separator.
// If prefix is empty, the topic is returned unchanged.
func prefixTopic(prefix, topic string) string {
	if prefix == "" {
		return topic
	}
	return fmt.Sprintf("%s.%s", prefix, topic)
}

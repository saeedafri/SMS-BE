package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Nothing set is today's single node, exactly.
func TestMultinodeDefaultsAreTheSingleNode(t *testing.T) {
	setValidEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Multinode
	host, _ := os.Hostname()
	if m.BusDriver != "local" || m.NodeRole != "all" || m.ShadowPublish || m.BindLease.Mode != "off" {
		t.Fatalf("defaults %+v are not the single node", m)
	}
	if m.NodeID != host {
		t.Errorf("NodeID = %q, want the hostname %q", m.NodeID, host)
	}
	if m.Kafka.Partitions != 24 || m.Kafka.ReplicationFactor != 3 || m.Kafka.MinInsyncReplicas != 2 ||
		m.Kafka.TopicPrefix != "relay." || m.Kafka.ClientID != "relay-"+host {
		t.Errorf("kafka defaults %+v", m.Kafka)
	}
	if m.BindLease.TTL != 15*time.Second || m.BindLease.Renew != 5*time.Second {
		t.Errorf("lease defaults %+v", m.BindLease)
	}
	if !m.NodeLease.Enabled || m.NodeLease.TTL != 15*time.Second || m.NodeLease.Wait != 90*time.Second {
		t.Errorf("node lease defaults %+v, want on, 15s TTL, 90s wait", m.NodeLease)
	}
	if len(m.Warnings) != 0 {
		t.Errorf("defaults warn: %v", m.Warnings)
	}
}

// The primary-node lease is read in full, and turning it off is allowed (for
// tests and tools) but said at boot, because a second full node on the same
// database sends every live campaign twice.
func TestNodeLeaseIsReadAndOffWarns(t *testing.T) {
	setValidEnv(t)
	t.Setenv("NODE_LEASE_TTL", "30s")
	t.Setenv("NODE_LEASE_WAIT", "2m")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if l := cfg.Multinode.NodeLease; !l.Enabled || l.TTL != 30*time.Second || l.Wait != 2*time.Minute {
		t.Fatalf("node lease %+v", l)
	}

	t.Setenv("NODE_LEASE", "off")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Multinode.NodeLease.Enabled {
		t.Fatal("NODE_LEASE=off left the lease on")
	}
	if !strings.Contains(strings.Join(cfg.Multinode.Warnings, "\n"), "NODE_LEASE") {
		t.Errorf("NODE_LEASE=off did not warn: %v", cfg.Multinode.Warnings)
	}
}

func TestMultinodeKafkaIsReadInFull(t *testing.T) {
	setValidEnv(t)
	for k, v := range map[string]string{
		"BUS_DRIVER": "Kafka", "BUS_SHADOW_PUBLISH": "true", "BUS_SHADOW_BUFFER": "5000",
		"NODE_ID": "relay-2", "KAFKA_BROKERS": "10.0.0.1:9092, 10.0.0.2:9192 ,10.0.0.3:9292",
		"KAFKA_TOPIC_PREFIX": "prod.relay.", "KAFKA_TRANSACTIONAL_ID": "relay-relay-2",
		"KAFKA_TLS": "true", "KAFKA_TLS_SERVER_NAME": "kafka.internal",
		"KAFKA_SASL_MECHANISM": "SCRAM-SHA-512", "KAFKA_SASL_USERNAME": "relay", "KAFKA_SASL_PASSWORD": "pw",
		"KAFKA_PARTITIONS": "48", "KAFKA_CREATE_TOPICS": "yes",
	} {
		t.Setenv(k, v)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Multinode
	if m.BusDriver != "kafka" || !m.ShadowPublish || m.ShadowBuffer != 5000 || m.NodeID != "relay-2" {
		t.Fatalf("got %+v", m)
	}
	k := m.Kafka
	if len(k.Brokers) != 3 || k.Brokers[1] != "10.0.0.2:9192" || k.ClientID != "relay-relay-2" ||
		k.TopicPrefix != "prod.relay." || k.TransactionalID != "relay-relay-2" || !k.TLS ||
		k.SASLMechanism != "scram-sha-512" || k.Partitions != 48 || !k.CreateTopics {
		t.Fatalf("got %+v", k)
	}
	if len(m.Warnings) != 0 {
		t.Errorf("a production-shaped config warns: %v", m.Warnings)
	}
}

// Every one of these stops the process: unknown values, a Kafka driver with
// nowhere to connect, and settings that would lose or leak data.
func TestMultinodeUnsafeOrUnknownConfigStopsTheProcess(t *testing.T) {
	kafka := map[string]string{"BUS_DRIVER": "kafka", "KAFKA_BROKERS": "k1:9092"}
	cases := map[string]struct {
		env  map[string]string
		want string
	}{
		"unknown driver":            {map[string]string{"BUS_DRIVER": "nats"}, "BUS_DRIVER"},
		"kafka without brokers":     {map[string]string{"BUS_DRIVER": "kafka"}, "KAFKA_BROKERS"},
		"broker without port":       {merge(kafka, "KAFKA_BROKERS", "k1"), "host:port"},
		"broker with bad port":      {merge(kafka, "KAFKA_BROKERS", "k1:0"), "port"},
		"unknown role":              {map[string]string{"NODE_ROLE": "gateway"}, "NODE_ROLE"},
		"role not built yet":        {map[string]string{"NODE_ROLE": "edge"}, "not built"},
		"bad node id":               {map[string]string{"NODE_ID": "relay 2"}, "NODE_ID"},
		"min isr above rf":          {merge(merge(kafka, "KAFKA_REPLICATION_FACTOR", "3"), "KAFKA_MIN_INSYNC_REPLICAS", "4"), "MIN_INSYNC"},
		"min isr zero":              {merge(kafka, "KAFKA_MIN_INSYNC_REPLICAS", "0"), "MIN_INSYNC"},
		"zero partitions":           {merge(kafka, "KAFKA_PARTITIONS", "0"), "PARTITIONS"},
		"unknown sasl":              {merge(kafka, "KAFKA_SASL_MECHANISM", "gssapi"), "SASL_MECHANISM"},
		"sasl without password":     {merge(merge(kafka, "KAFKA_SASL_MECHANISM", "scram-sha-256"), "KAFKA_SASL_USERNAME", "u"), "PASSWORD"},
		"plain sasl without tls":    {merge(merge(merge(kafka, "KAFKA_SASL_MECHANISM", "plain"), "KAFKA_SASL_USERNAME", "u"), "KAFKA_SASL_PASSWORD", "p"), "in clear"},
		"credentials without sasl":  {merge(kafka, "KAFKA_SASL_PASSWORD", "p"), "SASL_MECHANISM"},
		"cert without key":          {merge(merge(kafka, "KAFKA_TLS", "true"), "KAFKA_TLS_CERT_FILE", "/c.pem"), "go together"},
		"tls files with tls off":    {merge(kafka, "KAFKA_TLS_CA_FILE", "/ca.pem"), "KAFKA_TLS is off"},
		"tls not a boolean":         {merge(kafka, "KAFKA_TLS", "maybe"), "boolean"},
		"bad topic prefix":          {merge(kafka, "KAFKA_TOPIC_PREFIX", "relay/"), "TOPIC_PREFIX"},
		"shadow not a boolean":      {map[string]string{"BUS_SHADOW_PUBLISH": "sometimes"}, "boolean"},
		"unknown lease mode":        {map[string]string{"BIND_LEASE_MODE": "redis"}, "BIND_LEASE_MODE"},
		"lease mode not built yet":  {map[string]string{"BIND_LEASE_MODE": "table"}, "not enforced"},
		"lease renew too slow":      {map[string]string{"BIND_LEASE_TTL": "10s", "BIND_LEASE_RENEW": "6s"}, "twice"},
		"lease ttl not a duration":  {map[string]string{"BIND_LEASE_TTL": "15"}, "duration"},
		"negative shadow buffer":    {map[string]string{"BUS_SHADOW_BUFFER": "-1"}, "BUS_SHADOW_BUFFER"},
		"node lease not on or off":  {map[string]string{"NODE_LEASE": "maybe"}, "NODE_LEASE"},
		"node lease ttl too short":  {map[string]string{"NODE_LEASE_TTL": "2s"}, "NODE_LEASE_TTL"},
		"node lease wait garbage":   {map[string]string{"NODE_LEASE_WAIT": "soon"}, "NODE_LEASE_WAIT"},
		"transactional id with gap": {merge(kafka, "KAFKA_TRANSACTIONAL_ID", "relay 1"), "TRANSACTIONAL_ID"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			setValidEnv(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			_, err := Load()
			if err == nil {
				t.Fatal("Load accepted it")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

// Optional settings that make no sense together degrade with a warning, the
// project's rule for optional config.
func TestMultinodeHarmlessMismatchesWarn(t *testing.T) {
	cases := map[string]struct {
		env  map[string]string
		want string
	}{
		"shadow without kafka":  {map[string]string{"BUS_SHADOW_PUBLISH": "true"}, "shadow publish is off"},
		"brokers without kafka": {map[string]string{"KAFKA_BROKERS": "k1:9092"}, "not used"},
		"one replica":           {map[string]string{"BUS_DRIVER": "kafka", "KAFKA_BROKERS": "k1:9092", "KAFKA_REPLICATION_FACTOR": "1", "KAFKA_MIN_INSYNC_REPLICAS": "1"}, "production is 3 and 2"},
		"no tls no sasl":        {map[string]string{"BUS_DRIVER": "kafka", "KAFKA_BROKERS": "k1:9092"}, "private network"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			setValidEnv(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Multinode.ShadowPublish && cfg.Multinode.BusDriver != "kafka" {
				t.Error("shadow publish left on without kafka")
			}
			if !strings.Contains(strings.Join(cfg.Multinode.Warnings, "; "), c.want) {
				t.Errorf("warnings %v do not mention %q", cfg.Multinode.Warnings, c.want)
			}
		})
	}
}

func merge(base map[string]string, k, v string) map[string]string {
	out := map[string]string{k: v}
	for bk, bv := range base {
		if bk != k {
			out[bk] = bv
		}
	}
	return out
}

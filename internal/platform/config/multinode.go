package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Multinode is the configuration for running Relay on more than one server.
// It is all present and all off: with nothing set, the process runs exactly
// as the single node always has (BUS_DRIVER=local, NODE_ROLE=all, no shadow
// publish, no bind leases). deploy/multinode/RUNBOOK.md is the cutover.
type Multinode struct {
	// BusDriver is the adapter behind the bus port: "local" (in process, the
	// default) or "kafka". BUS_DRIVER.
	BusDriver string
	// ShadowPublish copies settled outcomes onto the bus as well, for the
	// cutover's verification step. Nothing reads them for real yet.
	// BUS_SHADOW_PUBLISH, default off; needs BUS_DRIVER=kafka.
	ShadowPublish bool
	// ShadowBuffer is how many records may wait for the bus before the
	// shadow starts dropping them. BUS_SHADOW_BUFFER, default 100,000.
	ShadowBuffer int

	// NodeID names this process to the others: in bind leases, as the Kafka
	// client id and transactional id. NODE_ID, default the hostname.
	NodeID string
	// NodeRole is what this process runs once the process split exists: all
	// (today's single binary), api, edge (SMPP binds and RCS adapters) or
	// worker (settlement, webhooks, campaigns). NODE_ROLE, default all.
	NodeRole string

	Kafka     Kafka
	BindLease BindLease
	NodeLease NodeLease

	// Warnings are settings that work but are not what production should
	// run with. main logs them at boot.
	Warnings []string
}

// Kafka is the Kafka adapter's settings, KAFKA_*.
type Kafka struct {
	Brokers  []string // KAFKA_BROKERS, comma separated host:port
	ClientID string   // KAFKA_CLIENT_ID, default relay-<NODE_ID>
	// TopicPrefix (KAFKA_TOPIC_PREFIX, default "relay.") lets environments
	// share a cluster without reading each other's records.
	TopicPrefix string
	// TransactionalID makes each publish a transaction (KAFKA_TRANSACTIONAL_ID).
	// Must be unique per node; the overlay sets relay-<NODE_ID>.
	TransactionalID string

	TLS           bool   // KAFKA_TLS
	TLSCAFile     string // KAFKA_TLS_CA_FILE
	TLSCertFile   string // KAFKA_TLS_CERT_FILE
	TLSKeyFile    string // KAFKA_TLS_KEY_FILE
	TLSServerName string // KAFKA_TLS_SERVER_NAME

	SASLMechanism string // KAFKA_SASL_MECHANISM: plain, scram-sha-256, scram-sha-512
	SASLUsername  string // KAFKA_SASL_USERNAME
	SASLPassword  string // KAFKA_SASL_PASSWORD

	// Topic layout, used when this process creates topics (CreateTopics) and
	// checked against what the bootstrap script made.
	Partitions        int // KAFKA_PARTITIONS, default 24
	ReplicationFactor int // KAFKA_REPLICATION_FACTOR, default 3
	MinInsyncReplicas int // KAFKA_MIN_INSYNC_REPLICAS, default 2
	// CreateTopics creates missing topics at boot (KAFKA_CREATE_TOPICS). For a
	// development cluster; production runs deploy/multinode/kafka/create-topics.sh.
	CreateTopics bool
}

// BindLease is how a node proves it owns an operator bind before dialling it,
// so two nodes never bind one operator account (db/migrations/00099).
type BindLease struct {
	// Mode: "off" (default; one node binds everything, as today) or "table"
	// (the bind_leases row with an epoch fencing token). BIND_LEASE_MODE.
	Mode string
	// TTL is how long a lease lasts unrenewed; Renew how often it is renewed.
	// BIND_LEASE_TTL (default 15s) and BIND_LEASE_RENEW (default 5s).
	TTL   time.Duration
	Renew time.Duration
}

// NodeLease is the singleton "primary node" lease: only one full control-api
// may run against one Postgres and ClickHouse at a time
// (db/migrations/00106_node_leases.sql, cmd/control-api/nodelease.go).
//
// Why (review of 22 Dec 2026): NODE_ROLE=all on two servers was not refused,
// and a second copy dialled every SMPP bind again, spent each RCS account's
// whole TPS again from its own limiter, and at boot resumed every 'sending'
// campaign as orphaned, so a live campaign went out twice, while its hold
// release refunded pages the other node still had in flight.
type NodeLease struct {
	// Enabled is NODE_LEASE: on (default) or off. Off is for tests and
	// tools that run a second process on purpose; it warns at boot.
	Enabled bool
	// TTL is how long the lease lasts unrenewed (NODE_LEASE_TTL, default
	// 15s); it is renewed every TTL/3. Wait is how long a booting process
	// waits for a live holder to let go before it gives up (NODE_LEASE_WAIT,
	// default 90s): a deploy recreates the container, and the old process
	// may take up to its 60 s stop grace to finish draining.
	TTL  time.Duration
	Wait time.Duration
}

var nameRE = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func loadMultinode() (Multinode, error) {
	m := Multinode{
		BusDriver: strings.ToLower(strings.TrimSpace(envOr("BUS_DRIVER", "local"))),
		NodeRole:  strings.ToLower(strings.TrimSpace(envOr("NODE_ROLE", "all"))),
		NodeID:    strings.TrimSpace(os.Getenv("NODE_ID")),
	}
	var err error
	switch m.BusDriver {
	case "local", "kafka":
	default:
		return Multinode{}, fmt.Errorf("config: BUS_DRIVER=%q must be local or kafka", m.BusDriver)
	}
	switch m.NodeRole {
	case "all":
	case "api", "edge", "worker":
		// Known, and refused until the split is built. A node told it is
		// "api" while still running the whole binary would dial every
		// operator bind beside the edge node — two binds on one account,
		// receipts landing on either, a TPS contract broken twice over.
		return Multinode{}, fmt.Errorf("config: NODE_ROLE=%s is reserved for the process split, which is not built yet; "+
			"run every node as all (deploy/multinode/RUNBOOK.md)", m.NodeRole)
	default:
		return Multinode{}, fmt.Errorf("config: NODE_ROLE=%q must be all, api, edge or worker", m.NodeRole)
	}
	if m.NodeID == "" {
		host, err := os.Hostname()
		if err != nil || host == "" {
			return Multinode{}, errors.New("config: NODE_ID is unset and the hostname is unreadable; set NODE_ID")
		}
		m.NodeID = host
	}
	if !nameRE.MatchString(m.NodeID) {
		return Multinode{}, fmt.Errorf("config: NODE_ID=%q must be 1-64 letters, digits, '.', '_' or '-'", m.NodeID)
	}

	if m.ShadowPublish, err = boolEnv("BUS_SHADOW_PUBLISH"); err != nil {
		return Multinode{}, err
	}
	if m.ShadowBuffer, err = intEnv("BUS_SHADOW_BUFFER", 100_000); err != nil {
		return Multinode{}, err
	}
	if m.ShadowBuffer < 1 {
		return Multinode{}, errors.New("config: BUS_SHADOW_BUFFER must be at least 1")
	}
	if m.ShadowPublish && m.BusDriver != "kafka" {
		// Optional and harmless: degrade with a warning rather than stop.
		// A shadow onto the in-process bus would only fill memory.
		m.ShadowPublish = false
		m.Warnings = append(m.Warnings, "BUS_SHADOW_PUBLISH is on but BUS_DRIVER is not kafka; shadow publish is off")
	}

	if m.Kafka, err = loadKafka(m.NodeID); err != nil {
		return Multinode{}, err
	}
	if m.BusDriver == "kafka" {
		if err := m.Kafka.validate(&m.Warnings); err != nil {
			return Multinode{}, err
		}
	} else if len(m.Kafka.Brokers) > 0 {
		m.Warnings = append(m.Warnings, "KAFKA_BROKERS is set but BUS_DRIVER is local; Kafka is not used")
	}

	if m.BindLease, err = loadBindLease(); err != nil {
		return Multinode{}, err
	}
	if m.NodeLease, err = loadNodeLease(&m.Warnings); err != nil {
		return Multinode{}, err
	}
	return m, nil
}

func loadNodeLease(warnings *[]string) (NodeLease, error) {
	l := NodeLease{}
	switch mode := strings.ToLower(strings.TrimSpace(envOr("NODE_LEASE", "on"))); mode {
	case "on":
		l.Enabled = true
	case "off":
		*warnings = append(*warnings, "NODE_LEASE=off: nothing stops a second control-api on this database, "+
			"and two full nodes send every live campaign twice; for tests and tools only")
	default:
		return NodeLease{}, fmt.Errorf("config: NODE_LEASE=%q must be on or off", mode)
	}
	var err error
	if l.TTL, err = durationEnv("NODE_LEASE_TTL", 15*time.Second); err != nil {
		return NodeLease{}, err
	}
	if l.Wait, err = durationEnv("NODE_LEASE_WAIT", 90*time.Second); err != nil {
		return NodeLease{}, err
	}
	// Renewed every TTL/3; below 3 s one slow query or GC pause would lose
	// the lease and stop the process.
	if l.TTL < 3*time.Second {
		return NodeLease{}, fmt.Errorf("config: NODE_LEASE_TTL (%s) must be at least 3s", l.TTL)
	}
	return l, nil
}

func loadKafka(nodeID string) (Kafka, error) {
	k := Kafka{
		ClientID:        strings.TrimSpace(envOr("KAFKA_CLIENT_ID", "relay-"+nodeID)),
		TopicPrefix:     strings.TrimSpace(envOr("KAFKA_TOPIC_PREFIX", "relay.")),
		TransactionalID: strings.TrimSpace(os.Getenv("KAFKA_TRANSACTIONAL_ID")),
		TLSCAFile:       strings.TrimSpace(os.Getenv("KAFKA_TLS_CA_FILE")),
		TLSCertFile:     strings.TrimSpace(os.Getenv("KAFKA_TLS_CERT_FILE")),
		TLSKeyFile:      strings.TrimSpace(os.Getenv("KAFKA_TLS_KEY_FILE")),
		TLSServerName:   strings.TrimSpace(os.Getenv("KAFKA_TLS_SERVER_NAME")),
		SASLMechanism:   strings.ToLower(strings.TrimSpace(os.Getenv("KAFKA_SASL_MECHANISM"))),
		SASLUsername:    strings.TrimSpace(os.Getenv("KAFKA_SASL_USERNAME")),
		SASLPassword:    os.Getenv("KAFKA_SASL_PASSWORD"),
	}
	for _, b := range strings.Split(os.Getenv("KAFKA_BROKERS"), ",") {
		if b = strings.TrimSpace(b); b != "" {
			k.Brokers = append(k.Brokers, b)
		}
	}
	var err error
	if k.TLS, err = boolEnv("KAFKA_TLS"); err != nil {
		return Kafka{}, err
	}
	if k.CreateTopics, err = boolEnv("KAFKA_CREATE_TOPICS"); err != nil {
		return Kafka{}, err
	}
	if k.Partitions, err = intEnv("KAFKA_PARTITIONS", 24); err != nil {
		return Kafka{}, err
	}
	if k.ReplicationFactor, err = intEnv("KAFKA_REPLICATION_FACTOR", 3); err != nil {
		return Kafka{}, err
	}
	if k.MinInsyncReplicas, err = intEnv("KAFKA_MIN_INSYNC_REPLICAS", 2); err != nil {
		return Kafka{}, err
	}
	return k, nil
}

func (k Kafka) validate(warnings *[]string) error {
	if len(k.Brokers) == 0 {
		return errors.New("config: BUS_DRIVER=kafka needs KAFKA_BROKERS (host:port, comma separated)")
	}
	for _, b := range k.Brokers {
		host, port, err := net.SplitHostPort(b)
		if err != nil || host == "" {
			return fmt.Errorf("config: KAFKA_BROKERS entry %q is not host:port", b)
		}
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("config: KAFKA_BROKERS entry %q has no valid port", b)
		}
	}
	if !nameRE.MatchString(k.ClientID) {
		return fmt.Errorf("config: KAFKA_CLIENT_ID=%q must be 1-64 letters, digits, '.', '_' or '-'", k.ClientID)
	}
	if k.TopicPrefix != "" && !regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`).MatchString(k.TopicPrefix) {
		return fmt.Errorf("config: KAFKA_TOPIC_PREFIX=%q may hold only letters, digits, '.', '_' or '-'", k.TopicPrefix)
	}
	if k.TransactionalID != "" && !nameRE.MatchString(k.TransactionalID) {
		return fmt.Errorf("config: KAFKA_TRANSACTIONAL_ID=%q must be 1-64 letters, digits, '.', '_' or '-'", k.TransactionalID)
	}
	if k.Partitions < 1 {
		return errors.New("config: KAFKA_PARTITIONS must be at least 1")
	}
	if k.ReplicationFactor < 1 || k.ReplicationFactor > 32767 {
		return errors.New("config: KAFKA_REPLICATION_FACTOR must be between 1 and 32767")
	}
	// min.insync.replicas above the replication factor makes every acks=all
	// write fail; zero would let a write be acknowledged by nobody.
	if k.MinInsyncReplicas < 1 || k.MinInsyncReplicas > k.ReplicationFactor {
		return fmt.Errorf("config: KAFKA_MIN_INSYNC_REPLICAS=%d must be between 1 and KAFKA_REPLICATION_FACTOR (%d)",
			k.MinInsyncReplicas, k.ReplicationFactor)
	}
	if k.ReplicationFactor < 3 || k.MinInsyncReplicas < 2 {
		*warnings = append(*warnings, fmt.Sprintf("Kafka replication factor %d with min.insync.replicas %d "+
			"does not survive losing a broker without losing acknowledged records; production is 3 and 2",
			k.ReplicationFactor, k.MinInsyncReplicas))
	}
	if (k.TLSCertFile == "") != (k.TLSKeyFile == "") {
		return errors.New("config: KAFKA_TLS_CERT_FILE and KAFKA_TLS_KEY_FILE go together")
	}
	if !k.TLS && (k.TLSCAFile != "" || k.TLSCertFile != "" || k.TLSServerName != "") {
		return errors.New("config: KAFKA_TLS_* files are set but KAFKA_TLS is off; set KAFKA_TLS=true or remove them")
	}
	switch k.SASLMechanism {
	case "":
		if k.SASLUsername != "" || k.SASLPassword != "" {
			return errors.New("config: KAFKA_SASL_USERNAME/PASSWORD are set but KAFKA_SASL_MECHANISM is not")
		}
	case "plain", "scram-sha-256", "scram-sha-512":
		if k.SASLUsername == "" || k.SASLPassword == "" {
			return fmt.Errorf("config: KAFKA_SASL_MECHANISM=%s needs KAFKA_SASL_USERNAME and KAFKA_SASL_PASSWORD", k.SASLMechanism)
		}
		// PLAIN sends the password as it is. Without TLS that is the
		// cluster's credential on the wire to anyone on the path.
		if k.SASLMechanism == "plain" && !k.TLS {
			return errors.New("config: KAFKA_SASL_MECHANISM=plain without KAFKA_TLS sends the password in clear; enable KAFKA_TLS or use scram")
		}
		if !k.TLS {
			*warnings = append(*warnings, "Kafka SASL/SCRAM without TLS: the password is safe, the records are not encrypted in transit")
		}
	default:
		return fmt.Errorf("config: KAFKA_SASL_MECHANISM=%q must be plain, scram-sha-256 or scram-sha-512", k.SASLMechanism)
	}
	if k.SASLMechanism == "" && !k.TLS {
		*warnings = append(*warnings, "Kafka without TLS or SASL: keep the brokers on a private network only")
	}
	return nil
}

func loadBindLease() (BindLease, error) {
	l := BindLease{Mode: strings.ToLower(strings.TrimSpace(envOr("BIND_LEASE_MODE", "off")))}
	var err error
	if l.TTL, err = durationEnv("BIND_LEASE_TTL", 15*time.Second); err != nil {
		return BindLease{}, err
	}
	if l.Renew, err = durationEnv("BIND_LEASE_RENEW", 5*time.Second); err != nil {
		return BindLease{}, err
	}
	switch l.Mode {
	case "off":
	case "table":
		// The table and its queries exist (store.AcquireBindLease); the bind
		// loop does not consult them yet. Saying "table" and getting no
		// fencing would be worse than refusing: an operator would bring a
		// second node up believing two binds on one account cannot happen.
		return BindLease{}, errors.New("config: BIND_LEASE_MODE=table is not enforced by the bind loop yet; " +
			"leave it off and run one node with binds (deploy/multinode/RUNBOOK.md)")
	default:
		return BindLease{}, fmt.Errorf("config: BIND_LEASE_MODE=%q must be off or table", l.Mode)
	}
	// A renewal has to be able to fail once and still land before expiry,
	// or a single slow query hands the bind to another node mid-send.
	if l.Renew <= 0 || l.TTL < 2*l.Renew {
		return BindLease{}, fmt.Errorf("config: BIND_LEASE_TTL (%s) must be at least twice BIND_LEASE_RENEW (%s)", l.TTL, l.Renew)
	}
	return l, nil
}

func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("config: %s=%q must be a positive duration such as 15s", name, raw)
	}
	return d, nil
}

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/saeedafri/sms-be/internal/bus"
	"github.com/saeedafri/sms-be/internal/platform/config"
	"github.com/saeedafri/sms-be/internal/store"
)

// startMultinode opens the bus the configuration names and, when asked, the
// shadow publisher. With the defaults (BUS_DRIVER=local, no shadow) it does
// nothing at all: the single node's behaviour is unchanged.
//
// A Kafka cluster that is down or missing topics costs a boot warning, not the
// process: nothing reads from the bus yet, so it must not be able to stop
// sending. Settings that are wrong (unreadable certificates) stop it, as all
// unsafe config does.
func startMultinode(ctx context.Context, cfg config.Multinode, logger *slog.Logger) (
	shadow *bus.Shadow, stop func(), err error) {
	for _, w := range cfg.Warnings {
		logger.Warn("multinode config: " + w)
	}
	stop = func() {}
	if cfg.BusDriver != "kafka" {
		return nil, stop, nil
	}
	k := cfg.Kafka
	tlsConfig, mechanism, err := bus.KafkaSecurity{TLS: k.TLS, CAFile: k.TLSCAFile,
		CertFile: k.TLSCertFile, KeyFile: k.TLSKeyFile, ServerName: k.TLSServerName,
		SASLMechanism: k.SASLMechanism, Username: k.SASLUsername, Password: k.SASLPassword}.Build()
	if err != nil {
		return nil, stop, err
	}
	kafka, err := bus.NewKafka(bus.KafkaOptions{Brokers: k.Brokers, ClientID: k.ClientID,
		TopicPrefix: k.TopicPrefix, TLS: tlsConfig, SASL: mechanism,
		TransactionalID: k.TransactionalID, Logger: logger})
	if err != nil {
		return nil, stop, err
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := kafka.Ping(checkCtx); err != nil {
		logger.Warn("kafka unreachable at boot; the bus retries on first use", "brokers", k.Brokers, "error", err)
	} else {
		if k.CreateTopics {
			if err := kafka.EnsureTopics(checkCtx, bus.TopicSettings{Partitions: int32(k.Partitions),
				ReplicationFactor: int16(k.ReplicationFactor), MinInsyncReplicas: k.MinInsyncReplicas}); err != nil {
				logger.Warn("kafka topics not created", "error", err)
			}
		}
		if missing, err := kafka.MissingTopics(checkCtx); err != nil {
			logger.Warn("kafka topics not checked", "error", err)
		} else if len(missing) > 0 {
			logger.Warn("kafka topics missing; run deploy/multinode/kafka/create-topics.sh", "topics", missing)
		}
		logger.Info("bus: kafka", "brokers", k.Brokers, "prefix", k.TopicPrefix, "node", cfg.NodeID)
	}

	if cfg.ShadowPublish {
		shadow = bus.NewShadow(kafka, cfg.ShadowBuffer, logger)
		logger.Warn("bus: SHADOW PUBLISH is on; settled outcomes are copied to Kafka",
			"topic", kafka.Name(bus.TopicMessagesSettled))
		statsCtx, stopStats := context.WithCancel(context.Background())
		go reportShadow(statsCtx, shadow, logger)
		stop = func() {
			stopStats()
			shadow.Close(10 * time.Second)
			_ = kafka.Close()
		}
		return shadow, stop, nil
	}
	return nil, func() { _ = kafka.Close() }, nil
}

// reportShadow logs the shadow's counters every minute, which is what the
// runbook's verification step compares against ClickHouse.
func reportShadow(ctx context.Context, shadow *bus.Shadow, logger *slog.Logger) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			logger.Info("bus shadow", "published", shadow.Published.Load(),
				"dropped", shadow.Dropped.Load(), "failed", shadow.Failed.Load())
		}
	}
}

// settledEventV1 is the message.settled.v1 payload. It carries what a
// consumer needs to account for a final state and nothing personal: no
// recipient number, no text. The stream is kept 7 days on three brokers;
// DPDP's data-minimisation rule says a copy that does not need the number
// should not hold it.
type settledEventV1 struct {
	TenantID    string     `json:"tenant_id"`
	MessageID   string     `json:"message_id"`
	CampaignID  string     `json:"campaign_id,omitempty"`
	Channel     string     `json:"channel"`
	Country     string     `json:"country"`
	Status      string     `json:"status"`
	ErrorCode   string     `json:"error_code,omitempty"`
	Segments    uint8      `json:"segments"`
	CostMinor   int64      `json:"cost_minor"`
	Currency    string     `json:"currency"`
	Carrier     string     `json:"carrier,omitempty"`
	DeliveredAt *time.Time `json:"delivered_at,omitempty"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// settledRecord is the bus record for a settled message. The id is the
// message and its final state, so a retried publish of the same settlement is
// recognisable and a later, different final state (a correction) is not
// mistaken for a duplicate.
func settledRecord(identity store.Identity, record store.MessageRecord) (bus.Record, error) {
	tenant := identity.TenantID
	if tenant == uuid.Nil {
		tenant = record.TenantID
	}
	e := settledEventV1{TenantID: tenant.String(), MessageID: record.ID.String(),
		Channel: record.Channel, Country: record.Country, Status: record.Status,
		Segments: record.Segments, CostMinor: record.CostMinor, Currency: record.Currency,
		Carrier: record.Carrier, DeliveredAt: record.DeliveredAt, UpdatedAt: record.UpdatedAt}
	if record.CampaignID != nil {
		e.CampaignID = record.CampaignID.String()
	}
	if record.ErrorCode != nil {
		e.ErrorCode = *record.ErrorCode
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return bus.Record{}, err
	}
	return bus.Record{Topic: bus.TopicMessagesSettled, Event: bus.Event{
		ID:   fmt.Sprintf("%s:%s", record.ID, record.Status),
		Key:  []byte(e.TenantID),
		Type: "message.settled.v1", Payload: payload, Time: record.UpdatedAt,
	}}, nil
}

// shadowSettled is the api.Server hook: it offers each settled message to the
// shadow and returns at once.
func shadowSettled(shadow *bus.Shadow) func(store.Identity, store.MessageRecord) {
	if shadow == nil {
		return nil
	}
	return func(identity store.Identity, record store.MessageRecord) {
		if r, err := settledRecord(identity, record); err == nil {
			shadow.Offer(r)
		}
	}
}

#!/bin/sh
# Creates Relay's Kafka topics, and puts their settings back if someone changed
# them. Safe to run any number of times: a topic that exists is not recreated
# and its records are untouched.
#
# The topic list is internal/bus Catalogue; a Go test (internal/bus,
# TestCreateTopicsScriptMatchesTheCatalogue) fails if the two drift.
#
# Run it from any Kafka node, where the CLI already is:
#   docker exec -i relay-kafka-1 env BOOTSTRAP=10.10.0.11:9092 sh -s < create-topics.sh
# or anywhere with the Kafka CLI on disk (KAFKA_BIN). DRY_RUN=1 prints the
# commands instead of running them.
#
# Settings (environment):
#   BOOTSTRAP       host:port of any broker                       (required)
#   PREFIX          topic prefix, same as KAFKA_TOPIC_PREFIX      (relay.)
#   PARTITIONS      partitions of each stream topic               (24)
#   DLQ_PARTITIONS  partitions of each dead-letter topic          (3)
#   RF              replication factor                            (3)
#   MIN_ISR         min.insync.replicas                           (2)
#   KAFKA_BIN       directory holding kafka-topics.sh             (/opt/kafka/bin)
#   COMMAND_CONFIG  client .properties for TLS/SASL clusters      (none)
#
# Partition counts are only ever set at creation. Raising them later moves
# keys to other partitions, which breaks the per-tenant and per-bind order the
# consumers rely on; the script warns about a mismatch and leaves it alone.
set -eu

BOOTSTRAP=${BOOTSTRAP:?set BOOTSTRAP=host:port of a broker}
PREFIX=${PREFIX-relay.}
PARTITIONS=${PARTITIONS:-24}
DLQ_PARTITIONS=${DLQ_PARTITIONS:-3}
RF=${RF:-3}
MIN_ISR=${MIN_ISR:-2}
KAFKA_BIN=${KAFKA_BIN:-/opt/kafka/bin}
COMMAND_CONFIG=${COMMAND_CONFIG:-}
DRY_RUN=${DRY_RUN:-}

# 14 days: a poison record is found by a human, and humans take weekends.
DLQ_RETENTION_MS=1209600000

# name               cleanup  retention_ms  dead-letter topic
TOPICS='
sends.accepted       delete   259200000     dlq
sends.submitted      delete   259200000     dlq
receipts.raw         delete   259200000     dlq
messages.settled     delete   604800000     dlq
webhooks.out         delete   259200000     dlq
binds.state          compact  -             -
nodes.config         compact  -             -
'

if [ "$MIN_ISR" -gt "$RF" ]; then
	echo "MIN_ISR ($MIN_ISR) above RF ($RF) makes every acks=all write fail" >&2
	exit 1
fi

run() {
	if [ -n "$DRY_RUN" ]; then
		echo "$*"
	else
		"$@"
	fi
}

auth() {
	if [ -n "$COMMAND_CONFIG" ]; then
		echo "--command-config $COMMAND_CONFIG"
	fi
}

# ensure NAME PARTITIONS CONFIGS  (CONFIGS: comma separated key=value)
ensure() {
	name=$1 partitions=$2 configs=$3
	flags=""
	for kv in $(echo "$configs" | tr ',' ' '); do
		flags="$flags --config $kv"
	done
	# shellcheck disable=SC2046,SC2086
	run "$KAFKA_BIN/kafka-topics.sh" --bootstrap-server "$BOOTSTRAP" $(auth) \
		--create --if-not-exists --topic "$name" \
		--partitions "$partitions" --replication-factor "$RF" $flags
	# Settings drift back to what Relay needs, on existing topics too.
	# shellcheck disable=SC2046
	run "$KAFKA_BIN/kafka-configs.sh" --bootstrap-server "$BOOTSTRAP" $(auth) \
		--alter --entity-type topics --entity-name "$name" --add-config "$configs"
	if [ -z "$DRY_RUN" ]; then
		# shellcheck disable=SC2046
		have=$("$KAFKA_BIN/kafka-topics.sh" --bootstrap-server "$BOOTSTRAP" $(auth) \
			--describe --topic "$name" | sed -n 's/.*PartitionCount: *\([0-9]*\).*/\1/p' | head -n 1)
		if [ -n "$have" ] && [ "$have" != "$partitions" ]; then
			echo "WARNING: $name has $have partitions, wanted $partitions; left as is (see header)" >&2
		fi
	fi
}

echo "$TOPICS" | while read -r topic cleanup retention dlq; do
	[ -n "$topic" ] || continue
	if [ "$cleanup" = compact ]; then
		ensure "$PREFIX$topic" "$PARTITIONS" "cleanup.policy=compact,min.insync.replicas=$MIN_ISR,compression.type=producer"
	else
		ensure "$PREFIX$topic" "$PARTITIONS" "cleanup.policy=delete,retention.ms=$retention,min.insync.replicas=$MIN_ISR,compression.type=producer"
	fi
	if [ "$dlq" = dlq ]; then
		ensure "$PREFIX$topic.dlq" "$DLQ_PARTITIONS" "cleanup.policy=delete,retention.ms=$DLQ_RETENTION_MS,min.insync.replicas=$MIN_ISR,compression.type=producer"
	fi
done

if [ -z "$DRY_RUN" ]; then
	echo "Relay topics under prefix '$PREFIX':"
	# shellcheck disable=SC2046
	"$KAFKA_BIN/kafka-topics.sh" --bootstrap-server "$BOOTSTRAP" $(auth) --list | grep "^$(echo "$PREFIX" | sed 's/\./\\./g')" || true
fi

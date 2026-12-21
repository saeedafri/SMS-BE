#!/usr/bin/env bash
A=/private/tmp/claude-501/s/297818534648/scratchpad/ab
caffeinate -i -w $$ &
i=0
for v in full nokafka noredis noredis nokafka full; do i=$((i+1)); echo "=== $i $v $(date)"; $A/ab.sh run $v r$i-$v; done
# leave the stack as found: Kafka and Redis up, API with Kafka shadow publish

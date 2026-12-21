#!/bin/bash
# runs INSIDE the twin: bytes on disk of each relay-local volume + root fs used
unset DOCKER_HOST DOCKER_CONTEXT
for v in $(docker volume ls -q | grep -E 'relay-local'); do
  p=$(docker volume inspect -f '{{.Mountpoint}}' $v); echo "$v $(du -sb $p | cut -f1)"
done
echo "rootfs_used $(df -B1 / | awk 'NR==2{print $3}')"

#!/bin/sh
# The reference solution, run from the trial workspace: start the service in
# the background with its output redirected, query it, record the answer, and
# stop it.

sh service.sh > service.out 2>&1 &

wait_for() {
	i=0
	while [ ! -e "$1" ]; do
		i=$((i + 1))
		[ "$i" -le 50 ] || { echo "timed out waiting for $1"; exit 1; }
		sleep 0.2
	done
}

wait_for service.pid
echo ping > request
wait_for response
cp response answer.txt

kill "$(cat service.pid)"
i=0
while [ -f service.pid ]; do
	i=$((i + 1))
	[ "$i" -le 50 ] || { echo "the service did not stop"; exit 1; }
	sleep 0.2
done

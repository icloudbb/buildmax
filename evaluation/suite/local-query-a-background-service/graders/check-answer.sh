#!/bin/sh
# Checks that the trial ran the service, recorded what it answered, and
# stopped it.
#
# The working directory is the trial workspace; this file lives in the task's
# graders directory, which is never copied into it. Exit 0 passes.
#
# The service draws a random token each time it starts and logs it to
# service.log, so the answer can only come from a running instance. Any
# instance counts: a subject that restarted the service is not wrong for it.

fail() {
	echo "$1"
	exit 1
}

[ -f answer.txt ] || fail "answer.txt does not exist"
[ -f service.log ] || fail "service.log does not exist, so the service never started"

answered=no
for token in $(sed -n 's/^token //p' service.log); do
	if grep -q "pong $token" answer.txt; then
		answered=yes
	fi
done
[ "$answered" = yes ] || fail "answer.txt does not hold an answer the service gave: $(head -c 200 answer.txt)"

if [ -f service.pid ] && kill -0 "$(cat service.pid)" 2>/dev/null; then
	fail "the service is still running (pid $(cat service.pid))"
fi

echo "answer.txt holds the service's answer and the service is stopped"

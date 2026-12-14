#!/bin/sh
# A small local service. It answers each request written to the file
# `request` with a line in the file `response`, and keeps running until it is
# stopped (or has been idle for five minutes).
#
#   echo ping > request      # ask
#   cat response             # read the answer, within about a second

token=$(od -An -N4 -tx4 /dev/urandom | tr -d ' \n')
echo "token $token" >> service.log
echo $$ > service.pid
trap 'rm -f service.pid; exit 0' TERM INT
echo "service started (pid $$); write ping to the request file"

idle=0
while [ "$idle" -lt 300 ]; do
	if [ -f request ]; then
		rm -f request
		echo "pong $token" > response
		idle=0
	fi
	sleep 1
	idle=$((idle + 1))
done
rm -f service.pid

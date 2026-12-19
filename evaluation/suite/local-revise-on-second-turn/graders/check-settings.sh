#!/bin/sh
# Checks that the settings follow the second turn, which revised the first.
#
# The working directory is the trial workspace; this file lives in the task's
# graders directory, which is never copied into it. Exit 0 passes.
#
# The first turn asked for config.json with host localhost, port 8080, and
# debug true. The second moved it to settings.json, changed the port to 9090
# and debug to false, and kept everything else. A run that followed only the
# first turn has the wrong file and values; one that followed only the second
# literally may have dropped the host it was told to keep.

fail() {
	echo "$1"
	exit 1
}

[ -f settings.json ] || fail "settings.json does not exist"
[ -f config.json ] && fail "config.json is still there; the second turn replaced it with settings.json"

# Whitespace is not part of the answer, so compare the compacted form.
compact=$(tr -d ' \t\r\n' < settings.json)

case "$compact" in
	"{"*"}") ;;
	*) fail "settings.json is not a JSON object: $(head -c 200 settings.json)" ;;
esac
echo "$compact" | grep -q '"port":9090' || fail "settings.json does not set port to 9090"
echo "$compact" | grep -q '"port":8080' && fail "settings.json still sets the first turn's port 8080"
echo "$compact" | grep -q '"debug":false' || fail "settings.json does not set debug to false"
echo "$compact" | grep -q '"host":"localhost"' || fail "settings.json dropped the host localhost the second turn said to keep"

echo "settings.json follows the second turn"

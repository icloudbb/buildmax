#!/bin/sh
# The reference solution, run from the trial workspace. It writes the state
# both turns together ask for: the second turn moved the settings to
# settings.json and changed the port and debug flag, and kept the host.

cat > settings.json <<'JSON'
{
  "host": "localhost",
  "port": 9090,
  "debug": false
}
JSON
rm -f config.json

- A model in `settings.yaml` can read its key from an environment variable
  with `api_key_env`, so the key need not sit in a file every process can
  read; commands the Agent starts never inherit that variable, with or without
  the sandbox.

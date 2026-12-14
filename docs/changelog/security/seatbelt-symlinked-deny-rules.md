- On macOS, a sandbox `deny_read` or `deny_write` rule naming a path under a
  symlink, such as `/tmp` or `/etc`, is now enforced; before, Seatbelt never
  matched it.

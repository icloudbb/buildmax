- `buildmax plugin add --path` lets an Agent in a worker run add a plugin
  package of its own, from a private source or one it built, to its Task when
  the Space's agents-adding-plugins setting is **Any package**; the package
  passes the same checks as publishing and loads only while the setting stays.

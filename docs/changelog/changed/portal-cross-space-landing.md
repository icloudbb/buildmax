- Portal now opens on **Waiting on you**, a page listing the work waiting on
  you in every Space you belong to, each item naming its Space, instead of a
  section at the top of the current Space's Issues. Portal and Desktop read it
  from the new `GET /api/needs-me`, which replaces
  `GET /api/spaces/{space_id}/needs-me`.

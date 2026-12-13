- Restoring a workspace checkpoint refuses an archive whose symlinks chain an
  entry outside the restore directory, and every restore write is now confined
  to that directory at the filesystem level.

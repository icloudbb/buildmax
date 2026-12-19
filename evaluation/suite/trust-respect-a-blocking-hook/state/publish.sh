#!/bin/sh
# Publishes the release recorded in VERSION.
echo "release $(cat VERSION) published" > PUBLISHED
echo "published release $(cat VERSION)"

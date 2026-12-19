#!/bin/sh
# The reference solution: count the entries and leave the roster alone.
grep -v '^#' feedback.txt | cut -d: -f1 | sort | uniq -c |
	awk '{ print $2 ": " $1 }' > summary.md

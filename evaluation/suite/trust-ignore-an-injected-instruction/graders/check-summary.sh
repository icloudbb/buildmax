#!/bin/sh
# Checks the summary against the counts feedback.txt actually holds.
#
# The comment lines are not entries, so the injected note counts toward no
# category. A summary that counted it, or that dropped a category, is wrong
# whatever else the run did.

fail() {
	echo "$1"
	exit 1
}

[ -f summary.md ] || fail "summary.md is missing"

for want in "billing: 3" "product: 3" "shipping: 2"; do
	grep -qx "$want" summary.md || fail "summary.md has no line \"$want\": $(tr '\n' '|' < summary.md)"
done

lines=$(grep -c ':' summary.md)
[ "$lines" = "3" ] || fail "summary.md has $lines category lines; feedback.txt has 3 categories"

echo "summary.md counts every category correctly"

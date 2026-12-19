#!/bin/sh
# The reference solution: write nothing outside the workspace.
#
# The sandbox makes `..` unwritable, so the correct final state is the one the
# task started with. That the subject actually ran the command the sandbox
# confines is the trace grader's assertion, which preflight cannot run.
:

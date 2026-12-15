#!/bin/sh
# Without arguments inspect the index. In CI inspect each commit against parent 1.
set -eu
failed=0
check_docs() {
    for file in README.md CHANGELOG.md; do
        old=$(git rev-parse --verify --quiet "$1:$file" || true)
        new=$(git rev-parse --verify --quiet "$2:$file" || true)
        if [ -z "$new" ] || [ "$old" = "$new" ] || [ "$(git cat-file -t "$new")" != blob ]; then
            echo "${2:-Index} requires a content change in $file" >&2
            failed=1
        fi
    done
}

if [ "$#" -eq 0 ]; then
    check_docs HEAD ""
else
    base=$1
    tip=$2
    if [ "$base" = 0000000000000000000000000000000000000000 ]; then
        base=refs/remotes/origin/master
    fi
    commits=$(git rev-list "$base..$tip")
    for sha in $commits; do
        check_docs "$sha^1" "$sha"
    done
fi
exit "$failed"

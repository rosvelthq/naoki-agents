#!/bin/sh
set -eu

test_dir=$(CDPATH= cd "$(dirname "$0")" && pwd)
script=$test_dir/naoki-registry.sh
test_tmp=$(mktemp -d)
supervisor_pid=
cleanup() {
    if [ -n "$supervisor_pid" ]; then
        kill -TERM "$supervisor_pid" 2>/dev/null || :
        wait "$supervisor_pid" 2>/dev/null || :
    fi
    rm -rf "$test_tmp"
}
trap cleanup 0
trap 'exit 1' HUP INT TERM
ROOT=$test_tmp/registry
export ROOT
REAPER_MAX_AGE_HOURS=72
REAPER_DRY_RUN=0
REAPER_GC=0
export REAPER_MAX_AGE_HOURS REAPER_DRY_RUN REAPER_GC
repositories=$ROOT/docker/registry/v2/repositories
used=$ROOT/_naoki_reaper/used
hex_a=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
hex_b=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
hex_c=cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc
hex_d=dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

reset_tree() {
    rm -rf "$ROOT"
    mkdir -p "$repositories"
}

stamp_hours_ago() {
    stamp_epoch=$(($(date +%s) - $1 * 3600))
    if stamp=$(date -u -r "$stamp_epoch" +%Y%m%d%H%M.%S 2>/dev/null); then
        :
    else
        stamp=$(date -u -d "@$stamp_epoch" +%Y%m%d%H%M.%S)
    fi
    TZ=UTC touch -t "$stamp" "$2"
}

make_tag() {
    make_link=$repositories/$1/_manifests/tags/$2/current/link
    mkdir -p "${make_link%/*}" "$repositories/$1/_layers" "$repositories/$1/_uploads"
    printf 'sha256:%s' "$3" > "$make_link"
    stamp_hours_ago "$4" "$make_link"
}

make_marker() {
    mkdir -p "$used/$1"
    touch "$used/$1/$2"
    stamp_hours_ago "$3" "$used/$1/$2"
}

access_log() {
    printf '192.168.65.1 - - [16/Oct/2026:21:16:49 +0000] "%s %s HTTP/1.1" %s 428 "" "go-containerregistry/v0.22.1"\n' "$1" "$2" "$3"
}

reap() {
    sh "$script" --reap-once > "$test_tmp/reap.log" || fail 'reap command failed'
}

expect_summary() {
    grep -q "naoki-reaper: tags_kept=$1 tags_deleted=$2 repos_deleted=$3 before_kib=[0-9][0-9]* after_kib=[0-9][0-9]* dry_run=$REAPER_DRY_RUN" \
        "$test_tmp/reap.log" || fail 'incorrect summary'
}

reset_tree
make_tag expired old "$hex_a" 100
make_marker expired "$hex_a" 100
reap
[ ! -e "$repositories/expired" ] || fail 'expired last tag left its repo behind'
[ ! -e "$used/expired/$hex_a" ] || fail 'deleted repository left a usage marker behind'
expect_summary 0 1 1
printf 'ok 1 - expired tag, last repository and orphan marker removed\n'

reset_tree
make_tag pulled-by-tag old "$hex_a" 100
make_tag pulled-by-digest old "$hex_b" 100
access_log GET /v2/pulled-by-tag/manifests/old 200 | sh "$script" --track
access_log HEAD "/v2/pulled-by-digest/manifests/sha256:$hex_b" 200 | sh "$script" --track
[ -f "$used/pulled-by-tag/$hex_a" ] || fail 'tag pull did not mark its digest'
[ -f "$used/pulled-by-digest/$hex_b" ] || fail 'digest pull did not mark its digest'
stamp_hours_ago 1 "$used/pulled-by-tag/$hex_a"
stamp_hours_ago 1 "$used/pulled-by-digest/$hex_b"
reap
[ -f "$repositories/pulled-by-tag/_manifests/tags/old/current/link" ] || fail 'recent tag pull was deleted'
[ -f "$repositories/pulled-by-digest/_manifests/tags/old/current/link" ] || fail 'recent digest pull was deleted'
expect_summary 2 0 0
printf 'ok 2 - recent pulls by tag and digest keep old pushes\n'

reset_tree
make_tag fresh latest "$hex_a" 1
make_marker fresh "$hex_a" 100
reap
[ -f "$repositories/fresh/_manifests/tags/latest/current/link" ] || fail 'fresh push was deleted'
expect_summary 1 0 0
printf 'ok 3 - fresh push wins over an older usage marker\n'

reset_tree
make_tag mixed expired "$hex_a" 100
make_tag mixed fresh "$hex_b" 1
reap
[ ! -d "$repositories/mixed/_manifests/tags/expired" ] || fail 'expired mixed tag kept'
[ -f "$repositories/mixed/_manifests/tags/fresh/current/link" ] || fail 'fresh mixed tag deleted'
[ -d "$repositories/mixed/_layers" ] || fail 'live repository metadata deleted'
expect_summary 1 1 0
printf 'ok 4 - mixed repository keeps its fresh tag and metadata\n'

reset_tree
make_tag naoki/dev/builder-test expired "$hex_a" 100
make_tag naoki/dev/builder-test fresh "$hex_b" 1
access_log GET /v2/naoki/dev/builder-test/manifests/fresh 200 | sh "$script" --track
[ -f "$used/naoki/dev/builder-test/$hex_b" ] || fail 'nested repository was not tracked'
reap
[ ! -d "$repositories/naoki/dev/builder-test/_manifests/tags/expired" ] || fail 'nested expired tag kept'
[ -f "$repositories/naoki/dev/builder-test/_manifests/tags/fresh/current/link" ] || fail 'nested fresh tag deleted'
expect_summary 1 1 0
stamp_hours_ago 100 "$repositories/naoki/dev/builder-test/_manifests/tags/fresh/current/link"
stamp_hours_ago 100 "$used/naoki/dev/builder-test/$hex_b"
reap
[ ! -e "$repositories/naoki" ] || fail 'empty namespace parents were not removed'
[ -d "$repositories" ] || fail 'repositories root was removed'
expect_summary 0 1 1
printf 'ok 5 - repository names containing slashes work\n'

reset_tree
make_tag naoki/dev/builder-test latest "$hex_a" 100
make_tag naoki/dev/builder-test pushed "$hex_c" 1
{
    access_log GET /v2/naoki/dev/builder-test/manifests/latest 200
    access_log HEAD "/v2/naoki/dev/builder-test/manifests/sha256:$hex_b" 204
    access_log GET "/v2/naoki/dev/builder-test/manifests/sha256:$hex_d" 404
    access_log GET /v2/naoki/dev/builder-test/manifests/missing 200
    access_log GET /v2/naoki/dev/builder-test/blobs/sha256:eeee 200
} | sh "$script" --track
[ ! -e "$ROOT/_naoki_reaper/last-write" ] || fail 'reads created last-write'
access_log PUT /v2/naoki/dev/builder-test/manifests/pushed 201 | sh "$script" --track
[ -f "$ROOT/_naoki_reaper/last-write" ] || fail 'PUT did not create last-write'
find "$ROOT/_naoki_reaper" -type f | sort > "$test_tmp/actual"
printf '%s\n' "$ROOT/_naoki_reaper/last-write" \
    "$used/naoki/dev/builder-test/$hex_a" "$used/naoki/dev/builder-test/$hex_b" \
    "$used/naoki/dev/builder-test/$hex_c" | sort > "$test_tmp/expected"
cmp -s "$test_tmp/expected" "$test_tmp/actual" || fail 'tracker produced unexpected markers'
printf 'ok 6 - access logs produce exactly the expected markers\n'

reset_tree
make_tag dry old "$hex_a" 100
make_marker dry "$hex_a" 100
make_marker absent "$hex_b" 100
REAPER_DRY_RUN=1
reap
[ -f "$repositories/dry/_manifests/tags/old/current/link" ] || fail 'dry run deleted tag'
[ -d "$repositories/dry/_layers" ] || fail 'dry run deleted repository metadata'
[ -f "$used/dry/$hex_a" ] || fail 'dry run deleted digest marker'
[ -f "$used/absent/$hex_b" ] || fail 'dry run deleted orphan marker'
grep -q 'naoki-reaper: would-delete dry:old' "$test_tmp/reap.log" || fail 'dry run did not log decision'
expect_summary 0 1 1
REAPER_DRY_RUN=0
printf 'ok 7 - dry run logs decisions without deleting anything\n'

reset_tree
make_tag naoki expired "$hex_a" 100
make_tag naoki/dev/builder-test fresh "$hex_b" 1
make_marker naoki "$hex_a" 100
make_marker naoki/dev/builder-test "$hex_b" 1
reap
[ -d "$repositories/naoki" ] || fail 'ancestor namespace deleted'
[ ! -e "$repositories/naoki/_manifests" ] || fail 'ancestor manifests kept'
[ ! -e "$repositories/naoki/_layers" ] || fail 'ancestor layers kept'
[ ! -e "$repositories/naoki/_uploads" ] || fail 'ancestor uploads kept'
[ -f "$repositories/naoki/dev/builder-test/_manifests/tags/fresh/current/link" ] || fail 'fresh nested repository deleted'
[ ! -e "$used/naoki/$hex_a" ] || fail 'expired ancestor marker kept'
[ -f "$used/naoki/dev/builder-test/$hex_b" ] || fail 'nested repository marker deleted'
expect_summary 1 1 1
printf 'ok 8 - expired ancestor cleanup preserves fresh nested repositories\n'

reset_tree
for method in PUT PATCH POST DELETE; do
    rm -f "$ROOT/_naoki_reaper/last-write"
    access_log "$method" /v2/upload/blobs/uploads/session 404 | sh "$script" --track
    [ -f "$ROOT/_naoki_reaper/last-write" ] || fail "$method did not mark a write"
done
access_log PUT "/v2/pushed/manifests/sha256:$hex_a" 201 | sh "$script" --track
[ -f "$used/pushed/$hex_a" ] || fail 'PUT by digest did not mark usage'
printf 'ok 9 - all write methods mark activity, and PUT by digest marks usage\n'

mkdir -p "$test_tmp/bin"
cat > "$test_tmp/bin/registry" <<'EOF'
#!/bin/sh
case "$1" in
    serve)
        [ "${MOCK_EXIT:-0}" = 0 ] || exit 0
        printf '%s\n' "$$" > "$ROOT/mock-registry-pid"
        mock_sleep=
        trap 'kill "$mock_sleep" 2>/dev/null || :; wait "$mock_sleep" 2>/dev/null || :; rm -f "$ROOT/mock-registry-pid"; printf "stop\n" >> "$MOCK_EVENTS"; exit 0' TERM INT
        printf 'registry stdout unchanged\n'
        printf 'registry stderr unchanged\n' >&2
        printf 'start\n' >> "$MOCK_EVENTS"
        while :; do
            sleep 1 &
            mock_sleep=$!
            wait "$mock_sleep" || :
        done
        ;;
    garbage-collect)
        [ ! -e "$ROOT/mock-registry-pid" ] || exit 20
        [ "$2" = --delete-untagged ] || exit 21
        [ "$3" = /etc/distribution/config.yml ] || exit 22
        printf 'gc\n' >> "$MOCK_EVENTS"
        ;;
    *) exit 23 ;;
esac
EOF
chmod +x "$test_tmp/bin/registry"
PATH=$test_tmp/bin:$PATH
MOCK_EVENTS=$test_tmp/events
export PATH MOCK_EVENTS

wait_for_log() {
    wait_seconds=0
    until grep -q "$1" "$test_tmp/supervisor.log"; do
        [ "$wait_seconds" -lt 10 ] || fail "timed out waiting for $1"
        sleep 1
        wait_seconds=$((wait_seconds + 1))
    done
}

start_supervisor() {
    : > "$MOCK_EVENTS"
    REAPER_FIRST_DELAY=0 REAPER_INTERVAL=3600 sh "$script" > "$test_tmp/supervisor.log" 2>&1 &
    supervisor_pid=$!
}

stop_supervisor() {
    kill -TERM "$supervisor_pid" || fail 'supervisor exited before TERM'
    wait "$supervisor_pid" || fail 'supervisor did not exit zero on TERM'
    supervisor_pid=
}

reset_tree
make_tag collected old "$hex_a" 100
: > "$MOCK_EVENTS"
REAPER_GC=1 sh "$script" --reap-once > "$test_tmp/reap.log"
[ "$(cat "$MOCK_EVENTS")" = gc ] || fail 'explicit one-shot GC did not run'
make_tag dry-gc old "$hex_b" 100
: > "$MOCK_EVENTS"
REAPER_DRY_RUN=1 REAPER_GC=1 sh "$script" --reap-once > "$test_tmp/reap.log"
[ ! -s "$MOCK_EVENTS" ] || fail 'dry run invoked GC'
[ -f "$repositories/dry-gc/_manifests/tags/old/current/link" ] || fail 'dry run with GC opt-in deleted a tag'
printf 'ok 10 - one-shot GC runs only when requested\n'

reset_tree
make_tag supervised old "$hex_a" 100
start_supervisor
wait_for_log 'naoki-reaper: tags_kept=0 tags_deleted=1 repos_deleted=1'
wait_seconds=0
while [ "$(grep -c '^start$' "$MOCK_EVENTS")" -lt 2 ]; do
    [ "$wait_seconds" -lt 10 ] || fail 'registry did not restart after GC'
    sleep 1
    wait_seconds=$((wait_seconds + 1))
done
stop_supervisor
printf 'start\nstop\ngc\nstart\nstop\n' > "$test_tmp/expected"
cmp -s "$test_tmp/expected" "$MOCK_EVENTS" || fail 'registry stop/GC/restart ordering is wrong'
[ "$(grep -c '^registry stdout unchanged$' "$test_tmp/supervisor.log")" -eq 2 ] || fail 'stdout was not copied unchanged'
[ "$(grep -c '^registry stderr unchanged$' "$test_tmp/supervisor.log")" -eq 2 ] || fail 'stderr was not copied unchanged'
printf 'ok 11 - supervisor stops before GC, restarts, copies logs and handles TERM\n'

reset_tree
mkdir -p "$ROOT/_naoki_reaper"
touch "$ROOT/_naoki_reaper/last-write"
start_supervisor
wait_for_log 'recent write; retrying in 900s'
stop_supervisor
printf 'start\nstop\n' > "$test_tmp/expected"
cmp -s "$test_tmp/expected" "$MOCK_EVENTS" || fail 'quiet check stopped or collected an active registry'
printf 'ok 12 - recent writes defer reaping without restarting the registry\n'

reset_tree
make_tag dry-supervisor old "$hex_a" 100
REAPER_DRY_RUN=1
start_supervisor
wait_for_log 'naoki-reaper: would-delete dry-supervisor:old'
stop_supervisor
printf 'start\nstop\n' > "$test_tmp/expected"
cmp -s "$test_tmp/expected" "$MOCK_EVENTS" || fail 'supervisor dry run stopped registry or ran GC'
[ -f "$repositories/dry-supervisor/_manifests/tags/old/current/link" ] || fail 'supervisor dry run deleted tag'
REAPER_DRY_RUN=0
printf 'ok 13 - supervisor dry run keeps the registry running and skips GC\n'

reset_tree
MOCK_EXIT=1
export MOCK_EXIT
start_supervisor
wait_for_log 'registry or tracker exited unexpectedly'
if wait "$supervisor_pid"; then
    fail 'supervisor returned zero after registry exited on its own'
fi
supervisor_pid=
printf 'ok 14 - registry exit, even zero, makes the supervisor fail\n'

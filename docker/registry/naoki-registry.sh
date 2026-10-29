#!/bin/sh

ROOT=${ROOT:-/var/lib/registry}
ROOT=${ROOT%/}
CONFIG=/etc/distribution/config.yml
REAPER_FIRST_DELAY=${REAPER_FIRST_DELAY:-600}
REAPER_INTERVAL=${REAPER_INTERVAL:-21600}
REAPER_QUIET_MINUTES=${REAPER_QUIET_MINUTES:-10}
REAPER_MAX_AGE_HOURS=${REAPER_MAX_AGE_HOURS:-72}
REAPER_DRY_RUN=${REAPER_DRY_RUN:-0}
repositories=$ROOT/docker/registry/v2/repositories
used=$ROOT/_naoki_reaper/used
last_write=$ROOT/_naoki_reaper/last-write

mtime() {
    stat -c %Y "$1" 2>/dev/null || stat -f %m "$1"
}

valid_repo() {
    case "$1" in
        ''|/*|*/|*[!a-z0-9._/-]*) return 1 ;;
    esac
    case "/$1/" in
        *'//'*|*'/./'*|*'/../'*) return 1 ;;
    esac
}

track() {
    while IFS= read -r track_line || [ -n "$track_line" ]; do
        if [ "$1" = 1 ]; then
            printf '%s\n' "$track_line" || return 1
        fi
        case "$track_line" in
            *\"*\"*) ;;
            *) continue ;;
        esac
        track_request=${track_line#*\"}
        track_response=${track_request#*\"}
        track_request=${track_request%%\"*}
        IFS=' ' read -r track_method track_path _ <<EOF
$track_request
EOF
        IFS=' ' read -r track_status _ <<EOF
$track_response
EOF
        track_path=${track_path%%\?*}
        case "$track_path" in
            /v2/*) ;;
            *) continue ;;
        esac
        case "$track_method" in
            PUT|PATCH|POST|DELETE)
                mkdir -p "$ROOT/_naoki_reaper" || return 1
                touch "$last_write" || return 1
                ;;
        esac
        case "$track_method:$track_status" in
            GET:2[0-9][0-9]|HEAD:2[0-9][0-9]|PUT:2[0-9][0-9]) ;;
            *) continue ;;
        esac
        case "$track_path" in
            /v2/*/manifests/*) ;;
            *) continue ;;
        esac
        track_manifest=${track_path#/v2/}
        track_repo=${track_manifest%/manifests/*}
        track_ref=${track_manifest##*/manifests/}
        valid_repo "$track_repo" || continue
        case "$track_ref" in
            sha256:*) track_digest=$track_ref ;;
            ''|.|..|*[!a-zA-Z0-9_.-]*) continue ;;
            *)
                track_digest=$(cat "$repositories/$track_repo/_manifests/tags/$track_ref/current/link" 2>/dev/null) || continue
                ;;
        esac
        case "$track_digest" in
            sha256:*) track_hex=${track_digest#sha256:} ;;
            *) continue ;;
        esac
        case "$track_hex" in
            ''|*[!0-9a-fA-F]*) continue ;;
        esac
        mkdir -p "$used/$track_repo" || return 1
        touch "$used/$track_repo/$track_hex" || return 1
    done
}

size_kib() {
    if [ -d "$ROOT" ]; then
        du -sk "$ROOT" | awk '{print $1}'
    else
        printf '0\n'
    fi
}

reap_once() {
    reap_before=$(size_kib) || return 1
    reap_cutoff=$(($(date +%s) - REAPER_MAX_AGE_HOURS * 3600))
    reap_kept=0
    reap_deleted=0
    reap_repos=0
    reap_rc=0
    reap_manifests=
    if [ -d "$repositories" ]; then
        reap_manifests=$(find "$repositories" -type d -name _manifests -prune -print) || return 1
    fi
    while IFS= read -r reap_manifest; do
        [ -n "$reap_manifest" ] || continue
        reap_repo_dir=${reap_manifest%/_manifests}
        reap_repo=${reap_repo_dir#"$repositories/"}
        reap_repo_kept=0
        for reap_tag_dir in "$reap_manifest/tags/"*; do
            [ -d "$reap_tag_dir" ] || continue
            reap_link=$reap_tag_dir/current/link
            # Keep incomplete tags conservatively: their push time is unknown.
            if [ ! -f "$reap_link" ]; then
                reap_kept=$((reap_kept + 1))
                reap_repo_kept=$((reap_repo_kept + 1))
                continue
            fi
            reap_last_used=$(mtime "$reap_link") || return 1
            reap_digest=$(cat "$reap_link") || return 1
            case "$reap_digest" in
                sha256:*) reap_hex=${reap_digest#sha256:} ;;
                *) reap_hex= ;;
            esac
            case "$reap_hex" in
                ''|*[!0-9a-fA-F]*) ;;
                *)
                    if [ -f "$used/$reap_repo/$reap_hex" ]; then
                        reap_marker_time=$(mtime "$used/$reap_repo/$reap_hex") || return 1
                        if [ "$reap_marker_time" -gt "$reap_last_used" ]; then
                            reap_last_used=$reap_marker_time
                        fi
                    fi
                    ;;
            esac
            if [ "$reap_last_used" -lt "$reap_cutoff" ]; then
                reap_deleted=$((reap_deleted + 1))
                reap_tag=${reap_tag_dir##*/}
                if [ "$REAPER_DRY_RUN" = 1 ]; then
                    printf 'naoki-reaper: would-delete %s:%s\n' "$reap_repo" "$reap_tag"
                else
                    rm -rf "$reap_tag_dir" || return 1
                    printf 'naoki-reaper: deleted %s:%s\n' "$reap_repo" "$reap_tag"
                fi
            else
                reap_kept=$((reap_kept + 1))
                reap_repo_kept=$((reap_repo_kept + 1))
            fi
        done
        if [ "$reap_repo_kept" -eq 0 ]; then
            reap_repos=$((reap_repos + 1))
            if [ "$REAPER_DRY_RUN" != 1 ]; then
                # A namespace can also contain other repositories; remove only its metadata.
                rm -rf "$reap_manifest" "$reap_repo_dir/_layers" "$reap_repo_dir/_uploads" || return 1
                reap_parent=$reap_repo_dir
                while [ "$reap_parent" != "$repositories" ]; do
                    rmdir "$reap_parent" 2>/dev/null || break
                    reap_parent=${reap_parent%/*}
                done
            fi
        fi
    done <<EOF
$reap_manifests
EOF
    if [ "$REAPER_DRY_RUN" != 1 ]; then
        if [ "$1" = 1 ]; then
            registry garbage-collect --delete-untagged "$CONFIG" &
            gc_pid=$!
            wait "$gc_pid" || reap_rc=$?
            gc_pid=
        fi
        if [ -d "$used" ]; then
            reap_markers=$(find "$used" -type f) || return 1
            while IFS= read -r reap_marker; do
                [ -n "$reap_marker" ] || continue
                reap_marker_repo=${reap_marker%/*}
                reap_marker_repo=${reap_marker_repo#"$used/"}
                if [ ! -d "$repositories/$reap_marker_repo/_manifests" ]; then
                    rm -f "$reap_marker" || return 1
                fi
            done <<EOF
$reap_markers
EOF
        fi
    fi
    reap_after=$(size_kib) || return 1
    printf 'naoki-reaper: tags_kept=%s tags_deleted=%s repos_deleted=%s before_kib=%s after_kib=%s dry_run=%s\n' \
        "$reap_kept" "$reap_deleted" "$reap_repos" "$reap_before" "$reap_after" "$REAPER_DRY_RUN"
    return "$reap_rc"
}

pause_one_second() {
    sleep 1 &
    sleeper_pid=$!
    wait "$sleeper_pid" || :
    sleeper_pid=
}

stop_child() {
    stop_pid=$1
    kill -TERM "$stop_pid" 2>/dev/null || :
    stop_seconds=0
    while kill -0 "$stop_pid" 2>/dev/null; do
        if [ "$stop_seconds" -ge 30 ]; then
            kill -KILL "$stop_pid" 2>/dev/null || :
            break
        fi
        pause_one_second
        stop_seconds=$((stop_seconds + 1))
    done
    wait "$stop_pid" 2>/dev/null || :
}

start_registry() {
    track 1 < "$log_fifo" &
    tracker_pid=$!
    registry serve "$CONFIG" > "$log_fifo" 2>&1 &
    registry_pid=$!
}

stop_registry() {
    if [ -n "$registry_pid" ]; then
        stop_child "$registry_pid"
        registry_pid=
    fi
    # Drain completed requests before making deletion decisions.
    if [ -n "$tracker_pid" ]; then
        wait "$tracker_pid"
        stop_tracker_rc=$?
        tracker_pid=
        return "$stop_tracker_rc"
    fi
}

shutdown() {
    trap '' TERM INT
    if [ -n "$sleeper_pid" ]; then
        kill "$sleeper_pid" 2>/dev/null || :
        wait "$sleeper_pid" 2>/dev/null || :
        sleeper_pid=
    fi
    if [ -n "$gc_pid" ]; then
        stop_child "$gc_pid"
    fi
    stop_registry
    rm -rf "$runtime_dir"
    exit "$1"
}

quiet() {
    [ -f "$last_write" ] || return 0
    quiet_time=$(mtime "$last_write") || return 1
    [ "$(($(date +%s) - quiet_time))" -ge "$((REAPER_QUIET_MINUTES * 60))" ]
}

supervise() {
    runtime_dir=$(mktemp -d "${TMPDIR:-/tmp}/naoki-registry.XXXXXX") || return 1
    log_fifo=$runtime_dir/logs
    mkfifo "$log_fifo" || { rm -rf "$runtime_dir"; return 1; }
    registry_pid=
    tracker_pid=
    gc_pid=
    sleeper_pid=
    trap 'shutdown 0' TERM INT
    start_registry
    next_reap=$(($(date +%s) + REAPER_FIRST_DELAY))
    while :; do
        if ! kill -0 "$registry_pid" 2>/dev/null || ! kill -0 "$tracker_pid" 2>/dev/null; then
            printf 'naoki-reaper: registry or tracker exited unexpectedly\n' >&2
            shutdown 1
        fi
        if [ "$(date +%s)" -ge "$next_reap" ]; then
            if ! quiet; then
                printf 'naoki-reaper: recent write; retrying in 900s\n'
                next_reap=$(($(date +%s) + 900))
            elif [ "$REAPER_DRY_RUN" = 1 ]; then
                reap_once 0 || printf 'naoki-reaper: dry run failed\n' >&2
                next_reap=$(($(date +%s) + REAPER_INTERVAL))
            else
                stop_registry || shutdown 1
                # A write may have completed between the quiet check and shutdown.
                if quiet; then
                    reap_once 1 || printf 'naoki-reaper: reap failed\n' >&2
                    next_reap=$(($(date +%s) + REAPER_INTERVAL))
                else
                    printf 'naoki-reaper: recent write during shutdown; retrying in 900s\n'
                    next_reap=$(($(date +%s) + 900))
                fi
                start_registry
            fi
        fi
        pause_one_second
    done
}

case "${1:-}" in
    --track) track 0 ;;
    --reap-once)
        CONFIG=${2:-$CONFIG}
        reap_once "${REAPER_GC:-0}"
        ;;
    *)
        CONFIG=${1:-$CONFIG}
        supervise
        ;;
esac

package environments

import "fmt"

const procProbeHelpers = `
tcp_file=${NAOKI_PROC_NET_TCP:-/proc/net/tcp}
tcp6_file=${NAOKI_PROC_NET_TCP6:-/proc/net/tcp6}
classify_address() {
  probe_family=$1
  probe_address=$2
  if [ "$probe_family" = tcp ]; then
    case "$probe_address" in
      00000000) probe_class=wildcard ;;
      0100007F) probe_class=loopback ;;
      *) probe_class=other ;;
    esac
  else
    case "$probe_address" in
      00000000000000000000000000000000) probe_class=wildcard ;;
      00000000000000000000000001000000|0000000000000000FFFF00000100007F) probe_class=loopback ;;
      *) probe_class=other ;;
    esac
  fi
}
`

// ListeningState returns a POSIX shell script that prints wildcard, loopback,
// or none for TCP listeners on port. Tests and constrained runtimes may point
// it at alternate proc files with NAOKI_PROC_NET_TCP and NAOKI_PROC_NET_TCP6.
func ListeningState(port int) string {
	return procProbeHelpers + fmt.Sprintf(`
probe_port=$(printf '%%04X' %d)
probe_wildcard=false
probe_loopback=false
probe_other=false
scan_state_file() {
  probe_family=$1
  probe_file=$2
  [ -r "$probe_file" ] || return
  while read -r probe_slot probe_local probe_remote probe_state probe_rest; do
    [ "$probe_state" = 0A ] || continue
    probe_local_port=${probe_local##*:}
    [ "$probe_local_port" = "$probe_port" ] || continue
    probe_address=${probe_local%%:*}
    classify_address "$probe_family" "$probe_address"
    case "$probe_class" in
      wildcard) probe_wildcard=true ;;
      loopback) probe_loopback=true ;;
      other) probe_other=true ;;
    esac
  done < "$probe_file"
}
scan_state_file tcp "$tcp_file"
scan_state_file tcp6 "$tcp6_file"
if [ "$probe_wildcard" = true ]; then
  printf 'wildcard\n'
elif [ "$probe_loopback" = true ] && [ "$probe_other" = false ]; then
  printf 'loopback\n'
else
  printf 'none\n'
fi
`, port)
}

// ListeningPorts returns a POSIX shell script that lists deduplicated TCP
// listeners as decimal-port(bind-class), separated by spaces.
func ListeningPorts() string {
	return procProbeHelpers + `
wildcard_ports=
loopback_ports=
other_ports=
add_probe_port() {
  probe_list=$1
  probe_value=$2
  case " $probe_list " in
    *" $probe_value "*) printf '%s' "$probe_list" ;;
    *) printf '%s' "$probe_list $probe_value" ;;
  esac
}
scan_ports_file() {
  probe_family=$1
  probe_file=$2
  [ -r "$probe_file" ] || return
  while read -r probe_slot probe_local probe_remote probe_state probe_rest; do
    [ "$probe_state" = 0A ] || continue
    probe_address=${probe_local%%:*}
    probe_local_port=${probe_local##*:}
    classify_address "$probe_family" "$probe_address"
    case "$probe_class" in
      wildcard) wildcard_ports=$(add_probe_port "$wildcard_ports" "$probe_local_port") ;;
      loopback) loopback_ports=$(add_probe_port "$loopback_ports" "$probe_local_port") ;;
      other) other_ports=$(add_probe_port "$other_ports" "$probe_local_port") ;;
    esac
  done < "$probe_file"
}
scan_ports_file tcp "$tcp_file"
scan_ports_file tcp6 "$tcp6_file"
probe_output=
for probe_hex in $wildcard_ports; do
  probe_decimal=$(printf '%d' "0x$probe_hex")
  probe_output="$probe_output $probe_decimal(wildcard)"
done
for probe_hex in $loopback_ports; do
  case " $wildcard_ports " in *" $probe_hex "*) continue ;; esac
  probe_decimal=$(printf '%d' "0x$probe_hex")
  probe_output="$probe_output $probe_decimal(loopback)"
done
for probe_hex in $other_ports; do
  case " $wildcard_ports $loopback_ports " in *" $probe_hex "*) continue ;; esac
  probe_decimal=$(printf '%d' "0x$probe_hex")
  probe_output="$probe_output $probe_decimal(other)"
done
printf '%s\n' "${probe_output# }"
`
}

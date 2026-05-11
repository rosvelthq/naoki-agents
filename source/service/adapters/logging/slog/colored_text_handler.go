package slogadapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"time"

	"golang.org/x/term"
)

// ColoredTextHandlerOptions configures [NewColoredTextHandler].
type ColoredTextHandlerOptions struct {
	// Level is the minimum level to log. Default is [slog.LevelDebug].
	Level slog.Leveler
	// NoColor disables ANSI sequences. When false, color is used only if the writer is a TTY.
	NoColor bool
	// TimeFormat is passed to [time.Time.Format]. Default is [time.StampMilli].
	TimeFormat string
}

const (
	ansiReset       = "\033[0m"
	ansiDim         = "\033[2m"
	ansiWhite       = "\033[97m"
	ansiBoldMutedFG = "\033[1;90m" // bold bright-black (muted labels TGS:/MSG:/CTX:)
	sectionIndent   = " "          // left margin for TGS/MSG/CTX lines
)

// softBoldLevel is bold + softer hue for the [DBG]/[INF]/… token in the header.
func softBoldLevel(level slog.Level) string {
	switch {
	case level < slog.LevelInfo:
		return "\033[1;36m" // bold cyan
	case level < slog.LevelWarn:
		return "\033[1;32m" // bold green
	case level < slog.LevelError:
		return "\033[1;33m" // bold yellow
	default:
		return "\033[1;31m" // bold red
	}
}

func keyColorForLevel(level slog.Level) string {
	switch {
	case level < slog.LevelInfo:
		return "\033[36m" // cyan — debug
	case level < slog.LevelWarn:
		return "\033[32m" // green — info
	case level < slog.LevelError:
		return "\033[33m" // yellow — warn
	default:
		return "\033[31m" // red — error
	}
}

func levelLabel(level slog.Level) string {
	switch {
	case level < slog.LevelInfo:
		return "DBG"
	case level < slog.LevelWarn:
		return "INF"
	case level < slog.LevelError:
		return "WRN"
	default:
		return "ERR"
	}
}

func writerIsTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// NewColoredTextHandler formats Entry JSON as two lines: "[INF] time\r\n" then one indented
// line " TGS:… MSG:… CTX:…" (bold muted labels, default-fg values). Non-Entry: same header + one body line.
func NewColoredTextHandler(w io.Writer, opts *ColoredTextHandlerOptions) slog.Handler {
	o := ColoredTextHandlerOptions{}
	if opts != nil {
		o = *opts
	}
	if o.Level == nil {
		o.Level = slog.LevelDebug
	}
	if o.TimeFormat == "" {
		o.TimeFormat = time.StampMilli
	}
	noColor := o.NoColor || !writerIsTTY(w)
	return &coloredTextHandler{
		w:         w,
		mu:        &sync.Mutex{},
		opts:      o,
		noColor:   noColor,
		groupPref: "",
	}
}

type coloredTextHandler struct {
	w         io.Writer
	mu        *sync.Mutex
	opts      ColoredTextHandlerOptions
	noColor   bool
	groupPref string
	attrs     []slog.Attr
}

func (h *coloredTextHandler) clone() *coloredTextHandler {
	c := *h
	return &c
}

func (h *coloredTextHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.opts.Level.Level()
}

func (h *coloredTextHandler) Handle(_ context.Context, r slog.Record) error {
	var buf bytes.Buffer

	type wireEntry struct {
		Level   string                    `json:"level"`
		Message string                    `json:"message"`
		Tags    []string                  `json:"tags"`
		Context map[string]map[string]any `json:"context"`
	}

	var wire wireEntry
	parsed := json.Unmarshal([]byte(r.Message), &wire) == nil && len(r.Message) > 0 && r.Message[0] == '{'
	expanded := parsed && (wire.Level != "" || wire.Message != "" ||
		len(wire.Tags) > 0 || (wire.Context != nil && len(wire.Context) > 0))

	lbl := levelLabel(r.Level)
	if h.noColor {
		buf.WriteByte('[')
		buf.WriteString(lbl)
		buf.WriteString("]")
	} else {
		buf.WriteString(softBoldLevel(r.Level))
		buf.WriteByte('[')
		buf.WriteString(lbl)
		buf.WriteString("]")
		buf.WriteString(ansiReset)
	}

	if !r.Time.IsZero() {
		buf.WriteByte(' ')
		if h.noColor {
			buf.WriteString(r.Time.Format(h.opts.TimeFormat))
		} else {
			buf.WriteString(ansiDim)
			buf.WriteString(r.Time.Format(h.opts.TimeFormat))
			buf.WriteString(ansiReset)
		}
	}

	for _, a := range h.attrs {
		buf.WriteByte(' ')
		h.appendAttr(&buf, r.Level, h.groupPref, a)
	}
	r.Attrs(func(a slog.Attr) bool {
		buf.WriteByte(' ')
		h.appendAttr(&buf, r.Level, h.groupPref, a)
		return true
	})

	buf.WriteString("\r\n")

	if expanded {
		tags := wire.Tags
		if tags == nil {
			tags = []string{}
		}
		tagsJSON, _ := json.Marshal(tags)
		ctx := any(wire.Context)
		if wire.Context == nil {
			ctx = map[string]map[string]any{}
		}
		ctxJSON, _ := json.Marshal(ctx)
		buf.WriteString(sectionIndent)
		h.writeSectionField(&buf, "TGS: ", string(tagsJSON))
		buf.WriteByte(' ')
		h.writeSectionField(&buf, "MSG: ", wire.Message)
		buf.WriteByte(' ')
		h.writeSectionField(&buf, "CTX: ", string(ctxJSON))
		buf.WriteByte('\n')
	} else {
		h.writeDefaultBodyLine(&buf, r.Message, "\n")
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := h.w.Write(buf.Bytes())
	return err
}

// writeSectionField writes label (bold+muted when colored) then value in default foreground.
func (h *coloredTextHandler) writeSectionField(buf *bytes.Buffer, label, value string) {
	if h.noColor {
		buf.WriteString(label)
		buf.WriteString(value)
		return
	}
	buf.WriteString(ansiBoldMutedFG)
	buf.WriteString(label)
	buf.WriteString(ansiReset)
	buf.WriteString(value)
}

// writeDefaultBodyLine writes an indented payload line (default fg), for non-Entry messages.
func (h *coloredTextHandler) writeDefaultBodyLine(buf *bytes.Buffer, content, lineEnd string) {
	buf.WriteString(sectionIndent)
	buf.WriteString(content)
	buf.WriteString(lineEnd)
}

func (h *coloredTextHandler) appendAttr(buf *bytes.Buffer, lvl slog.Level, prefix string, attr slog.Attr) {
	switch attr.Value.Kind() {
	case slog.KindGroup:
		attrs := attr.Value.Group()
		sub := prefix
		if attr.Key != "" {
			sub = prefix + attr.Key + "."
		}
		for i := range attrs {
			h.appendAttr(buf, lvl, sub, attrs[i])
		}
		return
	}

	key := prefix + attr.Key
	val := attrStringValue(attr.Value)

	if h.noColor {
		buf.WriteString(key)
		buf.WriteByte('=')
		buf.WriteString(val)
		return
	}

	buf.WriteString(keyColorForLevel(lvl))
	buf.WriteString(key)
	buf.WriteString(ansiReset)
	buf.WriteByte('=')
	buf.WriteString(ansiWhite)
	buf.WriteString(val)
	buf.WriteString(ansiReset)
}

func attrStringValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindString:
		return strconv.Quote(v.String())
	case slog.KindInt64:
		return strconv.FormatInt(v.Int64(), 10)
	case slog.KindUint64:
		return strconv.FormatUint(v.Uint64(), 10)
	case slog.KindFloat64:
		return strconv.FormatFloat(v.Float64(), 'g', -1, 64)
	case slog.KindBool:
		return strconv.FormatBool(v.Bool())
	case slog.KindDuration:
		return strconv.Quote(v.Duration().String())
	case slog.KindTime:
		return strconv.Quote(v.Time().Format(time.RFC3339Nano))
	case slog.KindAny:
		return strconv.Quote(fmt.Sprint(v.Any()))
	default:
		return strconv.Quote(v.String())
	}
}

func (h *coloredTextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	c := h.clone()
	c.attrs = append(append([]slog.Attr{}, h.attrs...), attrs...)
	return c
}

func (h *coloredTextHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := h.clone()
	c.groupPref = h.groupPref + name + "."
	return c
}

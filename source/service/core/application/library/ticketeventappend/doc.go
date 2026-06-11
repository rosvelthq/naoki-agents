// Package ticketeventappend holds cross-module payload codecs for tkt_events.
// Subfolder slug = ticketevent.Kind lower case, underscores removed.
//
// Each package exports Payload + Decode (+ read helpers). Append requests live
// next to their single writer (apply or notifier). Writes use
// TicketEventAppendService; reads use TicketEventRepository.
package ticketeventappend

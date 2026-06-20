// Package ticketcontext is the single read gate for ticket board data in agent jobs.
// All naoki_* tools and optional analyzer reads must go through ResolveTicket and loaders here.
package ticketcontext

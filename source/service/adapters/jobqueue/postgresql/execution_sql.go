package postgresql

// executionPayloadTicketIDExpr returns payload field(s) that hold the ticket
// id as text (canonical ticket_id or legacy tickets[0]).
func executionPayloadTicketIDExpr(jobAlias string) string {
	return `COALESCE(NULLIF(` + jobAlias + `.payload->>'ticket_id', ''), ` + jobAlias + `.payload->'tickets'->>0)`
}

// executionTicketJoinCondition matches a ticket row to a job payload without
// casting payload text to uuid — invalid values simply fail to join.
func executionTicketJoinCondition(jobAlias, ticketAlias string) string {
	return ticketAlias + `.organization_id = ` + jobAlias + `.organization_id AND ` +
		ticketAlias + `.id::text = ` + executionPayloadTicketIDExpr(jobAlias)
}

// executionOrgRunningCountSubquery counts RUNNING TICKETS_EXECUTION jobs for
// the organization resolved from candidateOrgAlias (prj_projects row).
func executionOrgRunningCountSubquery(candidateOrgAlias string) string {
	return `
	SELECT COUNT(*) FROM orc_jobs AS or_
	JOIN tkt_tickets AS ot ON ` + executionTicketJoinCondition("or_", "ot") + `
	JOIN tkt_trackers AS ott ON ott.organization_id = ot.organization_id AND ott.id = ot.ticket_tracker_id
	JOIN prj_projects AS op ON op.organization_id = ott.organization_id AND op.id = ott.project_id
	WHERE or_.status = 'RUNNING'
	  AND or_.kind = 'TICKETS_EXECUTION'
	  AND op.organization_id = ` + candidateOrgAlias + `.organization_id`
}

---
key: help/environment-variables
scope: PLATFORM
kind: FAQ
nature: STATIC
audience: [assistant]
tags: [environment, variables, secrets]
evidence: [desktop-project-settings-environment, desktop-ticket-config]
visibility: public
public_summary: "Where development variables are set and how ticket values override them."
---
# Where do I set environment variables and secrets?

In a project's settings, add development variables for the linked repository. Tickets inherit those values. In the ticket's Config tab, you can set development values for that ticket that override the project values. Sensitive values are one-way: their value is not shown after it is saved.

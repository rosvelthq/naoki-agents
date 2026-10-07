---
key: help/preview-failure
scope: PLATFORM
kind: FAQ
nature: STATIC
audience: [assistant]
tags: [preview, environment, variables]
evidence: [desktop-environment-error, desktop-repository-setup]
visibility: public
public_summary: "What to do when preview setup or startup fails."
---
# What should I do if preview says it is setting up the environment or fails?

Wait while setup is queued or analyzing. If Rosvelt reports missing environment variables or secrets, add the named values in the project's settings and start the preview again. If the message says the repository image has not built yet, wait for the first build to succeed and then start preview again. Other errors should be shared with the project team along with the visible error message.

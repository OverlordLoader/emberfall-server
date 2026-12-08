# Emberfall server cancellation authorization

Henry requested thorough completion with Muse on December 7, 2026. The client
review found an actual server ownership gap. Codex owns this isolated branch;
Muse reviews independently. Base: 9489125d49115138fa882f70de177137ed560340.

IN_SCOPE: authenticated cancel handler/store path, real PostgreSQL regression
checks and free public Ubuntu CI. No deployment, live database, secrets, paid
services, unrelated endpoint rewrites, or main merge. Existing 50% refund rule
and JSON contract stay unchanged. Scratch only in .ai/tmp/.

Acceptance: a nonowner cannot cancel/refund/change a queue; owner succeeds once;
concurrent repeat cancels refund once; build/vet/tests pass against actual Go.

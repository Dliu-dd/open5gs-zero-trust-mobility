# Routes
5g | docs/00-overview.md, PacketRusher, IIS 501000, Zero Trust, mobility, availability, handover, Open5GS, free5GC, SBI, PEP, PDP, UERANSIM | 5g.md
deployment | lab setup, topology, dependencies, limitations | deployment.md
development | sync.sh, PDP, PEP, API, remote build, tests | development.md
workspace | scope, discovery, search | workspace.md

# Write
- One route per topic: topic | keywords | relative path
- One fact per line in <topic>.md. Keep only applicable fields:
  - decision → reason + constraint
  - tool / script → when + prerequisites + exact invocation + expected result + side effects
  - failure → cause + fix + verification
  - handoff → blocker + next action + completion check. Remove when resolved.
- Keep reusable agent-only scripts in scripts/. Link existing tools by path. Use workspace-relative commands.
- Merge by topic across agents. Replace stale facts. Mark unverified claims. Skip transcripts, raw output, secrets and personal data.

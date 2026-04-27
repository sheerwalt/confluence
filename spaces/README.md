# Per-space context files

The `confluence-review` skill reads `spaces/<SPACEKEY>.md` at the start of a review to apply a reviewer's lens specific to that space. Different spaces host different kinds of content (RFCs, runbooks, meeting notes, onboarding), and a single default lens misses nuances.

## How to add one

1. Copy `EXAMPLE.md` to `<SPACEKEY>.md` (e.g., `DEV.md`, `ARCH.md`)
2. Fill in the sections (Purpose, Content Types, Naming / Organization Conventions, Review Lens)
3. Commit the file to this repo

The skill reads these at review time. Commit them so they're portable across users of the tool.

## Current space files

- `EXAMPLE.md` — template only, not a real space

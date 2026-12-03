# Random Issue IDs with repo-aware collision avoidance

Issue IDs are short random strings with no central allocator: no server, no CI job, no incremental numbers. The CLI avoids collisions by looking at the repository before it picks an ID.

The CLI builds the set of known IDs from the working tree, every local and remote-tracking branch, and every Issue file ever added in history. It sizes the ID from the number of known IDs so the chance of hitting an existing ID stays at or below 0.1 percent. It draws candidates from the operating system's secure random source and rejects any candidate that equals a known ID or is a prefix of one, or has one as a prefix.

We rejected incremental numbers assigned by a server or a CI job. Both reintroduce infrastructure and a network dependency into a tracker whose point is to need none, and a creation-time server breaks offline use and Agent sandboxes. We rejected deriving the ID from time or content because two parallel Agents with the same input would generate the same ID.

Consequence: two clones that are offline from each other can still create the same ID, with a small probability. Git will not report a conflict because filenames also contain a slug. The `validate` command detects duplicates, and `reid` repairs one of them. IDs already cited in commit messages cannot be rewritten, which is why the repair is rare and explicit.

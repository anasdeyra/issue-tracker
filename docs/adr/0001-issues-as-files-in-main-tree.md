# Issues are Markdown files in the main tree

Issues are stored as one Markdown file each (YAML frontmatter plus body) under a directory in the product repository, committed on ordinary branches. Issue IDs are short random strings so two branches can create Issues without colliding on merge.

We chose this over an orphan `issues` branch and over git notes/refs. Files in the main tree travel with the code, are reviewed in pull requests, can be read and edited by Agents with no API, and let an Issue be closed in the same commit that fixes it. The cost is that Issue Status is per-branch and can diverge until branches merge. We accept that.

A second cost: two branches that both append a Comment to the same Issue produce a merge conflict, because both add lines at the end of the same file. We accept that too. The resolution is always to keep both Comments, and `validate` confirms the result. Storing each Comment in its own file would avoid the conflict but would turn an Issue into a directory, which makes the format harder for Agents to read and write.

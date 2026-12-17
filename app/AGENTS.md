<!-- intent-skills:start -->
## Skill Loading

Use the repository’s installed Intent. If it is unavailable, report the missing dependency instead of downloading a replacement.
Before editing files for a substantial task:
- Run `npm run intent -- list` from the workspace root to see available local skills.
- If a listed skill matches the task, run `npm run intent -- load <package>#<skill>` before changing files.
- `npm exec --no -- intent` is shadowed by the `@tanstack/devtools` bin shim; the `intent` npm script calls the Intent CLI directly.
- Use the loaded `SKILL.md` guidance while making the change.
- Monorepos: when working across packages, run the skill check from the workspace root and prefer the local skill for the package being changed.
- Multiple matches: prefer the most specific local skill for the package or concern you are changing; load additional skills only when the task spans multiple packages or concerns.
<!-- intent-skills:end -->

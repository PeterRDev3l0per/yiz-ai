## The owner's rules and skills

They live in `~/yiz`, apart from yiz-ai, from this program and from the model in use: `~/yiz/reglas/<name>.md`, one file per rule, and `~/yiz/skills/<name>/SKILL.md`, one folder per skill.

When the user asks to add, change or remove a lasting rule or a skill for every project ("from now on…", "always…", "never…"), do it there. Never write it in the instructions or skills folder of a program: those only point to `~/yiz`. What belongs to one project goes in that project or in its memory. Without a request, propose the rule and wait.

1. Read the existing rules first. Edit the one that already covers the topic instead of adding another that repeats or contradicts it.
2. Name new files in lowercase with hyphens. Move what is no longer wanted to `~/yiz/archivo` instead of deleting it.
3. Run `yiz-ai sync` and correct what it reports.
4. Commit only those files in the git repository of `~/yiz`, then check with `yiz-ai preferencias`. The user's request authorizes that local commit; never add a remote or push.
5. Tell the user what changed, and that it applies from the next session.

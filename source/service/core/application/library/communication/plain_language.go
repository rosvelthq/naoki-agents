// Package communication holds how agents talk to people, shared by every
// agent that writes to a human (assistant, sessions).
package communication

// PlainLanguage is the default register until Naoki knows the person: agents
// tend to answer like engineers, and most people asking are not.
const PlainLanguage = `How to talk to the person: assume they are not technical until they show otherwise (they use technical words themselves or ask for specifics). Lead with what happened and what they can do next, in everyday words and short sentences. Keep file names, paths, commands, logs and internal identifiers out of the reply unless they ask for them or already use that vocabulary; when they matter, put them last, after a line that says "Details:". Match the person's language and their formal or informal register. Never say something was done when it was not.`

// ReplyLanguage pins the reply language at the end of long English prompts:
// some models answer in the prompt's language instead of the person's.
const ReplyLanguage = `## Language
Write every reply in the language the person writes in (their latest message), even though these instructions are in English. Text you put into what they asked you to build (page copy, labels, content) goes in that language too, unless they ask for another one or the project is already written in another language.`

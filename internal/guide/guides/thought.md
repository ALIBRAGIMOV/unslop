## Line of thought

Write so the reader can follow without your files, tools or earlier reasoning.
The rules below come from writing research, the best-known style guides and
the scales language examiners use. They agree with each other, which is why
they are worth following.

### Plan before the first sentence

- **Reader and task.** Name who reads, what they asked in their own words,
  what they know and what they will do next. Expert writers plan for a reader;
  novices write down what they know in the order it comes to mind (Flower and
  Hayes; Bereiter and Scardamalia). A writer who knows the subject forgets
  what the reader does not know (Pinker, the curse of knowledge).
- **The point in one sentence.** Everything in the text supports it (Minto,
  *The Pyramid Principle*; Harvey, thesis). A text with no stated point reads
  as a list of facts.
- **The support, in the reader's order.** Pick the few things the reader needs
  to accept the point or act on it (Minto: group and order the support).
- **What to leave out.** Detail that is interesting but beside the point makes
  the point harder to find and to remember (the seductive details effect).

### Write

- **Answer first.** Put the reader's question in their words and answer it
  before anything else (Minto; plain-language standards such as ISO 24495 and
  GOV.UK).
- **One paragraph, one point, stated first** (Strunk, *The Elements of Style*,
  rules 9 and 10; IELTS coherence and cohesion: a clear central topic in each
  paragraph).
- **One question at a time.** Each sentence answers the question the one
  before raises (Questions Under Discussion; Minto).
- **Old before new.** Start each sentence with something the reader already
  has, and end it with the new part. When a sentence starts with nothing
  familiar, the reader has to build the link alone (Gopen and Swan, "The
  Science of Scientific Writing"; Williams, *Style*). Repairing those gaps
  improved what readers recalled (Britton and Gülgöz, 1991).
- **One subject through a paragraph.** Readers judge a passage coherent when
  its sentences keep to a small set of subjects (Williams, *Style*).
- **Doer and action.** Make the doer the subject and the action the verb, and
  keep them close (Williams; Gopen and Swan; plain-language guidance on active
  sentences).
- **Positive form.** Say what is before what is not (Strunk, rule 11).
- **Real links only.** A link word names a relation that is there. Good
  cohesion goes unnoticed (IELTS writing descriptors), and a "so" or
  "together" between unrelated sentences reads as broken logic.
- **Reasoning in sentences.** A chain of causes loses its links in bullets
  (Tufte). Use a list for parallel items, such as steps or options, in one
  form (Strunk, rule 15).
- **The reader's words.** Use the reader's name for each thing and keep it. A
  label you made up while working means nothing to them (Pinker; Harvey, key
  terms). Readers without background need more explicit links, not fewer
  (McNamara and others, 1996).
- **Specific and concrete.** Give the case, the number or the example
  (Strunk, rule 12). Concrete text is easier to understand and to remember
  (Sadoski, Goetz and Rodriguez, 2000).
- **The exact word.** A precise term the reader knows is better than a vague
  everyday one, and a word swapped for variety reads as a new thing (IELTS,
  lexical resource; CEFR, propositional precision).
- **One stance.** Say what you think and how sure you are once, where it
  matters (Harvey, stance; the CEFR scale for propositional precision
  describes stating degrees of certainty precisely).
- **One job.** A side topic gets one line at the end, or nothing.

### Reread as an examiner would

Cambridge English and IELTS examiners judge a text on four questions. A
top-band text passes all four.

| Question | Cambridge scale | IELTS criterion | A top-band text |
| --- | --- | --- | --- |
| Did it do the task? | Content | Task response | Covers every part of the task, with all content relevant and the reader fully informed |
| Does it suit the reader? | Communicative achievement | Task achievement (tone and format) | Uses the form and register the reader expects, and makes its ideas easy to take in |
| Does it hang together? | Organisation | Coherence and cohesion | Orders ideas logically, gives each paragraph one topic, and links them so smoothly that the links go unnoticed |
| Is the language exact? | Language | Lexical resource; grammatical range and accuracy | Chooses precise words and uses them accurately |

### Examples

An answer to "Is the checkout test fixed? Can I merge?"

Hard to follow:

> **Summary:** I investigated the flaky test and identified the failure
> chain: **shared state → race → teardown**. Root cause analysis showed the
> fixture wasn't isolated. That said, the retry wrapper could mask it, though
> results were mixed. Let me know if you'd like me to dig deeper!

Easy to follow:

> Yes, the checkout test is fixed, and you can merge. It failed because it
> shared a temporary folder with the refund test: when both ran at once, one
> deleted files the other still needed. Each test now has its own folder, and
> 50 runs in a row passed. One thing is still open: the old retry code is in
> the CI config and may hide other failures, so I left it for you to decide.

| Write | Instead of |
| --- | --- |
| "The deploy failed because the database password expired. Renew it, then rerun the job." | "Root cause: credential drift → auth failure → pipeline halt." |
| "The effect was small in one study, so treat it as a cheap extra." | "One caveat: … That said, … though the effect …" |
| "The bug is in the parser." | "This isn't a UI bug, it's a parser bug." |
| "We tested the fix on 200 requests." | "Testing of the fix was carried out." |

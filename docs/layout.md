# Layout of the screens

What each screen shows, in what order, and its rules. The scope is delivery 1
(public presentation, login and the read-only dashboard) and, as each part is
approved, delivery 2 (what the console creates); the navigation keeps room
for delivery 3.

Only what the operator approved is recorded here, screen by screen. A sketch is
a proposal, never a record. The operator may revisit anything below after
seeing how the screens turn out; a change is agreed first and then recorded.

## The map

Approved by the operator. A "screen" here is a place with a question to answer;
whether it becomes a full page, a tab or a side panel is decided screen by
screen.

### Outside the console (no login)

| # | Screen | What it answers |
|---|---|---|
| 1 | Presentation (`/`) | What is this? Where do I sign in? |
| 2 | Sign-in refused | Why did I not get in (wrong account, sign-in error) and what to do? It became a state of the Presentation, not a screen of its own. |

### Inside the console, from general to specific

| # | Screen | What it answers |
|---|---|---|
| 3 | Overview | Is everything fine? What needs attention? Every project and environment, test projects apart. |
| 4 | Project | How is this project? Environments, components, the version of each component in each environment, the phase, the repository and whether the project file is valid. |
| 5 | Environment | How is this environment? Status of the system per resource, versions, addresses, database, cost, and variables and secrets (names only) per component. Tenants apart. |
| 6 | Tenant | How is this tenant in this environment? Its addresses and the status of each resource for it. |
| 7 | Resource | Everything about this resource: the explained fields and every other property the vendor returns. Secret values never show. |

### Inside the console, across projects

| # | Screen | What it answers |
|---|---|---|
| 8 | Shared platform | Is the instance on or stopped? Who uses it? What does it cost? |
| 9 | Domain | Which records does `aleogr.dev` have, what does each one do, and which belong to the console? |
| 10 | Not managed | What exists in the cloud that the console does not manage? Shown, marked, never touched. |
| 11 | Costs | How much is being spent, per environment, the platform apart? Exists only if reading costs proves possible (roadmap step 1.2). |
| 12 | Connections | Are the repository, cloud and DNS vendors connected? With what access, and until when? |
| 13 | Preferences | Language, theme and sign out. |

### Delivery 2: what the console creates

Approved by the operator on 16 December 2026. Each screen and part below was
then drawn and approved one by one (16 and 17 December 2026); the detail of
each is under its own title.

| # | Screen | What it answers | Where it is reached |
|---|---|---|---|
| 14 | New project (wizard) | What do I want to create? | The dashed block of the Overview (see "Creating") |
| 15 | Tasks | What is the console doing, and what has it done? | The side navigation, right after Overview |
| 16 | Task | How is this task? Each step, what it made, where it stopped | From Tasks |

One piece repeats: **"Before it starts"**. Every action that writes goes
through it. It shows everything that will be created or changed, where, what
it costs and which access it needs, and nothing starts without the operator's
yes.

New actions and parts inside the screens that exist:

| Screen | What it gains |
|---|---|
| Overview | The dashed "New project" block and the dashed "Add environment" card |
| Project | "Add environment"; "Promote" |
| Environment | "Initialize" while it is not in the cloud; "Promote"; the part Guests, after Tenants; the dashed "Add tenant" |
| Tenant | The guest list of the tenant |
| Shared platform | While it does not exist, the dashed "Create the shared platform" block, which leads to "Before it starts" with its cost (changed with the operator on 18 December 2026: it was born with the first environment that uses a database) |
| Connections | Which access each connection holds (read or write), raising and lowering it; a block for the door |
| Not managed | A part for doors the console does not manage |
| The frame | Tasks in the navigation; a sign in the top bar while a task runs |

Choices made in this map: the seats of the guests (how many of how many) show
inside the part Guests, with no screen of their own; a door has no screen of
its own and shows on the Environment screen, as the address does.

### Delivery 3: what the console changes, removes and launches

| Place | Where it is |
|---|---|
| Change, launch, remove | Actions inside Project, Environment and Tenant, each with a page of its own; see "Removing", "Changing" and "Launching" |
| The schedule that turns the instance on | A page inside Shared platform |
| Giving up a stopped task | An action inside Task |

### Choices made in the map

- **No Component screen.** Comparing one component across environments belongs
  to the Project screen; the detail belongs to the Resource screen.
- **Tenant has its own screen.** With many tenants the environment would grow
  too long, and status per tenant stays apart from the status of the system
  (decision 46).
- **Not managed has its own screen.** What the console does not manage belongs to no
  project of the console and needs a place. DNS records that are not managed stay on
  the Domain screen, marked.
- **Sign-in refused is a state of the Presentation**, chosen when its turn
  came: the public page stays discreet and there is one screen less to build.
  The numbers of the other screens did not change.

## The frame

Approved by the operator. The frame is what stays fixed around every screen of
the console.

In order:

| Part | What it holds |
|---|---|
| 1. Side navigation (left) | The product name, which leads to the Overview, then the places across projects, icon and name side by side: Overview, a divider, Shared platform, Domain, Not managed, Costs, Connections. The current place is highlighted. A button in the top bar collapses it to the icons alone and opens it again; the choice is remembered in the browser. |
| 2. Top bar | The path of where the operator is (for example Overview › Loja do Bairro › uat › acme); each step is a link back. On the right: the time of the last reading ("Read at 14:32"), a button to read again (while it reads, "Reading…" takes the place of the time and the button turns, for long enough to be seen), a button that switches between the light and the dark theme, and the preferences (language, theme, sign out). |
| 3. Connection warning | Only when a connection is down or expired: a strip under the top bar, on any screen, saying which connection, since when, and linking to Connections. |
| 4. Screen area | The content of the current screen. |

Rules:

- Project, Environment, Tenant and Resource are not in the side navigation.
  They are reached by going down from the Overview; the path in the top bar
  shows where the operator is and leads back.
- Costs is in the navigation only if reading costs proves possible (roadmap
  step 1.2).
- Delivery 2 adds to the frame without moving anything: the place Tasks,
  right after Overview. The side navigation has no "New project" button
  (changed with the operator on 16 December 2026; it was to be a prominent
  button at its top): a project is created from the Overview, by the dashed
  block described under "Creating".
- Narrow screens (phones): the side navigation becomes a panel opened by a
  menu button; the path shrinks to "back to the level above" plus the current
  name; the reading time shows without its label.
- Light and dark themes come from one Material 3 color scheme. The sketches
  used a blue-green base color; the base color is not decided.

### Words and tips (all screens)

- **"Not managed"** is the word on the screen for what the documents call
  "made outside the console": anything without the `aleogr-*` labels. It is
  shown, marked and never touched. "Managed" is the opposite: created by the
  console and carrying its labels. The concept and its rules do not change;
  only the word the operator reads does.
- **Tips.** A discreet sign sits beside the title of each part, the title of a
  column that needs it, and each term of the console (box, tenant, clean alias,
  not managed, and so on). The tip opens on hover, on keyboard focus and on
  tap. It has one or two sentences and no action. Names of the operator's own
  things and values never carry a tip.

### Creating (all screens, from delivery 2)

Approved by the operator on 16 December 2026. Whatever the operator can
create is created where it will live, by one same figure: an element with a
dashed border, a plus sign and the name of the action, placed after the last
item of its kind and shaped like its neighbours.

| What is created | Where the dashed element sits | Its shape |
|---|---|---|
| A project | On the Overview, after the last project | A block as wide as a project block |
| An environment | Inside a project, after its last environment | A card among the environment cards |
| A tenant | On the Environment screen, after the last tenant | A line as wide as the list |
| A guest | In a guest list, after the last guest | A line as wide as the list; chosen, it becomes the field for the e-mail |

Rules:

- The dashed element is the only way in to each creation; there is no second
  button elsewhere for the same thing.
- With nothing yet, the dashed element takes the place of the sentence that
  says there is none.
- Test projects have no dashed block of their own: being a test is a choice
  inside the creation of a project.
- Pieces the console makes by itself (boxes, services, databases, doors)
  have no dashed element: nobody creates them one by one. The shared platform
  has one, on its own screen, while it does not exist.

### Steps (a wizard)

Approved by the operator on 16 December 2026, from a sketch. The frame of any
screen that goes step by step:

- Top: one numbered circle per step, joined by a line, with the name of the
  step under its number. The current step is a filled circle. A step that is
  done keeps its number and gains a small "done" mark at its corner; the line
  up to the current step is in the accent color. A step leads to itself when
  chosen.
- Below it: the content of the current step, one step per page.
- "Back" (outlined) and "Next" (filled) sit in the same box as the steps:
  "Back" to the left of the first step, "Next" to the right of the last one.
  Both are square with rounded corners, of the same width, and as tall as the
  box, so they never move when the content of a step is longer or shorter. On
  the last step "Next" becomes the name of the action, in one word ("Create").
- "Cancel" is text, to the right of the title of the screen, away from the
  action.
- The name of a step is one word, so the box keeps the same height.
- The last two steps are always "Review" (what was chosen, each part leading
  back to its step) and "Confirm" (the "Before it starts" piece: everything the
  console will do, where, at what cost and with which access).

To verify during construction: on a narrow window the names of the steps run
into each other; showing only the name of the current step is one way out.

### Before it starts (every action that writes)

Approved by the operator on 17 December 2026, from a sketch. A full page with
its own step in the path ("Overview › Loja do Bairro › uat › Initialize"). The
last step of a wizard ("Confirm") holds the same parts.

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Title | The name of the action and what it acts on, and the sentence "Before it starts. Nothing was created or changed yet." |
| 2 | What the console will do | One line per thing: what, where (vendor and place) and its cost. A last line with the number of steps and the total cost. |
| 3 | The cost | Only when there is one: the amount per month, how long it goes on, and a switch to say yes. A line with a cost shows it in the warning color. |
| 4 | Access this needs | One line per connection: the access held now and what happens for this task (raised to write when it starts, and whether the vendor asks the operator; enough as it is; not needed). |
| 5 | Not done by this task | One sentence, and that nothing is undone by itself if it stops. |
| 6 | Foot | "Cancel" on the left, as text; "Back" (outlined) and "Start" (filled) on the right. |

Rules:

- With a cost, "Start" stays off until the switch of the cost is on. Without
  one, part 3 is absent and "Start" is ready.
- An environment that uses the shared database needs the shared platform to
  exist. While it does not, the page says so and links to Shared platform,
  where it is created, and "Start" stays off (changed with the operator on 18
  December 2026: before, the first environment created it).
- An action of a single step and no cost (adding a guest) does not open the
  page: the sentence in place, beside its button, does the part of this piece.
- Narrow: a line keeps what and cost side by side, with the place under.
- The amounts in the sketch were made up; the real cost of the instance is
  researched before roadmap step 2.5.

### Removing (from delivery 3)

Approved by the operator on 31 December 2026, from sketches, for an
environment. It follows decisions 70 and 72 to 75.

- **"Remove"** is an outlined button in the header of what it removes, before
  the main action. It opens a page of its own ("Overview › loja › uat ›
  Remove"), which says "Step 1 of 2" or "Step 2 of 2" on its first line.
- **Step 1, the project file**: "Before it starts" as in every task, with the
  pull request as the only thing done. It says that nothing changes in the
  cloud yet, and that closing the pull request gives up.
- **Between the two**: the screen of the environment says, under "Needs
  attention", that it is in the cloud and not in the project file, and under
  it that it goes on running and may cost, with "Finish the removal". What
  the cloud still has of it, its address and its database too, goes on being
  shown.
- **Step 2, the cloud**, in order:

| # | Part | What it holds |
|---|---|---|
| 1 | What goes | One line per thing: what, where, and whether it can come back, until when |
| 2 | What stays | One line per thing: what, where, until when |
| 3 | In the box and not made by the console | What is there and does not stop the removal; that the console does not see every kind of thing; a link to the box |
| 4 | Cost | Only when there is one, with its switch. An instance turned on for the last copy is stopped again when the task ends, and by the automatic shutdown if the task stops in the middle |
| 5 | Access this needs | As in "Before it starts" |
| 6 | The name | Typed to confirm; the button stays off until it is right |
| 7 | Foot | "Remove uat", in the error color, and "Cancel" |

- **Refused**: the page says that it cannot be removed now and that nothing
  was changed, then "What is in the way": what, why, and what to do, with a
  link to do it; "Read again" and "Back". It comes at step 1, and again at
  step 2 when something changed.
- The error color is only on the last button.

Approved on the same day, from sketches, for a tenant, a component and a
project:

- **Where the button is**: in the header of the Tenant and of the Project
  screen, aligned with the name; for a component, a link under its
  properties in the table of the Project screen, because a component has no
  screen of its own.
- **Tenant**: its address and its guest list go. Its data stays, and the page
  says that it belongs to the program and that the console neither sees nor
  erases it.
- **Component**: it leaves every environment at once, because the project
  file has one list of components; one line per environment. Its data, its
  images and its code stay, each said. The last component is refused: the
  page says to remove the project instead.
- **Project**: a page with what is left to do, in order: one line per
  environment (the ones that take versions from another first), then the
  project file and the automation. Each line says how it is now and has its
  own button, off while it waits for another. An environment has its own two
  steps and its own typed name; nothing removes a whole project at once. The
  page is where the operator comes back to after stopping. The repository is
  among what stays, with a link to archive or remove it at the vendor
  (decision 76).
- **A project may have no environment**: the project file accepts an empty
  list from step 3.5 on (it asked for one at least), or the last environment
  could not leave before the file. With none left, "+ Add environment" is not
  offered, and the last part opens its own "Before it starts" on the same page.
  A project that uses no database says nothing of copies.

- Narrow: each line of the tables becomes a block, one value under another.

### Changing (from delivery 3)

Approved by the operator on 31 December 2026, from sketches. It follows the
same order as a removal: the project file first, the cloud after.

- **"Change"** is an outlined button in the header, between "Remove" and the
  main action. For a component it is a link beside its "Remove". It opens a
  page of its own, with the form the thing was created with, filled in.
- What cannot change is shown as text, not as a field, and a line says why
  and what to do instead: the name and the region of an environment; the
  name, the kind and the folder of a component (the name and the folder since
  2 January 2027).
- **"What changes"**: a table with the property, now and after, only with what
  was touched. Then "Before it starts", with the pull request as the only
  thing done. Narrow: each value carries its title, "Now" or "After".
  It is one page: the form stays above and the rest follows it. Before
  something changes, a line says so and there is no "Start".
- What of an environment changes: where its versions come from, whether each
  asks for a yes, and the clean alias. Only the environments that do not take
  their versions from it, in the end, are offered as a source; `prd` always
  receives promoted versions, each with its own yes. The alias another has is
  not taken: it leaves there first. One that stops running the newest version
  loses, in the same pull request, the workflow that publishes to it.
- **After merging**, when the cloud does not have it yet, the screen of the
  environment says so under "Needs attention", naming what is missing, with
  "Apply the change", which opens "Before it starts" with the work in the
  cloud and its cost. A change that touches nothing in the cloud ends at the
  pull request.
- **"Apply the change"** does only what differs between the file and the
  cloud, and needs the shared instance on only for a program to enter the
  database. The service compares the two and the task compares again before
  doing anything; when it is no longer as shown, it stops. Approved by the
  operator on 2 January 2027:

  | In the project file | In the cloud | Cost |
  |---|---|---|
  | A new component | Only it is made, and connected to the address when it has one | None |
  | The address of a component | Where the door leads is changed | None |
  | A new or changed schedule | It is made, or its time changes | The schedules past the free ones of the vendor, each month |
  | A component that starts using the database | It gets its access and is plugged in | The hours the shared instance is on |
  | A schedule taken out | Only the schedule leaves; the job stays | None |
  | A component that stops using the database | It is unplugged and loses its access; **the data stays** | None |
  | The clean alias, marked for the environment | Its address is made at the door of the environment; another environment that has it loses it in the same task | None |
  | The clean alias, no longer marked | The address is taken off; the environment stays as it is | None |
  | The version of Go | Nothing: the code changes it | None |
  | Whether it is public | Nothing: it comes with the launch (decision 77) | None |

- **The clean alias**, approved by the operator on 2 January 2027: only
  "Apply the change" makes its address, never "Initialize", so that it comes,
  moves and leaves by one way. It is closed by the guest list of the
  environment and leads where its address does; the tenants get no other
  address. Until it is made the screen of the environment says "marked, not
  made yet"; made, it has a link and a row of its own in "Whole environment".
  While it moves, it does not answer for a moment. It leaves with its
  environment, and the page of that removal shows it.
- What leaves by "Apply the change" is a line of its own in "Before it
  starts", and "Start" confirms it: no page of removal and no name typed,
  because no data goes and the file brings it back. A component or an
  environment that leaves still has its own removal.
- The Overview and the Project screen say, under "Needs attention", which
  components of the file an environment in the cloud does not run yet.
- **"Add component"** is at the end of the list of components, on the Project
  screen. Its page has the form of a component of the New project wizard.
  Approved by the operator on 2 January 2027, in the place of what the sketch
  had: the pull request brings the component in the project file, its tests
  and its first files, in its folder, when the folder has no `Dockerfile`
  (never over a file of the project), so that its tests pass. The page says
  that the code is the project's to write, and in which folder. What
  publishes it does not come along, because there is nothing in the cloud to
  publish to yet: first the component is made in each environment, by "Apply
  the change", and then the Automation part proposes its publication, as for a
  new environment.
- Of a component, what changes is the version of Go, the address, whether it
  is public, whether it uses the database, and the schedule of a job. The
  last one at the address of the environments does not leave it.

### Launching (from delivery 3)

Approved by the operator on 31 December 2026, from sketches. It follows
decisions 24, 71, 77 and 78.

- **"Launch"** is the main action in the header of the Project screen, after
  "Remove" and "Change", while the project is in Incubation.
- It goes in **five parts**, and nobody outside sees anything before the last:

| # | Part | How |
|---|---|---|
| 1 | The project file | The form of `prd` and the pull request |
| 2 | The box, the database and the services | As "Initialize"; what costs starts here |
| 3 | The first version | Promoted from the environment chosen |
| 4 | The address on the project's own domain, closed | As "Make the address", with its guest list, so that the operator sees it there first |
| 5 | Open to everyone | A page of its own, with the domain typed to confirm |

- The project is in Incubation until anyone opens its address: what tells is
  the door, not the project file, which says `open` from part 1 on. With the
  doors not read, no phase is shown.
- The console knows only the prices of `us-central1`: another region is
  refused, because nothing is launched without its cost shown.
- **The page of the parts** is what "Launch" opens once part 1 was merged: each
  part, how it is now and its button, off while it waits for another. The
  operator may stop between two parts.
- **Parts 2 and 3** are the pages that exist: "Initialize", which puts the
  ceiling of instances on each service and leaves the address for part 4, and
  "Promote", opened by the button. A part is done when the cloud shows it: each
  component there; then each with a version of the project.
- **Part 4** is a page of its own, "Make the address", as the one of a tenant:
  what it creates, what stays as it is (the other records of the domain), the
  access it needs and "Start". Once made, the part says that it is done and
  closed, and leads to the guest list, on the screen of `prd`.
- An open environment that needs a database instance of its own is refused by
  "Initialize": the console does not make one yet (roadmap, "Reserved").
- Until the launch ends, "Access" of `prd` says that it is closed for now.
- **The form of part 1**: domain (one the access reaches), region, "Promoted
  from", with a warning when nothing sits between `prd` and an environment
  that always runs the newest version, and "Instances, at most" (one for each
  service, unless changed). As text, not as fields: the name `prd`, that each
  new version waits for a yes, and where the clean alias will lead.
- **"Cost each month"**: one line per thing, expected and at worst, and a
  total; what has no ceiling, such as what is sent out, is said in the total.
  Shown in parts 1 and 5, with the switch "I saw the cost". Narrow: each
  amount carries its title.
- **Part 5** says what changes (now and after): who opens the address, that
  the services answer at their own address at the vendor too, and the clean
  alias; and what stays the same: the other records of the domain, how many,
  read before and after and equal, and the other environments.
- "Close", on the screen of `prd`, puts the guest list in front again. It has a
  page of its own, in the same form: what changes, what stays, and a button
  with its name. It costs nothing, and nothing is typed to confirm it.
- While `prd` is open its screen says so, the part "Guests" says that the list
  is kept for when it closes, and the clean alias says where it sends the
  visitor.
- The switch "Clean alias" of the other environments leaves their forms after
  launch.

### Choices in a form

Approved by the operator on 16 December 2026, from a sketch.

- A choice between yes and no is a switch, with its name beside it. The safe
  state is "on" when one of the two states is a risk: the visibility of a
  repository is the switch "Private", on by default.
- A choice among named options (the way to merge, the kind of a component) is a
  row of options, one of them marked.
- Switches sit one per line, each line from edge to edge of the field: the
  name in bold and a short explanation under it on the left, the switch at the
  right end, a thin line between one and the next.
- A sentence that only explains a field or a group of fields is a tip beside
  its label (see "Words and tips"), not a line under it.
- A warning is never a tip. It shows only while it applies, on the line of the
  choice that causes it, in the warning color: with "Private" off, its line
  says that anyone can see the repository and that the console asks again
  before creating it.

## Screens

### 14. New project (wizard)

Approved by the operator on 16 December 2026, from a sketch. It follows "Steps
(a wizard)" and "Choices in a form". Nothing is created before "Create" on the
last step. It creates the repository and its first files only; putting an
environment in the cloud is "Initialize", on each environment, afterwards.

| # | Step | What it holds |
|---|---|---|
| 1 | Project | Display name; short name, checked as free; under "Options", the switches "Test project" and "Database". |
| 2 | Repository | Vendor and owner, from the connection; name, suggested from the short name and checked as free; description; settings: the way to merge (a row of options) and the switches "Private", "Delete the branch after merging", "Issues", "Wiki" and "Projects". With "Private" off its line shows the warning, and the console asks again before creating. A tip beside "Settings" says that they start at the defaults and that every choice is written in the project file. |
| 3 | Components | One card per component and the dashed card "Add component". A card opens to edit: name, kind, folder, language and version, address, public or not, database, schedule. |
| 4 | Environments | One card per environment and the dashed card "Add environment", which opens a new environment with its fields at once, filled with what is most common (see "Add environment", below the Project screen; decision 71). They are only written in the project file. Production is not offered: it comes with "Launch" (delivery 3). |
| 5 | Review | Four parts (project, repository, components, environments), each with "Change", which leads back to its step. |
| 6 | Confirm | The "Before it starts" piece: what the console will do, where and at what cost; the access it needs and has now; what this task does not do; a link to see the project file as it will be written. |

### 15. Tasks

Approved by the operator on 16 December 2026, from a sketch. It answers "what
is the console doing, and what has it done?".

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Now | A summary sentence ("Tasks that need you: 2 · running: 5") and one line per task that is running or that stopped and needs the operator. The stopped ones come first. With nothing to show it becomes a single line, "Nothing is running and nothing needs you"; before the first task ever, a line saying what starts a task. |
| 2 | History | What ended, newest first: task, where (project and environment), result, when it started and how long it took. Absent before the first task. |

A line of "Now" (always a line, even with one task; cards did not scale):

- State, centered in the height of the line: "Running", or "Stopped" with the
  button "Continue" under it, the word centered over the button. A stopped
  line carries a strip in the warning color at its edge.
- Task: its name and where ("Initialize uat · Loja do Bairro"), a link to the
  Task screen; when stopped, the reason in one sentence; under it, when it
  started or stopped.
- Progress: one segment per step, and "Step 4 of 9" with the name of the step.

History:

- Results are "Done", "Stopped · left as is" and, from delivery 3, "Given up ·
  left as is". Nothing is undone by itself
  (see `families.md`).
- Two filters, each a list that opens: "Project" and "Result". A button per
  project was dropped: it does not scale.
- The table shows the newest tasks, says how many of how many, and offers
  "Show older".

The frame: while a task runs or needs the operator, the top bar shows it on
every screen, to the left of the reading time: "2 need you" (warning color) and
"5 tasks running". Each leads to Tasks.

Narrow: the form changes by the width of the screen area, not of the window,
so it changes while the side navigation is still open. A line of "Now" keeps
the state on the left, beside the task, with the progress under the task. The
History table becomes lines: task and result on top, place and date under
them; how long it took shows only on the Task screen.

Explanations (what a task is; where the history is kept) are tips beside the
titles of the parts.

### 16. Task

Approved by the operator on 16 December 2026, from a sketch. It answers "how
is this task?": each step, what it made, where it stopped. Reached from a line
of Tasks; the path is "Tasks › Initialize uat · Loja do Bairro".

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | State | The same form as a line of "Now" on Tasks: the state on the left ("Running", "Stopped" with "Continue" under it, or "Done"), the current step, the progress, when it started, how long it runs or took (the time it was stopped does not count), how many times it was continued, and the cost the operator approved. Stopped, it also shows the reason in one sentence; done, a link to what it made ("Open the environment uat"). |
| 2 | Steps | One line per step: its number, in the circle of "Steps (a wizard)" (done keeps the number and gains the mark; the current one is filled; the one that stopped is filled in the warning color; the ones to come are faint), its name, the vendor, what it made (each item a link to its Resource screen) and how long it took. |
| 3 | What was shown before it started | Closed until opened: the "Before it starts" piece as the operator saw it, and the access raised for the task. |

**Giving up a stopped task** (delivery 3, approved from a sketch on
31 December 2026): "Give up", outlined, under "Continue". It asks in place,
without a typed name, because it erases nothing: the task cannot be continued
after it, and what it held is free for another task; nothing is undone, with
what was made and whether it costs; and how to go on later (the same action
again, which keeps what is made) or to take it away. The buttons are "Give up
the task" and "Keep it stopped". The task leaves "Now" and "need you", and in
History its result is "Given up · left as is", also in the filter. On Tasks,
"Give up" of a line leads to the Task screen.

**When another task holds the same thing**, a task does not start: the screen
that would start it says so, names the task and leads to it. "Continue" waits
only for a task that is running.

The step where the task stopped opens a box in the warning color: what the
vendor answered, whether anything of the step was made, and what to do before
"Continue". Steps that are done are kept and nothing is made twice.

A stopped task that named a first guest has forgotten who it was. When the
step that uses the guest has not been done, the State part gains the field
"First guest", as on "Initialize": optional, and left empty the task goes on
and puts nobody on the list. On Tasks, "Continue" of such a task leads to its
screen.

Narrow (by the width of the screen area, as on Tasks): what a step made goes
under its name, and the time it took stays at the right of the name.

The names of the steps come from the tasks themselves (roadmap step 2.3); the
sketch used examples.

### 3. Overview

Approved by the operator. It answers "is everything fine?" and "what needs
attention?".

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Summary line | Four short items, each a link to its place: connections (how many of how many are connected), the shared instance (on or stopped, and when it stops or starts), not managed (how many resources) and the cost of the month (with its delay stated). |
| 2 | Needs attention | Only what asks for action, one line each: what, where ("cleanup of prd, Loja do Bairro") and why; each line leads to the place. With nothing to show it becomes a single line, "Nothing needs attention". |
| 3 | Projects | One block per project, one card per environment. |
| 4 | Test projects | The same form as part 3, apart and below. Absent when there are none. |

A project block:

- Header: display name (link to the Project screen), short name, phase
  (Incubation or Launched), repository, and whether the project file is valid.
- The block can be collapsed; collapsed, the header shows a summary
  ("3 environments, all running").
- Open, one card per environment (changed with the operator on 16 December
  2026; it was a table, which scrolled sideways on a narrow window). The cards
  sit side by side and wrap to the next line when they do not fit. They stretch
  to fill the block, each up to half of it. A card holds:

| Item | What it shows |
|---|---|
| Environment | The name; a link to the Environment screen. |
| Status of the system | A summary of the status of its resources, as a count ("Running, 5 of 5", "1 of 5 needs attention", "Not in the cloud"). The status of each resource is on the Environment screen. |
| Address | The address of the environment. |
| Version | The version when every component runs the same one; otherwise "Mixed" and how many versions. |
| Tenants | How many, and their status, apart from the status of the system. |
| Database | Shared, own or none. |
| Cost | The cost of the month so far. |

Rules:

- What counts as needing attention: a resource that failed, an invalid project
  file, an environment that is in the project file and not in the cloud (or
  the reverse), a connection that is down, an address without a valid
  certificate.
- An environment that is offline because the shared instance is stopped does
  not need attention: it is the expected state at night and on weekends, and
  shows as a normal status on the environment's card.
- Status has three signs that differ in shape, not only in color: fine (filled
  circle), needs attention (triangle), stopped or absent (hollow circle).
- The cost of each card and the cost item of the summary exist only if reading costs
  proves possible (roadmap step 1.2).
- No projects: part 3 says no repository with a project file was found and how
  a project comes to show; the summary line stays, because what was made
  outside exists without any project. The shared platform item says "Not
  created yet" until the console creates one.
- Many projects: blocks collapse, and "Needs attention" spares reading the
  whole list.
- Narrow windows and phones: nothing scrolls sideways. The cards go three,
  two, then one in a row; the four items of the summary go four in a row, two
  and two, then one.
- From delivery 2 (agreed with the operator on 16 December 2026): after the
  last environment of a project, a card with a dashed border, a plus sign and
  "Add environment", which opens the creation of an environment. It takes the
  free place beside the cards, or a line of its own when the last line is
  full. After the last project, a dashed block "New project", which opens the
  wizard; with no project it takes the place of the sentence of part 3. See
  "Creating". Delivery 1 shows neither: nothing can be created yet.
- How a version is written (the sketches used `1.9.2`) is not decided.

### 4. Project

Approved by the operator. It answers "how is this project?". Everything is on
one page, one part below the other.

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Header | Display name, short name, phase, the "Test project" mark, the repository (owner, name, visibility, with a link) and whether the project file is valid. |
| 2 | Needs attention | As on the Overview, only for this project. Absent when there is nothing. |
| 3 | Environments and components | One single table; see below. |
| 4 | Automation | One table, one row per piece: the tests, the development container and the first files of each component, each with its place in the repository and whether it is there. Under the table, one sentence and at most one action; see below. Absent when the project file is not valid. |
| 5 | Configuration | The rest of the project file as name and value pairs: the vendor of each family, the format version and the repository settings; a link to the file in the repository and a way to see the whole file as written. |

The single table:

- One column per environment, in the order versions travel (`dev`, `uat`,
  `prd` with the templates); an environment outside the chain goes last. The
  column title is the environment name, a link to the Environment screen.
- Upper rows, about the environment: how it receives versions, status of the
  system (the same summary as on the Overview), tenants (how many and their
  status, apart), address, database, region, access, whether the clean alias
  points to it, and the cost of the month.
- A band separates the upper rows from the lower ones.
- Lower rows, one per component. The first cell has the component name and,
  under it in small type, its properties: kind, language, folder, address,
  whether it uses the database, whether it is public and, for a job, its
  schedule. Each environment cell has the status sign and the version of that
  component in that environment; a job adds the result of its last run.

So a column tells everything about one environment and a row tells everything
about one component. There are no separate Versions, Environments or
Components tables.

The Automation part (approved by the operator as a part of its own, not a
line in "Needs attention"; see [automation.md](automation.md)):

- A piece is "Missing", "Present" (written once, the project's since) or, for
  the tests, "Up to date" or "Behind", with the point of the common pieces the
  file points to and the one the console writes today.
- Something missing or behind: the sentence says how many pieces need a
  proposal, and the action is "Propose in a pull request" ("Propose the
  update" when only the tests are behind). It opens "Before it starts" for
  that task, at an address of its own, `/console/automation/<project>`: under
  `/console/projects/<project>/` the next name is an environment.
- A proposal already waits: the sentence says when it was proposed and links
  the pull request at the vendor; the action is "See the task". While the
  notebook no longer has that task, the sentence names the branch.
- Everything there and up to date: the part stays, with one sentence and no
  action.
- An environment that always takes the newest version, once it is in the
  cloud, adds a row: "Publication of dev", the file that publishes it at
  each merge. Its proposal says, in the lines before it starts and in the
  pull request, that merging it publishes. With Google Cloud not connected,
  a small line under the table says that publications are not told.
- A project the automation has no piece for (a language without one) says why
  in one sentence, with no table.

Rules:

- Invalid project file: a box under the header lists each problem. The table
  shows what was found in the cloud by its labels; component properties and
  Configuration say they could not be read.
- An environment that is in the project file and not in the cloud keeps its
  column, with "Not in the cloud" in its cells.
- With many environments the columns narrow and long addresses wrap; beyond
  that the table scrolls sideways with the first column fixed. Phones scroll
  the same way.
- Places kept for deliveries 2 and 3: "Promote" and "Add environment" by the
  table; "Change", "Launch" and "Remove" in the header.

#### Add environment

Approved by the operator on 30 December 2026, from sketches, with decision 71;
built in step 3.2.

- The dashed block "+ Add environment", after the last environment on the
  Overview and by the table here, is always there: a project may take one more
  environment at any time. It hides only when the file has none left, because
  the project is on its way out.
- It opens a page with one form, the same fields the wizard uses: name, empty;
  region, `us-central1`; versions, promoted from the environment that always
  runs the newest one; "Ask before promoting", off; "Clean alias", off. Under
  the form a line says what is not a choice yet: closed, and in the shared
  instance when the project has a database; an open one comes with "Launch".
- A name that does not serve says why under the field, and "Next" stays off:
  `prd` comes with "Launch", and no environment repeats a name of the project
  (decision 79). With a database the region is the one of the shared instance.
  The clean alias another environment has is not taken from it here.
- Then "Before it starts", as in every task, with "Back" to the form, and the
  pull request.
- In the wizard the block opens a new environment with these fields, with no
  question of a template before it.

### 5. Environment

Approved by the operator. It answers "how is this environment?". Here status
stops being a summary and becomes the status of each resource (decision 46).

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Header | The environment name and its project. Then its properties as name and value pairs: how it receives versions, region, access, database (shared or own), whether the clean alias points to it, the cost of the month, the version (one for all components, or "Mixed") and the name of its box in the cloud, with a link to the vendor's console. |
| 2 | Needs attention | Only for this environment. Absent when there is nothing. |
| 3 | Whole environment | The resources that belong to no single component: the main address (with its certificate), the database and the clean alias when it points here. Each with its own status. |
| 4 | Components | One block per component; see below. |
| 5 | Tenants | Apart. One row per tenant: name (a link to the Tenant screen), address, model and the summary of the status of the resources for that tenant. Without tenants, one line saying so. |
| 6 | Not managed, in this box | What exists in the box of this environment without the labels of the console, marked as never touched. Absent when there is nothing. |

A component block:

- Header: component name, kind, version, status and its address (or "No
  address", or the schedule of a job).
- The block can be collapsed; collapsed, only the header shows.
- Open, two small tables: **Resources** (resource, kind, status, details) and
  **Variables and secrets** (name, kind, value).

Rules:

- Each resource shows its own status and leads to the Resource screen, where
  every property is.
- The address under the console's domain is the first row of "Whole
  environment": its name opens it, the details name its door and say whether
  a guest list stands in front of it. Not made yet, it is "Absent" and says
  that "Initialize again" makes it. A door without a guest list, in an
  environment the project file closes, needs attention. In the header, and on
  the card of the Overview, the address is a link only once its door stands.
- A variable shows its name and value. A secret shows its name and the mark
  "Secret"; its value never shows (decision 43).
- A job shows the result and time of its last run and the time of the next.
- A static site, or a service without an address, shows only what it has.
- Shared instance stopped: a notice at the top says the environment is offline
  because of it and when the instance starts, with a link to Shared platform.
  Components show as offline with the "stopped" sign, and nothing enters
  "Needs attention".
- What was not read because a service of the vendor is not switched on in the
  box, because one region did not answer, or because the console never asks for
  the access it takes (the list of secrets), asks for no action: it is said in
  a quiet line under the status of the system, and not in "Needs attention"
  (roadmap step 3.10).
- An environment that is in the project file and not in the cloud: the header
  shows what the file says, "Needs attention" says it was not found, and parts
  3 to 6 give way to a short explanation.
- Many components or tenants: blocks collapse; the tenants table stays compact.
- Places kept for delivery 3: "Change" and "Remove" in the header.

What delivery 2 adds (approved by the operator on 16 December 2026, from a
sketch):

- **Promote.** A button beside the title, on the environment that receives the
  version, saying where it comes from ("Promote from dev"). Absent on an
  environment that always takes the newest version. It opens a box under the
  header: one line per component with the version here and the version there,
  and a mark on each one that goes (all marked at first). One that already
  runs the same version, or has no version there, has no mark to give.
  "Cancel" closes it; "Next" shows the "Before it starts" piece in the same
  box. When the project file asks for the environment's own confirmation, a
  switch gives it, and "Start" waits for it.
- **Initialize.** On an environment that is in the project file and not in the
  cloud, the short explanation that takes the place of parts 3 to 6 says what
  "Initialize" creates and carries the button, once; the header has no second
  button.
  On an environment that is already in the cloud, a quiet line at the end of
  the screen asks whether something is missing and links to the same page
  ("Initialize again: it creates only what is not there"). There, the page
  names the box and says that nothing that exists is changed.
  When the environment gets its address (closed, under the console's
  domain), the page has one field before what the console will do: "First
  guest", optional, with a note that says where the e-mail goes and that,
  left empty, nobody enters. An address that is not one is said under the
  field and "Start" stays off. What the console will do says only that the
  list has "the guest named above", never who.
- **Tenants** gains the dashed line "Add tenant" after the last tenant (see
  "Creating"). Chosen, it becomes a small form, in place: the name, the only
  field typed, checked as free in the environment; the address, made from the
  name and closed as the environment is; the model, "Shared", fixed, with a
  tip saying that the dedicated one is reserved. "Cancel" on the left, "Next"
  on the right; "Next" shows the "Before it starts" piece. The task proposes
  the tenant in the project file, in a pull request, as "Add environment"
  does. Once merged, the tenant shows in the table with its address not made
  yet and, right under the address, "Make the address", in the form of the
  "Remove" of a guest (chosen by the operator on 30 December 2026 among three
  sketches; it was a filled button in the column of the status). It has the
  same form on the screen of the tenant. It leads to a page of
  its own, as "Initialize" does, with the "Before it starts" piece. The button
  shows once the environment has its own address, which comes first;
  "Initialize again" makes both. With 9 tenants in a closed environment the dashed line
  gives place to a sentence saying that it is full (decision 69;
  agreed with the operator on 30 December 2026).
- **Guests**, a new part right after Tenants, on a closed environment. One
  line per guest: e-mail, the last sign-in, and "Remove", which asks for
  confirmation. The vendor does not keep when a guest was added; the last
  sign-in also tells who never came in (changed with the operator on 30
  December 2026). To the right of the title, the seats of the account ("5 of 50
  in use"). After the last guest, the dashed line "Add guest"; chosen, it
  becomes a field for the e-mail with "Add" and "Cancel", in place, and a
  sentence saying that it uses one seat and what the guest will have to do. A
  tip beside the title says who the list lets in.
- Narrow: a tenant or a guest becomes two short lines; the model of a tenant
  shows only on its screen.
- What a guest has to do when opening the address: ask for a code with that
  e-mail and type it; the code lasts 10 minutes ([facts.md](facts.md)).
- To verify during construction: what each resource really reports while the
  shared instance is stopped (the sketch assumed the database shows as stopped
  and the address still answers).

### 6. Tenant

Approved by the operator. It answers "how is this tenant in this environment?".
It is a full page, with its own step in the path (Overview › Loja do Bairro ›
uat › acme). In the shared model a tenant is one more address for the same
services, so the screen is small.

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Header | The tenant name, and which environment and project it belongs to. Then its properties as name and value pairs: model for services, model for the database, version (follows the system) and its main address. |
| 2 | Needs attention | Only for this tenant. Absent when there is nothing. |
| 3 | Shared with the system | A table of the resources the tenant shares with the system: services, jobs, static sites and the database. Columns: resource, kind, component, status for this tenant, version. |
| 4 | Only this tenant | A table of what belongs to this tenant alone: its addresses. Columns: resource, kind, component, status. |

Rules:

- The two tables are separate, shared first. There is no "belongs to" column:
  the title of each table says it.
- A shared resource shows the same status it has for the system (decision 46).
- Each resource leads to the Resource screen.
- Place kept: a dedicated tenant (reserved, decision 45) will have its own
  services, database and version in the "Only this tenant" table.

What delivery 2 adds (approved by the operator on 16 December 2026, from a
sketch):

- **Guests of this tenant**, a new part after the tables, with the form of the
  part Guests of the Environment screen: one line per guest (e-mail, last
  sign-in, "Remove"), the seats of the account beside the title, and the
  dashed line "Add guest" after the last one. With no guest of its own, the
  dashed line takes the place of the sentence and says so.
- Under the list, a sentence says that the guests of the environment also
  open this address, how many they are, and leads to them.
- A tip beside the title says that these guests open only the addresses of
  this tenant.
- Removing a guest here says that they still open the address when they are
  also a guest of the environment.
- Narrow: a resource of the two tables becomes its name with its status
  beside it, and under them its kind, component and version. An address takes a
  line, and its status the last one. Nothing scrolls sideways.
- This part depends on closing each tenant address apart when one service
  answers all tenants ([families.md](families.md), "Door family"): proved live
  in roadmap step 2.11.

### 7. Resource

Approved by the operator. It answers "what is there to know about this
resource?" and fulfils decision 43: every property is available and secret
values never show. It is a full page, with its own step in the path. It is
reached from Environment, Tenant, Not managed, Domain and Shared platform. A
resource may be a service, a job, a static site, a database, an address or a
DNS record.

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Header | Name, whom it serves (component, environment, project and, when it applies, tenant), kind, status, the mark "Managed by the console" or "Not managed, never touched", and a link to the vendor's console. |
| 2 | Explained fields | The fields the console chose, as a list (agreed with the operator on 16 December 2026; it was a table of three columns): the name of the field, its value and, under it, what it is in one short sentence. A long value takes the whole width. They change with the kind of resource. The screen of one DNS record shows them the same way. |
| 3 | Variables and secrets | Only for a service or a job. The same table as on the Environment screen. |
| 4 | Labels | The `aleogr-*` labels and any other the resource has, each with its meaning. |
| 5 | All other properties | Everything else the vendor returns, in a table of two columns (property and value) with a filter. It starts collapsed and says how many there are. It can also be seen as the vendor returned it. |

Rules:

- Where the vendor returns a secret value, the screen shows "Value never
  shown", in the table and in the text as returned.
- A resource that is not managed: part 2 shows only the fields the console can
  explain for that kind; parts 4 and 5 always show.
- The path follows where the resource belongs: a resource of an environment
  sits under that environment; a DNS record sits under Domain.
- Places kept for delivery 3: "Change" and "Remove" in the header, never on a
  resource that is not managed.
- Open: how the console recognizes a DNS record it created, since DNS records
  have no labels. It is settled with the Domain screen.

### 8. Shared platform

Approved by the operator. It answers "is the instance on or stopped?", "who
uses it?" and "what does it cost?".

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Header | "Shared platform", the cloud, the name of its box and a link to the vendor's console. |
| 2 | The instance | The state in evidence: on or stopped, and when it stops or since when it is stopped; on the same line, at the right, "Stop" or "Turn on". Below, as name and value pairs: name (a link to its Resource screen), region, size, database version, address ("Private only"), automatic shutdown (when), nightly copy (when, and the newest copy of each database in the backup bucket; when it was not made yet, a link to the screen that creates it, which shows the plan first), automatic start (on or off), the cost of the month, and that the cost is not split among projects. |
| 3 | Who uses it | A table with one row per environment that chose the instance: project, environment (a link), database name, region of the environment and status. |
| 4 | The rest of the platform | A table with the other resources of the box: the private network (and how many boxes it is shared with), the automatic shutdown, the backup bucket and the spending alert, each with kind, status and details; each leads to the Resource screen. |
| 5 | Not managed, in this box | As on the Environment screen. Absent when there is nothing. |

Rules:

- The cost is of the whole platform and is not split among projects
  (decision 48).
- In part 3, an environment in another region carries a warning on its row:
  the program is far from the database and the data stays in the region of the
  instance (decision 26).
- With the instance stopped, part 3 shows the environments as offline with the
  "stopped" sign; it is not an error.
- Narrow windows and phones (agreed with the operator on 16 December 2026):
  the tables stay tables and never scroll sideways; a row folds into two
  columns. In part 3, the project and the environment stay side by side, and
  the region and the status go to the line below them. In parts 4 and 5, the
  resource and its status stay side by side, and the kind and the details
  each take a line of their own below.
- Not created yet: the screen says what the platform will hold and shows the
  dashed "Create the shared platform" block, which leads to "Before it
  starts" with the monthly cost (agreed with the operator on 18 December
  2026). It also says that a database instance that the console does not
  manage is not the shared platform, with a link to Not managed.
- "Turn on" and "Stop" in part 2, one at a time by the state of the
  instance, are the main action of this screen (brought to delivery 2 with
  the operator on 18 December 2026, roadmap step 2.5). Each is a task.
  "Turn on" costs, so it opens "Before it starts" with the price by the hour,
  the amount until the next automatic shutdown and the switch of the cost.
  "Stop" costs nothing: it asks to confirm in place.
- Creating (approved from a sketch on 18 December 2026): "Before it starts"
  lists one row per thing created (the box, the private network, the
  instance, its disk, the automatic shutdown, the backup bucket, the spending
  alert) with where and the cost a month of each, and a total row with the
  two ends: stopped and always on. Prices are the vendor's list, in its
  currency, with the day they were read. Below: what it does not do, the
  access, and the cost with its switch.
- The role to share a network: when the operator's account lacks it, a
  notice at the top of "Before it starts" says so, says that only the
  operator can give it and links to how; "Start" stays off.
- The instance is born on and stops at the first automatic shutdown: every
  day at 10 PM, São Paulo time.
- The spending alert: the amount a month is a field of "Before it starts",
  in the currency of the bill, which is the only one the vendor warns in.
  It comes filled in and the operator may change it.
- "Stop" and "Turn on" raise the access at the vendor when it is read-only
  and start on the way back, as every task does. For Google the access
  stays raised until the operator lowers it on Connections; the access
  table of "Before it starts" says so.
- The automatic start (delivery 3, approved from a sketch on 31 December
  2026): "Change", beside "Off" or its days and time, opens a page of its own
  with one switch, "Turn on by itself", the days of the week and the time, in
  São Paulo time. "Cost each month" compares now and after: the hours on, from
  the time chosen to the automatic shutdown; the schedule itself, free up to
  the number of schedules the vendor gives, which the page counts; the disk;
  and the total, with the switch "I saw the cost". It is born off, and turning
  it off is on the same page, with no cost. It is a task, with no project
  file: the platform has none.
- As built (step 3.4): switched on, the page comes with the working days at
  8 AM. The time has to be before the automatic shutdown, so that a day on
  ends on the same day. Another day or another time takes "I saw the cost"
  back, because it is another amount. The schedules counted are the ones of
  every box the console sees, managed or not; when one could not be read, the
  page says "up to" the price of a schedule. The task compares the schedule
  that is there with the one the page showed and does not go on when they
  differ. "Automatic start" on Shared platform shows the days and the time,
  and the line under "Stopped" says when it starts by itself.

### 9. Domain

Approved by the operator. It answers "which records does `aleogr.dev` have?",
"what does each one do?" and "which belong to the console?". It follows
decision 17: every record shows as it is at the provider, grouped by what it
does, and the console only changes the ones it created.

In order:

| # | Part | What it holds |
|---|---|---|
| 1 | Header | The domain, the DNS provider, how many records there are, how many are managed by the console and how many are not. A link to the provider's console. |
| 2 | Needs attention | For example a record of the console that points to an environment that is not in the cloud, or an environment address without its record. Absent when there is nothing. |
| 3 | Domain proofs | A table of the records that prove ownership of the domain to some service. |
| 4 | E-mail | A table of the e-mail records. |
| 5 | Project addresses | A table of the records that lead to environments, clean aliases and tenants, with a filter by project that is always present. |
| 6 | Other | Any record the console could not classify. Always last. Absent when there is none. |

Columns:

| Group | Columns |
|---|---|
| Project addresses | Name, type, points to, proxy (on or off), project, environment, managed (yes or no). |
| Domain proofs, e-mail and other | Name, type, content, managed (yes or no). |

Rules:

- Each record leads to the Resource screen.
- A record that is not managed shows "No" in the Managed column and is never
  touched.
- The record of the address of an environment is made by the vendor together
  with the door. It shows as managed, with its project and its environment,
  because the door it leads to is of the console. When the doors could not be
  read, a line above the table says that such a record may show as not
  managed.
- Narrow windows and phones (agreed with the operator on 16 December 2026):
  the tables stay tables and never scroll sideways. A row keeps the name, the
  type and "managed" side by side; the content (or where it points) goes to a
  line of its own below them, across the whole width, inside the same row.
  The other columns (proxy, project, environment) show only in a wide
  window; in a narrow one they are on the screen of the record.
- What a record is for (one sentence) has no column (agreed with the operator
  on 16 December 2026; it had one). It shows in a tip under the name of the
  record, in every table, while the pointer is over the name or the name has
  the focus, and it is always on the screen of the record. The tip is a small
  card in the colors of the theme. Where there is no pointer (a phone), the
  sentence is read on the screen of the record.
- In project addresses, the project and the environment are links to their
  screens; a record that is not managed has neither.
- Place kept: when a project is launched on its own domain (delivery 3), the
  header gains a switch between domains (for example `aleogr.dev` and
  `loja.com.br`), with the same screen for each. Delivery 1 has only
  `aleogr.dev`.
- How the console recognizes a record it created is settled in the DNS family
  contract: see [families.md](families.md).

### 10. Not managed

Answers: what exists that the console does not manage? Everything here is
shown and never touched.

| # | Part | What it shows |
|---|---|---|
| 1 | Header | The name of the screen, "Shown, never touched", and the counts: boxes, resources, repositories and DNS records. |
| 2 | Boxes not managed | One block per box (cloud project) without the labels of the console: its name, its folder and how many resources it has. A block opens into a table of its resources: resource, kind, region, status. |
| 3 | Loose resources in boxes of the console | Resources without the labels inside boxes that the console manages: resource, kind, where it is (project and environment, a link), status. |
| 4 | Repositories not managed | Repositories without a project file: repository, visibility, last change. |
| 5 | DNS records not managed | Only the count and a link to the Domain screen, where the records are listed. |

Rules:

- Inside this screen no item repeats the mark "Not managed": the screen
  already says it.
- Each resource leads to the Resource screen. A box and a repository link to
  the vendor's console.
- A part with nothing is absent. With nothing at all, the screen says
  "Everything is managed".
- Many boxes: blocks collapse; the header counts stay.

What delivery 2 adds (settled with the operator on 17 December 2026, by
description, with no sketch):

- **Doors not managed**, a new part after "Repositories not managed": the
  doors that exist at the vendor and that the console did not make. One line
  per door: the address it stands in front of, its kind, and how many guests
  it has. Shown and never touched, as the rest of the screen; each line links
  to the vendor's console.
- The header counts doors with the other counts. With no door of this kind
  the part is absent.
- It shows only while the Door connection is connected (see Connections).

### 11. Costs

Answers: how much is being spent this month, and where? The screen exists only
if reading costs proves possible (roadmap step 1.2). Numbers only; a chart of
the spending per day may come later without moving the rest.

| # | Part | What it shows |
|---|---|---|
| 1 | Header | The name of the screen, the month, the currency and "as of yesterday". |
| 2 | Summary | The month so far, the whole previous month, and how much of the spending alert is used. |
| 3 | Shared platform | Apart, not split among projects: one row per part of the platform (database instance, backup bucket) and a total row. Columns: part, month so far, previous month. |
| 4 | By project and environment | One row per environment and a total row per project. Columns: project, environment, month so far, previous month. |
| 5 | Dedicated to tenants | Only what is dedicated to one tenant: project, environment, tenant, what is dedicated, month so far. Absent when there is none. |
| 6 | Not managed | One row per box that the console does not manage, and a total row. Absent when there is none. |

Rules:

- The total of the summary is the sum of parts 3, 4 and 6. Part 5 is already
  counted in its environment and says so.
- A total row is set apart from the rows above it in a subtle way: a neutral
  band one tone above the table and medium-weight text. No strong color.
- The titles say that the two periods differ: "so far" for the current month,
  "whole month" for the previous one.
- An environment leads to the Environment screen, the platform to Shared
  platform, a box to Not managed.
- An environment without spending shows zero; it does not disappear.
- No projects: the summary and the shared platform part stay; part 4 says
  there is no project.
- Read only in delivery 1: no button to change the alert or a budget.

### 12. Connections

Answers: is the console able to talk to each vendor, and if not, what to do?

| # | Part | What it shows |
|---|---|---|
| 1 | Header | The name of the screen and the count ("3 of 3 connected"). |
| 2 | One block per connection | GitHub, Google Cloud, Cloudflare, in this order, every block open. |
| 3 | Signed in as | Apart, at the end: who is signed in, through which doorkeeper and since when, and a sentence saying that signing in gives no access to anything. Never an e-mail address. |

Inside each connection block, in order:

| # | Item | What it shows |
|---|---|---|
| 1 | First line | The vendor, the status (Connected, Expired or Not connected), one sentence on what the connection is for, and the button (Connect, Reconnect or Disconnect). |
| 2 | Last error | Only when there is one: what failed, when, and from when the data on screen is. |
| 3 | Properties | The account or organization, how the access is kept (borrowed for the session, or a token in the secret store), since when and until when. |
| 4 | What the console can do with it | The permissions in plain words. In delivery 1, all of them read. |

Rules:

- This is the only screen of delivery 1 with action buttons. They change the
  access of the console and nothing in the cloud. Disconnect asks for
  confirmation.
- The value of a stored token is never shown.
- A connection that is down or expired moves to the top, carries an alert
  border and its button becomes the prominent one. The warning strip of the
  frame points here.
- First time, nothing connected: the three blocks show "Not connected", a
  sentence at the top says where to start (GitHub, where the projects are),
  and that button is the prominent one.
- A new vendor (AWS) is one more block; nothing moves.
- The real list of permissions comes from roadmap steps 1.2 and 1.3.

What delivery 2 adds (approved by the operator on 17 December 2026, from a
sketch):

- **The access line**, in each block, after the properties: a mark with two
  levels, "Read" and "Write", the current one filled; one sentence saying who
  raised it (the operator, or which task, as a link) and until when; and the
  button that raises or lowers it. In "Write" the mark and the border of the
  line take the warning color: write is not the normal state.
- **What the console can do with it** becomes two columns: "Can read" and
  "Can write, only while raised".
- Raising by hand is possible and not needed: the sentence says that a task
  raises the access when it needs to and gives it back when it ends.
- How each vendor does it, in the words of the button (checked in roadmap
  step 2.14, [facts.md](facts.md)):
  - GitHub: "Raise to write" sends the operator to authorize the second app,
    the one that can write (decision 59); "Lower to read" ends that access
    and leaves the reading as it is.
  - Google Cloud: "Raise to write" sends the operator to the vendor's page to
    accept the wider access; "Lower to read" ends the whole access, because
    the vendor cannot take back one part alone, and sends the operator to
    connect again for reading. The button says so before it acts.
  - Cloudflare: "Add write token" and "Remove write token" do not act. The
    console only reads its secret store, so each opens the steps to do it
    there: a second token, made by the operator at the vendor.
- **Door**, a fourth block, after Cloudflare: what stands in front of a closed
  address and holds its guest list, with its own token. Not connected, it says
  that the first "Initialize" of a closed environment needs it. Connected, its
  properties add how many doors the console has, the seats in use and how
  many doors are not managed, a link to Not managed.
- The header counts four connections and says how many can write now.
- The list of what can be written is what the vendor says about the access
  when it is raised; nothing is shown from memory.
- The Door block is built with the door itself, in roadmap step 2.7.

### 13. Preferences

Answers: how do I want to see the console, and how do I leave? A full page,
reached from the button in the top bar; it is not in the side navigation.

| # | Part | What it shows |
|---|---|---|
| 1 | Theme | Three options, one chosen: System (the default, "follows this device"), Light, Dark. |
| 2 | Language | The list of languages, one chosen. In delivery 1, only English. |
| 3 | A sentence | The choices are kept in this browser; another browser or device starts with System and English. |
| 4 | Sign out | Apart, at the end, with a sentence: it ends the session and the access borrowed from the vendors; nothing in the cloud changes. |

Rules:

- A choice takes effect at once; there is no save button.
- With a single language the Language part still shows, so the place exists
  when Portuguese arrives.
- Sign out does not ask for confirmation: leaving destroys nothing.
- Who is signed in is not shown here; it is on Connections.

### 1. Presentation

Answers: what is this, and where do I sign in? It is the public page at the
root, and it is discreet: it invites nobody in. The entrance sits in a corner
of the top, for who knows it is there.

| # | Part | What it shows |
|---|---|---|
| 1 | Top, left | The name, small. |
| 2 | Top, right | "Sign in" as plain text, and the theme button. |
| 3 | Center | One sentence in ordinary type: a private console, nothing here is public. |
| 4 | Foot | A link to the source repository. |

"Sign in" opens a small menu held to the corner of the top, without leaving
the page: one line ("For the operator only") and one button ("Continue with
Google").

Rules:

- No data shows: no project, count, name or status of anything.
- No large button and no Material 3 Expressive element on this screen.
- No credentials are typed here: the password is typed on the doorkeeper's
  page (decision 38).
- No side navigation and no path: the frame exists only after signing in.
- The menu closes on a click outside or with the Esc key. On phones it opens
  under the top, as wide as the screen.
- Who is already signed in and opens the root goes straight to the Overview.
- The theme button switches among system, light and dark; the full choice is
  on Preferences.
- The button in the menu follows the doorkeeper's branding rules (see
  [facts.md](facts.md)): it carries the Google "G" in its own colors, on the
  light or the dark look those rules define. Approved by the operator on the
  real screen; the sketch drew it as plain text. It stays inside the menu, so
  the page stays discreet.
- There is no logo decided.

### 2. Sign-in refused (a state of the Presentation)

Answers: why did I not get in, and what do I do? It is the Presentation with
the "Sign in" menu already open and a message in the place of the line "For
the operator only", above the button.

| Situation | Message | Button |
|---|---|---|
| An account that is not the allowed one | The account cannot enter; the console has a single operator. | Try another account |
| The sign-in failed or was cancelled | The sign-in did not finish, when, and that nothing was changed. | Try again |
| The session ended | The session ended; signing in again leads back to where the operator was. | Continue with Google |

Rules:

- The message never says which account is allowed, nor the name or address of
  who tried. A stranger learns nothing.
- No technical error code on screen; the detail stays in the log of the
  service.
- The message has no alert color and no icon: it follows the discreet line of
  the page.
- Nothing of the console shows behind the message.
- After a session that ended, signing in again returns to the screen the
  operator was on.

## Left out, and to verify during construction

Left out of this layout on purpose:

- The screens and actions of deliveries 2 and 3. Only their places are kept
  (see the map and the frame).
- The base color and the logo. The sketches used a blue-green color and a
  letter in a square; neither is decided.
- The exact wording of every text and tip. The texts in the sketches are
  examples; all texts come from translation files (decision 39).
- Phone versions of each screen. The frame, the Overview and the Presentation
  were drawn for phones; the other screens follow the same rules (the tables
  scroll sideways inside their own area) and were not drawn.
- A chart of spending per day on Costs.
- Tips on column titles and on loose terms were written as a rule and drawn
  only on the titles of parts.

To verify during construction, because the layout depends on it:

- Whether costs can be read (roadmap step 1.2). If not, the Costs screen, the
  cost columns and the cost item of the Overview do not exist.
- What each resource reports while the shared instance is stopped.
- The format of a version; `1.9.2` in the sketches is only an example.
- The real list of permissions of each connection (steps 1.2 and 1.3).
- No sketch was checked in a browser by the model; the operator saw them. The
  first real screens in `dev` are the check of spacing, contrast and widths.

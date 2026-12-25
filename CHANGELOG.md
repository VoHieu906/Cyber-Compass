# Changelog

What changed in each release of CyberCompass, for the people who use, teach with or run it. The
format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html): see "Releasing" in
[docs/DEPLOYMENT_GCP.md](docs/DEPLOYMENT_GCP.md).

## [1.4.0] - 2026-12-25

### Added

- **A new beginner course: Computer Networking 101.** 35 lessons follow one small message from a
  program on a laptop to a program on a server and back: cables, addresses, routers, TCP, the inside
  of both computers, names, encryption, email, the cloud, and how to find a fault.
- **Three network labs that go with it:** an office where only some computers see each other, a
  tunnel in which small pages load and large ones hang, and a connection that fails only sometimes.
- **"On this page" and the text fold together.** Folding or opening a heading in one place does the
  same in the other, in lessons and in blog posts, and a small sign in the list shows which text is
  folded. Prefer them apart? Turn it off under Settings, Preferences.
- **Four new command line labs**, from easy to hard: a laptop that cannot reach the internet, a web
  shop that is down after a restart, a release that breaks a service on Kubernetes, and a sudden
  flood of requests on Google Cloud. You find the cause, repair it and prove that it works. More
  than one fix counts, and a wrong one shows what it did and can be undone.
- **See what your commands do.** These labs draw the system beside the terminal and fill it in as
  you find things out. Output can also be shown as a table or a chart, and a piped command shows
  what each step passed on. Every drawing can be hidden.
- **Less to memorise.** "What do you want to do?" leads from an aim to a command with its parts
  explained, Tab completes what you type, and a mistyped command gets a suggestion.
- **For authors:** a lab can describe its own system and its own command line tools, in the lab
  editor or in a package written by an AI chatbot. The lab guide explains how, with a full example.
- **An overview of one chapter for AI chatbots.** "Overview" beside a chapter on the Courses page
  exports that chapter in full, with the titles and objectives of every other lesson, so a large
  course fits into a chat. The command line has it as `--chapter`.
- **The course overview says more:** the address of every source, and which sections cannot be
  removed because a graded exercise uses them. In the JSON export, `sources` is now a list of
  `{label, url, note}` instead of labels.

### Changed

- **A task map for every lab.** Tasks are shown as a map with one open task beside it, so a long
  lab needs no scrolling back and forth. After you finish, the map becomes a review of how you
  solved each task and why it mattered.

### Fixed

- **A feedback loop with three steps** no longer cuts off its lowest arrow.
- **A course exported as a zip and imported back changes nothing.** An image with the same bytes
  and alt text as a stored one is reused, so unchanged lessons no longer get a draft and images are
  not stored twice. An import no longer changes the alt text of an image that is already stored.
- **An exported course can always be imported again.** A text that began with a question mark was
  written in a form that could not be read back.
- **On a phone,** the numbers of a scale are no longer cut off, and long addresses and long rows of
  bits wrap instead of running off the screen.

## [1.3.0] - 2026-12-24

### Added

- **Publish a course with all its lessons in one step.** "Publish course and lessons" on the
  Courses page first shows what would go live: new and changed lessons, and any that are not ready
  and why. It then publishes the lessons one by one and switches the course on last. If it is
  interrupted, "Continue" picks up where it stopped.
- **Italic and underline in lessons and blog posts.** Authors can write `*italic*` and
  `++underline++` as well as `**bold**`, and combine them. The text block of the editor has B, I and
  U buttons.

### Changed

- **Wider lessons and blog posts.** Drawings, tables and code now use the free space beside "On
  this page", so they need less scrolling. Lines of text are only a little longer than before, to
  stay comfortable to read.
- **Bold text is clearly bold.** It was hard to tell from the text around it. Code inside bold text
  now shows as code instead of showing its backticks.
- **One notification about new lessons.** When several lessons are added to a course in one go,
  learners get one message with their number instead of one per lesson. A lesson is announced only
  once: hiding it and publishing it again tells nobody a second time.
- **A shorter, clearer guide for writing lessons with an AI chatbot.** The guide is about a third
  shorter, explains each kind of block in one place, and asks for every concept to be shown in more
  than one way, with sources. The course overview that goes with it now shows heading levels, and
  the errors copied for the chatbot say which rule was broken.

### Fixed

- **Publishing at the same moment.** Two people publishing at once could get an error; the platform
  now tries again by itself.
- **Chapter numbers in lesson packages.** A package can name the chapter of a new lesson by its
  number, as the error messages already said.

## [1.2.0] - 2026-12-22

### Changed

- **"On this page" stays on screen.** In lessons and blog posts, the list of sections is now a
  framed panel that always fits the window. A long list scrolls inside the panel and keeps the
  section you are reading in view.
- **Command options explain themselves directly.** Pointing at, tapping or tabbing to an option in
  a command (such as `-n` in `head -n 15`) shows what it means straight away, with its source at
  the bottom. The "Options in this command" list under each code block is gone. Keyboard users
  reach every option with Tab, Escape closes the explanation, and screen readers read it out.
- **Comparisons are easier to follow.** Each thing compared has its own colour on its heading and
  a light tint on its values, so a value can be traced to its column at a glance. Every heading
  still names what it compares.
- **Details open beside what you click.** In trees, flow charts, feedback loops, network
  drawings and groupings, clicking (or pressing Enter on) a marked item now opens its details in a
  small box right next to it, instead of below the drawing where you had to scroll to find them.
  Escape or a click elsewhere closes it. On a phone the details slide up from the bottom of the
  screen, and printed lessons still list every detail.
- **Trade-offs read as two sides.** In a trade-off slider, the two sides are blue and orange, and
  the track blends smoothly from one to the other through a neutral middle.

### Added

- **Headings at three levels, and folding by heading.** Lessons and blog posts can have headings
  at three levels, each with its own size and colour, so a part and its sub-parts are easy to tell
  apart. "On this page" shows them as a tree. Every heading has a small arrow that folds it away
  with everything under it, and one button folds or opens them all; the page remembers what you
  folded. A link to a folded part, "On this page" and your browser's find all open it again, and
  printing shows everything. In the content editor, each heading has a level picker that warns
  when a level is skipped. Lessons and posts written before keep one level: their headings take the new
  level-one style (a little bolder, in a colour of their own) and gain the fold arrow. The nine
  longest lessons of Computer Architecture 101 already use the levels.
- **Lines that show where you are.** Beside the text of a lesson or blog post, a thin line runs
  from each heading to the end of its part, like the lines beside nested comments. The lines of the
  part you are reading stand out. Point at a line to see which heading it belongs to, or click it to
  fold that part away.
- **Colours in diagrams.** Authors can colour a few steps, nodes, devices or items, and the lines
  between them, in flow charts (and feedback loops), trees, network drawings and groupings, using
  the same six colours as the layer drawings. When a colour means something, a key under the
  drawing says what, the text version names it, and the details box of a coloured item repeats
  it. Selecting an item in a coloured drawing fades the rest instead of changing its colour.
  Drawings without colours look exactly as before. In the content editor, each node and line has
  a colour picker (the six colours or the default) with a live preview, and the key is edited
  next to them.
- **Heading levels for lessons edited in the admin.** Loading the content files leaves those lessons
  as they are, so a new command, `content:apply-heading-levels`, gives them the new levels. It can
  show first what it would change, changes nothing but the levels, and lists every heading that no
  longer matches. The deployment guide has the steps.

### Fixed

- **Deploying from Windows.** The deployment script no longer has Git Bash turn the health check
  path `/up` into a Windows folder, and the deployment guide explains how to make `gcloud` use its
  own Python.

## [1.1.2] - 2026-12-20

### Fixed

- **Production web image build.** The 1.1.1 web image could not be built for deployment: its
  type check also read test files, which use example data kept outside the web app's folder.
  The production build now checks only the app itself (the tests are still checked in
  development and CI), and every release builds both production images exactly as a deployment
  does before it is tagged, so this cannot reach a deploy again.

## [1.1.1] - 2026-12-20

### Fixed

- **Flow diagrams for screen readers.** A step in a flow diagram is now announced with exactly
  the words it shows, its note included, so people who use speech or a screen reader can find and
  name it by what they see. This applies to every lesson's flow diagrams.
- **Accessibility checks on fixed lessons.** The automated accessibility check now always covers
  the same lessons (a flow diagram, a converted layer stack and a recursive layer picture), so a
  problem in one of them can no longer slip through depending on which lesson was edited last.

## [1.1.0] - 2026-12-20

### Added

- **Recursive layer diagrams.** One `layer-stack` block now draws both plain layer stacks and
  recursive layers: layers that span several scopes, layers built on lower layers, and links
  between their items. A side that continues past the drawing is marked "continues outside".
- **Pan and zoom for large layer diagrams.** The recursive stage can be dragged, zoomed and
  recentred with a mouse, touch or the keyboard. An item's details open in a popover next to it.
- **Warnings for broken blocks.** A block that no longer passes its checks is kept with its
  problems listed, never dropped. Learners see a short placeholder in its place, and admins see a
  count and a filter in the lesson and post lists.
- **Lossless package import.** A package with a broken block still imports: the block comes in as
  broken and is listed in the import report, so nothing is lost and an admin can fix it in the
  editor.
- **The version on every page.** The footer shows the release version, with its commit and build
  date on hover or keyboard focus. The admin overview has an About panel that compares the
  frontend's build with the API's and warns when they differ.

### Changed

- **The `zoom` block is replaced by `layer-stack`.** Existing lessons are converted automatically
  when this release is deployed, and so are packages that still use `zoom` when they are imported.

### Fixed

- **Background workers after a code change.** In development, a rebuild no longer leaves the old
  API, worker or scheduler process running beside the new one.

### Removed

- **The AWS deployment.** Google Cloud is now the only deployment target. Uploads and package
  transfers keep using Cloud Storage through its S3-compatible API, and they can be tested locally
  before a deploy.

## [1.0.0] - 2026-12-19

### Added

- First deployment on Google Cloud: learning paths, lessons, assessments, labs, the blog and the
  admin console, live for the first time.

[1.4.0]: https://github.com/VoHieu906/Cyber-Compass/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/VoHieu906/Cyber-Compass/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/VoHieu906/Cyber-Compass/compare/v1.1.2...v1.2.0
[1.1.2]: https://github.com/VoHieu906/Cyber-Compass/compare/v1.1.1...v1.1.2
[1.1.1]: https://github.com/VoHieu906/Cyber-Compass/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/VoHieu906/Cyber-Compass/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/VoHieu906/Cyber-Compass/releases/tag/v1.0.0

# Changelog

All notable changes to techo5-opentodo. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.2.0] - 2026-12-19

### Changed

- Done on a task with open subtasks asks first, then completes them at every depth with it, as
  OpenTodo's apps do. It does not ask when the account keeps open subtasks, or for a recurring task.

### Fixed

- Open subtasks under a completed task are no longer listed, as in OpenTodo's apps.

## [0.1.1] - 2026-12-18

### Fixed

- A Done or Undo tap marks the task whose button was drawn, also when a refresh reorders the list
  around the tap.
- A Done still within its 5 seconds when the address or token changes goes to the server the task
  was shown from, never to the new one.

### Changed

- The README says that with an `http://` address the API token travels in clear text.

## [0.1.0] - 2026-12-17

### Added

- A page under the Add-ons tab with OpenTodo's Today (its overdue part first), and the Inbox or
  chosen projects, switched with chips in the name bar. Each task has a Done button: the row is
  struck at once with an Undo button, and the task is marked done on the server only after 5 seconds
  without Undo. A Today task is not repeated in its project's list unless the settings say so.
- A card over the clock: off, one line by the clock, a compact card with the next two Today tasks,
  or a larger one with up to six tasks of Today and chosen projects.
- Settings with a Test button that says the server's version, whom the token signs in as, whether it
  may mark tasks done, and which of the projects named were found.
- English and German, by the device's screen language.
- Subtasks indented under their parent on the page, a step for each level up to three, and marked
  with "›" on the More card; a subtask shown without its parent above it names the parent under its
  title.

[Unreleased]: https://github.com/tioan/techo5-opentodo/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/tioan/techo5-opentodo/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/tioan/techo5-opentodo/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/tioan/techo5-opentodo/releases/tag/v0.1.0

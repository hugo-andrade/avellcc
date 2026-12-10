# Changelog

## [0.3.1](https://github.com/hugo-andrade/avellcc/compare/v0.3.0...v0.3.1) (2026-12-10)


### Features

* add Clevo EC power profile command and streamline systemd reload ([95763b1](https://github.com/hugo-andrade/avellcc/commit/95763b12f189e8ec8d6c7b792c7ca0a23ce1bbb5))

## [0.3.0](https://github.com/hugo-andrade/avellcc/compare/v0.2.4...v0.3.0) (2026-04-07)


### ⚠ BREAKING CHANGES

* --restore flag removed from keyboard and lightbar commands. Use `avellcc reload` instead.

### Features

* add top-level reload command and suspend/resume hook ([d149a0f](https://github.com/hugo-andrade/avellcc/commit/d149a0fb3b10996a7acd8460f5b2828ba29d7bd2))

## [0.2.4](https://github.com/hugo-andrade/avellcc/compare/v0.2.3...v0.2.4) (2026-03-08)


### Bug Fixes

* rename udev rules and improve systemd service ([0a3ec6f](https://github.com/hugo-andrade/avellcc/commit/0a3ec6f250d820d58fb7c7a12b7a62fb12876443))
* rename udev rules to 99-avellcc.rules for naming consistency ([9a2212a](https://github.com/hugo-andrade/avellcc/commit/9a2212a3fa6738cef6c2307d70152429611ef199))

## [0.2.3](https://github.com/hugo-andrade/avellcc/compare/v0.2.2...v0.2.3) (2026-03-08)


### Features

* add interactive TUI panels for keyboard, lightbar, and fan ([f932f80](https://github.com/hugo-andrade/avellcc/commit/f932f80f2f3d3d296538504eecfc766677088229))

## [0.2.2](https://github.com/hugo-andrade/avellcc/compare/v0.2.1...v0.2.2) (2026-03-08)


### Features

* add install script and improve README installation docs ([8945ae6](https://github.com/hugo-andrade/avellcc/commit/8945ae64e7ff448dbaa2690a1216e9cde34e2ead))

## [0.2.1](https://github.com/hugo-andrade/avellcc/compare/v0.2.0...v0.2.1) (2026-03-08)


### CI

* add Makefile, linter, GitHub Actions workflows, and issue templates ([53e09be](https://github.com/hugo-andrade/avellcc/commit/53e09bea3ca6665737a311b2ac83d2b929e143d8))
* bump GitHub Actions to latest versions ([660cea4](https://github.com/hugo-andrade/avellcc/commit/660cea4a95e856645b046a8166dd710952ba8a59))

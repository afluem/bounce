# Changelog

## [0.2.0](https://github.com/afluem/bounce/compare/v0.1.0...v0.2.0) (2026-11-30)


### Added

* decode utf-8 dsn addresses and add the owner_changed category ([b624c1f](https://github.com/afluem/bounce/commit/b624c1fe4f181ca18e3a2beacd96601ab62008ef))

## 0.1.0 (2026-11-30)


### ⚠ BREAKING CHANGES

* rename module path and links to the afluem organization

### Added

* add NewReply for the code and text smtp clients report ([e7495ab](https://github.com/afluem/bounce/commit/e7495aba21785630df1dff39b407fc7c3a9498a4))
* classify unregistered details by subject and add the lmtp stage ([8077a4c](https://github.com/afluem/bounce/commit/8077a4c9f1b4a6bd2e331a034be05c5cb298dff2))
* expose the notification and returned message headers of a dsn ([3919cb2](https://github.com/afluem/bounce/commit/3919cb2ed7d4e92d1533d7c40619b46b16f69e84))
* parse delivery status notifications per recipient ([855e959](https://github.com/afluem/bounce/commit/855e95926e1b986a00ae9de74ee10d5e9de412ca))
* parse smtp replies and classify delivery failures ([93cb386](https://github.com/afluem/bounce/commit/93cb3860de8451d204de4776ebd717e7a17a4510))
* tolerate deviant dsn shapes and list them as anomalies ([bc23ccd](https://github.com/afluem/bounce/commit/bc23ccd3bb7680baa7f09c68f0e4e95d165ab687))


### Fixed

* bound flattened diagnostics and accept deviant dsn shapes ([0d88659](https://github.com/afluem/bounce/commit/0d88659a9ee88fadeb6831633f3e409729849793))
* classify sender bans, delayed dsns and dsn fields correctly ([6812da9](https://github.com/afluem/bounce/commit/6812da9bb1acbf73f5f5c41d5da4b09c65ca03cf))
* close suppression and limit gaps found in review ([101f860](https://github.com/afluem/bounce/commit/101f860574c9ac4f53da9653baf762bd68cf7686))


### Chores

* rename module path and links to the afluem organization ([01fd10e](https://github.com/afluem/bounce/commit/01fd10ec77643a237afbfd1e6edacf5e7dfa0765))

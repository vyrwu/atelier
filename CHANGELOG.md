# Changelog

All notable changes to this project will be documented in this file.

The format loosely follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project aims for [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.3.0](https://github.com/vyrwu/atelier/compare/v1.2.0...v1.3.0) (2026-12-15)


### Features

* **agent:** Restore Antigravity CLI support ([#124](https://github.com/vyrwu/atelier/issues/124)) ([514ecc7](https://github.com/vyrwu/atelier/commit/514ecc75efd661d3a255c494a6fc60c0b4fddb98))
* **agent:** Show the 5h quota only above 80% ([#133](https://github.com/vyrwu/atelier/issues/133)) ([0be4bf1](https://github.com/vyrwu/atelier/commit/0be4bf1d15b80b48d3eee4967b8ac813fba45a58))
* **cli:** Administer a space's windows ([#120](https://github.com/vyrwu/atelier/issues/120)) ([d2001a8](https://github.com/vyrwu/atelier/commit/d2001a83015b3086e01a4202a9b09b1e13998bc2))
* **ui:** Count merge-queued PRs in M-s ([#134](https://github.com/vyrwu/atelier/issues/134)) ([9a7ae74](https://github.com/vyrwu/atelier/commit/9a7ae744ccb28b4f74db17c5d96bbcc90aede631))
* **ui:** Default M-p to active PRs, M-A for all ([#127](https://github.com/vyrwu/atelier/issues/127)) ([45bbeb6](https://github.com/vyrwu/atelier/commit/45bbeb6a8f48dd1669271516a5398449830a37ce))
* **ui:** Focus spaces at the top of M-s ([#119](https://github.com/vyrwu/atelier/issues/119)) ([0b24aa1](https://github.com/vyrwu/atelier/commit/0b24aa1ca90ebd1227108768b9d30ade4ef2030d))
* **ui:** merge and force-merge pull requests with M-m and M-M ([#136](https://github.com/vyrwu/atelier/issues/136)) ([1075d33](https://github.com/vyrwu/atelier/commit/1075d333460dc3a7c8e7c82beb19cea788f9731b))
* **ui:** Pin new spaces while focused ([#131](https://github.com/vyrwu/atelier/issues/131)) ([1581881](https://github.com/vyrwu/atelier/commit/1581881c6b363bed3268c5b05637dc76fbd09006))
* **ui:** Rebase PRs and show merge state ([#138](https://github.com/vyrwu/atelier/issues/138)) ([10b9de5](https://github.com/vyrwu/atelier/commit/10b9de59fb87105f95de82ff757f9520fd6006f1))


### Bug fixes

* **agent:** Drop the Antigravity quota tilde ([#132](https://github.com/vyrwu/atelier/issues/132)) ([bf8928b](https://github.com/vyrwu/atelier/commit/bf8928bf5261224cf1978f81812bda44e2023aef))
* **agent:** Keep attention in step with agents ([#144](https://github.com/vyrwu/atelier/issues/144)) ([1525a35](https://github.com/vyrwu/atelier/commit/1525a35a278a36305896b9640a9cb145e5f8715d))
* **agent:** Migrate legacy workspace guides on launch ([#130](https://github.com/vyrwu/atelier/issues/130)) ([66168bf](https://github.com/vyrwu/atelier/commit/66168bf3e9a49257fc313a8feb4efc5aa665ed47))
* **agent:** Read Antigravity quota between sessions ([#135](https://github.com/vyrwu/atelier/issues/135)) ([8837632](https://github.com/vyrwu/atelier/commit/88376327b98bd2aebc85a426943f4d4fb992f0da))
* **agent:** Show Antigravity quota as 5h and 7d ([#128](https://github.com/vyrwu/atelier/issues/128)) ([7cd5907](https://github.com/vyrwu/atelier/commit/7cd590760563ab302001a9d073d3391e9bc5a277))


### Performance

* **ui:** Draw popups without walking the Trash ([#126](https://github.com/vyrwu/atelier/issues/126)) ([db51a4b](https://github.com/vyrwu/atelier/commit/db51a4bf5360163576a246583b2a262cc47750db))


### Docs

* **readme:** Show the Atelier home screen ([#139](https://github.com/vyrwu/atelier/issues/139)) ([c35016a](https://github.com/vyrwu/atelier/commit/c35016a3ca07b4af37c16e6cb9c4ab31822fe2df))

## [1.2.0](https://github.com/vyrwu/atelier/compare/v1.1.0...v1.2.0) (2026-11-08)


### Features

* **agent:** add Grok Build provider ([#115](https://github.com/vyrwu/atelier/issues/115)) ([d341b42](https://github.com/vyrwu/atelier/commit/d341b42a5b24fea4e22b8b7a5ec714a0d9d1540a))
* List, purge, and garbage-collect spaces ([#112](https://github.com/vyrwu/atelier/issues/112)) ([6780a35](https://github.com/vyrwu/atelier/commit/6780a35b8cda1936722187d3ec4d25354efd44b3))
* Poll PR status from a tmux status job ([#110](https://github.com/vyrwu/atelier/issues/110)) ([eca0fe2](https://github.com/vyrwu/atelier/commit/eca0fe298c41a253c21d50a6a20af6896255dad1))
* **ui:** Mark merge-queued PRs in M-p ([#109](https://github.com/vyrwu/atelier/issues/109)) ([2472f89](https://github.com/vyrwu/atelier/commit/2472f89eb764a95b1525a319bd8d0ab54014a98f))


### Bug fixes

* **security:** Harden supply chain and release automation ([#113](https://github.com/vyrwu/atelier/issues/113)) ([9d366a4](https://github.com/vyrwu/atelier/commit/9d366a45969446e3d3239188cc3a86a8708d4a44))

## [1.1.0](https://github.com/vyrwu/atelier/compare/v1.0.1...v1.1.0) (2026-11-04)


### Features

* **agent:** Add Codex, session handoffs, and usage indicators ([#107](https://github.com/vyrwu/atelier/issues/107)) ([845f806](https://github.com/vyrwu/atelier/commit/845f80605407528fd10db9896261a488b9a088b0))

## [1.0.1](https://github.com/vyrwu/atelier/compare/v1.0.0...v1.0.1) (2026-10-25)


### Bug fixes

* **ui:** Re-run an open PR diff window on reopen ([#106](https://github.com/vyrwu/atelier/issues/106)) ([2f38bc9](https://github.com/vyrwu/atelier/commit/2f38bc95bea8262a4a3973d12a658892a2dbc092))


### Docs

* Replace V1.md with DESIGN.md, sync with v1 ([#102](https://github.com/vyrwu/atelier/issues/102)) ([fe5656c](https://github.com/vyrwu/atelier/commit/fe5656ce316998d5e025c06567c20837ca19e3c3))

## [1.0.0](https://github.com/vyrwu/atelier/compare/v0.9.0...v1.0.0) (2026-09-26)


### ⚠ BREAKING CHANGES

* replaces the v0.x implementation; config, state, and integration are not backward compatible.

### Features

* Atelier v1, a workshop for agents ([#100](https://github.com/vyrwu/atelier/issues/100)) ([1ca9fad](https://github.com/vyrwu/atelier/commit/1ca9fadfee7b5d2a7cee4a1c1cb43de7d373a3d8))


### Bug fixes

* **sandbox:** run the freshly-built binary, not the installed one ([#98](https://github.com/vyrwu/atelier/issues/98)) ([632fb9b](https://github.com/vyrwu/atelier/commit/632fb9b2cc1a5cc7cb8d800ace55846351585c4c))


### Docs

* **readme:** Fix key tables and notation ([#101](https://github.com/vyrwu/atelier/issues/101)) ([f210620](https://github.com/vyrwu/atelier/commit/f210620348f5f8f615e5c15efe532023f4afd09d))

## [0.9.0](https://github.com/vyrwu/atelier/compare/v0.8.0...v0.9.0) (2026-08-17)


### Features

* **ai:** track token usage for background Claude calls, fix --tools flag regression ([#95](https://github.com/vyrwu/atelier/issues/95)) ([906ea92](https://github.com/vyrwu/atelier/commit/906ea92200d0a678e2392a0163b5b71a46a72b91))

## [0.8.0](https://github.com/vyrwu/atelier/compare/v0.7.0...v0.8.0) (2026-08-08)


### ⚠ BREAKING CHANGES

* **config:** old [integrations]/[workspaces] name_gen_model/[claude] config keys are no longer read. Migrate to [ai]/[forge] per the map above.

### Features

* **config:** centralise AI config under [ai]/[forge] ([#94](https://github.com/vyrwu/atelier/issues/94)) ([8499dc5](https://github.com/vyrwu/atelier/commit/8499dc508d511a88ff35ab638772ca42c04c2efb)), closes [#34](https://github.com/vyrwu/atelier/issues/34)
* **workspaces:** make tag colors distinct ([#89](https://github.com/vyrwu/atelier/issues/89)) ([d25021f](https://github.com/vyrwu/atelier/commit/d25021fd25ea37df837a10e33a185c2b46dafa50))
* **workspaces:** watchdog + health check for refresh daemon ([#93](https://github.com/vyrwu/atelier/issues/93)) ([03a91f8](https://github.com/vyrwu/atelier/commit/03a91f8f39eaca9b2114b43770acf20781fdcdae))


### Bug fixes

* **state:** canonicalize session-name keys in statestore ([#90](https://github.com/vyrwu/atelier/issues/90)) ([e296e43](https://github.com/vyrwu/atelier/commit/e296e43b4fffc3f1d729090de167f8ae3139a551))
* **workspaces:** finished turn is idle, not running ([#91](https://github.com/vyrwu/atelier/issues/91)) ([beb8326](https://github.com/vyrwu/atelier/commit/beb83269e7853b1bdf5cd45104e6c4e9ea12601f))

## [0.7.0](https://github.com/vyrwu/atelier/compare/v0.6.0...v0.7.0) (2026-08-08)


### Features

* **workspaces:** continuous workspace observer — live badges, recap, agent status ([#85](https://github.com/vyrwu/atelier/issues/85)) ([902bc25](https://github.com/vyrwu/atelier/commit/902bc25ffe0ccf26ae3df23ab117292a5fbbac77)), closes [#17](https://github.com/vyrwu/atelier/issues/17) [#51](https://github.com/vyrwu/atelier/issues/51)


### Docs

* sync docs with observer-loop + kernel state ([#88](https://github.com/vyrwu/atelier/issues/88)) ([005ec99](https://github.com/vyrwu/atelier/commit/005ec9971e8df7d0a7294ab076aea6eeac6dfbcf))

## [0.6.0](https://github.com/vyrwu/atelier/compare/v0.5.2...v0.6.0) (2026-08-08)


### Features

* **state:** kernelize tmux state — one model, invariants, reconcile ([#80](https://github.com/vyrwu/atelier/issues/80)) ([bbaa039](https://github.com/vyrwu/atelier/commit/bbaa039f74fb383cf68bd7a3c2cbfdf7a3c268ef))

## [0.5.2](https://github.com/vyrwu/atelier/compare/v0.5.1...v0.5.2) (2026-08-03)


### Bug fixes

* **claude:** keep [@ai](https://github.com/ai)_workspace_kind durable ([#79](https://github.com/vyrwu/atelier/issues/79)) ([651ec57](https://github.com/vyrwu/atelier/commit/651ec57397ef8cf168cca4541c6ab41ecc2b7d36))
* **host/popup:** open tools on the invoked client, not the first ([#73](https://github.com/vyrwu/atelier/issues/73)) ([51a86c5](https://github.com/vyrwu/atelier/commit/51a86c5134ffaff78f52a0a0e375bf09f89ca6bb))


### Refactors

* **aws:** replace aws-vault with granted assume ([#76](https://github.com/vyrwu/atelier/issues/76)) ([cc6210c](https://github.com/vyrwu/atelier/commit/cc6210c907e6ec1c6872ede0779ea0b42be1b400))

## [0.5.1](https://github.com/vyrwu/atelier/compare/v0.5.0...v0.5.1) (2026-07-22)


### Bug fixes

* **initgen:** popup C-] copy-mode in engine layer ([#71](https://github.com/vyrwu/atelier/issues/71)) ([0b36b04](https://github.com/vyrwu/atelier/commit/0b36b04da51c54e9a38c70474b31499f2b46879b))
* **workspaces:** pass {1} {2} to picker delete binds, not {} ([#70](https://github.com/vyrwu/atelier/issues/70)) ([0b41a26](https://github.com/vyrwu/atelier/commit/0b41a26e6bc1e986fefe81a06b6d920dd63fad2c))

## [0.5.0](https://github.com/vyrwu/atelier/compare/v0.4.0...v0.5.0) (2026-07-20)


### Features

* **workspaces:** allow dismissing default workspace from M-s ([#66](https://github.com/vyrwu/atelier/issues/66)) ([d6e0cad](https://github.com/vyrwu/atelier/commit/d6e0cadcda49d3267f2fb33809684aadcecd31a7))


### Bug fixes

* **workspace:** support dots in repo names ([#64](https://github.com/vyrwu/atelier/issues/64)) ([38cd4e7](https://github.com/vyrwu/atelier/commit/38cd4e71a44588c5ce3a3414b7b5401438631912))

## [0.4.0](https://github.com/vyrwu/atelier/compare/v0.3.2...v0.4.0) (2026-07-19)


### Features

* **sandbox:** ephemeral seeded demo/scenario environment ([#7](https://github.com/vyrwu/atelier/issues/7)) ([e1ddbff](https://github.com/vyrwu/atelier/commit/e1ddbffacaf967d66208a6f9c1002fe681e8cc5c))
* **workspaces:** AI-suggested tags on workspace creation ([#57](https://github.com/vyrwu/atelier/issues/57)) ([1248ec0](https://github.com/vyrwu/atelier/commit/1248ec086df734ff5f31f081f23489eda391bd78))
* **workspaces:** branch-first picker + live M-t tag preview ([#46](https://github.com/vyrwu/atelier/issues/46)) ([5925138](https://github.com/vyrwu/atelier/commit/59251389955aa45bd2ecf312d55bd6cfdc4794ff)), closes [#44](https://github.com/vyrwu/atelier/issues/44)
* **workspaces:** M-t workspace tagging ([#50](https://github.com/vyrwu/atelier/issues/50)) ([90db19e](https://github.com/vyrwu/atelier/commit/90db19e15c94f5644c5d1c8d86b4be3856b69ec9)), closes [#45](https://github.com/vyrwu/atelier/issues/45)
* **workspaces:** sticky M-s scope pin (M-p) ([#59](https://github.com/vyrwu/atelier/issues/59)) ([5202854](https://github.com/vyrwu/atelier/commit/520285444d79bb4096869ef9ad303fa411e1d434)), closes [#47](https://github.com/vyrwu/atelier/issues/47)


### Bug fixes

* **statusline:** render only the focused workspace in the bar ([#62](https://github.com/vyrwu/atelier/issues/62)) ([f66b38e](https://github.com/vyrwu/atelier/commit/f66b38e8fc0cb4c983382c4c6c79e95e87702275))
* **workspaces:** uniform two-line rows in M-s picker ([#48](https://github.com/vyrwu/atelier/issues/48)) ([4c84134](https://github.com/vyrwu/atelier/commit/4c84134ed9c7a2f068f11b2efd91802d487955c9)), closes [#43](https://github.com/vyrwu/atelier/issues/43)


### Refactors

* **workspaces:** workspace age, attention→tag→forge sort, clean footers ([#55](https://github.com/vyrwu/atelier/issues/55)) ([e9b92e4](https://github.com/vyrwu/atelier/commit/e9b92e4880c604047d6d4b47d850a4977c9e7bfd))


### Docs

* add feature-request template + conventions ([#40](https://github.com/vyrwu/atelier/issues/40)) ([37390b2](https://github.com/vyrwu/atelier/commit/37390b291899858b7b0f3c224551cf99ab0c0be5))
* refresh demo image after bug fix ([#63](https://github.com/vyrwu/atelier/issues/63)) ([8644251](https://github.com/vyrwu/atelier/commit/86442516203b9fd9fae847c6241932e6b93f730f))
* refresh demo image after picker fix ([#60](https://github.com/vyrwu/atelier/issues/60)) ([31add7f](https://github.com/vyrwu/atelier/commit/31add7f5ed37aa15249f23f34120a5234c3eb1e0))
* update demo image to latest M-s picker ([#58](https://github.com/vyrwu/atelier/issues/58)) ([06cb754](https://github.com/vyrwu/atelier/commit/06cb7545f0e836762cf5fb14a06de9369e16d994))

## [0.3.2](https://github.com/vyrwu/atelier/compare/v0.3.1...v0.3.2) (2026-07-13)


### Bug fixes

* **testtmux:** stop leaked bg-pull procs flaking the e2e suite ([#32](https://github.com/vyrwu/atelier/issues/32)) ([1cf3955](https://github.com/vyrwu/atelier/commit/1cf395515e6d67b4a21d2992789a0baece7ac816))


### Refactors

* **pg:** drop pgcenter, pgcli only ([#30](https://github.com/vyrwu/atelier/issues/30)) ([bb5ccc3](https://github.com/vyrwu/atelier/commit/bb5ccc3a75f568fc406d28bba87c16441430d0be))


### Docs

* redo README + splash; drop TPM plugin ([#29](https://github.com/vyrwu/atelier/issues/29)) ([f60bd80](https://github.com/vyrwu/atelier/commit/f60bd80cc4fdc186e51376bec78868f2949e14f1))

## [0.3.1](https://github.com/vyrwu/atelier/compare/v0.3.0...v0.3.1) (2026-07-12)


### Bug fixes

* **workspaces:** kill tmux before TempDir in become-race e2e ([#25](https://github.com/vyrwu/atelier/issues/25)) ([1b1897b](https://github.com/vyrwu/atelier/commit/1b1897b97c1e1cb4e4ec362e00f8f8f8bd3ac627))

## [0.3.0](https://github.com/vyrwu/atelier/compare/v0.2.1...v0.3.0) (2026-07-12)


### Features

* **kernel:** single-binary kernel with adapter ports ([#16](https://github.com/vyrwu/atelier/issues/16)) ([4f04dca](https://github.com/vyrwu/atelier/commit/4f04dca40f1557ac8cbb08bb7946da8c6474c842))
* **statusline:** forge PR badge after attention ([#22](https://github.com/vyrwu/atelier/issues/22)) ([6830b94](https://github.com/vyrwu/atelier/commit/6830b9431b026df63e05eb21917c99d59ddab058))
* **workspaces:** forge badge TTL 5m→1m ([#19](https://github.com/vyrwu/atelier/issues/19)) ([3e60bc5](https://github.com/vyrwu/atelier/commit/3e60bc5776b4d04ed1a63c72bb97bb5198337ca0))
* **workspaces:** recap under name in M-s picker ([#21](https://github.com/vyrwu/atelier/issues/21)) ([78243ab](https://github.com/vyrwu/atelier/commit/78243abeac66efa4af3c0bf0fd2fbe3253760952))


### Bug fixes

* **claude:** Resume respawned sessions over stale prompt ([#20](https://github.com/vyrwu/atelier/issues/20)) ([26406e9](https://github.com/vyrwu/atelier/commit/26406e9b1b03888ee38b47a65fa3ab7a72e921f1))
* **workspaces:** stop flaky ai.prompt loss in e2e ([#23](https://github.com/vyrwu/atelier/issues/23)) ([e919576](https://github.com/vyrwu/atelier/commit/e9195764422f9966cb9f934ad4ba8d816c8203e8))

## [0.2.1](https://github.com/vyrwu/atelier/compare/v0.2.0...v0.2.1) (2026-07-08)


### Bug fixes

* **workspaces:** handle branch-exists gracefully in creator ([#11](https://github.com/vyrwu/atelier/issues/11)) ([00b50a7](https://github.com/vyrwu/atelier/commit/00b50a7455358b6cff4564b54b40a44a0e92576b))
* **workspaces:** make Claude session restore survive delete + recover ([#9](https://github.com/vyrwu/atelier/issues/9)) ([1fd2ffb](https://github.com/vyrwu/atelier/commit/1fd2ffb87968b2ead6b1fc803a80b69bc2ffda65))


### Performance

* **workspaces:** speed up M-s picker + add loading box ([#10](https://github.com/vyrwu/atelier/issues/10)) ([024cc19](https://github.com/vyrwu/atelier/commit/024cc199dfadb7e782cc4bcb5580f6424d67df12))


### Refactors

* **workspaces:** move PR badge after attention icon ([#15](https://github.com/vyrwu/atelier/issues/15)) ([1ea47bf](https://github.com/vyrwu/atelier/commit/1ea47bf797d8ef6dc8d475a7537219a4a508eb40))

## [0.2.0](https://github.com/vyrwu/atelier/compare/v0.1.0...v0.2.0) (2026-07-08)


### Features

* **ghpr:** per-workspace GitHub PR status badge + open ([#13](https://github.com/vyrwu/atelier/issues/13)) ([9acbde9](https://github.com/vyrwu/atelier/commit/9acbde9319beb414dee99f26cd1bbbbb72dd2387))


### Bug fixes

* **release:** remove release-as pin so version bumps ([#6](https://github.com/vyrwu/atelier/issues/6)) ([71b0ef3](https://github.com/vyrwu/atelier/commit/71b0ef3bd4b662a380c89753a2404c7a4775c9db))
* **statusline:** show only the current workspace in the bar ([#12](https://github.com/vyrwu/atelier/issues/12)) ([e15c2ef](https://github.com/vyrwu/atelier/commit/e15c2efc81eee3a7ba15f02ce629af4a091661eb))
* **workspaces:** dim workspace selector highlight ([#2](https://github.com/vyrwu/atelier/issues/2)) ([7f98214](https://github.com/vyrwu/atelier/commit/7f982148e1692022b0a551011e807058d256b97f))
* **workspaces:** render build spinner over Claude popup ([#5](https://github.com/vyrwu/atelier/issues/5)) ([4c00214](https://github.com/vyrwu/atelier/commit/4c00214a237fe3b6da2e428b28ce4e3e00d487f7))
* **workspaces:** switch instead of detach on active delete ([#8](https://github.com/vyrwu/atelier/issues/8)) ([596d3ff](https://github.com/vyrwu/atelier/commit/596d3ff3ebdb7dc3eb050fb2bf0d59b2c2ee559a))


### Performance

* **logging:** add always-on operation timing to debug log ([#4](https://github.com/vyrwu/atelier/issues/4)) ([dc7877b](https://github.com/vyrwu/atelier/commit/dc7877ba0f016bf8eef6605f773c991970907a70))

## 0.1.0 (2026-07-07)


### Features

* **ccusage:** stack blocks/weekly/monthly with auto-refresh ([8884661](https://github.com/vyrwu/atelier/commit/88846619739e4d6bc183eb03724e4c59e2e7a029))
* **k8s:** M-c reopens the context picker ([9a21f93](https://github.com/vyrwu/atelier/commit/9a21f934db39aa3e3b112426705f33fa6829c3c5))
* **server:** detach-by-default exit + atelier server kill/gc ([cb8aa77](https://github.com/vyrwu/atelier/commit/cb8aa775ef65410080748a7cd65ed179c4ba51af))
* **tools:** add gh-dash, gh-enhance, ccusage ([e8dc201](https://github.com/vyrwu/atelier/commit/e8dc2010dd6804c385a1193e477d65882ef3c8b2))
* **toolselector:** add Recover Workspace; rename Kubernetes → K9s ([6d99b95](https://github.com/vyrwu/atelier/commit/6d99b95e31bbdc8097ea7123e4c1f598f37705b0))
* **toolselector:** M-n/M-s/M-r swap sibling workspace pickers ([9b684e3](https://github.com/vyrwu/atelier/commit/9b684e3b03d6f4db0efeef39ead5412bf5247eaf))
* **workspaces:** M-l List Workspaces picker ([83ba073](https://github.com/vyrwu/atelier/commit/83ba0739427e9d993fed39dd7f3acb3ba9a06076))
* **workspaces:** M-r badges live workspaces with green ● live ([69772a7](https://github.com/vyrwu/atelier/commit/69772a73d2f28facdc10d1241cdde0e5da183397))
* **workspaces:** M-s M-x is a SOFT close — worktree stays on disk ([dc44cdf](https://github.com/vyrwu/atelier/commit/dc44cdf6d7d45bf8f108da2c534c22e5dc9f5e58))
* **workspaces:** rank soft-closed worktrees at top of M-r picker ([b0fef34](https://github.com/vyrwu/atelier/commit/b0fef3473211dca923e4521944cb03a64b5ad9cd))
* **workspaces:** rename to Recover Workspace (M-r) + delete orphans ([ee05ef8](https://github.com/vyrwu/atelier/commit/ee05ef84512b1528eb81b1b2a358412b3baaf2d7))
* **workspaces:** track remote branch when name matches ([51d68b8](https://github.com/vyrwu/atelier/commit/51d68b80e28338b440c21157d96e24937435c2da))


### Bug fixes

* **ccusage:** icon 金, loading hint before npx cold start ([8174dad](https://github.com/vyrwu/atelier/commit/8174dad7bac5ea558c8f275b8e165f809abe8059))
* **claudegen:** hard-disable tools; treat URLs as opaque in naming ([0505055](https://github.com/vyrwu/atelier/commit/050505598160cb9b27840d1f342aba0c9d0d67ba))
* **claudesettings:** also wire Notification hook to notify-attention ([165642c](https://github.com/vyrwu/atelier/commit/165642c10b9330cb097fd40ceb72cc9dbf4d7176))
* **k8s:** context picker renders in a small popup; K9s TUI is a ([b7960a7](https://github.com/vyrwu/atelier/commit/b7960a783321479b0d4d33314ffb8410a1af33db))
* **k8s:** M-c from inside K9s popup no longer spawns a duplicate ([f86acf7](https://github.com/vyrwu/atelier/commit/f86acf7e398176c3ac18c9298dfa0ec9a7c1f465))
* **k8s:** queue full K9s popup against the outer client ([9b8e77d](https://github.com/vyrwu/atelier/commit/9b8e77d645d49d5f2e2650ae23c3e273f62b12df))
* **k8s:** route K9s popup through OpenOnOuter (handles inner detach) ([27d4ce2](https://github.com/vyrwu/atelier/commit/27d4ce239a8df2030c6da9394bc8d94b6d75302a))
* **pg:** resolve context picker after fzf strips ANSI ([4b1caac](https://github.com/vyrwu/atelier/commit/4b1caacfc184a1d1e6a0648dfa836a3ca6611d58))
* **popup:** apply canonical style to SessionGlobal on Ensure ([14ecb74](https://github.com/vyrwu/atelier/commit/14ecb74f498bdaef8575f2cf85c8cdd85dfa3981))
* **popup:** size new sessions to outer client; gh-dash renders full ([59842e1](https://github.com/vyrwu/atelier/commit/59842e16c1079e3226f5b3b7f6e810c80457e966))
* **server:** use detach-client -t, not -c ([94b1032](https://github.com/vyrwu/atelier/commit/94b1032198aaf72ff4b24436f941f98b80b7f758))
* **statusline:** inject only when window-status-format has #W ([763da10](https://github.com/vyrwu/atelier/commit/763da10322023719fade60885d1dfebf02aceec4))
* **tools:** GH Enchance title, less-R trap for popups, Make rebuild deps ([c83149f](https://github.com/vyrwu/atelier/commit/c83149f63de2796d17c55df045dd12dfbabe0876))
* **workspace:** LandOuter re-stamps [@atelier](https://github.com/atelier)_outer_* after switch ([e0ad2c6](https://github.com/vyrwu/atelier/commit/e0ad2c6686eb27eeeade0aa7f77efd33c385ca1e))
* **workspaces:** branch-name gen uses haiku + truncates prompt ([4194d9d](https://github.com/vyrwu/atelier/commit/4194d9df13b76017fd7f5bd973ef79ac8921d749))
* **workspaces:** brighten M-s picker's selected-row background ([de72f24](https://github.com/vyrwu/atelier/commit/de72f2498cdb5b977b3e3a679e7a32e9880808f0))
* **workspaces:** drop one of the two spaces before sessions-picker recap ([7473b8e](https://github.com/vyrwu/atelier/commit/7473b8efefb9764bf0b64f65b8d5d6c9562d4b44))
* **workspaces:** harden naming prompts; sonnet for branch/session inference ([6f769d6](https://github.com/vyrwu/atelier/commit/6f769d6399bdf43b590c2dc3fa78a8dc4e486a85))
* **workspaces:** M-r badges render on the right, not the left ([450c40c](https://github.com/vyrwu/atelier/commit/450c40c7b4b7eb592627eb657e6658405b5d8a06))
* **workspaces:** pin claude popup cwd to new worktree ([7202260](https://github.com/vyrwu/atelier/commit/720226014a69eebff8c10170717a67147589d6d3))
* **workspaces:** preserve picker when M-x deletes the current workspace ([2ba01c1](https://github.com/vyrwu/atelier/commit/2ba01c13c5d9db0bd2e4ab401d210fce9884660f))
* **workspaces:** queue claude popup before LandOuter ([1632eb7](https://github.com/vyrwu/atelier/commit/1632eb78694ff14161aa3f5d8dcb6a0c46e6c266))
* **workspaces:** recover lands shell IN the worktree ([73b9c3a](https://github.com/vyrwu/atelier/commit/73b9c3a6e06f3d8a091bf5eaf8dea36b293406d3))
* **workspaces:** recover queues claude resume popup ([84fd7b4](https://github.com/vyrwu/atelier/commit/84fd7b42ff634b9a80cb2b6e50e2b7a99e3995d4))
* **workspaces:** repair claude popup -E command formatting ([cb6469f](https://github.com/vyrwu/atelier/commit/cb6469f17e5070d296f92c6385ccdfced2d18e8e))
* **workspaces:** route _delete-row's outer hop through LandOuter ([1ad7787](https://github.com/vyrwu/atelier/commit/1ad7787c3cdcaa6b888d60512f6d74552efe5fc9))


### Refactors

* **workspaces:** defer build into spinner popup ([3e764ea](https://github.com/vyrwu/atelier/commit/3e764eac48d13282f4209a467b7de94cc48755a9))


### Docs

* refresh README + purge private planning docs ([97bcdb0](https://github.com/vyrwu/atelier/commit/97bcdb0133b56e2102e5226b459ff0d487dddebd))

## [Unreleased]

## [0.1.0] — first public cut

### Architecture

- Core binary (`atelier`) is fully tool-agnostic. Tools live as separate
  `atelier-<name>` binaries discovered on `PATH`.
- Plugin contract: tools respond to `--atelier-manifest` with versioned
  JSON describing their name, bindings, popup kind, and requirements.
- Workspace primitive (`atelier workspace list|info|create|switch|delete`)
  lives in core. Tools query it for cwd/repo/branch instead of coupling.
- State object (`atelier state`) gives every tool typed runtime context:
  current pane, in-popup detection, outer-chain tracking.
- `atelier popup outer <cmd>` renders a popup on the outer (non-popup)
  client without detaching the inner — replaces bash `tmux_outer_popup`.

### Bundled tools

- `atelier-popupshell` — per-window persistent shell popup
- `atelier-lazygit` — per-window lazygit popup
- `atelier-claude` — per-window Claude Code popup with per-window prompt
  seeding (`@claude_prompt`) and recap parsing from transcripts
- `atelier-k8s` — singleton k9s popup with context switching from
  `~/.config/atelier/k8s/contexts.yaml` (aws-vault + EKS auth supported)
- `atelier-pg` — singleton pgcli/pgcenter with endpoint switching, AWS SSM
  password fetching, libpq URI construction
- `atelier-aws` — aws-vault profile picker that respawns the outer pane
- `atelier-workspaces` — fzf repo picker + git worktree creation, session
  switcher (sorted by attention/recap/name), multi-repo (non-git) sessions,
  clone-from-URL
- `atelier-toolselector` — fzf master picker over every discovered tool

### Distribution

- Prebuilt binaries for linux/macos × amd64/arm64 via goreleaser
- GitHub Actions CI runs build + unit + e2e on
  linux-amd64, linux-arm64, macos-amd64 (intel), macos-arm64 (apple silicon)
- GitHub Actions release workflow triggered on `v*.*.*` tag push
- Source-install path via `make install` (default `$HOME/.local/bin`)
- Nix dev shell with pinned tmux, go, fzf, jq, yq, golangci-lint, goreleaser

### Documentation

- `README.md` — install, wiring, CLI surface, state architecture
- `CONTRIBUTING.md` — plugin authoring guide with a 10-line bash example
- `DESIGN.md` — full architecture + bash → Go feature-parity inventory

[Unreleased]: https://github.com/vyrwu/atelier/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/vyrwu/atelier/releases/tag/v0.1.0

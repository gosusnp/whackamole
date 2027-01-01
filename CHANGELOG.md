# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.0](https://github.com/gosusnp/whackamole/compare/v0.1.4...v0.2.0) (2027-01-01)


### ⚠ BREAKING CHANGES

* sandbox checker sessions by default
* read database from the home config and reject ./.whackamole.yaml
* remove the local MD files and local_md_template
* take the project from allowed directories, not ./.whackamole.yaml
* apply project commands and auto mode only in allowed directories
* stop reading the database path from config files
* ask the user before agents close or remove tasks
* keep whack ui off the network and reject cross-site requests
* stop reading DATABASE and PROJECT env vars, reject missing MCP arguments, and keep config on load failure

### Features

* add an All projects tab to the web UI ([7657022](https://github.com/gosusnp/whackamole/commit/7657022962c2af0b24a8093491dbcb443536d1b3))
* add architect crew role ([5178a9e](https://github.com/gosusnp/whackamole/commit/5178a9e0f206fdd10fe2b2b05cd2c81689b15957))
* add per-project commands for crew agents ([afbcc43](https://github.com/gosusnp/whackamole/commit/afbcc43f86b967230cdac6198f411bae3f8c1e08))
* add prompt crew role ([9f73139](https://github.com/gosusnp/whackamole/commit/9f731394d4df9fa6439aab6beffa77039c6a44cd))
* add review findings for coder and reviewer agents ([0ff4781](https://github.com/gosusnp/whackamole/commit/0ff4781a915960842089767f8e2801756de97e2d))
* add security crew role ([13990c5](https://github.com/gosusnp/whackamole/commit/13990c53313088d288c8336901e258d53022194c))
* add ux crew role and per-role crew rules ([16075db](https://github.com/gosusnp/whackamole/commit/16075db9501e6467f6c5567768126562d5b1ba61))
* add whack mcp install-claude-code ([0882c6e](https://github.com/gosusnp/whackamole/commit/0882c6eb1dce8d6fc33ccb77e735c409e713bfc7))
* apply project commands and auto mode only in allowed directories ([61599f5](https://github.com/gosusnp/whackamole/commit/61599f589acb0256a397bf52ca8decf7a8faca51))
* ask the user before agents close or remove tasks ([92c9b70](https://github.com/gosusnp/whackamole/commit/92c9b70795828f1785f4525815658947b63ad53d))
* block checkers from reading credential and .env files ([66bb670](https://github.com/gosusnp/whackamole/commit/66bb6701772da41b2d91f751890aa5a34573e603))
* bring in a reviewer with the open_crew tool ([0ce19d7](https://github.com/gosusnp/whackamole/commit/0ce19d7bae3d041ea7fb3b89718eca2257a5f9f0))
* deny agents the whack CLI ([04b9ecc](https://github.com/gosusnp/whackamole/commit/04b9ecc074c786506896e8e80410f7f30655cc9b))
* escape control characters when text is saved ([5dec44f](https://github.com/gosusnp/whackamole/commit/5dec44f5527b59d2b07c64de3c3b40b41e86b740))
* give crew sessions rules for their role ([7270a8e](https://github.com/gosusnp/whackamole/commit/7270a8e5078a399dc70c071e5ff21150e1e9a45b))
* hold crew agents to short, needed docs and prompt text ([f82922a](https://github.com/gosusnp/whackamole/commit/f82922a0fe52b9ae81d9f8c241aef504468d2e89))
* improve agent permission setup ([d2ce5f5](https://github.com/gosusnp/whackamole/commit/d2ce5f5796a4504ea1069bcbde52933b08be5085))
* let checkers read listed paths without asking ([5a1c6b1](https://github.com/gosusnp/whackamole/commit/5a1c6b1b58617a241ee7ec68eaa3108fd44f512d))
* let checkers use the Docker socket, as a per-project opt-in ([a0eecce](https://github.com/gosusnp/whackamole/commit/a0eeccefad7ac9f17483699c44e9d966526ed6df))
* make it easier to start the doctor ([e1ae26b](https://github.com/gosusnp/whackamole/commit/e1ae26b977bbcd7e916c40dd712f286de0fae395))
* read database from the home config and reject ./.whackamole.yaml ([8ed6f71](https://github.com/gosusnp/whackamole/commit/8ed6f71434674261bf941db8f04dce07f6c6c663))
* reduce checker permission prompts, with opt-in auto mode ([afc21f2](https://github.com/gosusnp/whackamole/commit/afc21f2a288de70fc574d755fd53054de9b09497))
* refuse agents moving a task to review with unclosed findings ([4e6e89c](https://github.com/gosusnp/whackamole/commit/4e6e89c8bd0a31bb7e49c99b426333f1de298545))
* register crew sessions and enforce finding ownership ([1e05c3f](https://github.com/gosusnp/whackamole/commit/1e05c3ffea7104915095833fad4e6434c5e3db1b))
* remove the local MD files and local_md_template ([8c024a0](https://github.com/gosusnp/whackamole/commit/8c024a0bfd19b2df2530180ab49554e81d49c7db))
* review and improve prompts ([39552e0](https://github.com/gosusnp/whackamole/commit/39552e0bc0021e48c8800d87f5ec8d1b2ca6d3d9))
* rework limits to reduce prompts ([07b5d5b](https://github.com/gosusnp/whackamole/commit/07b5d5b25d99079709d06006b2f35ccfa09f2a17))
* sandbox checker sessions by default ([98fac51](https://github.com/gosusnp/whackamole/commit/98fac5167476c65ed41379f37ec9f4efa90378e2))
* setup tool permissions when opening an agent ([9064744](https://github.com/gosusnp/whackamole/commit/9064744cf2950188e1687178f73f4d914f7beb47))
* show a task's plan and crew status ([86971fc](https://github.com/gosusnp/whackamole/commit/86971fc1d034f525a9346e76feaf6ee58d3bc940))
* show which checker settings need the sandbox ([4a7c38a](https://github.com/gosusnp/whackamole/commit/4a7c38a4c8a9686eb1fb66b275510ab433b00c33))
* stop reading the database path from config files ([de71c38](https://github.com/gosusnp/whackamole/commit/de71c38e76e870f98829595fa090ec8058d10031))
* take the project from allowed directories, not ./.whackamole.yaml ([0186262](https://github.com/gosusnp/whackamole/commit/0186262fdd468465d94980c32b07f57c1f4d976c))
* **ui:** remember project task filters ([17c2dd8](https://github.com/gosusnp/whackamole/commit/17c2dd8ad5458bbeac26384cb497dd896bd95893))
* **ui:** show findings for a task ([637fa9d](https://github.com/gosusnp/whackamole/commit/637fa9d575afa20c2c182052e8478fa8d5349321))


### Bug Fixes

* fail without a home directory instead of using ./whackamole.db ([73c31d3](https://github.com/gosusnp/whackamole/commit/73c31d3d83e9e01c529a39d0d71b558c7986ee49))
* give agents the current names of crew sessions ([2f114d5](https://github.com/gosusnp/whackamole/commit/2f114d5334c036c5d2a156e39e1614570231358a))
* harden CLI output, database permissions, web UI and checker git rules ([d8224ce](https://github.com/gosusnp/whackamole/commit/d8224ce4a9758f8bddf7083e1e54e8059ca2d1a1))
* keep a checker's role when open_crew wakes or replaces it ([d6a5657](https://github.com/gosusnp/whackamole/commit/d6a5657f8b27ca202d8b0c01004330ddff224bc2))
* keep parallel changes in task update, fix task show order, and drop dead code ([5c77b15](https://github.com/gosusnp/whackamole/commit/5c77b15d70bb325b6d99363fba8d4da35406e6bd))
* keep the doctor's checkers from stalling ([c62a3d5](https://github.com/gosusnp/whackamole/commit/c62a3d53d1a5360c7f4fb5fe4e872d3cbc4fe86a))
* keep the task plan accurate ([31be5e4](https://github.com/gosusnp/whackamole/commit/31be5e4c8db7d178dbd7db86a1cbae8dff83a6f5))
* keep whack ui off the network and reject cross-site requests ([4822e2c](https://github.com/gosusnp/whackamole/commit/4822e2c59dec4a584eb7c6b2a692ef2743f69658))
* let a moved conversation take back its coder or doctor role ([e56403b](https://github.com/gosusnp/whackamole/commit/e56403b7ccf07cf92c3a3a60353e722998dd274c))
* reduce permission prompts for crew checkers ([bffab36](https://github.com/gosusnp/whackamole/commit/bffab36d76aae33e8a19038f12efbb061e141408))
* require Go 1.26.12 and scan for vulnerabilities in CI ([f56c1f9](https://github.com/gosusnp/whackamole/commit/f56c1f9843906166424a384e29ea90a8b16e4a64))
* show an error when a task edit fails in the web UI ([18d8721](https://github.com/gosusnp/whackamole/commit/18d87214a77d2baf53a657350a83cea3acd45c0d))
* skip built UI files in the licence header targets ([250d32a](https://github.com/gosusnp/whackamole/commit/250d32a36be467202f5c7211bcc135cae116b01c))
* steer crew checkers away from commands that prompt ([2d7e7d1](https://github.com/gosusnp/whackamole/commit/2d7e7d10009f7c6f07255e80eec2380ef95a0292))
* stop checker sessions from taking roles on other tasks ([06f4619](https://github.com/gosusnp/whackamole/commit/06f461980b0d8f25e5625b38f45b1552c538a088))
* stop reading DATABASE and PROJECT env vars, reject missing MCP arguments, and keep config on load failure ([411789b](https://github.com/gosusnp/whackamole/commit/411789bc541de3e595e716a08053bcb57daceeea))
* tab badges reappear on every page refresh ([40260a1](https://github.com/gosusnp/whackamole/commit/40260a139aaac62d4d3c757b2f151d4daa62c888))
* **test:** keep tests off the real database ([801e64a](https://github.com/gosusnp/whackamole/commit/801e64a779eed6713c1a02dce10d6a7fbcc8b8e1))
* **ui:** make small text and the game stats render at their size ([f684b4b](https://github.com/gosusnp/whackamole/commit/f684b4b8cbb41b9db9fc542c0d967130854ac176))
* **ui:** retry a failed sessions or findings fetch ([fc6ccff](https://github.com/gosusnp/whackamole/commit/fc6ccff59292c7f1b56a72274d0ca7b5f47bbede))
* **ui:** run pending deletes on leave, stop missing changes, clean up the API ([ef36bda](https://github.com/gosusnp/whackamole/commit/ef36bda38477bb0d6e5c40e7fca7cc9119b1a605))
* **ui:** stop agent-written Markdown from loading remote content ([20276f0](https://github.com/gosusnp/whackamole/commit/20276f0f02c399073d8c8ff65b7fefa7578753af))
* **ui:** stop announcing new tasks that are already listed or deleted ([3969e36](https://github.com/gosusnp/whackamole/commit/3969e3660339e64dc5ce281c3538c174922301ee))
* verify the download and install as root in install.sh ([5ab8e25](https://github.com/gosusnp/whackamole/commit/5ab8e254b7613e503882a79b11407e60d1e47472))

## [0.1.4](https://github.com/gosusnp/whackamole/compare/v0.1.3...v0.1.4) (2026-03-20)


### Features

* enum field updates are less strict for less agent failures ([951702d](https://github.com/gosusnp/whackamole/commit/951702d17f958404221d5f5a10a6cdc5cd6622cf))
* **ui:** make description text area resizable ([2bc363c](https://github.com/gosusnp/whackamole/commit/2bc363cc9fd4a3b17d462dd81b8024b58568782c))

## [0.1.3](https://github.com/gosusnp/whackamole/compare/v0.1.2...v0.1.3) (2026-03-16)


### Features

* add clear finished ([11c4204](https://github.com/gosusnp/whackamole/commit/11c4204ea75f019ca638bdd23739e24e37504147))
* add whack config write-local-mds ([ca5bc51](https://github.com/gosusnp/whackamole/commit/ca5bc51bbc81ab5a9f69858276c8e93a3f8b647a))

## [0.1.2](https://github.com/gosusnp/whackamole/compare/v0.1.1...v0.1.2) (2026-03-13)


### Features

* **ui:** leaderboard ([8890c40](https://github.com/gosusnp/whackamole/commit/8890c404b54c8a6be293025f3f1a4db5ddeadc0c))
* **ui:** whac-a-mole ([c2ac163](https://github.com/gosusnp/whackamole/commit/c2ac163c0b456ec98d41be2deee842198c972f08))


### Bug Fixes

* remove per request store instantiation ([e348cf7](https://github.com/gosusnp/whackamole/commit/e348cf78a7ad482931bf9dfa4752f15a504dfcdb))

## [0.1.1](https://github.com/gosusnp/whackamole/compare/v0.1.0...v0.1.1) (2026-03-13)


### Features

* add whack_history table ([faacd22](https://github.com/gosusnp/whackamole/commit/faacd228a82ad4b3137913e0c9a9a27332ac1a21))
* limit sqlite connections ([8ac7085](https://github.com/gosusnp/whackamole/commit/8ac70850aac246738a1b81f6d0b3de793b6e99e3))
* make large card collapsible ([b405a50](https://github.com/gosusnp/whackamole/commit/b405a5036bb79df8af6a5bcab2e6cd5bce9ff8dd))
* populate history table ([5ecfad2](https://github.com/gosusnp/whackamole/commit/5ecfad2ffbc2269f3523ca4014cc2e03d9082819))
* **ui:** listen to changes and update the content as needed ([3d7fc0c](https://github.com/gosusnp/whackamole/commit/3d7fc0c31a58ef6014a5a368c4ad0bbe8624c501))


### Bug Fixes

* ensure task status consistency ([10d41a3](https://github.com/gosusnp/whackamole/commit/10d41a39aa955483289a35e6115e7b5995853df8))
* improve history polling performance ([eb83e53](https://github.com/gosusnp/whackamole/commit/eb83e535354ca029a4b404fcd4a66a2772317b30))
* **ui:** address deletion progress bar cpu load ([2f3217c](https://github.com/gosusnp/whackamole/commit/2f3217c7d7655e0380c3e4ef4f58f231da4e37ec))
* **ui:** avoid re-render cascades ([0d721d6](https://github.com/gosusnp/whackamole/commit/0d721d6608056b6241eb1f7b14ee24e5f4f5aabc))
* **ui:** creating task do not trigger the refresh button ([c8e1f81](https://github.com/gosusnp/whackamole/commit/c8e1f8183c065cb4ef45ae8e20609010d7a5ce20))
* **ui:** deletion progressbar loop restarts on unrelated action ([cbdbbab](https://github.com/gosusnp/whackamole/commit/cbdbbabc58181bbe1d82b64b7dc3bb9aa0347bc7))
* **ui:** keep track of deletions despite tab changes ([6883b69](https://github.com/gosusnp/whackamole/commit/6883b69cac5782a9b258ea7b62ec74927e6b014a))

## [0.1.0](https://github.com/gosusnp/whackamole/compare/v0.0.8...v0.1.0) (2026-03-10)


### ⚠ BREAKING CHANGES

* merge fix type into bug for a cleare typing

### Features

* add a review status ([375e16b](https://github.com/gosusnp/whackamole/commit/375e16b82983316eafc75c31d6a4160e4c6e3fa4))
* add project key validation ([5f33422](https://github.com/gosusnp/whackamole/commit/5f33422ca6ecbecb446c8fe4d72ecbc21caee597))
* add support for configurable MCP.instructions ([8999156](https://github.com/gosusnp/whackamole/commit/89991562617b34f80159f2c33ceb9c67807e7c72))
* merge fix type into bug for a cleare typing ([e490110](https://github.com/gosusnp/whackamole/commit/e490110cda87d0eebc6a16f50ac6d3bf76399d16))

## [0.0.8](https://github.com/gosusnp/whackamole/compare/v0.0.7...v0.0.8) (2026-03-09)


### Features

* bolder task type color coding in the UI ([f6c0903](https://github.com/gosusnp/whackamole/commit/f6c0903a0adc693da2fe26052088936cfdad1287))
* **ui:** add project add button ([f9012f8](https://github.com/gosusnp/whackamole/commit/f9012f86c94826cc4c0e5d70e40ec66e7319fda0))
* **ui:** enable project delete ([09cf1a3](https://github.com/gosusnp/whackamole/commit/09cf1a3c0ad730e0303e33947fd4c842f97a4868))
* **ui:** style the statuses ([5058254](https://github.com/gosusnp/whackamole/commit/5058254a3bffae48082d6ec928402de15fff5ea8))


### Bug Fixes

* **ui:** fype type picker zIndex and color ([a6febc1](https://github.com/gosusnp/whackamole/commit/a6febc18b999de04df9456e375dce45efe7961fb))

## [0.0.7](https://github.com/gosusnp/whackamole/compare/v0.0.6...v0.0.7) (2026-03-07)


### Features

* task delete from the ui ([b0ac303](https://github.com/gosusnp/whackamole/commit/b0ac30328d7594dec23d5aaaeb885cfa1bea20fe))


### Bug Fixes

* ui can delete multiple tasks in parallel ([8910ab0](https://github.com/gosusnp/whackamole/commit/8910ab0fd93b7400628dd6ad60d440cffe479416))
* undo go version bump for gorelease and remove checks ([860ce70](https://github.com/gosusnp/whackamole/commit/860ce700fdab2553da2d90a18e5129d257bbf1c2))

## [0.0.6](https://github.com/gosusnp/whackamole/compare/v0.0.5...v0.0.6) (2026-03-07)


### Bug Fixes

* goreleaser with tests ([#10](https://github.com/gosusnp/whackamole/issues/10)) ([eade200](https://github.com/gosusnp/whackamole/commit/eade200585240b334cab0a1c5dd33d6370251c57))

## [0.0.5](https://github.com/gosusnp/whackamole/compare/v0.0.4...v0.0.5) (2026-03-07)


### Bug Fixes

* go release syntax ([6bd86dd](https://github.com/gosusnp/whackamole/commit/6bd86dd7360293ec5462eca5387ce0b7647fa0f8))

## [0.0.4](https://github.com/gosusnp/whackamole/compare/v0.0.3...v0.0.4) (2026-03-07)


### Reverts

* feat: trim binary size ([c8a23f6](https://github.com/gosusnp/whackamole/commit/c8a23f6453324e5138bbb46cff1a6a6f6567fe05))

## [0.0.3](https://github.com/gosusnp/whackamole/compare/v0.0.2...v0.0.3) (2026-03-06)


### Features

* ability to create task from the UI ([fb59587](https://github.com/gosusnp/whackamole/commit/fb59587e626d74d35e138934088af3c6f3be3aa1))
* add light and dark mode to the ui ([022a1ce](https://github.com/gosusnp/whackamole/commit/022a1ce4be52102e7e13fa45847ce087d940c83f))
* add whack ui ([#6](https://github.com/gosusnp/whackamole/issues/6)) ([2fe92db](https://github.com/gosusnp/whackamole/commit/2fe92dbc4b53969f53dc0a27c599440241abb51a))
* enable SQLite WAL mode ([7ccfc67](https://github.com/gosusnp/whackamole/commit/7ccfc67328a35ee4af306ede707f9f88a137de1d))
* expose markdown support to agents ([97a131f](https://github.com/gosusnp/whackamole/commit/97a131f528bf268ee4f948c54b1f9895c6a52917))
* show logo ([5f9cd16](https://github.com/gosusnp/whackamole/commit/5f9cd16d3cacac46e0beac55312c39741b863980))
* trim binary size ([7c6007e](https://github.com/gosusnp/whackamole/commit/7c6007e36a1c2478340fa41d5b0d219a72f9df09))
* ui patches tasks instead of overriding the whole object ([857871b](https://github.com/gosusnp/whackamole/commit/857871b6672f173a1816a734060adba4743d1afd))
* ui remembers last viewed project across refreshes ([9f6e84c](https://github.com/gosusnp/whackamole/commit/9f6e84ccd8a7102a6de283fd56dcb7bb96b090d3))

## [0.0.2](https://github.com/gosusnp/whackamole/compare/v0.0.1...v0.0.2) (2026-03-06)


### Bug Fixes

* clean up release-please-config ([33bf51d](https://github.com/gosusnp/whackamole/commit/33bf51d87f7d3deffbe0a9d6b0e1c3b553c53140))
* fix release please workflow ([60b368d](https://github.com/gosusnp/whackamole/commit/60b368d2c20ee04ccc733dc7bd0ab3b012d501a9))

## 0.0.1 (2026-03-05)


### Features

* add config file support ([54b2bff](https://github.com/gosusnp/whackamole/commit/54b2bffde081792488b37dcab7644633b853a98c))
* add project show ([c90a777](https://github.com/gosusnp/whackamole/commit/c90a777415946dc269a24f8c30fbaeee8cddf5cf))
* add stdio mcp server ([32f2b27](https://github.com/gosusnp/whackamole/commit/32f2b274940ae38a75d005adf747d0a3ad66f4f7))
* add task ([6486882](https://github.com/gosusnp/whackamole/commit/64868822c5269a53a21938c0b0e13e6a5b5b8df5))
* add whack config to print config used ([464f661](https://github.com/gosusnp/whackamole/commit/464f661d2e9b7a54ecac0e8a7a9b6af7cbf97d82))
* create db path if not exists ([31770c3](https://github.com/gosusnp/whackamole/commit/31770c356ec6ea20fd80f2feb57c08baf1beff01))
* default db path is in home instead of current dir ([3960062](https://github.com/gosusnp/whackamole/commit/3960062741a4d2c7ae7dfc7c6ee3888e8b38c6b7))
* improve task list output ([26af784](https://github.com/gosusnp/whackamole/commit/26af7846f68bf471ed69eb6045eedf9b151644dc))
* setup sqlite persistence and add whack project ([65aab65](https://github.com/gosusnp/whackamole/commit/65aab65459b36d761e39ee6b7ee56d2619f8d0a2))
* switch to using readable project key instead of id ([0b7d280](https://github.com/gosusnp/whackamole/commit/0b7d2802301776ab604bf7e69f704895f2f90f66))
* task list filters done tasks by default ([7e112e4](https://github.com/gosusnp/whackamole/commit/7e112e49c2fd3e35e0dd003ab95f8ca2f4d3d219))
* use hardened types ([2c08d77](https://github.com/gosusnp/whackamole/commit/2c08d7710cfa45e23932c274ef2a10f65560383a))


### Bug Fixes

* fix install flags ([fbd8adb](https://github.com/gosusnp/whackamole/commit/fbd8adb72ccb3a6c37abc62480831472b3cff68b))
* fix version string ([219e9ca](https://github.com/gosusnp/whackamole/commit/219e9ca01c6d2494ae691454d61dbdd42c6949a7))

## [Unreleased]

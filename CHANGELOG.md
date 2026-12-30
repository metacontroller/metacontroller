## [4.22.12](https://github.com/metacontroller/metacontroller/compare/v4.22.11...v4.22.12) (2026-12-30)

### Bug Fixes

* [#1412](https://github.com/metacontroller/metacontroller/issues/1412) - give each child a controller reference to the parent ([#1438](https://github.com/metacontroller/metacontroller/issues/1438)) ([7fabec3](https://github.com/metacontroller/metacontroller/commit/7fabec31238acc21e588a66152af461672429189)) — @grzesuav
* **hooks:** [#1370](https://github.com/metacontroller/metacontroller/issues/1370) - return the cached body of the sent ETag ([#1437](https://github.com/metacontroller/metacontroller/issues/1437)) ([dada6f0](https://github.com/metacontroller/metacontroller/commit/dada6f0452882779848f371aac1cc1cbb23f6050)) — @grzesuav
* Update deps ([#1443](https://github.com/metacontroller/metacontroller/issues/1443)) ([5e9f3cd](https://github.com/metacontroller/metacontroller/commit/5e9f3cd90772bde62d28753823e6fd3513fbd1a6)) — @grzesuav

## [4.22.11](https://github.com/metacontroller/metacontroller/compare/v4.22.10...v4.22.11) (2026-12-30)

### Bug Fixes

* **ssa:** [#1376](https://github.com/metacontroller/metacontroller/issues/1376) - keep children changed by admission on create ([#1410](https://github.com/metacontroller/metacontroller/issues/1410)) ([e824838](https://github.com/metacontroller/metacontroller/commit/e824838137838dadfb9f569520d1306112da6002)) — @grzesuav

## [4.22.10](https://github.com/metacontroller/metacontroller/compare/v4.22.9...v4.22.10) (2026-12-20)

### Bug Fixes

* **logging:** log the child kind of the manager in the adopt and release logs ([#1432](https://github.com/metacontroller/metacontroller/issues/1432)) ([db2fe39](https://github.com/metacontroller/metacontroller/commit/db2fe39561eb86695793f73008ffca8a37602c7f)) — @grzesuav
* **rollout:** keep lastTransitionTime of the live parent and accept a null status ([#1407](https://github.com/metacontroller/metacontroller/issues/1407)) ([f8a96e6](https://github.com/metacontroller/metacontroller/commit/f8a96e617385550d918deeebc74e63f62113d022)) — @grzesuav

## [4.22.9](https://github.com/metacontroller/metacontroller/compare/v4.22.8...v4.22.9) (2026-12-18)

### Bug Fixes

* **deps:** update alpine docker tag to v3.25.1 ([#1413](https://github.com/metacontroller/metacontroller/issues/1413)) ([cf8ce16](https://github.com/metacontroller/metacontroller/commit/cf8ce16ab833b113432644807ce1926ce5fc0813)) — @renovate-bot
* **deps:** Update k8s deps to 1.38 ([#1424](https://github.com/metacontroller/metacontroller/issues/1424)) ([55550a5](https://github.com/metacontroller/metacontroller/commit/55550a58b8bc057da1f5de3b22ecb9fc7b78af18)), references [#1418](https://github.com/metacontroller/metacontroller/issues/1418) — @grzesuav

## [4.22.8](https://github.com/metacontroller/metacontroller/compare/v4.22.7...v4.22.8) (2026-12-18)

### Bug Fixes

* **logging:** log only the kind, namespace, and name of parents and children ([#1416](https://github.com/metacontroller/metacontroller/issues/1416)) ([c21bf7c](https://github.com/metacontroller/metacontroller/commit/c21bf7cf207d69fffc56421ba245dca553d25071)) — @grzesuav
* **ssa:** [#1383](https://github.com/metacontroller/metacontroller/issues/1383) - create unobserved children with a create request ([#1401](https://github.com/metacontroller/metacontroller/issues/1401)) ([0102a00](https://github.com/metacontroller/metacontroller/commit/0102a00aa3672977503ceaed248530fcd0b76c97)) — @grzesuav
* **ssa:** use the UID of the observed child as a precondition ([#1415](https://github.com/metacontroller/metacontroller/issues/1415)) ([e4d4e9d](https://github.com/metacontroller/metacontroller/commit/e4d4e9d74fab93cf128410711d1c72b325d949a1)) — @grzesuav

## [4.22.7](https://github.com/metacontroller/metacontroller/compare/v4.22.6...v4.22.7) (2026-12-13)


### Bug Fixes

* **ssa:** [#1393](https://github.com/metacontroller/metacontroller/issues/1393) - apply a child again after another client changes an applied field ([#1395](https://github.com/metacontroller/metacontroller/issues/1395)) ([61a6839](https://github.com/metacontroller/metacontroller/commit/61a6839762f089924181323354978190949c29f9)) — @grzesuav

## [4.22.6](https://github.com/metacontroller/metacontroller/compare/v4.22.5...v4.22.6) (2026-12-12)


### Bug Fixes

* **rollout:** set Updated=True only when the last child is ready ([#1369](https://github.com/metacontroller/metacontroller/issues/1369)) ([0f530a5](https://github.com/metacontroller/metacontroller/commit/0f530a554b47660d2fb24fd3e5a2abe04c84e13a)) — @grzesuav

## [4.22.5](https://github.com/metacontroller/metacontroller/compare/v4.22.4...v4.22.5) (2026-12-12)


### Bug Fixes

* **ssa:** [#1037](https://github.com/metacontroller/metacontroller/issues/1037) - detect updated children in a rolling update with server-side apply ([#1368](https://github.com/metacontroller/metacontroller/issues/1368)) ([7b5350a](https://github.com/metacontroller/metacontroller/commit/7b5350ad62dcffaac2cfe63e252491eee399d7e1)) — @grzesuav

## [4.22.4](https://github.com/metacontroller/metacontroller/compare/v4.22.3...v4.22.4) (2026-12-09)


### Bug Fixes

* **controller:** [#1375](https://github.com/metacontroller/metacontroller/issues/1375) - sync the decorator parent again after an update conflict ([#1386](https://github.com/metacontroller/metacontroller/issues/1386)) ([71dc46c](https://github.com/metacontroller/metacontroller/commit/71dc46caf843e1f789cf4ea2dcb96b96f71dd3db)) — @grzesuav

* **ssa:** [#1037](https://github.com/metacontroller/metacontroller/issues/1037) - recreate a changed child after the server-side apply dry-run ([#1366](https://github.com/metacontroller/metacontroller/issues/1366)) ([db1b9ad](https://github.com/metacontroller/metacontroller/commit/db1b9ada99a8238186203db4a570b90789b7501d)), closes [#1374](https://github.com/metacontroller/metacontroller/issues/1374) [#1374](https://github.com/metacontroller/metacontroller/issues/1374) [#1374](https://github.com/metacontroller/metacontroller/issues/1374) [#1376](https://github.com/metacontroller/metacontroller/issues/1376) [#1376](https://github.com/metacontroller/metacontroller/issues/1376) [#1376](https://github.com/metacontroller/metacontroller/issues/1376) — @grzesuav

## [4.22.3](https://github.com/metacontroller/metacontroller/compare/v4.22.2...v4.22.3) (2026-12-09)


### Bug Fixes

* **controller:** [#1371](https://github.com/metacontroller/metacontroller/issues/1371) - fix small problems in deleteParent ([#1377](https://github.com/metacontroller/metacontroller/issues/1377)) ([b98dc9e](https://github.com/metacontroller/metacontroller/commit/b98dc9e96fbef2a7daa0b2e5a85280fe129179dd)) — @grzesuav

## [4.22.2](https://github.com/metacontroller/metacontroller/compare/v4.22.1...v4.22.2) (2026-12-09)


### Bug Fixes

* **deps:** update Go to 1.27.5 ([#1380](https://github.com/metacontroller/metacontroller/issues/1380)) ([5ca68b8](https://github.com/metacontroller/metacontroller/commit/5ca68b8be9502026484f093ff7648cd9f222dc30)) — @grzesuav

## [4.22.1](https://github.com/metacontroller/metacontroller/compare/v4.22.0...v4.22.1) (2026-12-08)


### Bug Fixes

* **rollout:** add the controller-uid label before the rollout check ([#1367](https://github.com/metacontroller/metacontroller/issues/1367)) ([69bdbdf](https://github.com/metacontroller/metacontroller/commit/69bdbdf453d114300aab976531362f4e5befc2ed)) — @grzesuav

# [4.22.0](https://github.com/metacontroller/metacontroller/compare/v4.21.3...v4.22.0) (2026-12-08)


### Features

* **controller:** [#77](https://github.com/metacontroller/metacontroller/issues/77) - add deleteParent to the sync hook response ([#1360](https://github.com/metacontroller/metacontroller/issues/1360)) ([4ed4284](https://github.com/metacontroller/metacontroller/commit/4ed4284ffff64868db1a30109a52c49270f9932a)), closes [#875](https://github.com/metacontroller/metacontroller/issues/875) — @grzesuav

## [4.21.3](https://github.com/metacontroller/metacontroller/compare/v4.21.2...v4.21.3) (2026-12-07)


### Bug Fixes

* **rollout:** find namespaced children in a rolling update ([#1365](https://github.com/metacontroller/metacontroller/issues/1365)) ([22d1fe4](https://github.com/metacontroller/metacontroller/commit/22d1fe4456416b34da7ae1ac1ac2f9419817f23e)) — @grzesuav

## [4.21.2](https://github.com/metacontroller/metacontroller/compare/v4.21.1...v4.21.2) (2026-12-07)


### Bug Fixes

* **controller:** [#1327](https://github.com/metacontroller/metacontroller/issues/1327) - log ignored status changes only for managed children ([#1364](https://github.com/metacontroller/metacontroller/issues/1364)) ([5d72fac](https://github.com/metacontroller/metacontroller/commit/5d72fac519ff06d1ee11b4bcb54d9397e49a418f)) — @grzesuav

## [4.21.1](https://github.com/metacontroller/metacontroller/compare/v4.21.0...v4.21.1) (2026-12-06)


### Bug Fixes

* **ControllerRevision:** [#194](https://github.com/metacontroller/metacontroller/issues/194) - match revision labels to the parent selector ([#1358](https://github.com/metacontroller/metacontroller/issues/1358)) ([bae69f4](https://github.com/metacontroller/metacontroller/commit/bae69f4a1792f9c87fb4d8c964b5dd031192636c)) — @grzesuav

# [4.21.0](https://github.com/metacontroller/metacontroller/compare/v4.20.0...v4.21.0) (2026-12-06)


### Features

* **controller:** [#238](https://github.com/metacontroller/metacontroller/issues/238) - warn about invalid desired children ([#1349](https://github.com/metacontroller/metacontroller/issues/1349)) ([40a24a6](https://github.com/metacontroller/metacontroller/commit/40a24a671cd2618c599faf8bcabd32b470361bb5)) — @grzesuav

# [4.20.0](https://github.com/metacontroller/metacontroller/compare/v4.19.1...v4.20.0) (2026-12-05)


### Features

* **controller:** [#875](https://github.com/metacontroller/metacontroller/issues/875) - add gracePeriodSeconds to the hook response ([#1350](https://github.com/metacontroller/metacontroller/issues/1350)) ([c1c0503](https://github.com/metacontroller/metacontroller/commit/c1c05039577cbda09de3a815f41c7141b615554a)) — @grzesuav

## [4.19.1](https://github.com/metacontroller/metacontroller/compare/v4.19.0...v4.19.1) (2026-12-04)


### Bug Fixes

* **deps:** update k8s.io/utils digest to 229abab ([#1343](https://github.com/metacontroller/metacontroller/issues/1343)) ([c646de7](https://github.com/metacontroller/metacontroller/commit/c646de741b19ac16ca200b351c9fc83742d0ee72)), closes [#1338](https://github.com/metacontroller/metacontroller/issues/1338) — @grzesuav

# [4.19.0](https://github.com/metacontroller/metacontroller/compare/v4.18.2...v4.19.0) (2026-12-04)


### Features

* **controller:** [#1327](https://github.com/metacontroller/metacontroller/issues/1327) - add ignoreStatusChanges to child resources ([#1341](https://github.com/metacontroller/metacontroller/issues/1341)) ([d25d821](https://github.com/metacontroller/metacontroller/commit/d25d821b159833da5448c5c046ecbf0c3722b3a3)) — @grzesuav

## [4.18.2](https://github.com/metacontroller/metacontroller/compare/v4.18.1...v4.18.2) (2026-12-04)


### Bug Fixes

* **deps:** update alpine docker tag to v3.25.0 ([#1340](https://github.com/metacontroller/metacontroller/issues/1340)) ([4f6f898](https://github.com/metacontroller/metacontroller/commit/4f6f898dac12eafeb688bb3488eef37d6d606147)) — @renovate-bot

## [4.18.1](https://github.com/metacontroller/metacontroller/compare/v4.18.0...v4.18.1) (2026-12-01)


### Bug Fixes

* **docker,security:** install OpenSSL libraries with the fix for CVE-2026-124709 ([#1335](https://github.com/metacontroller/metacontroller/issues/1335)) ([2ca8d40](https://github.com/metacontroller/metacontroller/commit/2ca8d40e49beed96c70b4227bf74c72288ce2c5e)) — @grzesuav

# [4.18.0](https://github.com/metacontroller/metacontroller/compare/v4.17.12...v4.18.0) (2026-12-01)


### Features

* **metrics:** [#587](https://github.com/metacontroller/metacontroller/issues/587) - count webhook transport errors and all log errors ([#1326](https://github.com/metacontroller/metacontroller/issues/1326)) ([08c2f7f](https://github.com/metacontroller/metacontroller/commit/08c2f7f6fa6fe65f3442e36aa9e7b3dd30739e7b)) — @grzesuav

## [4.17.12](https://github.com/metacontroller/metacontroller/compare/v4.17.11...v4.17.12) (2026-11-26)


### Bug Fixes

* **deps:** update kubernetes monorepo to v0.37.3 and golang.org/x/net to v0.63.0 ([#1330](https://github.com/metacontroller/metacontroller/issues/1330)) ([a0759b4](https://github.com/metacontroller/metacontroller/commit/a0759b4e8705ef51f2d476f07143c38ba09bc9ed)) — @grzesuav

## [4.17.11](https://github.com/metacontroller/metacontroller/compare/v4.17.10...v4.17.11) (2026-11-22)


### Bug Fixes

* **controllers:** [#1003](https://github.com/metacontroller/metacontroller/issues/1003) - stop the update loop when a hook returns the observed child ([#1325](https://github.com/metacontroller/metacontroller/issues/1325)) ([da303f5](https://github.com/metacontroller/metacontroller/commit/da303f5c4212ec251d44446d0582d5ca6ee637f1)) — @grzesuav

## [4.17.10](https://github.com/metacontroller/metacontroller/compare/v4.17.9...v4.17.10) (2026-11-17)


### Bug Fixes

* **deps:** update dependencies  ([#1319](https://github.com/metacontroller/metacontroller/issues/1319)) ([718c780](https://github.com/metacontroller/metacontroller/commit/718c780de6762b489844e4725a2b759bd4fb2e04)) — @grzesuav

## [4.17.9](https://github.com/metacontroller/metacontroller/compare/v4.17.8...v4.17.9) (2026-11-16)


### Bug Fixes

* **controllers:** [#1286](https://github.com/metacontroller/metacontroller/issues/1286) - remove the parent finalizer after a spec change ([#1315](https://github.com/metacontroller/metacontroller/issues/1315)) ([82f0bc1](https://github.com/metacontroller/metacontroller/commit/82f0bc142b170c19ca2863e134b122084f6d1a12)), closes [#1285](https://github.com/metacontroller/metacontroller/issues/1285) — @grzesuav

## [4.17.8](https://github.com/metacontroller/metacontroller/compare/v4.17.7...v4.17.8) (2026-11-15)


### Bug Fixes

* **dynamic:** [#171](https://github.com/metacontroller/metacontroller/issues/171) - use client-go dynamic informers ([#1311](https://github.com/metacontroller/metacontroller/issues/1311)) ([3e79029](https://github.com/metacontroller/metacontroller/commit/3e790299dc812cedd0173ba59f7c0aee0a51780c)) — @grzesuav

## [4.17.7](https://github.com/metacontroller/metacontroller/compare/v4.17.6...v4.17.7) (2026-11-13)


### Bug Fixes

* **deps:** Update dependencies ([#1306](https://github.com/metacontroller/metacontroller/issues/1306)) ([cc1dab1](https://github.com/metacontroller/metacontroller/commit/cc1dab1555f955d23d4d171081a81c2ab1455137)) — @grzesuav

## [4.17.6](https://github.com/metacontroller/metacontroller/compare/v4.17.5...v4.17.6) (2026-10-15)


### Bug Fixes

* **controllers:**  Removing finalizer from the parent resource on controller deletion ([#1285](https://github.com/metacontroller/metacontroller/issues/1285)) ([fc23f14](https://github.com/metacontroller/metacontroller/commit/fc23f14e93402b19b0ac556eefa5a87660f9cdc7)), closes [#1062](https://github.com/metacontroller/metacontroller/issues/1062) — @grzesuav

## [4.17.5](https://github.com/metacontroller/metacontroller/compare/v4.17.4...v4.17.5) (2026-10-13)


### Bug Fixes

* **dependencies:** Update dependencies ([#1281](https://github.com/metacontroller/metacontroller/issues/1281)) ([e1fef79](https://github.com/metacontroller/metacontroller/commit/e1fef79f18279e7fa1243a4dc525254b0badf06e)) — @grzesuav

## [4.17.4](https://github.com/metacontroller/metacontroller/compare/v4.17.3...v4.17.4) (2026-10-13)


### Bug Fixes

* **customize:** [#1253](https://github.com/metacontroller/metacontroller/issues/1253) - call customize hook only for parents that match the selector ([#1271](https://github.com/metacontroller/metacontroller/issues/1271)) ([06bc718](https://github.com/metacontroller/metacontroller/commit/06bc71894fe54c54ae3016521a26100cedc35a5e)) — @grzesuav

## [4.17.3](https://github.com/metacontroller/metacontroller/compare/v4.17.2...v4.17.3) (2026-10-13)


### Bug Fixes

* **dependency:** Updates several dependencies ([#1273](https://github.com/metacontroller/metacontroller/issues/1273)) ([9632316](https://github.com/metacontroller/metacontroller/commit/96323165faaaa400d55e8e4f05a57c90ae1502c5)) — @grzesuav

## [4.17.2](https://github.com/metacontroller/metacontroller/compare/v4.17.1...v4.17.2) (2026-08-13)


### Bug Fixes

* allow resync events through ignoreStatusChanges filter ([#1252](https://github.com/metacontroller/metacontroller/issues/1252)) ([0dbb2ed](https://github.com/metacontroller/metacontroller/commit/0dbb2ed4380253725d48608fb5578f11f4449526)) — @AruneshDwivedi

## [4.17.1](https://github.com/metacontroller/metacontroller/compare/v4.17.0...v4.17.1) (2026-08-12)


### Bug Fixes

* **deps:** Upgrade k8s dependencies to 1.36 ([#1257](https://github.com/metacontroller/metacontroller/issues/1257)) ([7f47156](https://github.com/metacontroller/metacontroller/commit/7f4715624ee519b32f398b003c9f184fc5c3836c)) — @grzesuav

# [4.17.0](https://github.com/metacontroller/metacontroller/compare/v4.16.7...v4.17.0) (2026-08-11)


### Features

* Improve context handling ([#1202](https://github.com/metacontroller/metacontroller/issues/1202)) ([6c6dd89](https://github.com/metacontroller/metacontroller/commit/6c6dd892651aace7c3b38cde68c40e1d865d84cc)) — @grzesuav

## [4.16.7](https://github.com/metacontroller/metacontroller/compare/v4.16.6...v4.16.7) (2026-07-23)


### Bug Fixes

* **deps:** Update golang deps ([#1245](https://github.com/metacontroller/metacontroller/issues/1245)) ([bf28a29](https://github.com/metacontroller/metacontroller/commit/bf28a293593476197d5277652d7a7b3d6ba87547)) — @grzesuav

## [4.16.6](https://github.com/metacontroller/metacontroller/compare/v4.16.5...v4.16.6) (2026-07-22)


### Bug Fixes

* **deps:** Update golang dependencies ([#1242](https://github.com/metacontroller/metacontroller/issues/1242)) ([05ae79d](https://github.com/metacontroller/metacontroller/commit/05ae79d31c9e155924814b9a4ba4ab6941aa049a)) — @grzesuav

## [4.16.5](https://github.com/metacontroller/metacontroller/compare/v4.16.4...v4.16.5) (2026-07-09)


### Bug Fixes

* **hooks:** log invalid webhook configuration instead of failing silently ([#1231](https://github.com/metacontroller/metacontroller/issues/1231)) ([499a078](https://github.com/metacontroller/metacontroller/commit/499a0788135b5e71c7b29cccd2a110de34700cbd))

## [4.16.4](https://github.com/metacontroller/metacontroller/compare/v4.16.3...v4.16.4) (2026-07-09)


### Bug Fixes

* **release:** Fix semantic release process ([#1232](https://github.com/metacontroller/metacontroller/issues/1232)) ([dc6e44c](https://github.com/metacontroller/metacontroller/commit/dc6e44cdac2a11e9eeb9c2e17bccb3a585e4ba57))

## [4.16.3](https://github.com/metacontroller/metacontroller/compare/v4.16.2...v4.16.3) (2026-07-09)


### Bug Fixes

* **deps:** update golang docker tag to v1.26.5 ([#1227](https://github.com/metacontroller/metacontroller/issues/1227)) ([6b9fce2](https://github.com/metacontroller/metacontroller/commit/6b9fce24f0a75d07de990b7f4bb27dbb2327c012))

## [4.16.2](https://github.com/metacontroller/metacontroller/compare/v4.16.1...v4.16.2) (2026-07-03)


### Bug Fixes

* **endpoints Config:** Add min tls 1.2, few after review fixes ([#1211](https://github.com/metacontroller/metacontroller/issues/1211)) ([0f0b8f7](https://github.com/metacontroller/metacontroller/commit/0f0b8f75aa9ae885ddb270a861729654b3477003))

## [4.16.1](https://github.com/metacontroller/metacontroller/compare/v4.16.0...v4.16.1) (2026-07-03)


### Bug Fixes

* **update:** Update packages dependencies ([ef4913a](https://github.com/metacontroller/metacontroller/commit/ef4913a3705767d17f0c2def683e1cec5e74c80c))

# [4.16.0](https://github.com/metacontroller/metacontroller/compare/v4.15.1...v4.16.0) (2026-07-03)


### Bug Fixes

* **webhook:** preserve DefaultTransport settings in buildTLSTransport ([3d3b699](https://github.com/metacontroller/metacontroller/commit/3d3b699cfc9adb17311aabbccc615fcd553e41e4))


### Features

* **webhook:** add caBundle support for HTTPS webhook endpoints ([2b9657f](https://github.com/metacontroller/metacontroller/commit/2b9657f5f2ba1aaeb47f67862d2154aab5bfff5b)), closes [#255](https://github.com/metacontroller/metacontroller/issues/255)
* **webhook:** add per-webhook and per-host auth and mTLS support ([d76f280](https://github.com/metacontroller/metacontroller/commit/d76f280655a8184200e34afd0f1f8fb24f996192)), closes [#255](https://github.com/metacontroller/metacontroller/issues/255)

## [4.15.1](https://github.com/metacontroller/metacontroller/compare/v4.15.0...v4.15.1) (2026-06-29)


### Bug Fixes

* **deps:** update alpine docker tag to v3.24.1 ([b174d17](https://github.com/metacontroller/metacontroller/commit/b174d17d66667d9d9afeec04e2cbf598c45fb330))
* Update go version and fix nancy action ([b143699](https://github.com/metacontroller/metacontroller/commit/b1436992a773a6a2d0aa022bcffdd65347c6f355))

# [4.15.0](https://github.com/metacontroller/metacontroller/compare/v4.14.0...v4.15.0) (2026-03-23)


### Bug Fixes

* **sync:** Protect resources against concurrent close ([ec03baa](https://github.com/metacontroller/metacontroller/commit/ec03baa9df80934b167f2b518649327185501140))


### Features

* Handle hook versioning ([b6b93d6](https://github.com/metacontroller/metacontroller/commit/b6b93d699987d722b8f307baa439255235cff1b2)), closes [#1142](https://github.com/metacontroller/metacontroller/issues/1142) [#842](https://github.com/metacontroller/metacontroller/issues/842) [#496](https://github.com/metacontroller/metacontroller/issues/496) [#345](https://github.com/metacontroller/metacontroller/issues/345)

# [4.14.0](https://github.com/metacontroller/metacontroller/compare/v4.13.1...v4.14.0) (2026-03-23)


### Features

* allow ssa in decorator controller ([c86d8c2](https://github.com/metacontroller/metacontroller/commit/c86d8c2b1661893bd3644e0624c9a0567cc59666))

## [4.13.1](https://github.com/metacontroller/metacontroller/compare/v4.13.0...v4.13.1) (2026-03-14)


### Bug Fixes

* optimize cpu usage on claiming children ([ed465e4](https://github.com/metacontroller/metacontroller/commit/ed465e4cc6ad405b2d6889aefff4c1b2b441ef6b))

# [4.13.0](https://github.com/metacontroller/metacontroller/compare/v4.12.13...v4.13.0) (2026-03-11)


### Bug Fixes

* **concurrency:** Add wider protection againts concurrent use ([942d5d7](https://github.com/metacontroller/metacontroller/commit/942d5d7ad0a68d5d721e1430510eeddd1b2c9fce))
* **race:** Fix race condition when accessing structs from different goroutines ([f0fe99c](https://github.com/metacontroller/metacontroller/commit/f0fe99ceb518e592bb45e0e323aaed1ff01dda39)), closes [#1160](https://github.com/metacontroller/metacontroller/issues/1160)


### Features

* **helm:** support setting environment variables ([fa3505c](https://github.com/metacontroller/metacontroller/commit/fa3505c4351b032e8593544351bb5035523b61f1))

## [4.12.13](https://github.com/metacontroller/metacontroller/compare/v4.12.12...v4.12.13) (2026-03-10)


### Bug Fixes

* fallback to resourceversion for ssa cache ([95545a9](https://github.com/metacontroller/metacontroller/commit/95545a97f4bb880f765916d3e18eec3ee1fd30fe))

## [4.12.12](https://github.com/metacontroller/metacontroller/compare/v4.12.11...v4.12.12) (2026-03-09)


### Bug Fixes

* **deps:** Update dependencies ([9b28dbd](https://github.com/metacontroller/metacontroller/commit/9b28dbd5c8aa45a2b96959431043b388adc39b6c))
* **deps:** update golang docker tag to v1.26.1 ([2f1806b](https://github.com/metacontroller/metacontroller/commit/2f1806b57528a0fdb42ba834273ef1fee0026e7c))
* **ssa:** don't recreate all over again ([29ae9a0](https://github.com/metacontroller/metacontroller/commit/29ae9a0ab9940353c2fe3b9a927a8eed8b7e1c70))

## [4.12.11](https://github.com/metacontroller/metacontroller/compare/v4.12.10...v4.12.11) (2026-02-28)


### Bug Fixes

* **deps:** Update k8s dependencies to v1.35.2 ([63f0836](https://github.com/metacontroller/metacontroller/commit/63f083682cf8abbd0b406783b7e3529d733e3664))

## [4.12.10](https://github.com/metacontroller/metacontroller/compare/v4.12.9...v4.12.10) (2026-02-28)


### Bug Fixes

* **1.35:** Handle 1.35 listwatch support ([908a5a1](https://github.com/metacontroller/metacontroller/commit/908a5a1fd8a54b9dbe11d1fb86d9e960f27b8ec5))
* **deps:** Update dependencies ([66ebff2](https://github.com/metacontroller/metacontroller/commit/66ebff2470231ab7c6444b24938c6d0b4a1667ac))

## [4.12.9](https://github.com/metacontroller/metacontroller/compare/v4.12.8...v4.12.9) (2026-02-26)


### Bug Fixes

* handle updatestrategy correctly for SSA ([8bd1f73](https://github.com/metacontroller/metacontroller/commit/8bd1f73bfd0bb01570d9807edec0277a49bad4a7))

## [4.12.8](https://github.com/metacontroller/metacontroller/compare/v4.12.7...v4.12.8) (2026-02-25)


### Bug Fixes

* **release:** Ignore windows/arm build target ([17415e6](https://github.com/metacontroller/metacontroller/commit/17415e6e303e69d0b681207776e9a66d4e6c5e97))

## [4.12.7](https://github.com/metacontroller/metacontroller/compare/v4.12.6...v4.12.7) (2026-02-25)


### Bug Fixes

* **goreleaser:** Fix goreleaser configuraion ([9bcf2f0](https://github.com/metacontroller/metacontroller/commit/9bcf2f0db5da3fbb79a2dafc36765f0945d056f9))
* **release:** Ignore unsupported build targets ([a778e10](https://github.com/metacontroller/metacontroller/commit/a778e10cbc47ebaecf6d7e9401a4cbd893d8cd2d))
* **release:** Remove unsupported windows arm release target ([aecbe44](https://github.com/metacontroller/metacontroller/commit/aecbe448a5684a6b8657011f14b6afe514f58368))

## [4.12.6](https://github.com/metacontroller/metacontroller/compare/v4.12.5...v4.12.6) (2026-02-24)


### Bug Fixes

* **deps:** Update actions and dockerfiles ([6a3e946](https://github.com/metacontroller/metacontroller/commit/6a3e946f65addfd8e28933b75206645454ca889b))
* **deps:** Update golang to 1.26.0 ([8eccb5c](https://github.com/metacontroller/metacontroller/commit/8eccb5c83a3a9033aca0ae470d43007cd9e6f66a))

## [4.12.5](https://github.com/metacontroller/metacontroller/compare/v4.12.4...v4.12.5) (2025-08-09)


### Bug Fixes

* **deps:** update golang docker tag to v1.24.6 ([ce95125](https://github.com/metacontroller/metacontroller/commit/ce951250fc6dc762911fe902709b8939cd663dbd))

## [4.12.4](https://github.com/metacontroller/metacontroller/compare/v4.12.3...v4.12.4) (2025-08-03)


### Bug Fixes

* **deps:** update alpine docker tag to v3.22.1 ([c45ac62](https://github.com/metacontroller/metacontroller/commit/c45ac6245cee9e0f5aedb330516cc3556f8b5c6f))
* **deps:** update golang docker tag to v1.24.5 ([c5ffb1e](https://github.com/metacontroller/metacontroller/commit/c5ffb1e3c88447299368a92b4307562686af09a8))

## [4.12.3](https://github.com/metacontroller/metacontroller/compare/v4.12.2...v4.12.3) (2025-06-30)


### Bug Fixes

* **docker,security:** Update distroless bage image ([545be2e](https://github.com/metacontroller/metacontroller/commit/545be2e7055667703f506bfd4cf62a81e73ee037)), closes [#1114](https://github.com/metacontroller/metacontroller/issues/1114)
* **docs:** [[#1087](https://github.com/metacontroller/metacontroller/issues/1087)] Fix documentation link: point cache flush reference to configuration guide ([f683f8a](https://github.com/metacontroller/metacontroller/commit/f683f8a6f7467c75c16cb2223974363d70678ae5))

## [4.12.2](https://github.com/metacontroller/metacontroller/compare/v4.12.1...v4.12.2) (2025-06-11)


### Bug Fixes

* **deps:** update golang docker tag to v1.24.4 ([4504dfc](https://github.com/metacontroller/metacontroller/commit/4504dfcdfee8ab3b87a4499febf8f0155f228799))
* **deps:** update latest batch of dependencies ([27cce71](https://github.com/metacontroller/metacontroller/commit/27cce716c373bab7f512dc4ce864d18f78257a63))

## [4.12.1](https://github.com/metacontroller/metacontroller/compare/v4.12.0...v4.12.1) (2025-05-15)


### Bug Fixes

* **crds:** regenerated crds to include missing field ignoreStatusChanges [#1089](https://github.com/metacontroller/metacontroller/issues/1089) ([7dc92ce](https://github.com/metacontroller/metacontroller/commit/7dc92cedf7c6bea86f845192ca14cb68645e0948))
* **deps:** update latest batch of dependencies ([d743799](https://github.com/metacontroller/metacontroller/commit/d74379987990c8c45beee8472516b4520f1a0ee3))
* escape json patch correctly for server side apply annotation removal ([ad845af](https://github.com/metacontroller/metacontroller/commit/ad845afc426360878eb29957933d00b55c8d1078))

# [4.12.0](https://github.com/metacontroller/metacontroller/compare/v4.11.25...v4.12.0) (2025-03-27)


### Features

* support server side apply ([9113e43](https://github.com/metacontroller/metacontroller/commit/9113e435dd38c9dce02346b422869a5d78e3a855))

## [4.11.25](https://github.com/metacontroller/metacontroller/compare/v4.11.24...v4.11.25) (2025-03-21)


### Bug Fixes

* **config:** migrate config renovate.json ([3908a82](https://github.com/metacontroller/metacontroller/commit/3908a82839831fc4694da3b097ac3d60113cd854))

## [4.11.24](https://github.com/metacontroller/metacontroller/compare/v4.11.23...v4.11.24) (2025-03-15)


### Bug Fixes

* **deps:** update golang docker tag to v1.24.1 ([b471ef1](https://github.com/metacontroller/metacontroller/commit/b471ef11bb7f891a1db8a60e2373385b242727ff))

## [4.11.23](https://github.com/metacontroller/metacontroller/compare/v4.11.22...v4.11.23) (2025-03-15)


### Bug Fixes

* **deps:** update alpine docker tag to v3.21.3 ([4efacb5](https://github.com/metacontroller/metacontroller/commit/4efacb5f1160e9e4657d6618e8b2022292c5de58))
* **security:** Update golang.org/x/net to v0.36.0 to fix CVE-2025-22870 ([6522e64](https://github.com/metacontroller/metacontroller/commit/6522e64402efbafa3210c4942b5827503f844f57))

## [4.11.22](https://github.com/metacontroller/metacontroller/compare/v4.11.21...v4.11.22) (2024-12-31)


### Bug Fixes

* **deps:** update alpine docker tag to v3.21.0 ([82616ab](https://github.com/metacontroller/metacontroller/commit/82616ab99a70c6e2f4d54971600953bf90ccacd1))
* **deps:** update golang container image to 1.23.4 ([b270789](https://github.com/metacontroller/metacontroller/commit/b2707895bf9470846bfad4be390ab60f5d1f58ba))
* **deps:** update k8s.io packages to v0.32.0 (minor) ([217bb88](https://github.com/metacontroller/metacontroller/commit/217bb888ffb1585d59ce1dafef766efd4dbff202))
* **deps:** update k8s.io/utils digest to 24370be ([ded53a8](https://github.com/metacontroller/metacontroller/commit/ded53a8edccd669d28ad4e4ce40a62d6fd18c36e))
* **deps:** update module github.com/stretchr/testify to v1.10.0 ([4de4edf](https://github.com/metacontroller/metacontroller/commit/4de4edf2a928deb92fab0bb314fa760b1ae1d7ab))
* **deps:** update module golang.org/x/net to v0.33.0 ([e703248](https://github.com/metacontroller/metacontroller/commit/e70324828faa31c2314d69d19d4894b1c096848a))
* **deps:** update module sigs.k8s.io/controller-runtime to v0.19.3 ([0d1348f](https://github.com/metacontroller/metacontroller/commit/0d1348f9862e8b4f80c559d4208418a1e9110058))

## [4.11.21](https://github.com/metacontroller/metacontroller/compare/v4.11.20...v4.11.21) (2024-11-20)


### Bug Fixes

* **deps:** update alpine:3.20.3 docker digest to 1e42bbe ([c2270a2](https://github.com/metacontroller/metacontroller/commit/c2270a2bab380bd25f1eaf1ee56b0931412cd03a))
* **deps:** update dependency go to v1.23.3 ([d058332](https://github.com/metacontroller/metacontroller/commit/d058332ebe507655f83ddf168a5109d84691c512))

## [4.11.20](https://github.com/metacontroller/metacontroller/compare/v4.11.19...v4.11.20) (2024-10-17)


### Bug Fixes

* **deps:** update dependency go to v1.23.2 ([5ab2414](https://github.com/metacontroller/metacontroller/commit/5ab2414e961f8f11cacf4c90657a4570bdab4f19))
* **deps:** update module github.com/prometheus/client_golang to v1.20.5 ([1106076](https://github.com/metacontroller/metacontroller/commit/11060769458e1a1376669426b32284bd71a3e493))
* **deps:** update module golang.org/x/net to v0.30.0 ([a47dfd6](https://github.com/metacontroller/metacontroller/commit/a47dfd6115a957a447a60474d9c7d757ac1711e0))
* **deps:** update python version to 3.10 ([b659ead](https://github.com/metacontroller/metacontroller/commit/b659ead4cfaab0dc011a7095d5aeefe626390d14))
* **deps:** update python version to 3.11.10 ([faa187d](https://github.com/metacontroller/metacontroller/commit/faa187d3153371e426ce881bfe4aed0ec2224218))
* **deps:** update sigs.k8s.io/json digest to cfa47c3 ([3fdfdb3](https://github.com/metacontroller/metacontroller/commit/3fdfdb3104a7c98e59ee0aa8db0594f3d157be3e))

## [4.11.19](https://github.com/metacontroller/metacontroller/compare/v4.11.18...v4.11.19) (2024-09-19)


### Bug Fixes

* **deps:** switch ratelimiting to new typed rate limiting interface ([6a0290b](https://github.com/metacontroller/metacontroller/commit/6a0290bf82de82839102c1dbdc327fac87063c0a))
* **deps:** switch ratelimiting to new typed rate limiting interface for decoratorcontroller ([a106ac2](https://github.com/metacontroller/metacontroller/commit/a106ac2554d8d35b9ecd5ff5ddcdc4ba49ee930a))
* **deps:** update a batch of dependencies ([e31c65f](https://github.com/metacontroller/metacontroller/commit/e31c65f9e6d54f34bbc9d9f904f56d3003e79ae5))

## [4.11.18](https://github.com/metacontroller/metacontroller/compare/v4.11.17...v4.11.18) (2024-09-12)


### Bug Fixes

* **deps:** update alpine docker tag to v3.20.3 ([f3a8025](https://github.com/metacontroller/metacontroller/commit/f3a80256c5d07994d94609cb011e82e16a3b36b7))
* **deps:** update dependency go to v1.23.1 ([429c714](https://github.com/metacontroller/metacontroller/commit/429c714911f3d1f18ae64fc7f48783ed2cd9ebe8))

## [4.11.17](https://github.com/metacontroller/metacontroller/compare/v4.11.16...v4.11.17) (2024-06-25)


### Bug Fixes

* allow update enqueue for parent resources being deleted ([9c6d1e0](https://github.com/metacontroller/metacontroller/commit/9c6d1e0fe9b2805a0e03caca772958d93b9b8202))

## [4.11.16](https://github.com/metacontroller/metacontroller/compare/v4.11.15...v4.11.16) (2024-06-24)


### Bug Fixes

* **deps:** update alpine docker tag to v3.20.1 ([bd0c872](https://github.com/metacontroller/metacontroller/commit/bd0c872121353d5884e3600d2e04fe1e89b4e82b))

## [4.11.15](https://github.com/metacontroller/metacontroller/compare/v4.11.14...v4.11.15) (2024-06-23)


### Bug Fixes

* **deps:** update dependency go to v1.22.4 ([0335afc](https://github.com/metacontroller/metacontroller/commit/0335afcd7be8ac59d24c63fe61fd18790b40da86))

## [4.11.14](https://github.com/metacontroller/metacontroller/compare/v4.11.13...v4.11.14) (2024-06-01)


### Bug Fixes

* **deps:** update alpine docker tag to v3.20.0 ([4cfc97c](https://github.com/metacontroller/metacontroller/commit/4cfc97c7c1b727a7efe2746da6dc8b74464b60f3))

## [4.11.13](https://github.com/metacontroller/metacontroller/compare/v4.11.12...v4.11.13) (2024-05-22)


### Bug Fixes

* **deps:** update module github.com/prometheus/client_golang to v1.19.1 ([7ebc10a](https://github.com/metacontroller/metacontroller/commit/7ebc10aadfd49d9d4a1d69ac8fcf83b98d25545c))
* **deps:** update module golang.org/x/net to v0.25.0 ([80d6086](https://github.com/metacontroller/metacontroller/commit/80d6086dc458d30042fa68e5814759f539ae96a4))
* **deps:** update module k8s.io/utils to v0.0.0-20240502163921-fe8a2dddb1d0 ([5e29d28](https://github.com/metacontroller/metacontroller/commit/5e29d288cf934d45e73e18b7aa7c32d99711f84f))
* **deps:** update module sigs.k8s.io/controller-runtime to v0.18.2 ([c3017b4](https://github.com/metacontroller/metacontroller/commit/c3017b43f984d19dfbab54ae6d5a06b78c164c9e))

## [4.11.12](https://github.com/metacontroller/metacontroller/compare/v4.11.11...v4.11.12) (2024-05-08)


### Bug Fixes

* **deps:** update dependency go to v1.22.3 ([9df3d64](https://github.com/metacontroller/metacontroller/commit/9df3d64f6e6419f534030f4100cf697e467baaae))

## [4.11.11](https://github.com/metacontroller/metacontroller/compare/v4.11.10...v4.11.11) (2024-03-26)


### Bug Fixes

* **fix-deps:** add nocoverageredesign for integration-test ([c6f8be9](https://github.com/metacontroller/metacontroller/commit/c6f8be9a56bd05932cac974754ce7bcb439955d3))
* **fix-deps:** added error checking; fixed deprecation in .golangci.yml ([361ad96](https://github.com/metacontroller/metacontroller/commit/361ad9634c54b328d7e7a127bd369fc7129381de))
* **fix-deps:** resolved golangci-lint goimports ([aaba4b4](https://github.com/metacontroller/metacontroller/commit/aaba4b4f651ee1aabd8ec44339e204e572b7e8c3))

## [4.11.10](https://github.com/metacontroller/metacontroller/compare/v4.11.9...v4.11.10) (2024-03-11)


### Bug Fixes

* **deps:** fix issue with goimports lint ([4a8a585](https://github.com/metacontroller/metacontroller/commit/4a8a58571f573381ee77b4cbfd7b57d588d6a294))
* **deps:** update google.golang.org/protobuf to v1.33.0 ([8cc4bf9](https://github.com/metacontroller/metacontroller/commit/8cc4bf9ba9dbf22e9e02f3a733a1d38466b94387))
* **deps:** update k8s.io/utils digest to 4693a02 ([9b7651e](https://github.com/metacontroller/metacontroller/commit/9b7651ed10a08ded228ee07d886e3a62529d07c1))

## [4.11.9](https://github.com/metacontroller/metacontroller/compare/v4.11.8...v4.11.9) (2024-03-08)


### Bug Fixes

* **deps:** update module github.com/stretchr/testify to v1.9.0 ([dee11f1](https://github.com/metacontroller/metacontroller/commit/dee11f1f1fc71c34afb8f032d8c24cb1e42675e5))

## [4.11.8](https://github.com/metacontroller/metacontroller/compare/v4.11.7...v4.11.8) (2024-02-28)


### Bug Fixes

* **deps:** update alpine docker tag to v3.19.1 ([46a244b](https://github.com/metacontroller/metacontroller/commit/46a244b7f0eea068631759ff195a3d8e2d8e0ddf))
* **helm:** [[#946](https://github.com/metacontroller/metacontroller/issues/946)] - Drop v prefix from helm chart version ([101041f](https://github.com/metacontroller/metacontroller/commit/101041f123c29c3f6a717c888313d8404e898ba0))

## [4.11.7](https://github.com/metacontroller/metacontroller/compare/v4.11.6...v4.11.7) (2023-12-01)


### Bug Fixes

* **deps:** update alpine docker tag to v3.18.5 ([dc0b086](https://github.com/metacontroller/metacontroller/commit/dc0b086621840d1deba1018a62ebbffabc6a86b1))

## [4.11.6](https://github.com/metacontroller/metacontroller/compare/v4.11.5...v4.11.6) (2023-11-24)


### Bug Fixes

* **hooks:** [#702](https://github.com/metacontroller/metacontroller/issues/702) Handle missing sync hook scenario ([e7f469f](https://github.com/metacontroller/metacontroller/commit/e7f469f2003787026552497260183a877e3a525b))

## [4.11.5](https://github.com/metacontroller/metacontroller/compare/v4.11.4...v4.11.5) (2023-10-18)


### Bug Fixes

* **deps:** Update dependencies ([07ef821](https://github.com/metacontroller/metacontroller/commit/07ef821af27261c4ee6e4144377fc64e32494808))

## [4.11.4](https://github.com/metacontroller/metacontroller/compare/v4.11.3...v4.11.4) (2023-10-17)


### Bug Fixes

* **fix_related_resources_informer:** Call getCustomizeHookResponse in findRelatedParents ([bcd5c74](https://github.com/metacontroller/metacontroller/commit/bcd5c74772bcf3f5db41ed86db4cda28dc832963))

## [4.11.3](https://github.com/metacontroller/metacontroller/compare/v4.11.2...v4.11.3) (2023-10-17)


### Bug Fixes

* **fix_related_kind_check:** Fix bug where kind not matching resource ([1cd8419](https://github.com/metacontroller/metacontroller/commit/1cd841948350f03ea72bcef04f599c747accec0d))

## [4.11.2](https://github.com/metacontroller/metacontroller/compare/v4.11.1...v4.11.2) (2023-10-16)


### Bug Fixes

* **deps:** update alpine docker tag to v3.18.4 ([7626ad8](https://github.com/metacontroller/metacontroller/commit/7626ad8562df4d2c28faff2da906a383b319ed44))

## [4.11.1](https://github.com/metacontroller/metacontroller/compare/v4.11.0...v4.11.1) (2023-10-16)


### Bug Fixes

* **matches_related_rule:** Add check to match Kind and Resource for matchesRelatedRule ([5a86976](https://github.com/metacontroller/metacontroller/commit/5a8697628f6e927d444d61801fa3cc0bcb6e7e2a))

# [4.11.0](https://github.com/metacontroller/metacontroller/compare/v4.10.7...v4.11.0) (2023-08-28)


### Features

* **target_label_selector:** Add target-label-selector for multi-instance ([d6b5737](https://github.com/metacontroller/metacontroller/commit/d6b5737133c55d6a25a478c4f93b6b1f3a30004c))

## [4.10.7](https://github.com/metacontroller/metacontroller/compare/v4.10.6...v4.10.7) (2023-08-28)


### Bug Fixes

* **deps:** update alpine docker tag to v3.18.3 ([5a9e9c9](https://github.com/metacontroller/metacontroller/commit/5a9e9c9f1b93c711c38ab51b31e2f02a74c6024c))

## [4.10.6](https://github.com/metacontroller/metacontroller/compare/v4.10.5...v4.10.6) (2023-08-26)


### Bug Fixes

* **hooks:** Make ETag header RFC compliant ([#850](https://github.com/metacontroller/metacontroller/issues/850)) ([81b5c09](https://github.com/metacontroller/metacontroller/commit/81b5c093e8b29ec5d99f7e782ba5ca58951350e8))

## [4.10.5](https://github.com/metacontroller/metacontroller/compare/v4.10.4...v4.10.5) (2023-08-22)


### Bug Fixes

* **helm:** Make helm CRD's up to date ([f33d59d](https://github.com/metacontroller/metacontroller/commit/f33d59d7e99d8a655596d2af466bf2285875af82)), closes [#838](https://github.com/metacontroller/metacontroller/issues/838)

## [4.10.4](https://github.com/metacontroller/metacontroller/compare/v4.10.3...v4.10.4) (2023-06-22)


### Bug Fixes

* **deps:** update alpine docker tag to v3.18.2 ([acd1a21](https://github.com/metacontroller/metacontroller/commit/acd1a2178e82edca50f6ebe05d095d41ae3f224f))
* **deps:** update module github.com/stretchr/testify to v1.8.4 ([7498c6c](https://github.com/metacontroller/metacontroller/commit/7498c6c2a5079670626d77555f69726c1a0931d3))

## [4.10.3](https://github.com/metacontroller/metacontroller/compare/v4.10.2...v4.10.3) (2023-05-03)


### Bug Fixes

* **deps:** update golang docker tag to v1.20.4 ([95b0699](https://github.com/metacontroller/metacontroller/commit/95b0699f1658abceb52f8d55bf0c49889551c50c))

## [4.10.2](https://github.com/metacontroller/metacontroller/compare/v4.10.1...v4.10.2) (2023-04-25)


### Bug Fixes

* **deps:** Update github.com/go-logr/logr to v1.2.4 ([89b55d1](https://github.com/metacontroller/metacontroller/commit/89b55d1654b42e09766a9a18961c7096c9eececf))
* **deps:** Update github.com/prometheus/client_golang to v1.15.0 ([682c0ae](https://github.com/metacontroller/metacontroller/commit/682c0ae360ba472adc05545db8a03441d6e43d41))
* **deps:** Update k8s.io packages to v0.25.9 ([1b351d4](https://github.com/metacontroller/metacontroller/commit/1b351d486067ce309d540206547baaa3984b4feb))
* **deps:** Update k8s.io/klog/v2 to v2.90.1 ([9b5187d](https://github.com/metacontroller/metacontroller/commit/9b5187d8047208d956e160e4b7344930047bb467))
* **deps:** Update k8s.io/utils to v0.0.0-20230406110748-d93618cff8a2 ([f3d01b9](https://github.com/metacontroller/metacontroller/commit/f3d01b9d2bb6da554e744ce38bdf58d668d02c17))

## [4.10.1](https://github.com/metacontroller/metacontroller/compare/v4.10.0...v4.10.1) (2023-04-08)


### Bug Fixes

* **deps:** update alpine docker tag to v3.17.3 ([e0984d1](https://github.com/metacontroller/metacontroller/commit/e0984d14c8763cf9216b8eabedb28ba29af0fe93))
* **deps:** update golang docker tag to v1.20.3 ([f9f0997](https://github.com/metacontroller/metacontroller/commit/f9f0997f3b3a4528112e46f79f6bc061982b2b27))

# [4.10.0](https://github.com/metacontroller/metacontroller/compare/v4.9.0...v4.10.0) (2023-03-28)


### Features

* **helm/manifests:** Switch to ghcr.io container repository ([6db766b](https://github.com/metacontroller/metacontroller/commit/6db766b1c2556678a6ea14890b2dfd616979ad7e))

# [4.9.0](https://github.com/metacontroller/metacontroller/compare/v4.8.0...v4.9.0) (2023-03-22)


### Features

* **handle-429:** [#533](https://github.com/metacontroller/metacontroller/issues/533) - Fix lint about literal unkeyed field and use errors.As instead of cast directly. ([87698dd](https://github.com/metacontroller/metacontroller/commit/87698dd54f53c716f412098a37f69353e2057722))
* **handle-429:** [#533](https://github.com/metacontroller/metacontroller/issues/533) - Fix lint errors. ([6821512](https://github.com/metacontroller/metacontroller/commit/68215126632fd71a6d93a3d2555ac7fb4a6fc738))
* **handle-429:** [#533](https://github.com/metacontroller/metacontroller/issues/533) - Requeue item when syncing meet TooManyRequestError. ([b812df8](https://github.com/metacontroller/metacontroller/commit/b812df8f55c41a416f059a830f55186fc0e990f3))
* **handle-429:** [#533](https://github.com/metacontroller/metacontroller/issues/533) - Support rate limiting based on retry-after header. ([b149833](https://github.com/metacontroller/metacontroller/commit/b1498334321fce1c370acc91321c759b62edbc73))
* **handle-429:** [#533](https://github.com/metacontroller/metacontroller/issues/533) - Use goimports fix linting error. ([9a5a279](https://github.com/metacontroller/metacontroller/commit/9a5a279ec856bfe8401cf4a5c73bf629fc034875))

# [4.8.0](https://github.com/metacontroller/metacontroller/compare/v4.7.10...v4.8.0) (2023-03-21)


### Features

* Add 390x support ([f8b6ca7](https://github.com/metacontroller/metacontroller/commit/f8b6ca7bf893a7c9ce43b9549af5ac80adf6d5ca))

## [4.7.10](https://github.com/metacontroller/metacontroller/compare/v4.7.9...v4.7.10) (2023-03-20)


### Bug Fixes

* **deps:** update alpine:3.17.2 docker digest to ff6bdca ([8857bca](https://github.com/metacontroller/metacontroller/commit/8857bcace96951eed3e97916ec9c53fcc86775a4))
* **deps:** update golang docker tag to v1.20.2 ([c12742c](https://github.com/metacontroller/metacontroller/commit/c12742c9244aca025c2b31fbcd1d324c85cef2b4))
* **deps:** update module github.com/stretchr/testify to v1.8.2 ([a83a5b9](https://github.com/metacontroller/metacontroller/commit/a83a5b9712dc449a5df813c6885bfb776a1de7d2))

## [4.7.9](https://github.com/metacontroller/metacontroller/compare/v4.7.8...v4.7.9) (2023-03-19)


### Bug Fixes

* **cve-2022-41723:** Fix cve 2022-41723 ([06d1c67](https://github.com/metacontroller/metacontroller/commit/06d1c67f4dee9101dc69f2273e6d461802b8848f))

## [4.7.8](https://github.com/metacontroller/metacontroller/compare/v4.7.7...v4.7.8) (2023-02-17)


### Bug Fixes

* **deps:** Update k8s.io/klog/v2 to v2.90.0 ([31d7850](https://github.com/metacontroller/metacontroller/commit/31d7850d2b32c316b7daf50f4aa93f3665ffc476))
* **deps:** Update k8s.io/utils to v0.0.0-20230209194617-a36077c30491 ([fb92f04](https://github.com/metacontroller/metacontroller/commit/fb92f042ee7c83062cd2af95dd241bf17b1c98d0))
* **deps:** Update kubernetes packages to v0.25.6 ([d82a47a](https://github.com/metacontroller/metacontroller/commit/d82a47a95d123f1242f2ce3dc7d944cad5c20f23))

## [4.7.7](https://github.com/metacontroller/metacontroller/compare/v4.7.6...v4.7.7) (2023-02-17)


### Bug Fixes

* **deps:** update golang docker tag to v1.20.1 ([343126e](https://github.com/metacontroller/metacontroller/commit/343126ebc2674601a669a21b831e4ed15eedea12))

## [4.7.6](https://github.com/metacontroller/metacontroller/compare/v4.7.5...v4.7.6) (2023-02-16)


### Bug Fixes

* Support testing on arm64 ([3b9b8dd](https://github.com/metacontroller/metacontroller/commit/3b9b8ddae6c52a249f50c2443e94f0e12f8fc1d7))

## [4.7.5](https://github.com/metacontroller/metacontroller/compare/v4.7.4...v4.7.5) (2023-02-16)


### Bug Fixes

* **deps:** update alpine docker tag to v3.17.2 ([2285ce5](https://github.com/metacontroller/metacontroller/commit/2285ce57083816af31835513297f7476c4cb3601))

## [4.7.4](https://github.com/metacontroller/metacontroller/compare/v4.7.3...v4.7.4) (2023-02-02)


### Bug Fixes

* **deps:** update golang docker tag to v1.20.0 ([333c539](https://github.com/metacontroller/metacontroller/commit/333c539020d25d0695153bdfba033bbb8a597fcd))

## [4.7.3](https://github.com/metacontroller/metacontroller/compare/v4.7.2...v4.7.3) (2023-01-13)


### Bug Fixes

* **deps:** update alpine docker tag to v3.17.1 ([4ec4ab3](https://github.com/metacontroller/metacontroller/commit/4ec4ab3f0072d39ec49c970c53fb578a5d86d00b))
* **deps:** Update go.uber.org/zap to v1.24.0 ([edfa9aa](https://github.com/metacontroller/metacontroller/commit/edfa9aa3c8a9b2961c71ebee00cae22e66180ae1))
* **deps:** update golang docker tag to v1.19.5 ([c154e8c](https://github.com/metacontroller/metacontroller/commit/c154e8c73dd20511c82b631f07723782ec9fa14e))
* **deps:** Update sigs.k8s.io/json to v0.0.0-20221116044647-bc3834ca7abd ([7b37bf1](https://github.com/metacontroller/metacontroller/commit/7b37bf146f623190d6036e5cc53eaa2e40cc16b0))

## [4.7.2](https://github.com/metacontroller/metacontroller/compare/v4.7.1...v4.7.2) (2022-12-09)


### Bug Fixes

* **deps:** update golang docker tag to v1.19.4 ([cc6c6f9](https://github.com/metacontroller/metacontroller/commit/cc6c6f921dedefe2f0b34a5e3f6abaca30a53b74))

## [4.7.1](https://github.com/metacontroller/metacontroller/compare/v4.7.0...v4.7.1) (2022-11-23)


### Bug Fixes

* **deps:** update alpine docker tag to v3.17.0 ([36e92fe](https://github.com/metacontroller/metacontroller/commit/36e92fedd42b282dd35a102d6628ec4e5771c85d))

# [4.7.0](https://github.com/metacontroller/metacontroller/compare/v4.6.1...v4.7.0) (2022-11-15)


### Bug Fixes

* **helm:** Start delve immediately for e2e tests ([94b2015](https://github.com/metacontroller/metacontroller/commit/94b2015227b49eb0c1f5986531dd5d86bc9bf005))


### Features

* **probes:** Add liveness and readiness probes ([43cb4de](https://github.com/metacontroller/metacontroller/commit/43cb4dec08ad176530fd0afc805974d579758a9a))

## [4.6.1](https://github.com/metacontroller/metacontroller/compare/v4.6.0...v4.6.1) (2022-11-12)


### Bug Fixes

* **deps:** update alpine docker tag to v3.16.3 ([65a6712](https://github.com/metacontroller/metacontroller/commit/65a671202dd6270a77de2d7bcfff004f6277f98d))

# [4.6.0](https://github.com/metacontroller/metacontroller/compare/v4.5.8...v4.6.0) (2022-11-11)


### Features

* **composite controller:** Add label selector to choose parent objects ([5a2adb7](https://github.com/metacontroller/metacontroller/commit/5a2adb784f8e90f7ebc7cc2b60d9b9387b2e2644)), closes [#695](https://github.com/metacontroller/metacontroller/issues/695)

## [4.5.8](https://github.com/metacontroller/metacontroller/compare/v4.5.7...v4.5.8) (2022-11-11)


### Bug Fixes

* **deps:** github.com/prometheus/client_golang to v1.14.0 ([a7ffd56](https://github.com/metacontroller/metacontroller/commit/a7ffd566f6d1af3e3fddb941ead8a318ed055482))
* **deps:** update alpine:3.16.2 docker digest to 65a2763 ([65cebb2](https://github.com/metacontroller/metacontroller/commit/65cebb2608d44b3f650e0df5ac293e8b5927ef53))
* **deps:** Update golang.org/x/net to v0.2.0 ([205adc2](https://github.com/metacontroller/metacontroller/commit/205adc279f433d916baa23d7fc35c0ebd1394195))
* **deps:** Update k8s.io packages to v0.25.4 ([be96b2d](https://github.com/metacontroller/metacontroller/commit/be96b2d3c445470c42bfa9a6cb89fc65fae82e1f))
* **deps:** Update k8s.io/utils to v0.0.0-20221108210102-8e77b1f39fe2 ([47d686d](https://github.com/metacontroller/metacontroller/commit/47d686d371244b4ff5cedf2a80157acfc319e802))
* **deps:** Update sigs.k8s.io/controller-runtime to v0.13.1 ([c934953](https://github.com/metacontroller/metacontroller/commit/c9349536523cc35ea82606a36186551ed25e18d0))

## [4.5.7](https://github.com/metacontroller/metacontroller/compare/v4.5.6...v4.5.7) (2022-11-01)


### Bug Fixes

* **deps:** update module github.com/stretchr/testify to v1.8.1 ([e971cec](https://github.com/metacontroller/metacontroller/commit/e971cecfc71338838d0c05b023d0006f1a0d7fbd))

## [4.5.6](https://github.com/metacontroller/metacontroller/compare/v4.5.5...v4.5.6) (2022-11-01)


### Bug Fixes

* **security, CVE-2022-32149:** Update golang.org/x/text to v0.3.8 to fix CVE-2022-32149 ([cc377af](https://github.com/metacontroller/metacontroller/commit/cc377af9cabf9313e5c1944f77b6e4e1a8167d60))

## [4.5.5](https://github.com/metacontroller/metacontroller/compare/v4.5.4...v4.5.5) (2022-10-18)


### Bug Fixes

* **deps:** Update k8s dependencies to v0.25.3 ([4f35f0f](https://github.com/metacontroller/metacontroller/commit/4f35f0ff6fa3ac2e1e990e832fa93a8b5c0c92bb))

## [4.5.4](https://github.com/metacontroller/metacontroller/compare/v4.5.3...v4.5.4) (2022-09-19)


### Bug Fixes

* **deps:** Update golang.org/x/net to v0.0.0-20220919171627-f8f703f97925 ([e603f78](https://github.com/metacontroller/metacontroller/commit/e603f78d6f4b431ec75a78bb765131ef05ac0573))
* **deps:** Update k8s.io to v0.25.1 ([0ba5706](https://github.com/metacontroller/metacontroller/commit/0ba57062d827ab367a6f96b8b048235cd92f6cd1))

## [4.5.3](https://github.com/metacontroller/metacontroller/compare/v4.5.2...v4.5.3) (2022-09-18)


### Bug Fixes

* **dynamic apply:** Add 'mountPath' as known merge keys ([281aaf6](https://github.com/metacontroller/metacontroller/commit/281aaf67ed751f938b6a3e46a30067a7ee08eb63)), closes [#650](https://github.com/metacontroller/metacontroller/issues/650)

## [4.5.2](https://github.com/metacontroller/metacontroller/compare/v4.5.1...v4.5.2) (2022-09-14)


### Bug Fixes

* **deps, security:** Update golang.org/x/net to fix CVE-2022-27664 ([a0ddbf3](https://github.com/metacontroller/metacontroller/commit/a0ddbf32ed9bb5f8328bac47a5efb5ea8c51111b))

## [4.5.1](https://github.com/metacontroller/metacontroller/compare/v4.5.0...v4.5.1) (2022-09-14)


### Bug Fixes

* **deps:** Update github.com/google/go-cmp to v0.5.9 ([f0d7c9d](https://github.com/metacontroller/metacontroller/commit/f0d7c9dad6e2277755e387c03da9b601d79eda83))
* **deps:** Update k8s.io/klog/v2 to v2.80.1 ([6d17582](https://github.com/metacontroller/metacontroller/commit/6d17582fb1c725a42e2f497e5e48fe43f934630c))

# [4.5.0](https://github.com/metacontroller/metacontroller/compare/v4.4.0...v4.5.0) (2022-09-13)


### Features

* **webhooks:** Select json deserialization mode of response: 'loose' (default) or 'strict' ([99bca2f](https://github.com/metacontroller/metacontroller/commit/99bca2fbe1c5fa20fee016dffd5856761ee90cc3)), closes [#572](https://github.com/metacontroller/metacontroller/issues/572)

# [4.4.0](https://github.com/metacontroller/metacontroller/compare/v4.3.9...v4.4.0) (2022-09-08)


### Features

* **hooks:** Add versioning to hook API [#496](https://github.com/metacontroller/metacontroller/issues/496) ([6bb9690](https://github.com/metacontroller/metacontroller/commit/6bb96908bec27d753ad484ac6042737b6f2b7f0e))

## [4.3.9](https://github.com/metacontroller/metacontroller/compare/v4.3.8...v4.3.9) (2022-09-04)


### Bug Fixes

* **deps:** Update k8s.io/klog/v2 to v2.80.0 ([9b6ee29](https://github.com/metacontroller/metacontroller/commit/9b6ee29776979021090724214bcfcd3654ec6246))
* **deps:** Update sigs.k8s.io/controller-runtime to v0.13.0 ([52db9d0](https://github.com/metacontroller/metacontroller/commit/52db9d05fb7fd2a14d53fcf36c04c6baa62c0d7b))

## [4.3.8](https://github.com/metacontroller/metacontroller/compare/v4.3.7...v4.3.8) (2022-08-31)


### Bug Fixes

* **deps:** Update go.uber.org/zap to v1.23.0 ([039b78f](https://github.com/metacontroller/metacontroller/commit/039b78f90f915fc49d5b6559b2d03358778ddec5))
* **deps:** Update k8s.io packages to v0.25.0 ([6396cbb](https://github.com/metacontroller/metacontroller/commit/6396cbbce815e8c800117f4a224f07f0b1773ae6))
* **deps:** Update k8s.io/utils to v0.0.0-20220823124924-e9cbc92d1a73 ([c501bd9](https://github.com/metacontroller/metacontroller/commit/c501bd90e523b77f4843b8957c23bb902e647b79))

## [4.3.7](https://github.com/metacontroller/metacontroller/compare/v4.3.6...v4.3.7) (2022-08-18)


### Bug Fixes

* **deps:** Update kubernetes packages to v0.24.4 ([76787c2](https://github.com/metacontroller/metacontroller/commit/76787c2b11c9d7937c9577dfc4b4d4598443d331))

## [4.3.6](https://github.com/metacontroller/metacontroller/compare/v4.3.5...v4.3.6) (2022-08-18)


### Bug Fixes

* **helm:** Publish helm chart on release ([7695d50](https://github.com/metacontroller/metacontroller/commit/7695d504750eb2648acfe4afe9a4838fede699a1)), closes [#621](https://github.com/metacontroller/metacontroller/issues/621)

## [4.3.5](https://github.com/metacontroller/metacontroller/compare/v4.3.4...v4.3.5) (2022-08-16)


### Bug Fixes

* **deps:** Update k8s.io/kube-openapi to v0.0.0-20220803164354-a70c9af30aea ([6d52edd](https://github.com/metacontroller/metacontroller/commit/6d52edd6c2261439357fcc7d1a60b555acbb33ff))
* **deps:** Update k8s.io/utils to v0.0.0-20220812165043-ad590609e2e5 ([a2e7af5](https://github.com/metacontroller/metacontroller/commit/a2e7af5931adec2af8f1270e43dbe4b9c54e0655))
* **release:** Set wrapping to single quotes in release command ([3250c2e](https://github.com/metacontroller/metacontroller/commit/3250c2e3e768a77a505b9faf2a13362d5ba0be4d))
* **release:** Use version with `v` prefix in docker push ([a53b064](https://github.com/metacontroller/metacontroller/commit/a53b06440ab3efcd8c3042b80983f6a0e7858482)), closes [#611](https://github.com/metacontroller/metacontroller/issues/611)


### Reverts

* Revert "chore(release): [skip ci] 4.3.6" ([0a88efa](https://github.com/metacontroller/metacontroller/commit/0a88efa130826b8dded701c917458d65fbaff13c))
* Revert "chore(release): [skip ci] 4.3.5" ([64aac8e](https://github.com/metacontroller/metacontroller/commit/64aac8e022277b93e37a6f3dd93f51ed92140a14))

## [4.3.4](https://github.com/metacontroller/metacontroller/compare/v4.3.3...v4.3.4) (2022-08-10)


### Bug Fixes

* **release:** Fix dockehub repository url ([de7e293](https://github.com/metacontroller/metacontroller/commit/de7e293312dcdef58e4530e3666b33d1fb454c8e))

## [4.3.3](https://github.com/metacontroller/metacontroller/compare/v4.3.2...v4.3.3) (2022-08-10)


### Bug Fixes

* **deps:** Update go.uber.org/zap to v1.22.0 ([faa93f2](https://github.com/metacontroller/metacontroller/commit/faa93f2df53922ecc463c6cb4b98e42d3e15c4bc))
* **deps:** Update k8s.io/utils to v0.0.0-20220810061631-2e139fc3ae1e ([61d1f9a](https://github.com/metacontroller/metacontroller/commit/61d1f9ad4beef6d29472fcb8f90d8932aec7a2e8))

## [4.3.2](https://github.com/metacontroller/metacontroller/compare/v4.3.1...v4.3.2) (2022-08-10)


### Bug Fixes

* **deps:** Update golang to 1.19 ([b53b5de](https://github.com/metacontroller/metacontroller/commit/b53b5de0595a0219301b4e0babe146f8eabd33c7))

## [4.3.1](https://github.com/metacontroller/metacontroller/compare/v4.3.0...v4.3.1) (2022-08-10)


### Bug Fixes

* **deps:** update dependency alpine to v3.16.2 ([80e11a3](https://github.com/metacontroller/metacontroller/commit/80e11a37663b05806d0a92dcd6c09c33501f78e7))

# [4.3.0](https://github.com/metacontroller/metacontroller/compare/v4.2.5...v4.3.0) (2022-07-21)


### Features

* **webhooks:** add etag support ([4c06eb6](https://github.com/metacontroller/metacontroller/commit/4c06eb6264ffa48c54f6fabb71100ecee43565ac))

## [4.2.5](https://github.com/metacontroller/metacontroller/compare/v4.2.4...v4.2.5) (2022-07-21)


### Bug Fixes

* **security:** Add ReadHeaderTimeout to pprof server to mitigate G112 ([a11059f](https://github.com/metacontroller/metacontroller/commit/a11059fb48f3f896839739d13ea97a54b5ca4c01))

## [4.2.4](https://github.com/metacontroller/metacontroller/compare/v4.2.3...v4.2.4) (2022-07-21)


### Bug Fixes

* **deps:** update dependency alpine to v3.16.1 ([d82df9a](https://github.com/metacontroller/metacontroller/commit/d82df9a01fd1af53a0b00150de47832212799e06))

## [4.2.3](https://github.com/metacontroller/metacontroller/compare/v4.2.2...v4.2.3) (2022-07-14)


### Bug Fixes

* **deps:** update dependency golang to v1.18.4 ([8d74fd4](https://github.com/metacontroller/metacontroller/commit/8d74fd435bc6aa9d3e6f07e1697e91b3bf02f072))

## [4.2.2](https://github.com/metacontroller/metacontroller/compare/v4.2.1...v4.2.2) (2022-07-14)


### Bug Fixes

* **deps:** Update controller-runtime to v0.12.3 ([2f7e062](https://github.com/metacontroller/metacontroller/commit/2f7e062d3dc7a4ee16246d248cc8eaa3d65e820c))
* **deps:** Update k8s dependencies to v0.24.3 ([c911040](https://github.com/metacontroller/metacontroller/commit/c911040e516603925ac0bbb786edb5f8ff097197))
* **deps:** Update k8s.io/klog/v2 to v2.70.1 ([63f1388](https://github.com/metacontroller/metacontroller/commit/63f13880c14bd435c4d762517c44dd68d3d20dc6))
* **deps:** Update k8s.io/utils to v0.0.0-20220713171938-56c0de1e6f5e ([63f6d0b](https://github.com/metacontroller/metacontroller/commit/63f6d0b87566c5723be998a81ad4cca47c3a36de))
* **security:** Fix CVE-2022-1996 by updating k8s.io/kube-openapi to v0.0.0-20220627174259-011e075b9cb8 ([42eabbc](https://github.com/metacontroller/metacontroller/commit/42eabbc0c74657a8ad95517689c1043e6c6cc6a3))

## [4.2.1](https://github.com/metacontroller/metacontroller/compare/v4.2.0...v4.2.1) (2022-06-16)


### Bug Fixes

* **deps:** update dependency golang to v1.18.3 ([676078e](https://github.com/metacontroller/metacontroller/commit/676078e2b7e25ed0e72a929204437aa662b27e74))
* **deps:** Update k8s.io packages to v0.24.1 ([44b5406](https://github.com/metacontroller/metacontroller/commit/44b5406510c7740e2d4ddc75310985396de82dbb))
* **deps:** Update zgo.at/zcache to v1.2.0 ([4bc4c94](https://github.com/metacontroller/metacontroller/commit/4bc4c94f1e7aa87fb33b69b0532c9e5b4ffc6abd))

# [4.2.0](https://github.com/metacontroller/metacontroller/compare/v4.1.0...v4.2.0) (2022-05-27)


### Features

* **helm:** Add service to chart and prometheus examples ([60916a9](https://github.com/metacontroller/metacontroller/commit/60916a93fb883f973a08a925e370380327aa3ff9))

# [4.1.0](https://github.com/metacontroller/metacontroller/compare/v4.0.3...v4.1.0) (2022-05-26)


### Bug Fixes

* **deps:** Update prometheus/client_golang to v1.12.2 ([85affb4](https://github.com/metacontroller/metacontroller/commit/85affb4f50cd428c21598e1eb2667b7e8eb5d3d7))
* **update:** Update controller-runtime to v0.12.1 ([dbd4fd9](https://github.com/metacontroller/metacontroller/commit/dbd4fd9aabfdf3cad51947b23044be9b6c1019ef))


### Features

* **Dockerfile:** Run apline images as nonroot user ([6e633bd](https://github.com/metacontroller/metacontroller/commit/6e633bd2036273d06b15c43d6a0882918843f18e))

## [4.0.3](https://github.com/metacontroller/metacontroller/compare/v4.0.2...v4.0.3) (2022-05-25)


### Bug Fixes

* **deps:** update dependency alpine to v3.16.0 ([568f988](https://github.com/metacontroller/metacontroller/commit/568f98898cfd4687aa73c3ff4e4969aa3ec3e236))

## [4.0.2](https://github.com/metacontroller/metacontroller/compare/v4.0.1...v4.0.2) (2022-05-11)


### Bug Fixes

* **deps:** update dependency golang to v1.18.2 ([0ed47d2](https://github.com/metacontroller/metacontroller/commit/0ed47d24a5fe76730727977871044a780d2164d6))

## [4.0.1](https://github.com/metacontroller/metacontroller/compare/v4.0.0...v4.0.1) (2022-05-10)


### Bug Fixes

* **deps:** Update github.com/google/go-cmp to v0.5.8 ([8f81c66](https://github.com/metacontroller/metacontroller/commit/8f81c66f9927efb2cc47eed0b64e9f8e71f058df))
* **deps:** Update go-logr/logr to 1.2.3 ([89dff29](https://github.com/metacontroller/metacontroller/commit/89dff2983277935077efcf7c12830b36c39016bb))
* **deps:** Update k8s.io packages to v0.24.0 ([8ac00eb](https://github.com/metacontroller/metacontroller/commit/8ac00eb232ec861403056d621b9fe126d07b89c1))

# [4.0.0](https://github.com/metacontroller/metacontroller/compare/v3.0.2...v4.0.0) (2022-05-04)


### Bug Fixes

* Add dlv to debug dockerfile and expose command in helm chart ([1e2b611](https://github.com/metacontroller/metacontroller/commit/1e2b611f6f2e52200adee462295895631f6beea2))


### chore

* **helm:** Use commandArgs for all command arguments ([b78476e](https://github.com/metacontroller/metacontroller/commit/b78476ec91624c1f97fa5acb48b755949ab02f9f))


### BREAKING CHANGES

* **helm:** The following helm values are removed.
The equivalent command arguments can now be passed directly to the
`commandArgs` value.

- discoveryInterval
- cacheFlushInterval
- zap.logLevel
- zap.devel
- zap.encoder
- zap.stacktraceLevel

Signed-off-by: Mike Smith <10135646+mjsmith1028@users.noreply.github.com>

## [3.0.2](https://github.com/metacontroller/metacontroller/compare/v3.0.1...v3.0.2) (2022-04-28)


### Bug Fixes

* **deps:** update dependency golang to v1.18.1 ([62109ed](https://github.com/metacontroller/metacontroller/commit/62109ed4c5a98c254aa89c31be75cd8399cca80f))

## [3.0.1](https://github.com/metacontroller/metacontroller/compare/v3.0.0...v3.0.1) (2022-04-11)


### Bug Fixes

* **dynamic apply:** Add `path` key as candidate to list merging ([a1de874](https://github.com/metacontroller/metacontroller/commit/a1de874c9421a3d95d96a31e8b9a328b4421f09e)), closes [#443](https://github.com/metacontroller/metacontroller/issues/443)

# [3.0.0](https://github.com/metacontroller/metacontroller/compare/v2.6.1...v3.0.0) (2022-04-08)


### Code Refactoring

* Use controller-runtime to read crd's ([f0b0c98](https://github.com/metacontroller/metacontroller/commit/f0b0c98978fc8d527ab911ad1c1783fe4629cc40))


### BREAKING CHANGES

* Dropping support for kubernetes older than 1.16

## [2.6.1](https://github.com/metacontroller/metacontroller/compare/v2.6.0...v2.6.1) (2022-04-06)


### Bug Fixes

* **helm:** Change helm field zapLogLevel to zap.logLevel ([870c8aa](https://github.com/metacontroller/metacontroller/commit/870c8aab776adc76322c8070d1e89932a469f57a)), closes [#482](https://github.com/metacontroller/metacontroller/issues/482)
* **helm:** Fix indenting for pdb spec ([1bcfb8f](https://github.com/metacontroller/metacontroller/commit/1bcfb8f3a611617db9a67723a22c46a0b643d749))

# [2.6.0](https://github.com/metacontroller/metacontroller/compare/v2.5.1...v2.6.0) (2022-04-06)


### Features

* **helm:** implement pod disruption budget ([d467934](https://github.com/metacontroller/metacontroller/commit/d46793449ed1ad5c68ac58240e15df1c2eb1146a))

## [2.5.1](https://github.com/metacontroller/metacontroller/compare/v2.5.0...v2.5.1) (2022-04-05)


### Bug Fixes

* **deps:** Update controller-runtime to v0.11.2 ([b243732](https://github.com/metacontroller/metacontroller/commit/b243732bee248da792388d5fb3c57465f7e85763))
* **deps:** Update k8s.api to v0.23.5 ([e88bce6](https://github.com/metacontroller/metacontroller/commit/e88bce6018961f7d6f540da3b44ab8568f602331))
* **deps:** Update klog/v2 to v2.60.1 ([d40bc8b](https://github.com/metacontroller/metacontroller/commit/d40bc8bcdb195b4ca312202a7bcfb31bbe11ca57))
* **deps:** Update zcache to v1.1.0 ([4e89577](https://github.com/metacontroller/metacontroller/commit/4e89577d86b18aa7b8a96c3e714bf64ade4b6845))

# [2.5.0](https://github.com/metacontroller/metacontroller/compare/v2.4.1...v2.5.0) (2022-04-05)


### Bug Fixes

* **deps:** update dependency alpine to v3.15.4 ([28beef9](https://github.com/metacontroller/metacontroller/commit/28beef9f1444955503bf63ea3d1dfba079126efe))


### Features

* **helm:** [#471](https://github.com/metacontroller/metacontroller/issues/471) - Expose rules and aggregateRule in ClusterRole ([41a462e](https://github.com/metacontroller/metacontroller/commit/41a462eb9f2577a9a3b5e064530d7c9769a6b29f))

## [2.4.1](https://github.com/metacontroller/metacontroller/compare/v2.4.0...v2.4.1) (2022-03-23)


### Bug Fixes

* **deps:** update dependency alpine to v3.15.2 ([ce68114](https://github.com/metacontroller/metacontroller/commit/ce6811460cbf8dadf42ac765471687dbd1c946af))

# [2.4.0](https://github.com/metacontroller/metacontroller/compare/v2.3.2...v2.4.0) (2022-03-21)


### Features

* Add priorityClassName to helm chart ([a4c5c10](https://github.com/metacontroller/metacontroller/commit/a4c5c106a9a0ada95fda1abb7a393b77b1fff64c))

## [2.3.2](https://github.com/metacontroller/metacontroller/compare/v2.3.1...v2.3.2) (2022-03-17)


### Bug Fixes

* **deps:** update dependency alpine to v3.15.1 ([3a005ec](https://github.com/metacontroller/metacontroller/commit/3a005ecf6d03a02fe46fef1a4d83c40a5b262a2c))

## [2.3.1](https://github.com/metacontroller/metacontroller/compare/v2.3.0...v2.3.1) (2022-03-17)


### Bug Fixes

* **deps:** update dependency golang to v1.18.0 ([3c433eb](https://github.com/metacontroller/metacontroller/commit/3c433eba38cf1d2053850b68359fd7fc9e0a942b))

# [2.3.0](https://github.com/metacontroller/metacontroller/compare/v2.2.6...v2.3.0) (2022-03-08)


### Features

* Add leader election ([29563b2](https://github.com/metacontroller/metacontroller/commit/29563b248979da69fa4722611a14809333c21d87))

## [2.2.6](https://github.com/metacontroller/metacontroller/compare/v2.2.5...v2.2.6) (2022-03-08)


### Bug Fixes

* **deps:** update dependency golang to v1.17.8 ([1c9e884](https://github.com/metacontroller/metacontroller/commit/1c9e884eaaf981e131b821f9ac55aa8eb12e3560))

## [2.2.5](https://github.com/metacontroller/metacontroller/compare/v2.2.4...v2.2.5) (2022-02-21)


### Bug Fixes

* **deps:** Update controller-runtime to v0.11.1 ([c4e9058](https://github.com/metacontroller/metacontroller/commit/c4e905852573e897bb1c005519a702bc60a17546))

## [2.2.4](https://github.com/metacontroller/metacontroller/compare/v2.2.3...v2.2.4) (2022-02-14)


### Bug Fixes

* **deps:** Update github.com/go-logr/logr to v1.2.2 ([1cf5dc4](https://github.com/metacontroller/metacontroller/commit/1cf5dc41c1b45496543cf3e388e4046dcf36c5bd))
* **deps:** Update go.uber.org/zap to v1.21.0 ([466bbc3](https://github.com/metacontroller/metacontroller/commit/466bbc3e8f233a15b6ed0c3208885c0678290a3c))
* **deps:** Update k8s.io/utils to v0.0.0-20220210201930-3a6ce19ff2f9 ([6c12b98](https://github.com/metacontroller/metacontroller/commit/6c12b989dc1630ecbb7526ec84fe8f391d25c070))

## [2.2.3](https://github.com/metacontroller/metacontroller/compare/v2.2.2...v2.2.3) (2022-02-14)


### Bug Fixes

* **release:** Fix latest tag, to point to alpine image ([ce02f32](https://github.com/metacontroller/metacontroller/commit/ce02f32cb9921758bd610d9723616549dd778852))

## [2.2.2](https://github.com/metacontroller/metacontroller/compare/v2.2.1...v2.2.2) (2022-02-14)


### Bug Fixes

* **deps:** update dependency golang to v1.17.7 ([007aeeb](https://github.com/metacontroller/metacontroller/commit/007aeeb0a37b61190753cdb6eb1e915f270aacff))

## [2.2.1](https://github.com/metacontroller/metacontroller/compare/v2.2.0...v2.2.1) (2022-02-14)


### Bug Fixes

* **deps:** Update controller-runtime to v0.11.0 and k8s to v0.23.3 ([937cbf2](https://github.com/metacontroller/metacontroller/commit/937cbf2beda18ace13cff29975fe6bfd527e0f27))
* **deps:** Update github.com/google/go-cmp to v0.5.7 ([5fa1396](https://github.com/metacontroller/metacontroller/commit/5fa139641fd4c4d011d6f3f2a987be2bbdce2d04))
* **deps:** Update github.com/prometheus/client_golang to v1.12.1 ([0897f66](https://github.com/metacontroller/metacontroller/commit/0897f663eef9282a64fa03869a81e4235944a734))

# [2.2.0](https://github.com/metacontroller/metacontroller/compare/v2.1.3...v2.2.0) (2022-01-28)


### Features

* Add pprof to enable profiling ([1dbf3f6](https://github.com/metacontroller/metacontroller/commit/1dbf3f61881181df488870deadec6d6daad9dfb5))

## [2.1.3](https://github.com/metacontroller/metacontroller/compare/v2.1.2...v2.1.3) (2022-01-24)


### Bug Fixes

* **customize:** [#414](https://github.com/metacontroller/metacontroller/issues/414) - Use 'UID' as cache key to avoid collisions between objects in different namespaces ([38126d1](https://github.com/metacontroller/metacontroller/commit/38126d16e211a014b19ae1c2d7c96b753b878d1e))

## [2.1.2](https://github.com/metacontroller/metacontroller/compare/v2.1.1...v2.1.2) (2022-01-22)


### Bug Fixes

* change invalid log message when InPlace update strategy is used ([1ca006e](https://github.com/metacontroller/metacontroller/commit/1ca006eeb3f4ecaca6776de53079186c161d93f1))

## [2.1.1](https://github.com/metacontroller/metacontroller/compare/v2.1.0...v2.1.1) (2022-01-17)


### Bug Fixes

* **hooks:** [#383](https://github.com/metacontroller/metacontroller/issues/383) - Correct handling of nil arrays in responses ([2d916fd](https://github.com/metacontroller/metacontroller/commit/2d916fd1f08399f6e170d2d63d982766a85d3301))

# [2.1.0](https://github.com/metacontroller/metacontroller/compare/v2.0.19...v2.1.0) (2022-01-09)


### Bug Fixes

* **deps:** update golang docker tag to v1.17.6 ([bf0e583](https://github.com/metacontroller/metacontroller/commit/bf0e5836248e96251ae71ac02fc6a34cf0617840))


### Features

* Add K8s API communiction check on startup ([de00e67](https://github.com/metacontroller/metacontroller/commit/de00e672263a71a60e2843a53b1ef2604c18f72a))

## [2.0.19](https://github.com/metacontroller/metacontroller/compare/v2.0.18...v2.0.19) (2021-12-09)


### Bug Fixes

* **deps:** update golang docker tag to v1.17.5 ([9f2abd8](https://github.com/metacontroller/metacontroller/commit/9f2abd811debfc7c2267e2c996d417d6854d4cfb))

## [2.0.18](https://github.com/metacontroller/metacontroller/compare/v2.0.17...v2.0.18) (2021-12-07)


### Bug Fixes

* **deps:** Update controller-runtime to v0.10.3 ([195fde1](https://github.com/metacontroller/metacontroller/commit/195fde15e4c6d3ca2a1b073c12c96abad1060970))
* **deps:** update golang docker tag to v1.17.4 ([937f91d](https://github.com/metacontroller/metacontroller/commit/937f91dfa084e1ea62551cf68391960e8e82afea))
* **discovery:** Do not fail if missing a subset of resources during API discover ([6dce893](https://github.com/metacontroller/metacontroller/commit/6dce893657d0e25a0e9183d99247c5a814135e3f))

## [2.0.17](https://github.com/metacontroller/metacontroller/compare/v2.0.16...v2.0.17) (2021-11-25)


### Bug Fixes

* **deps:** Update rest of k8s.io dependencies to v0.22.4 ([f5a4a1d](https://github.com/metacontroller/metacontroller/commit/f5a4a1dd74bbd7b59165301ba8fd1f8e22dc44a4))

## [2.0.16](https://github.com/metacontroller/metacontroller/compare/v2.0.15...v2.0.16) (2021-11-25)


### Bug Fixes

* **deps:** update alpine docker tag to v3.15.0 ([dd1e402](https://github.com/metacontroller/metacontroller/commit/dd1e4024764d74e1fda47609c0761a0a32f3ee3f))

## [2.0.15](https://github.com/metacontroller/metacontroller/compare/v2.0.14...v2.0.15) (2021-11-25)


### Bug Fixes

* **controller:** Ignore 404/409 error responses ([5c983a4](https://github.com/metacontroller/metacontroller/commit/5c983a4aa3a79cd5255509ad602e6190ecc414f1))

## [2.0.14](https://github.com/metacontroller/metacontroller/compare/v2.0.13...v2.0.14) (2021-11-24)


### Bug Fixes

* **deps:** Update json-patch to v5.6.0, k8s.io to v0.22.4 and k8s.io/utils ([889f355](https://github.com/metacontroller/metacontroller/commit/889f355134c36be2b11f0b9a9e4aab33236e237b))

## [2.0.13](https://github.com/metacontroller/metacontroller/compare/v2.0.12...v2.0.13) (2021-11-24)


### Bug Fixes

* **deps:** Update alpine to 3.14.3 and golang to 1.17.3 ([44c6595](https://github.com/metacontroller/metacontroller/commit/44c65951026a11b727b49028aa6ebff4981a343e))

## [2.0.12](https://github.com/metacontroller/metacontroller/compare/v2.0.11...v2.0.12) (2021-09-26)


### Bug Fixes

* Add command line arguments parameterization to Helm chart ([2081bcf](https://github.com/metacontroller/metacontroller/commit/2081bcf89fe6310838e47d2186a3a937ff62dfe9))

## [2.0.11](https://github.com/metacontroller/metacontroller/compare/v2.0.10...v2.0.11) (2021-09-26)


### Bug Fixes

* **deps:** update github.com/nsf/jsondiff commit hash to 0e9c064 ([b9fe982](https://github.com/metacontroller/metacontroller/commit/b9fe982947fd57d35750da2fce6d4edd90bee76e))
* **deps:** update github.com/nsf/jsondiff commit hash to 1e845ec ([55983c3](https://github.com/metacontroller/metacontroller/commit/55983c360bee54049a821809a88802c9c2ceca52))

## [2.0.10](https://github.com/metacontroller/metacontroller/compare/v2.0.9...v2.0.10) (2021-09-15)


### Bug Fixes

* **deps:** update golang docker tag to v1.17.1 ([8214d11](https://github.com/metacontroller/metacontroller/commit/8214d118ef9986fe19b25d09119c37555e40602a))

## [2.0.9](https://github.com/metacontroller/metacontroller/compare/v2.0.8...v2.0.9) (2021-09-08)


### Bug Fixes

* **docker:** [#351](https://github.com/metacontroller/metacontroller/issues/351) - Add arm32 image ([9685bd6](https://github.com/metacontroller/metacontroller/commit/9685bd67db5eae54e88c6ac79c689477c241dc22))

## [2.0.8](https://github.com/metacontroller/metacontroller/compare/v2.0.7...v2.0.8) (2021-09-08)


### Bug Fixes

* **deps:** Update k8s.io to v0.22.1 ([5382cc9](https://github.com/metacontroller/metacontroller/commit/5382cc966d86c4cb578b7a2396007ff942f5f5a3))

## [2.0.7](https://github.com/metacontroller/metacontroller/compare/v2.0.6...v2.0.7) (2021-09-08)


### Bug Fixes

* Delete metacontroller-crds-v1beta1.yaml ([ed15539](https://github.com/metacontroller/metacontroller/commit/ed155391e250ac73fef44f32f76ec94788eb417e))

## [2.0.6](https://github.com/metacontroller/metacontroller/compare/v2.0.5...v2.0.6) (2021-09-07)


### Bug Fixes

* **deps:** update golang docker tag to v1.17.0 ([e8a572b](https://github.com/metacontroller/metacontroller/commit/e8a572b9db260b9b82ab5c63c424b15d7d1ed8f1))

## [2.0.5](https://github.com/metacontroller/metacontroller/compare/v2.0.4...v2.0.5) (2021-09-07)


### Bug Fixes

* **deps:** update alpine docker tag to v3.14.2 ([d9393bf](https://github.com/metacontroller/metacontroller/commit/d9393bf9080a8b5511d56bb0aab1c9f349a6cbe1))

## [2.0.4](https://github.com/metacontroller/metacontroller/compare/v2.0.3...v2.0.4) (2021-08-10)


### Bug Fixes

* **deps:** update alpine docker tag to v3.14.1 ([0599592](https://github.com/metacontroller/metacontroller/commit/0599592ae8c8991c3c3a3ccf1314a9a7f77d7252))
* **deps:** update golang docker tag to v1.16.7 ([26b916a](https://github.com/metacontroller/metacontroller/commit/26b916a4d2e54162b985eeb5cdfc956b9d575c6d))

## [2.0.3](https://github.com/metacontroller/metacontroller/compare/v2.0.2...v2.0.3) (2021-08-03)


### Bug Fixes

* **metrics:** Add http client metrics ([3d2391d](https://github.com/metacontroller/metacontroller/commit/3d2391d1740418cb313e8dc0eb9c28d69a013461))

## [2.0.2](https://github.com/metacontroller/metacontroller/compare/v2.0.1...v2.0.2) (2021-07-31)


### Bug Fixes

* **deps:** update alpine:3.14.0 docker digest to adab384 ([cfc6956](https://github.com/metacontroller/metacontroller/commit/cfc69560695bbbf6b28c9402951808138eddb4c8))

## [2.0.1](https://github.com/metacontroller/metacontroller/compare/v2.0.0...v2.0.1) (2021-07-29)


### Bug Fixes

* **deps:** Update controller-runtime to v0.9.5 and k8s.io/utils ([5bfcb90](https://github.com/metacontroller/metacontroller/commit/5bfcb905f1d100eb71f5ac32c8081879aa5fbbed))


### Performance Improvements

* **webhooks:** [#255](https://github.com/metacontroller/metacontroller/issues/255) - Create httpClient per controller instead ad-hoc creation ([a8f5c39](https://github.com/metacontroller/metacontroller/commit/a8f5c3993996ffb90ce275ebf926dbeabf7e82eb))

# [2.0.0](https://github.com/metacontroller/metacontroller/compare/v1.5.20...v2.0.0) (2021-07-22)


### Bug Fixes

* **deps:** Update controller-runtime to 0.9.3 and k8s packages to v0.21.3 ([5d06b06](https://github.com/metacontroller/metacontroller/commit/5d06b0662f4acecac5c65792a3ab2e3a75e0d91e))
* **deps:** Update k8s.io/klog/v2 to v2.10.0 ([47b107d](https://github.com/metacontroller/metacontroller/commit/47b107da7da3416bd700ca0569813e7e5b5af239))


### Features

* Remove deprecated --client-config-path - switched to --kubeconfig ([9cf558a](https://github.com/metacontroller/metacontroller/commit/9cf558ae12f4f65d82d4547d00c3ef2a2a4ab74c))
* Rename --debug-addr to --metrics-address ([86cda55](https://github.com/metacontroller/metacontroller/commit/86cda55ea5d332fe3539e6d12c2ba9b91bad85aa))
* **logging:** [#233](https://github.com/metacontroller/metacontroller/issues/233) - Allow logging in json format ([8f11b37](https://github.com/metacontroller/metacontroller/commit/8f11b37aaa4dae991b7f5860d183a204361745ab))


### BREAKING CHANGES

* Flag --client-config-path is removed in favour of
--kubeconfig

Signed-off-by: grzesuav <grzesuav@gmail.com>
* Flag --debug-addr was renamed to --metrics-address

Signed-off-by: grzesuav <grzesuav@gmail.com>
* **logging:** Removed klog flags - `-v`, `--logtostderr` etc. Added zap logger flags
instead:
- --zap-log-level
- --zap-devel
- --zap-encoder
- --zap-stacktrace-level
Please read documentation (User Guide/Configuration) and/or check
manifest changes to check which should be used.

Signed-off-by: grzesuav <grzesuav@gmail.com>

## [1.5.20](https://github.com/metacontroller/metacontroller/compare/v1.5.19...v1.5.20) (2021-07-13)


### Bug Fixes

* **deps:** update golang docker tag to v1.16.6 ([2210565](https://github.com/metacontroller/metacontroller/commit/221056565061e0a3b7c5c84f1d517bbc07e0e76f))

## [1.5.19](https://github.com/metacontroller/metacontroller/compare/v1.5.18...v1.5.19) (2021-06-25)


### Bug Fixes

* **deps:** Update controllrt-runtime to 0.9.2 & k8s.io to v0.21.2 ([4031180](https://github.com/metacontroller/metacontroller/commit/4031180ed0c416b727da8c84efb3ee5b50b01dbd))

## [1.5.18](https://github.com/metacontroller/metacontroller/compare/v1.5.17...v1.5.18) (2021-06-23)


### Bug Fixes

* **metrics:** Utilize controller-runtime  metrics server ([45b80c3](https://github.com/metacontroller/metacontroller/commit/45b80c35170863e7377a2960bb8dacac0893a186))

## [1.5.17](https://github.com/metacontroller/metacontroller/compare/v1.5.16...v1.5.17) (2021-06-23)


### Bug Fixes

* **metrics:** [#289](https://github.com/metacontroller/metacontroller/issues/289) - Wait on signal before exiting to fix http server with metrics ([f646a90](https://github.com/metacontroller/metacontroller/commit/f646a9078785aef40deda04db9e870805f89f026))

## [1.5.16](https://github.com/metacontroller/metacontroller/compare/v1.5.15...v1.5.16) (2021-06-16)


### Bug Fixes

* **deps:** update alpine docker tag to v3.14.0 ([a252fbb](https://github.com/metacontroller/metacontroller/commit/a252fbb271f6691373c21d4ce1aee3bb2f8c7894))

## [1.5.15](https://github.com/metacontroller/metacontroller/compare/v1.5.14...v1.5.15) (2021-06-11)


### Bug Fixes

* **deps:** update module github.com/prometheus/client_golang to v1.11.0 ([06ea53d](https://github.com/metacontroller/metacontroller/commit/06ea53db876f3888004c34beab1bacc19aa50cd3))
* **deps:** update module sigs.k8s.io/controller-runtime to v0.9.0 and k8s.io packages to v0.21.1 ([c07dcb3](https://github.com/metacontroller/metacontroller/commit/c07dcb3a50a7d1976dd85a294ec71b69843c4a24))

## [1.5.14](https://github.com/metacontroller/metacontroller/compare/v1.5.13...v1.5.14) (2021-06-11)


### Bug Fixes

* **deps:** update golang docker tag to v1.16.5 ([d6fca11](https://github.com/metacontroller/metacontroller/commit/d6fca11088663668dfe04b1a6bf8bcedf9f45cdb))

## [1.5.13](https://github.com/metacontroller/metacontroller/compare/v1.5.12...v1.5.13) (2021-06-10)


### Bug Fixes

* **deps:** Update k8s and controller-runtime dependencies ([256f20e](https://github.com/metacontroller/metacontroller/commit/256f20e2c5c3e86fcacf882d781ed2881cbe6f95))

## [1.5.12](https://github.com/metacontroller/metacontroller/compare/v1.5.11...v1.5.12) (2021-05-30)


### Bug Fixes

* **customize:** [#259](https://github.com/metacontroller/metacontroller/issues/259) - Add guard for customize cache against concurrent writes ([b765c17](https://github.com/metacontroller/metacontroller/commit/b765c1731dfe28917fd84aee35c3e8e175a3850f))
* **deps:** Update klog/v2 to v2.9.0 ([47aa552](https://github.com/metacontroller/metacontroller/commit/47aa552f6648a016ca69edf7527404f006032224))

## [1.5.11](https://github.com/metacontroller/metacontroller/compare/v1.5.10...v1.5.11) (2021-05-29)


### Bug Fixes

* **deps:** update k8s.io/utils commit hash to 6fdb442 ([f713086](https://github.com/metacontroller/metacontroller/commit/f713086f6c93f0873e3257e1bc035cb6f4900819))
* **security:** Update golang.org/x/crypto because of CVE-2020-29652 ([38c0c2f](https://github.com/metacontroller/metacontroller/commit/38c0c2fdb7e24345a9fde27ad005cd095a6e29fc))

## [1.5.10](https://github.com/metacontroller/metacontroller/compare/v1.5.9...v1.5.10) (2021-05-25)


### Bug Fixes

* **deps:** Update go-cmp v0.5.6 prometheus/client_golang v1.10.0 ([1748a91](https://github.com/metacontroller/metacontroller/commit/1748a9171b37dde7d527edc16b74cf0ba7f49cc5))

## [1.5.9](https://github.com/metacontroller/metacontroller/compare/v1.5.8...v1.5.9) (2021-05-25)


### Performance Improvements

* **k8sClient:** use a cache-based version of k8s client ([17f3dd2](https://github.com/metacontroller/metacontroller/commit/17f3dd259890f4942ba22347e3dbe6bd2c9eedd3))

## [1.5.8](https://github.com/metacontroller/metacontroller/compare/v1.5.7...v1.5.8) (2021-05-09)


### Bug Fixes

* **deps:** Update golang to 1.16.4 ([b7e8a33](https://github.com/metacontroller/metacontroller/commit/b7e8a33a376d38f02f924fc5e154b3a07130af1e))
* **deps:** Update golang.org/x/text dependency due to CVE-2020-14040 ([3e6ae6a](https://github.com/metacontroller/metacontroller/commit/3e6ae6a6bb83804f9efc25b59e2024a7e159ac09))

## [1.5.7](https://github.com/metacontroller/metacontroller/compare/v1.5.6...v1.5.7) (2021-04-27)


### Bug Fixes

* **ControllerRevision:** [#144](https://github.com/metacontroller/metacontroller/issues/144) - Fix ControllerRevision management ([d405959](https://github.com/metacontroller/metacontroller/commit/d4059597ebc222ef01e4156b00b04536fa97ca64))

## [1.5.6](https://github.com/metacontroller/metacontroller/compare/v1.5.5...v1.5.6) (2021-04-21)


### Bug Fixes

* **events:** Emit events for controller sync errors ([9b7258d](https://github.com/metacontroller/metacontroller/commit/9b7258d10fb72ab6e7f49d6cf9af4eaf8d538dc7))

## [1.5.5](https://github.com/metacontroller/metacontroller/compare/v1.5.4...v1.5.5) (2021-04-15)


### Bug Fixes

* **deps:** update alpine docker tag to v3.13.5 ([bef407b](https://github.com/metacontroller/metacontroller/commit/bef407b441d572c0dfb78e7b5cc1da0882a25327))

## [1.5.4](https://github.com/metacontroller/metacontroller/compare/v1.5.3...v1.5.4) (2021-04-14)


### Bug Fixes

* **composite controller:** [#68](https://github.com/metacontroller/metacontroller/issues/68) - Skip registration until parent resource ([71fd2df](https://github.com/metacontroller/metacontroller/commit/71fd2df5c5505750636b94a3c83459cb85970fda))

## [1.5.3](https://github.com/metacontroller/metacontroller/compare/v1.5.2...v1.5.3) (2021-04-09)


### Bug Fixes

* **deps:** update golang docker tag to v1.16.3 ([a5ab1fc](https://github.com/metacontroller/metacontroller/commit/a5ab1fcab058af2db3d203fe3afeb8371ceabc92))

## [1.5.2](https://github.com/metacontroller/metacontroller/compare/v1.5.1...v1.5.2) (2021-04-01)


### Bug Fixes

* **deps:** update golang docker tag to v1.16.2 ([53d66d4](https://github.com/metacontroller/metacontroller/commit/53d66d4aaff1818871346d244dece0a9876cf020))

## [1.5.1](https://github.com/metacontroller/metacontroller/compare/v1.5.0...v1.5.1) (2021-03-31)


### Bug Fixes

* **deps:** update alpine docker tag to v3.13.4 ([c3901c9](https://github.com/metacontroller/metacontroller/commit/c3901c92d3d7dee61707a0777967690c5b0dae77))

# [1.5.0](https://github.com/metacontroller/metacontroller/compare/v1.4.8...v1.5.0) (2021-03-30)


### Features

* [#170](https://github.com/metacontroller/metacontroller/issues/170) - Emit kubernetes events ([260acca](https://github.com/metacontroller/metacontroller/commit/260accaffe954c77614d14859ef4aba07c61bcc6))

## [1.4.8](https://github.com/metacontroller/metacontroller/compare/v1.4.7...v1.4.8) (2021-03-26)


### Bug Fixes

* **deps:** update alpine docker tag to v3.13.3 ([953ae99](https://github.com/metacontroller/metacontroller/commit/953ae99ed2e0e447025afc97c8500f7f271c8290))

## [1.4.7](https://github.com/metacontroller/metacontroller/compare/v1.4.6...v1.4.7) (2021-03-17)


### Bug Fixes

* **deps:** Update klog2 to v2.8.0 ([9cf1ecc](https://github.com/metacontroller/metacontroller/commit/9cf1ecc9b66636fcff74e8c4336341052620fa73))

## [1.4.6](https://github.com/metacontroller/metacontroller/compare/v1.4.5...v1.4.6) (2021-03-11)


### Bug Fixes

* **composite controller:** Fixed GroupVersion management ([c5f4c09](https://github.com/metacontroller/metacontroller/commit/c5f4c09a49f1c8192980e7c799d9d457c6dddb2c))

## [1.4.5](https://github.com/metacontroller/metacontroller/compare/v1.4.4...v1.4.5) (2021-02-21)


### Bug Fixes

* **release:** [#197](https://github.com/metacontroller/metacontroller/issues/197) - Change release message to trigger CI pipeline ([3fb3847](https://github.com/metacontroller/metacontroller/commit/3fb384787ebcf68ac3c777bdc9b9de4d4f0d60aa))

## [1.4.4](https://github.com/metacontroller/metacontroller/compare/v1.4.3...v1.4.4) (2021-02-19)


### Bug Fixes

* **deps:** update golang docker tag to v1.16.0 ([1a684bf](https://github.com/metacontroller/metacontroller/commit/1a684bf9db79e0efac8e3f7e849bf87357d39ccd))

## [1.4.3](https://github.com/metacontroller/metacontroller/compare/v1.4.2...v1.4.3) (2021-02-19)


### Bug Fixes

* **deps:** update alpine docker tag to v3.13.2 ([ecb8a13](https://github.com/metacontroller/metacontroller/commit/ecb8a1312163aa6bc889f77b24990711521283a5))

## [1.4.2](https://github.com/metacontroller/metacontroller/compare/v1.4.1...v1.4.2) (2021-02-05)


### Bug Fixes

* **deps:** update golang docker tag to v1.15.8 ([32c8b8f](https://github.com/metacontroller/metacontroller/commit/32c8b8f03afd9501c08b0063f43a9045a36d019a))

## [1.4.1](https://github.com/metacontroller/metacontroller/compare/v1.4.0...v1.4.1) (2021-02-05)


### Bug Fixes

* **deps:** Update klog2 to 2.5.0 ([2988b74](https://github.com/metacontroller/metacontroller/commit/2988b74142f7f378da9fa70e1e5b5421abc56494))
* Add build information ([00f9858](https://github.com/metacontroller/metacontroller/commit/00f9858b5013962b6c9737011c012c6e26ea1d6c))
* Update alpine to 3.13.1 ([7d10f84](https://github.com/metacontroller/metacontroller/commit/7d10f84609d51ce46a40eeedd3b0bb94e9b8edcd))

# [1.4.0](https://github.com/metacontroller/metacontroller/compare/v1.3.0...v1.4.0) (2021-01-25)


### Features

* Ship CRD's manifests also in version v1beta1 for kubernetes 1.15 ([284b3e2](https://github.com/metacontroller/metacontroller/commit/284b3e222bad1a54ceedc8efc4e1b4d308c82d63))

# [1.3.0](https://github.com/metacontroller/metacontroller/compare/v1.2.1...v1.3.0) (2021-01-22)


### Features

* **#69:** Migration of customize hook implementation ([7c959db](https://github.com/metacontroller/metacontroller/commit/7c959db081eab9f69340fcb23b46f7e5791c0321)), closes [#69](https://github.com/metacontroller/metacontroller/issues/69)
* Implement customize hook ([2facbdb](https://github.com/metacontroller/metacontroller/commit/2facbdbaa4f775670d5aab2959e41bd2dfc9e92e))

## [1.2.1](https://github.com/metacontroller/metacontroller/compare/v1.2.0...v1.2.1) (2021-01-20)


### Bug Fixes

* **docker:** Disable `latest` tag for distroless variants ([8ce7a8d](https://github.com/metacontroller/metacontroller/commit/8ce7a8d9ada65358e9f371f30db0e25374a3a35c))

# [1.2.0](https://github.com/metacontroller/metacontroller/compare/v1.1.3...v1.2.0) (2021-01-20)


### Bug Fixes

* **deps:** Update go to 1.15.7 ([e9d7a22](https://github.com/metacontroller/metacontroller/commit/e9d7a2211c3be833fa8216724fe7ba16715c1985))
* **deps:** Update k8s.io packages to 0.17.17 ([6ff338e](https://github.com/metacontroller/metacontroller/commit/6ff338ec8c96ccf8a46456b07b5bbb86ed6e33b6))
* **deps:** Update prometheus/client_golang to v1.9.0 ([d288bce](https://github.com/metacontroller/metacontroller/commit/d288bceaed5f17073044caf85a3af52213513479))


### Features

* **#31:** Add distroless images, migrate to build action v2 ([bbd9715](https://github.com/metacontroller/metacontroller/commit/bbd9715b08968fa146082480ddcac52c0bb67d74)), closes [#31](https://github.com/metacontroller/metacontroller/issues/31)

## [1.1.3](https://github.com/metacontroller/metacontroller/compare/v1.1.2...v1.1.3) (2021-01-20)


### Bug Fixes

* **deps:** update alpine docker tag to v3.13.0 ([2f62ec1](https://github.com/metacontroller/metacontroller/commit/2f62ec1506f21026e31c4947b29bd12ac88dafaa))

## [1.1.2](https://github.com/metacontroller/metacontroller/compare/v1.1.1...v1.1.2) (2021-01-11)


### Bug Fixes

* **deps:** Update k8s.io packages to v0.17.16 ([2f11f21](https://github.com/metacontroller/metacontroller/commit/2f11f21b8faca344ff6a2ed041adfe3e238d49bd))

## [1.1.1](https://github.com/metacontroller/metacontroller/compare/v1.1.0...v1.1.1) (2020-12-19)


### Bug Fixes

* **deps:** Update alpine to 3.12.3 and go to 1.15.6 ([091f3b2](https://github.com/metacontroller/metacontroller/commit/091f3b2231ac3c6b481dd159183739fdcc31e7b3))

# [1.1.0](https://github.com/metacontroller/metacontroller/compare/v1.0.3...v1.1.0) (2020-12-14)


### Features

* **perf:** Add a flag to configure the number of workers to run ([3f07022](https://github.com/metacontroller/metacontroller/commit/3f070229327b735a532d114b06175d6f46d30e82))

## [1.0.3](https://github.com/metacontroller/metacontroller/compare/v1.0.2...v1.0.3) (2020-12-13)


### Bug Fixes

* **security:** Update vunerable openssl packages -  CVE-2020-1971 ([060a2d9](https://github.com/metacontroller/metacontroller/commit/060a2d9b178936e7ed535310525bbf6e68ac77dd))

## [1.0.2](https://github.com/metacontroller/metacontroller/compare/v1.0.1...v1.0.2) (2020-12-11)


### Bug Fixes

* **deps:** update alpine docker tag to v3.12.2 ([08a9d26](https://github.com/metacontroller/metacontroller/commit/08a9d260a6366ba0caa0e747cdb96b99d01be9b2))

## [1.0.1](https://github.com/metacontroller/metacontroller/compare/v1.0.0...v1.0.1) (2020-12-10)


### Bug Fixes

* **deps:** update k8s.io packages to v0.17.15 ([34a0c98](https://github.com/metacontroller/metacontroller/commit/34a0c98c03d4940c8abd18c85ddbcb6f876ea837))

# [1.0.0](https://github.com/metacontroller/metacontroller/compare/v0.4.5...v1.0.0) (2020-12-01)


### chore

* **api:** Update CRD api versions to v1 ([c38b399](https://github.com/metacontroller/metacontroller/commit/c38b39944b04fa88185786c4d3ecd8d2dd951753))


### BREAKING CHANGES

* **api:** Migrated CRD api version to 'apiextensions.k8s.io/v1' introduced in kubernetes 1.16. This now makes 1.16 the minimal supported kubernetes version

Signed-off-by: Filip Petkovski <filip.petkovski@personio.de>

## [0.4.5](https://github.com/metacontroller/metacontroller/compare/v0.4.4...v0.4.5) (2020-11-28)


### Bug Fixes

* **deps:** update k8s.io packages to v0.17.14 ([4be7525](https://github.com/metacontroller/metacontroller/commit/4be75251892b4fca3db91ba767865303991f5064))

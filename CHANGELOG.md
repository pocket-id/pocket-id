## v3.6.0

### Features

- add ability to move to a new domain without losing passkeys ([\#2084](https://github.com/pocket-id/pocket-id/pull/2084) by @stonith404)
- add support for token exchange (RFC 8693) ([814315d](https://github.com/pocket-id/pocket-id/commit/814315de3750e417c1429872d446c23608409404) by @stonith404)
- add squircle corners option ([\#2070](https://github.com/pocket-id/pocket-id/pull/2070) by @cnbrown04)
- add link previews ([f553c6b](https://github.com/pocket-id/pocket-id/commit/f553c6b08468c1859fb1fc8e679df55111991fc8) by @stonith404)
- add square logo for home screens and link previews ([92da679](https://github.com/pocket-id/pocket-id/commit/92da679e76cd88542ca03f083e022e29a5a753c9) by @stonith404)

### Bug Fixes

- failed page loads could crash the server ([9980e83](https://github.com/pocket-id/pocket-id/commit/9980e8375bd12975f3d979a46fc1bfcdfecc89c7) by @stonith404)
- unpack each frontend asset only once ([1ed9fe8](https://github.com/pocket-id/pocket-id/commit/1ed9fe857e2472e1bf9e0e88382a44cb84285d5d) by @stonith404)
- refuse form submissions from signed-out browsers too ([a440332](https://github.com/pocket-id/pocket-id/commit/a44033264121692856a1446ab9c5f1c73c501bca) by @stonith404)
- refuse huge RSA keys in federated client assertions ([4b2a439](https://github.com/pocket-id/pocket-id/commit/4b2a4392ca19ec607bac8dcf2f854eedafe3a11b) by @stonith404)
- logout with an outdated ID token didn't end the grant ([9caac2f](https://github.com/pocket-id/pocket-id/commit/9caac2f1052f1982f6836be188953415c4fcc157) by @stonith404)
- name metadata document clients by their host on the sign-out page ([0e59d40](https://github.com/pocket-id/pocket-id/commit/0e59d40c667555aca29dcfb32f44eca66890a4b9) by @stonith404)
- adding many groups to a client could block all writes ([b39727f](https://github.com/pocket-id/pocket-id/commit/b39727ff5c333e5e145bfd943466f0c9faa80e7c) by @stonith404)
- a consent revoked during sign-in was granted again without asking ([f30c59a](https://github.com/pocket-id/pocket-id/commit/f30c59a726ea4d139a6d9105c3d930eab49f41d6) by @stonith404)
- bound the stored size of every authorization request ([fc86950](https://github.com/pocket-id/pocket-id/commit/fc86950f369e36cab5e7bfe5ae339252ec52b798) by @stonith404)
- refuse a grant when its session ended while the request was held open ([90c52b3](https://github.com/pocket-id/pocket-id/commit/90c52b328adcea4ed10430ec8f07112199578413) by @stonith404)
- a deselected scope was granted again on the next sign-in ([e64a9d3](https://github.com/pocket-id/pocket-id/commit/e64a9d3120b27f43c9d68e36d60b48e548e93780) by @stonith404)
- announce a session only once when a client's access is revoked ([6635b47](https://github.com/pocket-id/pocket-id/commit/6635b4708dac4b0fdb152483529fd7a6ef24ec27) by @stonith404)
- limit the number of sessions per user ([0061245](https://github.com/pocket-id/pocket-id/commit/006124540929799fd68bb4f5120cb61a5aa4945c) by @stonith404)
- delete login codes before ending the sessions when signing out everywhere ([ca6ed02](https://github.com/pocket-id/pocket-id/commit/ca6ed02c2a76631b36a851e591d2e4f00476c0e2) by @stonith404)
- leave chosen text out of sign-in emails to unconfirmed addresses ([f15fdb4](https://github.com/pocket-id/pocket-id/commit/f15fdb45c657158786317e05653d0cac0970cda6) by @stonith404)
- leave chosen text out of API key expiry emails to unconfirmed addresses ([1bc7599](https://github.com/pocket-id/pocket-id/commit/1bc75992c13ec6318c250e0cbd0ef767e5eb405d) by @stonith404)
- config:write could choose the groups and claims of new accounts ([8ca88ae](https://github.com/pocket-id/pocket-id/commit/8ca88ae311a74e84c29b56156e28c8b18baba3d0) by @stonith404)
- limit the number of custom claims per user and group ([fc0e7ac](https://github.com/pocket-id/pocket-id/commit/fc0e7acdc59aa30435666e635f75be5c7520d054) by @stonith404)
- refuse overlong resource IDs from SCIM providers ([ac62b7b](https://github.com/pocket-id/pocket-id/commit/ac62b7b0e7a3bf0a39fe5f3f6b1c27f6c2acef58) by @stonith404)
- pressing Enter quickly could confirm a page that just came to the front ([74bc668](https://github.com/pocket-id/pocket-id/commit/74bc66866b629687fa0d7ecaed92fc9526efeb04) by @stonith404)
- guard the sign-out pages against double clickjacking ([0a08367](https://github.com/pocket-id/pocket-id/commit/0a083679014c6ac93d430b6b84d550c2621cb676) by @stonith404)
- drop unpacked frontend assets from memory after ten minutes ([2e42873](https://github.com/pocket-id/pocket-id/commit/2e4287365b1d7a87f0230c439928d0785aa6a24a) by @stonith404)
- API keys and app tokens could turn on emailed login codes ([248a153](https://github.com/pocket-id/pocket-id/commit/248a153abda9426ecc75d2db6306b96307af1f7b) by @stonith404)
- client secrets of authorization requests were stored without a size limit ([a1cc49e](https://github.com/pocket-id/pocket-id/commit/a1cc49e23509ede657a9d0ab5df1666e178d298c) by @stonith404)
- an email link could verify a lookalike address on Postgres ([0846d76](https://github.com/pocket-id/pocket-id/commit/0846d76837bfcd0e810ab437608e9bc2391aa16b) by @stonith404)
- refuse grants of clients the user no longer authorizes ([b9bc7e1](https://github.com/pocket-id/pocket-id/commit/b9bc7e1a7c2946699a82f63b652cadd4e4d019d6) by @stonith404)
- limit the total size of custom claims per user and group ([d4f2882](https://github.com/pocket-id/pocket-id/commit/d4f2882086bb31102d476c8df2333b0ee0bcca5f) by @stonith404)
- refuse JPEG images that take seconds to decode ([34688b3](https://github.com/pocket-id/pocket-id/commit/34688b31f3ffc0f68b8de5310d900479d4014028) by @stonith404)
- canceled requests skipped the rate limit of another replica ([c984011](https://github.com/pocket-id/pocket-id/commit/c984011788f7fcf0c9a89233dc461aa2b9034373) by @stonith404)
- API keys and app tokens could turn off sign-in notifications ([9277fa1](https://github.com/pocket-id/pocket-id/commit/9277fa178a55748175cb4b6b789c3253cfb76300) by @stonith404)
- check max_age again when an interaction is resumed ([631c9d5](https://github.com/pocket-id/pocket-id/commit/631c9d5d08d3ecaa47962897c12f4060e0034342) by @stonith404)
- warn that key rotation can't stop replicas with a standalone Francis runtime ([7cdeb55](https://github.com/pocket-id/pocket-id/commit/7cdeb554068cb087d688aac7e51b3e3c0fa168de) by @stonith404)
- remove every metadata chunk from PNG images ([8c864d4](https://github.com/pocket-id/pocket-id/commit/8c864d4f7d0b193f06e46945f506f77514b18ef1) by @stonith404)
- leave the query out of traces ([143466b](https://github.com/pocket-id/pocket-id/commit/143466b6b7c51114ace11ece9c8fb660e9ea52b2) by @stonith404)
- stop waiting for clients that don't read their response ([b9a55fd](https://github.com/pocket-id/pocket-id/commit/b9a55fd78924f4cc2e34befd5dcbe5207d7e86c5) by @stonith404)
- name metadata document clients by their host in the tab title of the sign-in page ([8016b4d](https://github.com/pocket-id/pocket-id/commit/8016b4dce7319206c6730e100b0ab62ecb7b9241) by @stonith404)
- label metadata document clients wherever admins pick or list clients ([00fc51d](https://github.com/pocket-id/pocket-id/commit/00fc51dcc3667ad06bdafdef603ab1370bc50984) by @stonith404)
- offer all supported image formats in the background and logo pickers ([bcf5675](https://github.com/pocket-id/pocket-id/commit/bcf5675e12392bf80024861a649a54e9146b33d1) by @stonith404)
- clean up the device code from the verification link ([\#2086](https://github.com/pocket-id/pocket-id/pull/2086) by @tcoenraad)
- make QR codes easier to scan ([fadfb95](https://github.com/pocket-id/pocket-id/commit/fadfb95460bf79f8d537e7cccfcbfe5349bbaae3) by @stonith404)
- passkey registration with security keys fails in Firefox on Windows ([8c9b20d](https://github.com/pocket-id/pocket-id/commit/8c9b20d1b00269610c87fd4727a25d79d420ed43) by @stonith404)

### Documentation

- clean up contribution section in README ([8f79287](https://github.com/pocket-id/pocket-id/commit/8f7928784f3f50e5130803fc8f71813861241fa4) by @stonith404)

### Other

- replace deprecated Svelte `{@const}` tags with `{const}` ([\#2079](https://github.com/pocket-id/pocket-id/pull/2079) by @kmendell)
- raise the minimum Svelte and SvelteKit versions ([d57ebd5](https://github.com/pocket-id/pocket-id/commit/d57ebd52a92e84f43b32f44de634d3862abcfce2) by @stonith404)
- replace deprecated Svelte and SvelteKit syntax ([a0b2af9](https://github.com/pocket-id/pocket-id/commit/a0b2af9c0c6ccd85c736c39c55bdc661d6a6572a) by @stonith404)
- modernize Go code with go fix ([dfa0452](https://github.com/pocket-id/pocket-id/commit/dfa0452c7405072188c05b2a8bbacec5117a5e5a) by @stonith404)
- refuse translations with links that the English text doesn't have ([a0f03ce](https://github.com/pocket-id/pocket-id/commit/a0f03ce6b6a69514e45cd3ab8bf2f7a820cfce95) by @stonith404)
- fix session limit test on Windows ([daaaf7a](https://github.com/pocket-id/pocket-id/commit/daaaf7a1ec6c7ed8d1de9282b4532367b0402934) by @stonith404)
- shorten the metadata document label to CIMD ([b3e943b](https://github.com/pocket-id/pocket-id/commit/b3e943b49f02bd509a7fd869d14fd947d258a8ad) by @stonith404)
- update dependencies ([c886890](https://github.com/pocket-id/pocket-id/commit/c886890794f17337bcf85fd96a6d372bf24fd926) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v3.5.0...v3.6.0
## v3.5.0

### Features

- add a token revocation endpoint ([3cb7b41](https://github.com/pocket-id/pocket-id/commit/3cb7b41016dbc7cce82275e6127f896ebf511f65) by @stonith404)

### Bug Fixes

- show new API keys on a single line ([d41e9e8](https://github.com/pocket-id/pocket-id/commit/d41e9e82b3a6398999597711834a89b971739352) by @stonith404)
- members of an LDAP group with an invalid name are no longer synced ([\#2052](https://github.com/pocket-id/pocket-id/pull/2052) by @libnewton)
- signup links can add users to any group with only users:invite ([\#2056](https://github.com/pocket-id/pocket-id/pull/2056) by @libnewton)
- a user with more than 10 emails stops the SCIM sync ([\#2048](https://github.com/pocket-id/pocket-id/pull/2048) by @libnewton)
- signing out everywhere fails for users with very many grants ([\#2049](https://github.com/pocket-id/pocket-id/pull/2049) by @libnewton)
- a very long LDAP email stops the sync for everyone on Postgres ([\#2051](https://github.com/pocket-id/pocket-id/pull/2051) by @libnewton)
- an LDAP group name that is already taken stops the sync ([\#2053](https://github.com/pocket-id/pocket-id/pull/2053) by @libnewton)
- login codes still work after signing a user out everywhere ([\#2058](https://github.com/pocket-id/pocket-id/pull/2058) by @libnewton)
- the device code consent page does not mention the other device ([\#2059](https://github.com/pocket-id/pocket-id/pull/2059) by @libnewton)
- waiting device sign-ins can block other requests between replicas ([\#2061](https://github.com/pocket-id/pocket-id/pull/2061) by @libnewton)
- LDAP sync marks an email the user entered themselves as verified ([9499bc9](https://github.com/pocket-id/pocket-id/commit/9499bc9293b6597768aededa903118869c73cb6a) by @stonith404)
- apps can sign users out without asking with an ID token from another session ([ab81c0e](https://github.com/pocket-id/pocket-id/commit/ab81c0ecec284442f19c51d34a2289e5736d0a32) by @stonith404)
- signing a user out everywhere leaves them signed in to apps they opened without staying signed in ([c5b18c2](https://github.com/pocket-id/pocket-id/commit/c5b18c254d31d4a278694b9ab819ba0f8496402b) by @stonith404)
- closing the connection while signing out can leave the session's apps signed in ([3ca9807](https://github.com/pocket-id/pocket-id/commit/3ca98073d9f1e4e5bdc17cc8e9f764cf7e782d5e) by @stonith404)
- a U2F security key can pass as any certified model of its vendor ([a014a4a](https://github.com/pocket-id/pocket-id/commit/a014a4a742f6d161698525fec46bcc65259089a1) by @stonith404)
- callback URL wildcards ignore letters, digits and underscores that follow them ([0ca3a33](https://github.com/pocket-id/pocket-id/commit/0ca3a3309d1d0cfcd3a7118fbf04cacbc07319ba) by @stonith404)
- the import confirmation shows the database password ([d432c92](https://github.com/pocket-id/pocket-id/commit/d432c92a3f3f5ea421b01ca3d5daf66afff9fed9) by @stonith404)
- a used client assertion can be replayed shortly after it expires ([5f3daf1](https://github.com/pocket-id/pocket-id/commit/5f3daf172e1a1e8b2b26c17e5fbca0e042bba6ed) by @stonith404)
- device authorization requests reveal whether an API exists ([e14f07f](https://github.com/pocket-id/pocket-id/commit/e14f07fcb4143ce8aff772d7429de29e56eabff2) by @stonith404)
- a request held open while signing out everywhere still gets a lasting grant ([fe6a5c5](https://github.com/pocket-id/pocket-id/commit/fe6a5c5f2a39d8140bdcbcb56833a5d5971f25e2) by @stonith404)
- apps are not told about sign-outs when many users lose access at once ([c6eb2e1](https://github.com/pocket-id/pocket-id/commit/c6eb2e1feed121d83f21b00e423f2242c5f312c4) by @stonith404)
- a stolen session token can bind the session to another device long after sign-in ([a9fb195](https://github.com/pocket-id/pocket-id/commit/a9fb195d3a46244279b6819e2d0fc8a83e353e6d) by @stonith404)
- clients on an IPv6 link-local address bypass rate limits ([306ce91](https://github.com/pocket-id/pocket-id/commit/306ce9143b3302c6adddc98de8fc81fc211f4a93) by @stonith404)
- an invalid client IP address keeps actions out of the audit log ([3d02f8c](https://github.com/pocket-id/pocket-id/commit/3d02f8c6441f6957d9f099cb51c3557034859d2e) by @stonith404)
- browser traces can claim to come from another service ([74d4163](https://github.com/pocket-id/pocket-id/commit/74d416391faa94f7f931c1683e2dd3fd70c51661) by @stonith404)
- login codes requested by email still work after they were turned off ([09ecffe](https://github.com/pocket-id/pocket-id/commit/09ecffefcc7436d97d6f3c3fced17576c20eba15) by @stonith404)
- a user's audit log shows the IP address and device of the admin who changed their account ([9795e71](https://github.com/pocket-id/pocket-id/commit/9795e71275819a0b69e17af9deacf3b733568dbb) by @stonith404)
- turning on login codes by email needs no admin access while admins are included ([fcf5598](https://github.com/pocket-id/pocket-id/commit/fcf5598a916937b61caa1afae9d241f069c32d2c) by @stonith404)
- a profile update with the same field in two spellings can skip the limit on username and email changes ([b87ee22](https://github.com/pocket-id/pocket-id/commit/b87ee2299aa074c905a032f3aeea1e180e35dad4) by @stonith404)
- sessions and grants of a deleted user work again when the user is created with the same ID ([a695974](https://github.com/pocket-id/pocket-id/commit/a6959744a1b145e036d572dc6d967ba67ef9e4b2) by @stonith404)
- group notes are returned to API keys that may only read users ([84c230c](https://github.com/pocket-id/pocket-id/commit/84c230cef83e50558c5993510fc6331d484c71dd) by @stonith404)
- a group can be put back on a client with access to Pocket ID's own API while an admin removes it ([9974016](https://github.com/pocket-id/pocket-id/commit/997401657c33c5c6f400d4349e570ed003270ec5) by @stonith404)
- setup requests on Postgres wait for the users table and can use up the database connections ([5d4d565](https://github.com/pocket-id/pocket-id/commit/5d4d5655451eb3239864bc73b22560ba0c8c1526) by @stonith404)
- a metadata document client taken off the allowlist can still sign users out ([6556496](https://github.com/pocket-id/pocket-id/commit/6556496b3557cd1b9d09754aa2371703732eb866) by @stonith404)
- a sign-in started before a user became an admin grants admin access without the passkey ([5da47af](https://github.com/pocket-id/pocket-id/commit/5da47af0290b7ef8f346fd0687b6839ce13f6181) by @stonith404)
- a metadata document client keeps skipping consent after its redirect URIs changed ([05c30ac](https://github.com/pocket-id/pocket-id/commit/05c30acdea1f2c4b1ac738bcfc9dbe740a38c32f) by @stonith404)
- signing in as another account in the sign-in-again dialog keeps the previous account's recent items ([a3346c4](https://github.com/pocket-id/pocket-id/commit/a3346c4a8b6e503e17ae1d06b13c382fde012ce9) by @stonith404)
- the device asking for a sign-in can add its own text to the approval prompt ([1330fb0](https://github.com/pocket-id/pocket-id/commit/1330fb09258a5167313295cc519ffac662ec2048) by @stonith404)
- verification emails carry the name an unverified user chose ([b8ce523](https://github.com/pocket-id/pocket-id/commit/b8ce523c0e2ce1d5e6ba258d7522847657b43f5e) by @stonith404)
- signing out redirects to a logout callback URL the app didn't ask for ([ddea0d0](https://github.com/pocket-id/pocket-id/commit/ddea0d0dafcc2284bd3e7e379dae4ae7753eeed0) by @stonith404)
- apps are not told which session to end when it has expired in Pocket ID ([7a299d4](https://github.com/pocket-id/pocket-id/commit/7a299d451e43573affdb66cd07de56f024ac8767) by @stonith404)
- a second LDAP group with the name of the admin group makes its members admins ([b17db13](https://github.com/pocket-id/pocket-id/commit/b17db13fae1cac911ad0adfad791237d3fa59f62) by @stonith404)
- changing a group's allowed clients needs no write access to clients ([0dec7e2](https://github.com/pocket-id/pocket-id/commit/0dec7e28bb30eb210aa6d98ed8295fb3a6a1234f) by @stonith404)
- certificate checks can be turned off without entering the SMTP or LDAP password again ([9679116](https://github.com/pocket-id/pocket-id/commit/9679116390e848803dc05dfedcf1b5ba5360d964) by @stonith404)
- an email change requested before a user became an admin still applies without admin access ([71af53e](https://github.com/pocket-id/pocket-id/commit/71af53e158c3bc45d8d4be2a03df64159f1ad0bc) by @stonith404)
- signing in fails on Postgres when the client address is not an IP address ([f425b89](https://github.com/pocket-id/pocket-id/commit/f425b899ffef43f26c6767d49c1699b4d4be183f) by @stonith404)
- an LDAP server that stops answering blocks all later syncs ([893b55b](https://github.com/pocket-id/pocket-id/commit/893b55baae067b8822f26fdb0db3a137e2bf600b) by @stonith404)
- an encryption key rotation that failed halfway cannot be finished ([3ba7a45](https://github.com/pocket-id/pocket-id/commit/3ba7a455547b5a60bab0effb497008366f6044c6) by @stonith404)
- a hostname with special characters can pass as a trusted host and skip the address check ([a837d51](https://github.com/pocket-id/pocket-id/commit/a837d51d86da018e8d3c6e34fbab0e8af58f06ba) by @stonith404)
- removing an email skips the checks and the audit log entry of an email change ([ddf8cf9](https://github.com/pocket-id/pocket-id/commit/ddf8cf9aed1956b9bd2e14c785854b637b13a9ec) by @stonith404)
- disabled users get login codes by email that do not work ([6c0302c](https://github.com/pocket-id/pocket-id/commit/6c0302ca9a9d8266f8e10c0e245bc8cf28f18059) by @stonith404)
- uploading a logo for a client that does not exist leaves the file behind ([d67d6fd](https://github.com/pocket-id/pocket-id/commit/d67d6fdd08f6cbbd5a122739a476a99c4791a5fd) by @stonith404)
- adding passkeys at the same time writes the app name to shared configuration ([1a09076](https://github.com/pocket-id/pocket-id/commit/1a0907601bc0c78b74f64d0bf4f7066c426379d3) by @stonith404)
- photo metadata stays in JPEG logos with padding between their segments ([9f2716f](https://github.com/pocket-id/pocket-id/commit/9f2716f0c21138d1d0464154a06e4b630d5973e4) by @stonith404)
- a MaxMind license key with a trailing newline ends up in the logs ([258689f](https://github.com/pocket-id/pocket-id/commit/258689fc7ae0b1fca5abff49fd78caf3eb04ca7e) by @stonith404)
- signing up in a browser without passkey support locks people out ([10a8e0a](https://github.com/pocket-id/pocket-id/commit/10a8e0a0264b17725d0d7fc1e8e117fd9954bd1b) by @stonith404)
- apps with offline access are not told which session to end when it has expired in Pocket ID ([f818a9b](https://github.com/pocket-id/pocket-id/commit/f818a9bf402ba76e50245a650f6cefbab3a7dfb2) by @stonith404)
- a sign-in link of a client with a wildcard callback URL can send requests to Pocket ID with the user's session ([e080faf](https://github.com/pocket-id/pocket-id/commit/e080faf9759bcbfea2ab1ec0bb8a114252652b0f) by @stonith404)
- client logos can be loaded from other services on the host of a self-hosted icon library ([19b1c2b](https://github.com/pocket-id/pocket-id/commit/19b1c2b2a600752591cf8855ddc25ed70045038b) by @stonith404)
- a client blocked for an admin works again when someone without admin access adds the admin back to its group ([ca5369e](https://github.com/pocket-id/pocket-id/commit/ca5369e4d83dbeded89a966c1eb3c8564c8d8cda) by @stonith404)
- apps with a metadata document can't use a callback URL on Pocket ID's own host ([82a231a](https://github.com/pocket-id/pocket-id/commit/82a231a8cbbc7587186cf83ab33d58ae0233088f) by @stonith404)
- users can work out where an admin acted from by sorting their own audit log ([01b739d](https://github.com/pocket-id/pocket-id/commit/01b739d637c46abb6b879042a164da53312c7471) by @stonith404)
- saved SMTP and LDAP passwords can be guessed without admin access ([567cae8](https://github.com/pocket-id/pocket-id/commit/567cae8f8708c1cdbbca438e4822a68c2a63bee9) by @stonith404)
- login codes created with another spelling of the user ID survive signing the user out everywhere ([4c8d6f5](https://github.com/pocket-id/pocket-id/commit/4c8d6f57be1196c93638cd123558949f599be394) by @stonith404)
- a user can make the export fail with a date before year 1 ([dae3cf2](https://github.com/pocket-id/pocket-id/commit/dae3cf21332f2b4520bcf5c464b1ac1e2e8dbf53) by @stonith404)
- a stolen token of a device-bound session keeps the session from ending when unused ([a58415e](https://github.com/pocket-id/pocket-id/commit/a58415e3c55e5b51040012b0513d73267879d5bc) by @stonith404)
- a login code still works after the user turned login codes by email off for themselves ([c9e7057](https://github.com/pocket-id/pocket-id/commit/c9e7057065344a31c5a788ee8cdd32519708bb4a) by @stonith404)
- signing out a device doesn't stop a device login it approved shortly before ([0d83826](https://github.com/pocket-id/pocket-id/commit/0d8382621c425732bc01f721c5d02c8bf903d252) by @stonith404)
- a sign-in cut off by the client can suppress the new sign-in email of the next one ([85488f4](https://github.com/pocket-id/pocket-id/commit/85488f4e4cc84438f6c181ef94d6694a5666e31d) by @stonith404)
- an API key that can only revoke sessions can revoke the tokens of a client ([392d985](https://github.com/pocket-id/pocket-id/commit/392d985a71e4ab6a7ea48656be4e6cd0659d0efc) by @stonith404)
- a user can fill up the session storage by padding device keys ([59e8a6e](https://github.com/pocket-id/pocket-id/commit/59e8a6e1b3c9abcc2865fd56e05b0026ddcf5698) by @stonith404)
- visitors can sign up with an email address of any length ([b47a2a5](https://github.com/pocket-id/pocket-id/commit/b47a2a59d0fd16566b9d96da95c0e7ff03888b81) by @stonith404)
- sign-up links can be sent to an email address of any length ([7ae8ca7](https://github.com/pocket-id/pocket-id/commit/7ae8ca7c5b06b20a32857e0507229b6b2e0f9727) by @stonith404)
- a claim mapping preview with many scopes can keep the server busy ([2b2d2c1](https://github.com/pocket-id/pocket-id/commit/2b2d2c18b4b46bec81fe8baead9b3dcbe3be34a0) by @stonith404)
- reading users is enough to see the settings of a client through its preview ([591cbe6](https://github.com/pocket-id/pocket-id/commit/591cbe6763b431bebe5f1be1f97439f7f849d1ff) by @stonith404)
- signing in again and again floods an unconfirmed email address with notifications ([89ee99e](https://github.com/pocket-id/pocket-id/commit/89ee99e70017f3fee51609bb3ac456915d61f513) by @stonith404)
- API key expiry warnings can flood an unconfirmed email address ([07a4d8b](https://github.com/pocket-id/pocket-id/commit/07a4d8b7270f4e22e929d32dc9f3e083f50f95a8) by @stonith404)
- a user who keeps changing their account can hold off the SCIM sync ([ab1cdd1](https://github.com/pocket-id/pocket-id/commit/ab1cdd18e57dd47df71c3e88f23ee58cb505f697) by @stonith404)
- a client can have a hidden second SCIM provider that keeps receiving the directory ([c9407d7](https://github.com/pocket-id/pocket-id/commit/c9407d7866fbeb9d51fe4e50f18f8fdcda3e5edd) by @stonith404)
- wrong client secrets can keep clients with an old secret from getting tokens ([9fce829](https://github.com/pocket-id/pocket-id/commit/9fce829319b3c2e22a35171e5071bcb7aa374bb3) by @stonith404)
- a device approval held open while the user is signed out still grants access ([0a92c9e](https://github.com/pocket-id/pocket-id/commit/0a92c9e834d6c307b38b67e99d53627e91552aa7) by @stonith404)
- a link to someone else's sign-in request can sign a user out ([368a96f](https://github.com/pocket-id/pocket-id/commit/368a96fa9b9c5716ea92d82b9c96f049fdaf102d) by @stonith404)
- interrupted uploads of application images leave files that are never deleted ([d985b3b](https://github.com/pocket-id/pocket-id/commit/d985b3bb8366e04f5f15f1c0ff848c0dd16c2977) by @stonith404)
- the logo URL of a client can show other files of a host that only the server can reach ([d42a2d8](https://github.com/pocket-id/pocket-id/commit/d42a2d80c77263a06c31ea9df55a4b01215eeb2f) by @stonith404)
- photos with a wrong file extension keep their location in public images ([dc0bff8](https://github.com/pocket-id/pocket-id/commit/dc0bff804b8716a6e25dd6131a04c695e89b03ff) by @stonith404)
- photos that aren't perfectly formed keep their location in public images ([2e7d167](https://github.com/pocket-id/pocket-id/commit/2e7d167022050448664b7e9eef30492b4cd95880) by @stonith404)
- photos keep author, captions, previews and videos in public images ([94f14ed](https://github.com/pocket-id/pocket-id/commit/94f14ed6172a1336364728b0d05141a7ff9534a8) by @stonith404)
- sessions of a user the LDAP sync deleted come back when a user is created with the same ID ([7c18757](https://github.com/pocket-id/pocket-id/commit/7c18757321805dbde787d47cda43f34d547b74d0) by @stonith404)
- anyone can add any number of clients through metadata documents ([7e55b4f](https://github.com/pocket-id/pocket-id/commit/7e55b4f28829cbba83166f956256339e0879cc80) by @stonith404)
- HEIC images can be uploaded although most browsers don't show them ([c741f69](https://github.com/pocket-id/pocket-id/commit/c741f69e57bb9e31e0f93f248073e036c9447f7d) by @stonith404)
- keep the write-ahead log small while old audit logs are deleted ([bb7be40](https://github.com/pocket-id/pocket-id/commit/bb7be404f96e9ea155c2d4edea2a615b667c05c8) by @stonith404)
- wait for a crashed instance to expire instead of exiting on start ([0b84c8c](https://github.com/pocket-id/pocket-id/commit/0b84c8cbac3b247cf316bf426c75bc265a7310b6) by @stonith404)
- keep the keyboard focus in the sidebar after opening a page ([000f7fd](https://github.com/pocket-id/pocket-id/commit/000f7fd57ec69ddeb33b83e322377d3d31e3a659) by @stonith404)
- open clients that have duplicate callback URLs ([62523de](https://github.com/pocket-id/pocket-id/commit/62523de012128ff6cd5f2a5b72670deaca284559) by @stonith404)
- reject LDAP profile pictures that are one byte too large ([0534320](https://github.com/pocket-id/pocket-id/commit/053432091ef2543498ef3bdcfabf30c7af014dc1) by @stonith404)
- refuse duplicate callback URLs ([a048fec](https://github.com/pocket-id/pocket-id/commit/a048fec124258fd26d45bcf4aecbdfe9d869d968) by @stonith404)
- the continue link breaks a sign-in while the client is still loading ([8300569](https://github.com/pocket-id/pocket-id/commit/8300569a37ade5af7eefa4f606a97a7eb17a17e8) by @stonith404)
- broken row lines and truncated names in tables on phones ([46781a3](https://github.com/pocket-id/pocket-id/commit/46781a33755f856ea1a6d994a7b5db97036bac02) by @stonith404)
- people who may not use a client can't switch to another account ([8bbd128](https://github.com/pocket-id/pocket-id/commit/8bbd128ddaade4d9b150c3a644d1389bff25ff17) by @stonith404)
- requests opened before an admin is removed still run with their old access ([191ac75](https://github.com/pocket-id/pocket-id/commit/191ac75310b2030d8cefa31b6713d32ccded75e9) by @stonith404)
- add a guard to prevent double clickjacking ([8802f76](https://github.com/pocket-id/pocket-id/commit/8802f76ea5918db7ce256ad61a74db40b1925d9e) by @stonith404)

### Performance Improvements

- keep SQLite connections open between requests ([49fa93b](https://github.com/pocket-id/pocket-id/commit/49fa93b4a3b5975d10cb00fc5d16af412cd07240) by @stonith404)
- don't wait for the SQLite write lock to read claims ([0a7b0ee](https://github.com/pocket-id/pocket-id/commit/0a7b0eea7e332263506e0af69a1057163f9d94ef) by @stonith404)
- don't load groups and custom claims to authenticate a session ([1b38ffd](https://github.com/pocket-id/pocket-id/commit/1b38ffd52c7ca2b8ce2dce3dea83e1d98e3cc8c4) by @stonith404)
- add missing database indexes and drop redundant ones ([7c89e2e](https://github.com/pocket-id/pocket-id/commit/7c89e2e61458d2b0f533fa1a546ed515bcc3ce54) by @stonith404)
- don't read the whole audit log to list its users and clients ([4a2163a](https://github.com/pocket-id/pocket-id/commit/4a2163aa80b16bf29ba3d63e2fc7782327698cb0) by @stonith404)
- skip users and groups that didn't change in the LDAP sync ([1e671b4](https://github.com/pocket-id/pocket-id/commit/1e671b40e30abb5672e0bbd05a2f4fc5d7da48f4) by @stonith404)
- don't request LDAP profile pictures the sync ignores ([78dd604](https://github.com/pocket-id/pocket-id/commit/78dd604cef69e5b3a03dc936c0235b885daaa584) by @stonith404)
- find SCIM users and members without searching the whole list ([fb9ab96](https://github.com/pocket-id/pocket-id/commit/fb9ab96653799c1dcf313daac7c6e60f7a786751) by @stonith404)
- don't load the allowed groups to serve a client logo ([b254c19](https://github.com/pocket-id/pocket-id/commit/b254c19bfb41be2c475278161ff5173ae46ea482) by @stonith404)
- convert only the used column name of a list request ([58dba59](https://github.com/pocket-id/pocket-id/commit/58dba59617e753f371d101eacd621d784b29811f) by @stonith404)
- import database rows in batches ([ddac1b3](https://github.com/pocket-id/pocket-id/commit/ddac1b3d06ec4db9773a04b93ac0704069f09c46) by @stonith404)
- export the database without holding it in memory ([180ff8e](https://github.com/pocket-id/pocket-id/commit/180ff8e070eb99751235b6934c79381781bff2b4) by @stonith404)
- load the custom claims of a user and their groups with one query ([f665762](https://github.com/pocket-id/pocket-id/commit/f665762899fc86742aa0f1968ae98e4fde2e50f1) by @stonith404)
- store OAuth sessions without an extra transaction and JSON parsing ([c634931](https://github.com/pocket-id/pocket-id/commit/c634931f5e4d5fb81ae1a7017a836084a74a9ed7) by @stonith404)
- register only the called tool for an MCP tool call ([c7b3a40](https://github.com/pocket-id/pocket-id/commit/c7b3a407dd96524316068e177f573299a545bcf9) by @stonith404)
- reduce the size of the binary ([18ff17f](https://github.com/pocket-id/pocket-id/commit/18ff17f11ab356f5eb10d68314cbc97479d25f07) by @stonith404)
- delete old audit logs in batches ([d4e4089](https://github.com/pocket-id/pocket-id/commit/d4e408967eab7309c1a2095a6de8676094d16b43) by @stonith404)
- record the last use of an API key at most every five minutes ([f15c61f](https://github.com/pocket-id/pocket-id/commit/f15c61f99cfa4b42e039778ee3e831dc22ad921d) by @stonith404)
- skip the SCIM sync when an LDAP sync changed nothing ([ffa2316](https://github.com/pocket-id/pocket-id/commit/ffa2316d80918247f285d331214cae442a59288c) by @stonith404)
- skip LDAP profile pictures that did not change ([d93301f](https://github.com/pocket-id/pocket-id/commit/d93301f0ca774c45789744573ede2e43c28e5a6c) by @stonith404)
- remove the AWS config loader from the binary ([fab3233](https://github.com/pocket-id/pocket-id/commit/fab323350778f82e42d6796930e3b1b1b52f0fd3) by @stonith404)
- import the database without holding it in memory ([a9c1395](https://github.com/pocket-id/pocket-id/commit/a9c139596c9bace40c81928c8a7c6e887f0db895) by @stonith404)
- leave the token claims out of the stored OAuth sessions ([111d4ac](https://github.com/pocket-id/pocket-id/commit/111d4ac3f192c79fb05f2c6cc4144fd26663867b) by @stonith404)
- embed only the compressed frontend files in the binary ([810083b](https://github.com/pocket-id/pocket-id/commit/810083b12f6febac3f6c38e78e876381ab01a873) by @stonith404)
- render the options of a long table filter while scrolling ([035d91f](https://github.com/pocket-id/pocket-id/commit/035d91ff2088bf37d4999a119ff4ba2a31b40c15) by @stonith404)
- load client logos only when they are about to be seen ([8524130](https://github.com/pocket-id/pocket-id/commit/85241302de7d82658b390eb0bab26cb3e3ddfc99) by @stonith404)
- leave used sign-in sessions to the cleanup job ([a95bffa](https://github.com/pocket-id/pocket-id/commit/a95bffaca9c8e8ee02ad8034474c8edeb4b112ce) by @stonith404)
- load each client once per sign-in request ([91f7f03](https://github.com/pocket-id/pocket-id/commit/91f7f03e14666876039fab81832c5058240524fe) by @stonith404)
- keep the settings data while moving between settings pages ([a4e0579](https://github.com/pocket-id/pocket-id/commit/a4e05796bd418b57b407c40885c29b959e6a3ff6) by @stonith404)
- load the members of a group in pages ([f4b043c](https://github.com/pocket-id/pocket-id/commit/f4b043ca4e4110d9e3ca46c0a3ab77a73b8b4c45) by @stonith404)

### Other

- add a sandbox command to see and test changes without Docker ([63ec8d3](https://github.com/pocket-id/pocket-id/commit/63ec8d34d9809a0d5f6defe757648cb803c429f9) by @stonith404)
- run the official OpenID conformance suite unattended ([49923e1](https://github.com/pocket-id/pocket-id/commit/49923e1b95010def8be8b01b0492dd2e01a8b868) by @stonith404)
- build token claims from the granted scopes for every grant ([ce65237](https://github.com/pocket-id/pocket-id/commit/ce65237c4406187d10a387b2c281f9c1b1ee7be0) by @stonith404)
- Bump the "dependencies" group with 2 updates across multiple ecosystems ([\#2067](https://github.com/pocket-id/pocket-id/pull/2067) by @dependabot\[bot\])
- detect the type of downloaded images with the mimetype library ([8e6b67e](https://github.com/pocket-id/pocket-id/commit/8e6b67e9e0f0de30a06fe510f8678553cb226293) by @stonith404)
- move the image size error to the image package ([6125866](https://github.com/pocket-id/pocket-id/commit/6125866052a7643b0850bd06371278a2f4902677) by @stonith404)
- keep the conformance runner from interrupting the browser's requests ([9beec54](https://github.com/pocket-id/pocket-id/commit/9beec54515d723dba7ff359871f0bb259614e6d2) by @stonith404)
- keep the conformance runner from restarting Pocket ID ([8dd5f3e](https://github.com/pocket-id/pocket-id/commit/8dd5f3e51e82143de1c274a7ba0fa507b5f1be77) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v3.4.0...v3.5.0
## v3.4.0

### Features

- add optional coordinator to the Helm chart to run more than 4 replicas ([\#2035](https://github.com/pocket-id/pocket-id/pull/2035) by @stonith404)

### Bug Fixes

- replicas starting together on an empty Postgres database can fail to create the built-in API ([1622513](https://github.com/pocket-id/pocket-id/commit/162251382a5083540387e690eaddc76d9209d494) by @stonith404)
- wait for Postgres at startup instead of exiting while it's unreachable ([6854c65](https://github.com/pocket-id/pocket-id/commit/6854c656a0e58fe6da0afa0623ced861a3e934ef) by @stonith404)
- external network filter in the audit log shows no entries ([26575d3](https://github.com/pocket-id/pocket-id/commit/26575d36b548aa3e4fc32199da74a17790d59979) by @stonith404)
- merge patches with many members can block the database ([ee28dc7](https://github.com/pocket-id/pocket-id/commit/ee28dc7e01d5ad2fc89d7ffd860629c657b7785c) by @stonith404)
- group custom claims with many values can block the database ([2cd43f6](https://github.com/pocket-id/pocket-id/commit/2cd43f6c9403f75de7e2e6d2a99999406fe6c5ee) by @stonith404)
- callback URLs without a path match every path of the host ([5583745](https://github.com/pocket-id/pocket-id/commit/558374508d012335e6fbbdc570245f1e746046c2) by @stonith404)
- limit the length of API key descriptions and the number of keys per user ([ae8889d](https://github.com/pocket-id/pocket-id/commit/ae8889d39d5f6b5f0df42df3e1c07db35605b551) by @stonith404)
- limit the length of validated lists in request bodies ([0933291](https://github.com/pocket-id/pocket-id/commit/0933291df73133b243d921fc7ec1b06abe585e28) by @stonith404)
- a panic in an MCP tool ends the whole process ([d8c237d](https://github.com/pocket-id/pocket-id/commit/d8c237d02e37f8ea4b30772deec3b2b78010983c) by @stonith404)
- reject JSON-RPC batches on the MCP endpoint ([fba0c2c](https://github.com/pocket-id/pocket-id/commit/fba0c2c5572b6556eb2f925038056cd1aac231a6) by @stonith404)
- appearance settings can inject CSS into every page ([7ae58dc](https://github.com/pocket-id/pocket-id/commit/7ae58dc83ce250d5031b4d15c0eb0bacabefc1b9) by @stonith404)
- metadata document clients can skip the consent for Pocket ID's own API ([0b2cd56](https://github.com/pocket-id/pocket-id/commit/0b2cd563db16628da52516e7c5bb44d3f0278701) by @stonith404)
- a telemetry payload of many empty batches grows to a multiple of its size ([60f67a4](https://github.com/pocket-id/pocket-id/commit/60f67a4b767ffcea766a3cf3141374aa26b3f341) by @stonith404)
- a user can register passkeys without a limit on the CPU time it takes ([d6e6a15](https://github.com/pocket-id/pocket-id/commit/d6e6a150526fdee5a908833303298ee54f4d2c65) by @stonith404)
- connections that withhold their body or stay idle are never closed ([4c18032](https://github.com/pocket-id/pocket-id/commit/4c1803227b25f8d53911bee342b00837e341f8df) by @stonith404)
- a user can store an unlimited number of passkeys ([210e766](https://github.com/pocket-id/pocket-id/commit/210e7668340127ca4e5cfbe3b2ef1ad6fb80e580) by @stonith404)
- anyone can store large pushed authorization requests ([217b484](https://github.com/pocket-id/pocket-id/commit/217b484b68a822694cf4bb400b392ea6e7f47d25) by @stonith404)
- anyone can store large device authorization requests ([46b6af4](https://github.com/pocket-id/pocket-id/commit/46b6af435c32f1ab7ed33a940d90e2ea897ff60b) by @stonith404)
- requests with a wrong secret for a client from v1 or v2 can use all CPU cores ([20b7a4b](https://github.com/pocket-id/pocket-id/commit/20b7a4b7909f991122db88b4ec8d122406d45066) by @stonith404)
- a SCIM provider that fails every deletion can use up the memory ([087a597](https://github.com/pocket-id/pocket-id/commit/087a5974384919b3f5c637e51e4a4fe9aff014c3) by @stonith404)
- an LDAP group member outside the user filter passes its membership to a user of the same name ([c45ec9e](https://github.com/pocket-id/pocket-id/commit/c45ec9eb82b3c252cfc5743ad560539d2641beaa) by @stonith404)
- a SCIM provider can use up the memory with its responses to created users ([089fe3e](https://github.com/pocket-id/pocket-id/commit/089fe3e2d9bd0bbb25f45454e333394287fa3bbb) by @stonith404)
- a SCIM listing with millions of empty items takes a multiple of its size in memory ([b73b5b3](https://github.com/pocket-id/pocket-id/commit/b73b5b3d4a1ab733afb0dc203f588fad5d42d76d) by @stonith404)
- signing out loads every stored token of the session's grants into memory ([3ed6fb1](https://github.com/pocket-id/pocket-id/commit/3ed6fb1e18e7b2b195a4bb8a880ecef342fac977) by @stonith404)
- a failed import lets the first visitor set up an admin account ([299b0a7](https://github.com/pocket-id/pocket-id/commit/299b0a7d0e929dea5bea3130f4c117acdbba56cb) by @stonith404)
- a NUL byte in one LDAP user's name stops the sync for everyone on Postgres ([75d2e9c](https://github.com/pocket-id/pocket-id/commit/75d2e9c5088e86877c520f4f7222ff89f988f990) by @stonith404)
- only trust proxies in private IP ranges by default in the Helm chart ([92e3383](https://github.com/pocket-id/pocket-id/commit/92e338335369c62435cb6dfea7ad130a92c1e2d5) by @stonith404)
- signed-in users behind the same IP share rate limits ([057a3bb](https://github.com/pocket-id/pocket-id/commit/057a3bb45010d43d8c832c319fc1e00013fab01e) by @stonith404)
- a stalled request can change a client after it gained access to Pocket ID's own API ([3680377](https://github.com/pocket-id/pocket-id/commit/368037772bc2660bfefd03a5ff4b58fdc043edb8) by @stonith404)
- an upload can block the profile picture upload ([f0a976f](https://github.com/pocket-id/pocket-id/commit/f0a976f80504f7540203f023f4ccb694acbd2391) by @stonith404)
- only let login codes from an admin or the CLI add a passkey to an admin's account ([493a288](https://github.com/pocket-id/pocket-id/commit/493a288d9729a3cb0052665707fad5b3aa21ccb1) by @stonith404)
- explain that write access to users can be enough to sign in as them ([cf9b837](https://github.com/pocket-id/pocket-id/commit/cf9b837a5d64f165d2cd804a1c870a6a864dfcd2) by @stonith404)
- a sign-in approved on another device is reported as a login code ([e67238a](https://github.com/pocket-id/pocket-id/commit/e67238a92e2b71d2a2dce00036f5faadce463183) by @stonith404)
- startup doesn't wait for Postgres behind PgBouncer ([02e323f](https://github.com/pocket-id/pocket-id/commit/02e323f326dca6a0a1338f6239571f792e2442e5) by @stonith404)
- login codes are sent to email addresses nobody has confirmed ([90b9e76](https://github.com/pocket-id/pocket-id/commit/90b9e7666248b95b692a06eb979bd11666f28273) by @stonith404)
- only the first federated credential of an issuer is used ([f1d639a](https://github.com/pocket-id/pocket-id/commit/f1d639ad39999c2b6ac013c6d8c17b4e0fa19a16) by @stonith404)

### Other

- bump go to v1.27.5 ([99dd9a2](https://github.com/pocket-id/pocket-id/commit/99dd9a2c76289690462c38959a5a172ff70bcb6f) by @stonith404)
- update francis to v0.4.2 ([\#2037](https://github.com/pocket-id/pocket-id/pull/2037) by @ItalyPaleAle)
- retry pushing the Helm chart ([6fd3016](https://github.com/pocket-id/pocket-id/commit/6fd30167e615365a6765e93ed2bac37778667148) by @stonith404)
- disallow NULL in columns the app always sets ([6a65c92](https://github.com/pocket-id/pocket-id/commit/6a65c92c0056a022d181963f749f033b7275c98e) by @stonith404)
- let fosite ignore authorize parameters that were not pushed ([1ad7ba6](https://github.com/pocket-id/pocket-id/commit/1ad7ba6d05ef51e18082a9b62d4507f714b8b85f) by @stonith404)
- check the size of stored authorization requests only once ([90dfdd6](https://github.com/pocket-id/pocket-id/commit/90dfdd6d9189145bbb70f8aab4affaacebafd639) by @stonith404)
- remove dead code ([457c6c0](https://github.com/pocket-id/pocket-id/commit/457c6c018ad69b67235e0b6fa73ff534addf7e12) by @stonith404)
- update fosite to v2 ([b10a2dc](https://github.com/pocket-id/pocket-id/commit/b10a2dc303d4f1991b22f624ef36dadd7713bd03) by @stonith404)
- update dependencies ([1d218ba](https://github.com/pocket-id/pocket-id/commit/1d218ba3728ec51b8fb5ba11332300e23930e114) by @stonith404)
- update major dependencies ([8c3c0a6](https://github.com/pocket-id/pocket-id/commit/8c3c0a6e496fa1080716f2f6a3c535cad9df551d) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v3.3.0...v3.4.0
## v3.3.0

### Features

- log more details about sent emails ([afa0f63](https://github.com/pocket-id/pocket-id/commit/afa0f63f8cfb56f184e46aae21fb63e0462f43eb) by @stonith404)
- tell admins that login codes are off for admins when they ask for one ([c2e0edb](https://github.com/pocket-id/pocket-id/commit/c2e0edb57b0b246f2a1d6e0fb23c462cc46fc184) by @stonith404)
- widen the feature selection sheet when the photo has room ([4bd6e8e](https://github.com/pocket-id/pocket-id/commit/4bd6e8e1d3bb2f39eef9674b13451dce0680b87d) by @stonith404)
- allow changing the resource URI of an API ([f35f7c7](https://github.com/pocket-id/pocket-id/commit/f35f7c79647bb58c9ce80dd2ca3cd0fde9794866) by @stonith404)
- prefix generated tokens, API keys and client secrets with pid ([5f37aa1](https://github.com/pocket-id/pocket-id/commit/5f37aa1e4151a6382b595dc45f3e5fe3e519d49a) by @stonith404)
- show the device sign-in QR code on phones ([cebcc8f](https://github.com/pocket-id/pocket-id/commit/cebcc8fca9f4a98d990065a77ec932c2833eb4ef) by @stonith404)

### Bug Fixes

- run the upgrade tool from /tmp first and fall back to the cache folder ([31c2e7b](https://github.com/pocket-id/pocket-id/commit/31c2e7b2fcbb74d4de867a8c9fab1f53026a78bd) by @stonith404)
- cap the size of a passkey registration response ([f25db37](https://github.com/pocket-id/pocket-id/commit/f25db373ac155cd9605b9c6b32f208c32551f154) by @stonith404)
- require admin access to change CIMD clients that may use Pocket ID's API ([bbdee9a](https://github.com/pocket-id/pocket-id/commit/bbdee9aa1eca57e3a8b316c9d5807acf1d197ac2) by @stonith404)
- reject oversized RSA device keys in session binding proofs ([f8c61d2](https://github.com/pocket-id/pocket-id/commit/f8c61d27a90bd41c22802ee4c4686b69c7518f6f) by @stonith404)
- reject session identifiers whose user ID isn't a UUID before activating an actor ([a1fa75a](https://github.com/pocket-id/pocket-id/commit/a1fa75a9db27f3610f90854e70063414ce888caa) by @stonith404)
- limit and clean up the rows anonymous authorization and passkey requests store ([f05337f](https://github.com/pocket-id/pocket-id/commit/f05337f00bcdd22e71a32fe0b4b53bb3dafc091f) by @stonith404)
- bound the memory SCIM listings and write responses can take ([3f871f3](https://github.com/pocket-id/pocket-id/commit/3f871f30eed28ac51e56641b862264bb79ace2df) by @stonith404)
- stop a running SCIM sync from stalling the changes that schedule the next one ([10d1c56](https://github.com/pocket-id/pocket-id/commit/10d1c564a342a7b91ad82f6e275ce0cc1a3a9e48) by @stonith404)
- keep client IDs and API resources from naming the same audience ([94cde8a](https://github.com/pocket-id/pocket-id/commit/94cde8a74f54181cba40aad6d8db7f8978b46d48) by @stonith404)
- require admin access to turn on login codes for admins ([9027ef1](https://github.com/pocket-id/pocket-id/commit/9027ef19b6073068ee4a96493d3c572b409b7327) by @stonith404)
- require the SCIM token again when certificate checks are turned off ([41e4e8f](https://github.com/pocket-id/pocket-id/commit/41e4e8f5956916207d1ffdaa6556a0e2331f6c41) by @stonith404)
- require users:read and groups:read to choose a SCIM endpoint or start a sync ([0d63c4d](https://github.com/pocket-id/pocket-id/commit/0d63c4d33cc208afafbdbfa2900feeea5a977cb6) by @stonith404)
- keep a Cloudflare city header the audit log can't store from dropping the entry ([55b7596](https://github.com/pocket-id/pocket-id/commit/55b75963e5d1362ed2089bdea7e6ac858ae6aba2) by @stonith404)
- hide internal details of logo errors from the create_client tool ([dd23288](https://github.com/pocket-id/pocket-id/commit/dd232887aaddecb897894cb23cd421dba4979fa6) by @stonith404)
- cap the length of a search_docs query ([9cc8049](https://github.com/pocket-id/pocket-id/commit/9cc8049b9a519f60c1b7684d3e43c9d92a1aed2c) by @stonith404)
- compare a sign-in only with the user's recent browsers ([dec4f08](https://github.com/pocket-id/pocket-id/commit/dec4f08462eed6581cb160666a838c76c830dde3) by @stonith404)
- match CIMD redirect URIs exactly instead of as callback URL patterns ([7ea4559](https://github.com/pocket-id/pocket-id/commit/7ea455985e6695ce691abe7adecf3f32e7f563b1) by @stonith404)
- stop login codes from sessions without sudo mode from signing in as a later-promoted admin ([442c6bf](https://github.com/pocket-id/pocket-id/commit/442c6bfe1bbd304f9b1374b3a13da285c1c5e77a) by @stonith404)
- never follow redirects from a SCIM provider ([8f8451e](https://github.com/pocket-id/pocket-id/commit/8f8451ef4877f6bab0ca7725bf354a5b71d15680) by @stonith404)
- never let a wildcard outbound host match an IPv6 literal ([b8f5e79](https://github.com/pocket-id/pocket-id/commit/b8f5e7992fd3f071658cef7500f1703eb54f8f34) by @stonith404)
- let admins preview appearance options while the configuration is read-only ([8402b75](https://github.com/pocket-id/pocket-id/commit/8402b7589b7c35b5cf1ae5c036c3b26497d9f821) by @stonith404)
- end a user's sessions and grants when they are disabled ([1d43091](https://github.com/pocket-id/pocket-id/commit/1d43091dfc8dec6f79b92aa1c8ab504b0cdfb92f) by @stonith404)
- cap the redirect path of login code emails ([1c37d6f](https://github.com/pocket-id/pocket-id/commit/1c37d6f78848a3f876ce4591a281e9f9c9dd5c8f) by @stonith404)
- rate-limit guessing a device flow's user code ([ec62def](https://github.com/pocket-id/pocket-id/commit/ec62def018f6e5c71bef9f5f961533ade03e0a9d) by @stonith404)
- accept only supported locales on sign-up and user updates ([1256c25](https://github.com/pocket-id/pocket-id/commit/1256c25f84b0370c990ae6c95b51942f2d2cc74d) by @stonith404)
- stop image metadata stripping from looping on huge chunk lengths on 32-bit builds ([aa7ea78](https://github.com/pocket-id/pocket-id/commit/aa7ea78305d330ba962cc0eb957d769a4502c271) by @stonith404)
- consume the WebAuthn challenge even when login or reauthentication fails ([b48fcfb](https://github.com/pocket-id/pocket-id/commit/b48fcfbbd48c49498449254fae6e6c442b1a916f) by @stonith404)
- raise the WebAuthn ceremony timeout to 5 minutes ([0c255df](https://github.com/pocket-id/pocket-id/commit/0c255df38774a4783e7d58926908454fb251615c) by @stonith404)
- allow direct connections when PROXY_PROTOCOL is set ([d99c2be](https://github.com/pocket-id/pocket-id/commit/d99c2bee69406f8f3d8ac08ac71e48a38b66cedd) by @stonith404)
- draw the backdrop layout's scrollbar in the gap beside the content card ([f812662](https://github.com/pocket-id/pocket-id/commit/f812662e9f97d23747cf540871efbc0b122b8fef) by @stonith404)

### Other

- stop the actor host cleanup from hanging after an early host failure ([032e5df](https://github.com/pocket-id/pocket-id/commit/032e5df81846afd48e29849c535ce90f85728a5d) by @stonith404)
- rename the dependabot group to reset its server-side state ([4a1a676](https://github.com/pocket-id/pocket-id/commit/4a1a676d508e0973129bec88a1cbf0fc242c0137) by @stonith404)
- expect the pid_ak\_ prefix on created API keys ([0338dd3](https://github.com/pocket-id/pocket-id/commit/0338dd388b1f81bbbf6fe67f55482c1f9c55a6f5) by @stonith404)
- Bump the "dependencies" group with 4 updates across multiple ecosystems ([\#2031](https://github.com/pocket-id/pocket-id/pull/2031) by @dependabot\[bot\])

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v3.2.0...v3.3.0
## v3.2.0

### Features

- end the session after a sign-in without staying signed in ([7f4243e](https://github.com/pocket-id/pocket-id/commit/7f4243ea6a1bda181994afc51878f0112418332c) by @stonith404)
- add a switch to sync SCIM users without groups ([439dd9d](https://github.com/pocket-id/pocket-id/commit/439dd9dcd9b8eb866c2a383b150dc8d192f9da23) by @stonith404)
- show up to 12 apps as tiles on My apps ([8635a64](https://github.com/pocket-id/pocket-id/commit/8635a64ca8f9599661c83f8d08283b0736aa3988) by @stonith404)

### Bug Fixes

- show the update banner only for a newer release ([1021118](https://github.com/pocket-id/pocket-id/commit/10211186e9b22e9a1ef112e3f2bc43371ce48b20) by @stonith404)
- send SCIM emails with the work type ([011d983](https://github.com/pocket-id/pocket-id/commit/011d983b5ba105c4ac0ea3624760c9c82a8ad93d) by @stonith404)
- reject API access a client can't hold instead of dropping it ([7126aef](https://github.com/pocket-id/pocket-id/commit/7126aef69e6d4c75c05af5e10feaa5b583d5ad3f) by @stonith404)
- passkey registration fails in Firefox on Windows ([aa7a8ad](https://github.com/pocket-id/pocket-id/commit/aa7a8adf8b743de642030686a15563489639aca3) by @stonith404)
- hide the passkey warning from users who get login codes by email ([fc4337d](https://github.com/pocket-id/pocket-id/commit/fc4337d4fd98d4567fb848a7fea223244ab76bae) by @stonith404)

### Other

- keep translations of changed source strings in Crowdin ([43b08a6](https://github.com/pocket-id/pocket-id/commit/43b08a694b3ae1a1194b1afc34eedad1203c4566) by @stonith404)
- start the Crowdin translation sync job after uploading sources ([18c3e43](https://github.com/pocket-id/pocket-id/commit/18c3e4374e94068aa4c5d19a6037823e68ea3f44) by @stonith404)
- log successful email sends at debug level ([20e15ec](https://github.com/pocket-id/pocket-id/commit/20e15ecce6d205e7afe3d0f311809ddc2459799c) by @stonith404)
- add Slovenian language files ([f35a1fb](https://github.com/pocket-id/pocket-id/commit/f35a1fb8a07b376d61d15e512c4adba2a870ce67) by @stonith404)
- add Croatian language files ([6b6dcb9](https://github.com/pocket-id/pocket-id/commit/6b6dcb91417aaff8f47f74ef9f5a254c698aa1eb) by @stonith404)
- reset the SCIM test server between e2e tests ([bdd6fa1](https://github.com/pocket-id/pocket-id/commit/bdd6fa1567de686f7d962609d20e1416c71661dd) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v3.1.0...v3.2.0
## v3.1.0

### Features

- let people dismiss the backup passkey reminder and environment notices ([96497d2](https://github.com/pocket-id/pocket-id/commit/96497d20472480043f99ae945414a0362cab35ee) by @stonith404)
- fold several banners into one line that opens into the list ([77378d3](https://github.com/pocket-id/pocket-id/commit/77378d314ad93f4d4eace1230dbd5fcfe93c7f4c) by @stonith404)
- set application images from a URL ([06e9693](https://github.com/pocket-id/pocket-id/commit/06e96937a0f5fb3910d0e175fc8dbe3092825963) by @stonith404)
- make the pinned apps and launch URL hints on My apps dismissible ([c2e871e](https://github.com/pocket-id/pocket-id/commit/c2e871efa7e3d3c885162fd41e7b7f5a50e9fc67) by @stonith404)
- add a client_groups scope and claim source for the groups a client allows ([69a3775](https://github.com/pocket-id/pocket-id/commit/69a37756a4886fedc7f349bf5aa3950aaae5a601) by @stonith404)
- set application images and the title font from files with environment variables ([e871973](https://github.com/pocket-id/pocket-id/commit/e871973cc82888d5181b6b66ec7353e3e57670d0) by @stonith404)
- add passkey-endpoints JSON ([\#1950](https://github.com/pocket-id/pocket-id/pull/1950) by @michaelbeaumont)

### Bug Fixes

- explain that an unpacked upgrade tool must be the original .gz file ([5f5beca](https://github.com/pocket-id/pocket-id/commit/5f5becaa5b4ce6e3c5af5724fa5ace0d9728109a) by @stonith404)
- scale small tile corners with the corner radius setting ([bf2237d](https://github.com/pocket-id/pocket-id/commit/bf2237df525990c8d2a43da03721cbcd22aba38e) by @stonith404)
- give upgrade tool errors a hint that matches the failure ([9ed63af](https://github.com/pocket-id/pocket-id/commit/9ed63af60dbd0fa645aa3c0cf88f4a9ddc94e3df) by @stonith404)
- show clients that only have a dark logo on My apps ([3885cd8](https://github.com/pocket-id/pocket-id/commit/3885cd8180ec50ab9c0658f997bf1491e31301f3) by @stonith404)
- fall back to display name or username in the My apps greeting ([\#1986](https://github.com/pocket-id/pocket-id/pull/1986) by @n624-dev)
- remove trailing ellipses from button and action labels ([\#1995](https://github.com/pocket-id/pocket-id/pull/1995) by @kmendell)
- passkey registration fails in Firefox on macOS ([7bd9810](https://github.com/pocket-id/pocket-id/commit/7bd98107f29547ed8ce1b05ee6a17f5b8658f6f1) by @stonith404)
- focus the primary action on every sign-in step ([5aa9a9d](https://github.com/pocket-id/pocket-id/commit/5aa9a9de50e0dd505f0cf14365d769f78fc70563) by @stonith404)
- accept punycode and internationalized email addresses ([7940224](https://github.com/pocket-id/pocket-id/commit/79402249c6963c76ca557993179355eca66128c1) by @stonith404)
- show Active in the users table status column for active users ([b490610](https://github.com/pocket-id/pocket-id/commit/b490610d27d1519ff33466ac422908a0e48e94ed) by @stonith404)
- shrink a long application name to fit instead of truncating it ([9bb90b3](https://github.com/pocket-id/pocket-id/commit/9bb90b31c1176333d4c4ed3ac9fab86adc4f69a1) by @stonith404)
- keep custom range date inputs inside the date filter popover on iOS ([\#1981](https://github.com/pocket-id/pocket-id/pull/1981) by @MartinReisinger)
- hide the MCP server menu item when API keys and CIMD are disabled ([34b8ba1](https://github.com/pocket-id/pocket-id/commit/34b8ba17fb72efc43a81449dc4c2001f9eb2c5b3) by @stonith404)

### Documentation

- update Screenshots in README ([6614cd7](https://github.com/pocket-id/pocket-id/commit/6614cd7f0fb8db307b5da7d2714b05b10c4df29e) by @stonith404)

### Other

- publish the UI package from a GitHub-hosted runner ([6c2b9a1](https://github.com/pocket-id/pocket-id/commit/6c2b9a1b3a8decba7a0a3493a208421c0dc23b2a) by @stonith404)
- bump voidzero-dev/vite-plus from 1.8.0 to 1.10.0 in /docker in the all-dependencies group across 1 directory ([\#1975](https://github.com/pocket-id/pocket-id/pull/1975) by @dependabot\[bot\])
- bump the all-dependencies group in /backend with 8 updates ([\#1974](https://github.com/pocket-id/pocket-id/pull/1974) by @dependabot\[bot\])
- bump the all-dependencies group with 3 updates ([\#1973](https://github.com/pocket-id/pocket-id/pull/1973) by @dependabot\[bot\])
- bump the all-dependencies group with 17 updates ([\#1976](https://github.com/pocket-id/pocket-id/pull/1976) by @dependabot\[bot\])
- upgrade francis to 0.4.0 ([\#1993](https://github.com/pocket-id/pocket-id/pull/1993) by @ItalyPaleAle)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v3.0.0...v3.1.0
## v3.0.0

### Features

- add v3 design tokens, fonts and color themes ([0161f16](https://github.com/pocket-id/pocket-id/commit/0161f160f98fcc50a93671ad24e5ce65cac3bce3) by @stonith404)
- add optional features with an enabledFeatures setting ([b5af74d](https://github.com/pocket-id/pocket-id/commit/b5af74d9150e67bdd53b713e5457ce6a204dd2c2) by @stonith404)
- add v3 app shell with sidebar, rail and phone navigation ([d9758e2](https://github.com/pocket-id/pocket-id/commit/d9758e21af4f9c0637a6dc56f8f75ed5f34f05a3) by @stonith404)
- restyle ui primitives for v3 ([56c1776](https://github.com/pocket-id/pocket-id/commit/56c17765133245ba3ab7f1cfa7055570da4b6b70) by @stonith404)
- add v3 compositions for pages, settings, tables and identity ([b38a08f](https://github.com/pocket-id/pocket-id/commit/b38a08fd64163e55e033509138c7859134447dd8) by @stonith404)
- rebuild screens with the v3 design ([33019a8](https://github.com/pocket-id/pocket-id/commit/33019a8fefc590c6e505b1e85a302d3dd52fed0b) by @stonith404)
- use plain-language validation messages ([c2e6311](https://github.com/pocket-id/pocket-id/commit/c2e6311b2da2478039db8fb2a313845152032cab) by @stonith404)
- show menus as bottom sheets on phones ([b6b0512](https://github.com/pocket-id/pocket-id/commit/b6b0512c49acfa482f8f506ab68b0fa099100279) by @stonith404)
- add the command palette ([384049a](https://github.com/pocket-id/pocket-id/commit/384049a93d0f8108d92a3ed9aa5cdd2183607fd8) by @stonith404)
- apply disable animations before the first paint ([29769fd](https://github.com/pocket-id/pocket-id/commit/29769fd16005ccf857e60f2a62b6f5f6d05e1928) by @stonith404)
- animate sidebar icons on hover ([fb24cd1](https://github.com/pocket-id/pocket-id/commit/fb24cd1b94001d239c1ac2c3ea8a973a4c1c3194) by @stonith404)
- filter audit logs by date and flag sign-ins from new browsers ([b8a40fb](https://github.com/pocket-id/pocket-id/commit/b8a40fb1f7e4bec407420f83e82888df444b0846) by @stonith404)
- return access_denied to the app when sign-in is cancelled ([c6cc288](https://github.com/pocket-id/pocket-id/commit/c6cc288665bb88c666045b0e38598060f277629b) by @stonith404)
- rework empty states for apps, users and passkeys ([3c8e52d](https://github.com/pocket-id/pocket-id/commit/3c8e52dd78c07f04e5cf499df00230058b6994c6) by @stonith404)
- add ability to create custom claim mapping policy ([a4bbcd8](https://github.com/pocket-id/pocket-id/commit/a4bbcd879c5b76edcb79c287d619ce2512bbb8a9) by @ghoudmon)
- add transition after add passkey or welcome screen ([ac6c262](https://github.com/pocket-id/pocket-id/commit/ac6c262b224daba77f0dd056d4262e9e6ad9c0fb) by @stonith404)
- add ability to scope API keys ([b324671](https://github.com/pocket-id/pocket-id/commit/b3246719707ca10d55adad238e3a923464ae6151) by @stonith404)
- add API key rotation with a grace period ([53fbb03](https://github.com/pocket-id/pocket-id/commit/53fbb036ac369c4d39542255f00bc1d1239befee) by @stonith404)
- redesign email templates for v3 ([327eec3](https://github.com/pocket-id/pocket-id/commit/327eec3bb61db22d74b2c19f7ede904b3cc24f01) by @stonith404)
- add Pocket ID as a built-in API resource ([61f9cf2](https://github.com/pocket-id/pocket-id/commit/61f9cf2a3db795cc40756db8cbd7c0c9283494ec) by @stonith404)
- support client credentials tokens on the Pocket ID API ([c3073b7](https://github.com/pocket-id/pocket-id/commit/c3073b71acd7be655231f4115d39f15031d84b62) by @stonith404)
- add stateful sessions that users can review and revoke ([697ecaf](https://github.com/pocket-id/pocket-id/commit/697ecaf10fc8f081e97be333080abe1405110b86) by @stonith404)
- replace the Funnel fonts with Young Serif and DM Sans ([e7ec373](https://github.com/pocket-id/pocket-id/commit/e7ec373c3ce97f20a36594f2cb269e4e567b7fb9) by @stonith404)
- add more room to the profile page ([9413f80](https://github.com/pocket-id/pocket-id/commit/9413f80fc26f8622773d88f5a4c098a253af3ef0) by @stonith404)
- show a text shimmer instead of a spinner on loading buttons ([aba696d](https://github.com/pocket-id/pocket-id/commit/aba696db6e509199aa00eb8d6d73fa9ffad4fcd9) by @stonith404)
- redesign My apps page ([ee51e78](https://github.com/pocket-id/pocket-id/commit/ee51e78acd4b9dfe95861e65bbc33913df482ebc) by @stonith404)
- add layout and design customization options ([18be079](https://github.com/pocket-id/pocket-id/commit/18be079cc62673a3b44f8c58c5e4837d1c82ad77) by @stonith404)
- store the appearance for everyone ([3049f8a](https://github.com/pocket-id/pocket-id/commit/3049f8a0e5af0a7bda39f857aa3be46b3a14726c) by @stonith404)
- redesign sign in with another device as a countdown ring ([0faf59d](https://github.com/pocket-id/pocket-id/commit/0faf59d81a46e4fbb3893413ad0da72519afea8a) by @stonith404)
- remove the disable animations setting in favor of prefers-reduced-motion ([4346198](https://github.com/pocket-id/pocket-id/commit/43461988411304b999bf91c449108cd946da8b3d) by @stonith404)
- redesign qr code pages ([418bb10](https://github.com/pocket-id/pocket-id/commit/418bb106de40013916e4795c381ff4f23ca272ce) by @stonith404)
- final touches on auth page redesign ([6ee1677](https://github.com/pocket-id/pocket-id/commit/6ee167743313dd08468995d6044c18c834d2946f) by @stonith404)
- clarify feature selection on the welcome step ([8ff4ea7](https://github.com/pocket-id/pocket-id/commit/8ff4ea72b600e2e05fc6e6961d6445dcde9f45c7) by @stonith404)
- allow environment variables to override single app config settings ([0540aba](https://github.com/pocket-id/pocket-id/commit/0540aba907b5fc33841a4fb0456a88155e302d1b) by @stonith404)
- encrypt secret app config values in the database ([3284b05](https://github.com/pocket-id/pocket-id/commit/3284b052b9e04471ddc55af4f83335f3b8bb9157) by @stonith404)
- sign in again in a dialog when the session ends ([2aa1db6](https://github.com/pocket-id/pocket-id/commit/2aa1db694318bf725139b75fb418a40ad5d35609) by @stonith404)
- add keep me signed in option ([c14eda8](https://github.com/pocket-id/pocket-id/commit/c14eda8a53ac343412737d50bbd006433c6218f1) by @stonith404)
- keep the app details in view while scrolling the consent scopes ([7688255](https://github.com/pocket-id/pocket-id/commit/7688255fd95a834356b3b092f0e8094ebc8bd896) by @stonith404)
- fade scroll areas at their edges ([3af80ac](https://github.com/pocket-id/pocket-id/commit/3af80ac538fb18552e623572c7e47f19e6165661) by @stonith404)
- animate the sidebar collapse and expand ([d2cf9f6](https://github.com/pocket-id/pocket-id/commit/d2cf9f6361161abfc853698536302f1105afdd5d) by @stonith404)
- add an MCP server ([6e7ca8e](https://github.com/pocket-id/pocket-id/commit/6e7ca8e2c61622084162cf7ba8337ef7a2c34f9a) by @stonith404)
- select a range of list items with shift-click ([a00bc76](https://github.com/pocket-id/pocket-id/commit/a00bc768d26e42033fd0ccbc0c651e4a2f5d9486) by @stonith404)
- drop API initials icons and show the resource URI in its own sortable column ([84cda4b](https://github.com/pocket-id/pocket-id/commit/84cda4b91be9824fc8e4b25e867338ae4240a1bb) by @stonith404)
- move the client ID from the client list into an optional column ([40a6546](https://github.com/pocket-id/pocket-id/commit/40a6546c5f05c0bb2c434b76ecd85eb9133087d4) by @stonith404)
- allow disabling OIDC clients ([25e421c](https://github.com/pocket-id/pocket-id/commit/25e421c4f906f06cd55bde7ad83cbb0a062af815) by @stonith404)
- reorder table columns by dragging their headers ([4900e21](https://github.com/pocket-id/pocket-id/commit/4900e2126bee94d9a65f857f5c98e11ddb3f120a) by @stonith404)
- only show table filters for visible columns ([f9977d0](https://github.com/pocket-id/pocket-id/commit/f9977d080a12cd4c1dc22a1e4c18436c7d59beb3) by @stonith404)
- replace the sidebar search bar with an icon next to the title ([cf75e4d](https://github.com/pocket-id/pocket-id/commit/cf75e4dd734c3de1fef82a89d9c68dc9859e4346) by @stonith404)
- reorder table columns in the column picker instead of by dragging headers ([73734a1](https://github.com/pocket-id/pocket-id/commit/73734a108cdf7c9f3a944542d6f188edc90902b6) by @stonith404)
- show one line per audit log column except the event ([c4e0395](https://github.com/pocket-id/pocket-id/commit/c4e03951cba8bd83f6525cbee97ace29ce21b1ab) by @stonith404)
- make filters with many options searchable ([8b57842](https://github.com/pocket-id/pocket-id/commit/8b5784206b886f484caa98dd306f179b3a128b73) by @stonith404)
- record more events in the audit log ([cadc78f](https://github.com/pocket-id/pocket-id/commit/cadc78f4c2589d46b95c4e9163aa710a66d56b6a) by @stonith404)
- show the audit log in configurable actor and resource columns ([25c2e15](https://github.com/pocket-id/pocket-id/commit/25c2e154efa803739748cd8319befe5bb4a4bfd7) by @stonith404)
- make the sidebar resizable ([d0e1e16](https://github.com/pocket-id/pocket-id/commit/d0e1e16a3486e7f7a8981c9af9c5ae4b5c48d1c3) by @stonith404)
- add a top bar layout ([8b834e4](https://github.com/pocket-id/pocket-id/commit/8b834e44d5bcd130920ca809329b1e31c023269c) by @stonith404)
- close phone menu sheets with a downward swipe ([8b1e5da](https://github.com/pocket-id/pocket-id/commit/8b1e5da53f74a0dc7dea10358e5197b72d1fdc89) by @stonith404)
- add custom OIDC scopes ([aba016b](https://github.com/pocket-id/pocket-id/commit/aba016b4d0b2385be272d6542f1d7ea9a245509a) by @stonith404)
- sign users out of apps when their session ends ([6e3f706](https://github.com/pocket-id/pocket-id/commit/6e3f706adeab4c88cf5a504218353671eeb78503) by @stonith404)
- separate settings groups into cards on detail and configuration pages ([c338d8e](https://github.com/pocket-id/pocket-id/commit/c338d8ea727a0ec0c0091177234f0dc87d419175) by @stonith404)
- authenticate the static API key without a synthetic user ([40b648d](https://github.com/pocket-id/pocket-id/commit/40b648de72cbcce252aa3d6082342fb27c1a7e4b) by @stonith404)
- support PATCH as JSON merge patch on update endpoints ([a149de7](https://github.com/pocket-id/pocket-id/commit/a149de730e225f3071a48ef640e82e8cc932e30c) by @stonith404)
- compact human-readable request logs that show every field at debug level ([24ac914](https://github.com/pocket-id/pocket-id/commit/24ac9142007e6c9e4c4d4401e7bb760e36c4edd6) by @stonith404)
- require verified authenticators for passkeys with FIDO metadata attestation ([05ca25d](https://github.com/pocket-id/pocket-id/commit/05ca25d1ab5f80e877248b5428ab1b143d451b16) by @stonith404)
- reorder pinned apps with drag and drop ([41f796b](https://github.com/pocket-id/pocket-id/commit/41f796b4fc41cd0d46345445875a7d5be1f03fda) by @stonith404)
- move admin endpoints and the MCP endpoint under /api/admin ([72c3b6d](https://github.com/pocket-id/pocket-id/commit/72c3b6d0eda0751c62e8ebd824e8e6363dd10f32) by @stonith404)
- accept Android and Apple hardware attestations without a FIDO metadata entry ([42f8472](https://github.com/pocket-id/pocket-id/commit/42f8472ea05fd39fdac7cd35f6ed3e58e87ab5a1) by @stonith404)
- align client ID metadata documents with draft 03 ([5194ffc](https://github.com/pocket-id/pocket-id/commit/5194ffc4c873183f9f1e1d35585afa5d505d2270) by @stonith404)
- replace OIDC client description with admin notes ([11332b6](https://github.com/pocket-id/pocket-id/commit/11332b6a0c06c31a5fde793603ba3eea718aaaf7) by @stonith404)
- send signup links by email from the admin UI ([f5cd5c8](https://github.com/pocket-id/pocket-id/commit/f5cd5c885a70fcac7c4a0a7417c7e7b820a9c9be) by @stonith404)
- upgrade databases of earlier major versions with pocket-id/upgrade ([6fe579a](https://github.com/pocket-id/pocket-id/commit/6fe579a0c4fea35fb34e84de8b753e79aed61f4a) by @stonith404)
- show where to enter the device login code next to the QR code ([e22f0b6](https://github.com/pocket-id/pocket-id/commit/e22f0b6e672878920378b67d68ca355a5c4d1760) by @stonith404)
- add scopes for admin access, login codes and signup links ([d787f49](https://github.com/pocket-id/pocket-id/commit/d787f49627d54e0010635a4ca3816e887f624986) by @stonith404)
- use compressed binaries for upgrade tool ([d09a48d](https://github.com/pocket-id/pocket-id/commit/d09a48d335678cfb5af9cbf159ecd6beb3b5a18b) by @stonith404)
- store login codes and signup tokens as hashes ([a4b25ad](https://github.com/pocket-id/pocket-id/commit/a4b25ad6e202241f9474dbfb48799632d2e0900d) by @stonith404)
- require passkey confirmation for changes that decide who holds admin access ([89f0020](https://github.com/pocket-id/pocket-id/commit/89f00207fe9c6a303e42de710086d37dfd12ef04) by @stonith404)
- document the scope and credentials each route requires in the OpenAPI spec ([24d61b4](https://github.com/pocket-id/pocket-id/commit/24d61b48f86b2be941c315afdc1601607257f4de) by @stonith404)
- redirect a fresh install to the initial admin setup ([4bfde20](https://github.com/pocket-id/pocket-id/commit/4bfde202592e730a7389a6d400c4231e49fde5a0) by @stonith404)
- add notes to user groups ([27a38c8](https://github.com/pocket-id/pocket-id/commit/27a38c8c12c3ca0b75727c4cc423586a72fe44b5) by @stonith404)
- keep the color icon of an icon library logo in dark mode unless it blends into the background ([e5ff13e](https://github.com/pocket-id/pocket-id/commit/e5ff13edd51b4f85d6abbe7e05c7f8f497bf4500) by @stonith404)
- fill the language of LDAP users from their preferredLanguage attribute ([6be585d](https://github.com/pocket-id/pocket-id/commit/6be585d255de65c95d0ff45f5b0ae6d19cf5c691) by @stonith404)
- send emails in the language of the recipient ([5df1373](https://github.com/pocket-id/pocket-id/commit/5df13731a6f7eec8cdfe8e902a29d2a7a6e2479f) by @stonith404)
- Allow LDAP users to override profile picture settings ([\#1881](https://github.com/pocket-id/pocket-id/pull/1881) by @jsonger)
- bind sessions to the device with Device Bound Session Credentials ([4f7ba96](https://github.com/pocket-id/pocket-id/commit/4f7ba96f2b58a3f90d77b6840988389d7b8f3e4d) by @stonith404)
- make distroless the default container image ([\#1919](https://github.com/pocket-id/pocket-id/pull/1919) by @stonith404)
- request PRF extension for passkeys ([8e79914](https://github.com/pocket-id/pocket-id/commit/8e79914fbdbca6c58b82331310649e1cefffef79) by @stonith404)
- allow passkey sign-in in iframes of trusted origins ([5b78e6f](https://github.com/pocket-id/pocket-id/commit/5b78e6f3361ea1a9c49411dce47dcaffcb2b76b5) by @stonith404)
- store Francis data in a separate SQLite database ([\#1926](https://github.com/pocket-id/pocket-id/pull/1926) by @stonith404)
- let replicas migrate one at a time and keep running on a newer schema ([8693810](https://github.com/pocket-id/pocket-id/commit/8693810741fc7336a5e4203454af68340f3cd1ea) by @stonith404)
- warn admins when the database was migrated by a newer version ([39570a9](https://github.com/pocket-id/pocket-id/commit/39570a948b65bcc18ca9a161deb62eb6d6840dcb) by @stonith404)
- list admin warnings from one endpoint in a paged banner ([2b1605e](https://github.com/pocket-id/pocket-id/commit/2b1605e2a2cb6bf887c53f8d08d92cd764243c71) by @stonith404)
- add HA_ENABLED and rename the actor runtime env vars ([7e09c77](https://github.com/pocket-id/pocket-id/commit/7e09c7747ad8f648c20cb57fb120b32b8ee3ef13) by @stonith404)
- record group renames and the group ID in the audit log ([a6212f0](https://github.com/pocket-id/pocket-id/commit/a6212f08773dcb309c99f90034183adfcd9c68cd) by @stonith404)
- name the requested API on the consent screen ([ed7ae49](https://github.com/pocket-id/pocket-id/commit/ed7ae4994d1683dbe781f1055aee4352f08ad482) by @stonith404)
- move regenerable files to a separate cache folder ([\#1932](https://github.com/pocket-id/pocket-id/pull/1932) by @stonith404)
- require confirmation for login code links ([\#1884](https://github.com/pocket-id/pocket-id/pull/1884) by @TheNarratorsFrevor)
- add Helm chart ([\#1941](https://github.com/pocket-id/pocket-id/pull/1941) by @stonith404)
- replace the phone tab bar with a navigation drawer ([d1c29d1](https://github.com/pocket-id/pocket-id/commit/d1c29d192922efce6e916ae1ac17973dab2988f9) by @stonith404)
- allow turning off the device code grant per client ([ae54c7c](https://github.com/pocket-id/pocket-id/commit/ae54c7c6d1496e27e11c31b2998023d294feb7fb) by @stonith404)
- add icons to API permissions and custom scopes on the consent screen ([b3e4231](https://github.com/pocket-id/pocket-id/commit/b3e423172f466c37d54bb946fea4120a6e2a85ae) by @stonith404)
- load passkey names and icons from the FIDO convenience metadata service ([d7d0647](https://github.com/pocket-id/pocket-id/commit/d7d064723754424f6e97442bd0ff4156a3e80ca9) by @stonith404)
- download the FIDO metadata once per cluster into the file storage ([ded4026](https://github.com/pocket-id/pocket-id/commit/ded40268e93618273798eff8014beaa9d04a7297) by @stonith404)
- group the sign-in settings on one configuration tab ([3b1248b](https://github.com/pocket-id/pocket-id/commit/3b1248bd765c25f6e8a349b6d49b49475c81e2f8) by @stonith404)
- show a subtitle on the sign-in page when sign-ups are closed ([87259a5](https://github.com/pocket-id/pocket-id/commit/87259a5440c327bf585161e32167c087932c4c27) by @stonith404)
- add "Don't allow" to the consent step ([2cd762b](https://github.com/pocket-id/pocket-id/commit/2cd762b0b9139da048ad2bb36d97f55f7026dd78) by @stonith404)
- add a setting to skip certificate verification per SCIM provider ([e75edc4](https://github.com/pocket-id/pocket-id/commit/e75edc4efb0600922f9046af522484bcfa9d7c0a) by @stonith404)
- add a classic layout with the look of Pocket ID 2 ([6f00a50](https://github.com/pocket-id/pocket-id/commit/6f00a50bc603812d68d9e44ceed7ccd17fae9028) by @stonith404)
- move email notifications to user preferences and add a switch to turn emails on and off ([df13d30](https://github.com/pocket-id/pocket-id/commit/df13d3072841ed8ac0184cd58abc507f25d68b53) by @stonith404)
- tell users who turned off login codes that someone asked for one ([444344b](https://github.com/pocket-id/pocket-id/commit/444344be8f8b62e4e6097494418baed0759936aa) by @stonith404)
- keep the SCIM configuration when provisioning is disabled ([8d616c4](https://github.com/pocket-id/pocket-id/commit/8d616c452456c092166731f0ae31995ad5149ebd) by @stonith404)
- save pinned apps with the account instead of in the browser ([dfd6bf7](https://github.com/pocket-id/pocket-id/commit/dfd6bf7b39c0aaeca97c248d6fe83303a422789b) by @stonith404)
- publish linux/arm/v7 Docker images ([62c122f](https://github.com/pocket-id/pocket-id/commit/62c122fe22fb7c8ec2a1bf5d5c5e792d8e47c8ae) by @stonith404)
- allow admins to turn off sign-in with another device ([cd21f66](https://github.com/pocket-id/pocket-id/commit/cd21f66cf1614bc5f4736be295b5be3dc21e8989) by @stonith404)
- add Arabic translation and right-to-left layout ([\#1946](https://github.com/pocket-id/pocket-id/pull/1946) by @njarrar)
- add a panel sign-in layout beside the background image and shorten the sign-in copy ([6a6ab1a](https://github.com/pocket-id/pocket-id/commit/6a6ab1abce8f0526845913d151ecea24570e21a2) by @stonith404)
- return API errors as RFC 9457 problem details ([af3aa12](https://github.com/pocket-id/pocket-id/commit/af3aa128ad2c28d7e3d6c37eb526ef71ca57c322) by @stonith404)
- forward the audit log to a SIEM ([c42998a](https://github.com/pocket-id/pocket-id/commit/c42998a632ef6f5ecd24d9be2562f7a39b328cde) by @stonith404)
- disallow insecure callback URLs by default ([c9dfcca](https://github.com/pocket-id/pocket-id/commit/c9dfcca25de5136ec7ef802fa89ab5cfc9f517fb) by @stonith404)
- send Strict-Transport-Security when APP_URL uses HTTPS ([6f1f01a](https://github.com/pocket-id/pocket-id/commit/6f1f01a701f756f80fcd7499dba63ee024ec5600) by @stonith404)
- add MCP tools to list and delete signup links ([51f7787](https://github.com/pocket-id/pocket-id/commit/51f7787552db25853812d0703f5730f3e2c9083d) by @stonith404)
- add MCP tools for the application configuration ([4d45b18](https://github.com/pocket-id/pocket-id/commit/4d45b1891c4022ede107ae49627415ac7ab64b53) by @stonith404)
- add MCP tools for OIDC claim mapping policies ([7a40025](https://github.com/pocket-id/pocket-id/commit/7a400255f7f8bb329d8a45ab50a4ae0ad9276175) by @stonith404)
- add MCP tools for user sessions ([6e86e35](https://github.com/pocket-id/pocket-id/commit/6e86e3577110908beae6765950d11c0fdfed6b42) by @stonith404)
- add filters, locale and preferences to the MCP user tools ([851faa4](https://github.com/pocket-id/pocket-id/commit/851faa48362a28a95682aa094cf3ab69b70ae9de) by @stonith404)
- add MCP tools for APIs, their permissions and client access ([270fb17](https://github.com/pocket-id/pocket-id/commit/270fb17be64eb4390cf0735ac2ade3c9f1a6df76) by @stonith404)
- add MCP tools for the allowed groups of OIDC clients and close gaps of the client tools ([fa4a24f](https://github.com/pocket-id/pocket-id/commit/fa4a24f9b91510e973e2c3696719701d441bb2aa) by @stonith404)
- add MCP tools for custom claims of users and groups ([0f57255](https://github.com/pocket-id/pocket-id/commit/0f57255743e51fe8a9f5a523899561c06697f0b2) by @stonith404)
- filter the MCP audit log search by several events and list oldest first ([6bb9fcc](https://github.com/pocket-id/pocket-id/commit/6bb9fcc76961f2a0c6f9dd10f90a7888ab7ddc43) by @stonith404)
- name the new tool areas in the MCP server instructions ([d815c57](https://github.com/pocket-id/pocket-id/commit/d815c57581ab4db5b5124762f697e50ca21caafb) by @stonith404)
- rename OIDC clients to clients in the database, API and MCP tools ([2d65080](https://github.com/pocket-id/pocket-id/commit/2d65080773ab24ab2e7a6c14a4cea72ee1d023b0) by @stonith404)
- call OIDC clients just clients in the UI ([6dbe6e0](https://github.com/pocket-id/pocket-id/commit/6dbe6e0e3236fb31db26fa90b22453c48d98b2b9) by @stonith404)
- upgrade fosite to v1.9.0 ([\#1962](https://github.com/pocket-id/pocket-id/pull/1962) by @ItalyPaleAle)
- point browsers without passkey support to other ways to sign in ([4cd64a7](https://github.com/pocket-id/pocket-id/commit/4cd64a754d1c00f6d8db47a7df3b46a27e68b423) by @stonith404)
- make login codes by email opt-in or exclude admins ([b4c21b3](https://github.com/pocket-id/pocket-id/commit/b4c21b3223f17ca612ceec49d5564c65e397663f) by @stonith404)
- show setting notes as a footnote with a hint or warning icon ([ea6a62d](https://github.com/pocket-id/pocket-id/commit/ea6a62d352a3b27b0a99a45d80c12ef2d2a4937a) by @stonith404)
- show the feature selection on onboarding as setting cards beside the heading ([87bdb86](https://github.com/pocket-id/pocket-id/commit/87bdb860c63efab7d7d4728ac8174036f865d4f2) by @stonith404)
- let clients and APIs choose the algorithm that signs their tokens ([\#1960](https://github.com/pocket-id/pocket-id/pull/1960) by @stonith404)
- add MCP tools for custom scopes ([827afbc](https://github.com/pocket-id/pocket-id/commit/827afbcb4f2dea43782fc07f35909f81607f730f) by @stonith404)
- describe every signup option ([152ab88](https://github.com/pocket-id/pocket-id/commit/152ab883365de798f3cd1f2276dcda2d3aee01cb) by @stonith404)
- return the member count of a client's and a user's groups ([026d356](https://github.com/pocket-id/pocket-id/commit/026d356edd79d21ff7adbeab87ce0f7316f3c3e3) by @stonith404)
- list a client's allowed groups like a user's groups ([7345bbe](https://github.com/pocket-id/pocket-id/commit/7345bbe50000bd017f5c8509bd1a61b0a3c7fef5) by @stonith404)
- restyle toasts as surface cards ([55f53df](https://github.com/pocket-id/pocket-id/commit/55f53df57a72d2b91ae55c6da4ca1a3b53f5799c) by @stonith404)
- add an appearance option to turn off animations ([4f44b47](https://github.com/pocket-id/pocket-id/commit/4f44b47ed403204953f55a7bc59641e527df3d5a) by @stonith404)

### Bug Fixes

- return API permissions sorted by key ([90e3b27](https://github.com/pocket-id/pocket-id/commit/90e3b27dd7a02bf3a3ed578291f0ce1235b0b6c3) by @stonith404)
- hide update badge on next builds ([\#1889](https://github.com/pocket-id/pocket-id/pull/1889) by @kmendell)
- add select all to API permissions modal ([ba36161](https://github.com/pocket-id/pocket-id/commit/ba361618b115cd09d460d84fc78260b0d227ff1e) by @stonith404)
- rate limit verification emails per user instead of the update user endpoint ([2fbe49d](https://github.com/pocket-id/pocket-id/commit/2fbe49da22ec6b028690731113ec196b60bf64b2) by @stonith404)
- add the built-in Pocket ID API to the e2e export fixture ([0dd9c6d](https://github.com/pocket-id/pocket-id/commit/0dd9c6d64b0a3c0e72d06cfdbefcd36810ea2c55) by @stonith404)
- use the configured application name in the web app manifest ([586d0b6](https://github.com/pocket-id/pocket-id/commit/586d0b621d2483f4943e9e4488b4eae487f48930) by @stonith404)
- restore the shadcn scrollbar in picker dialogs ([0691435](https://github.com/pocket-id/pocket-id/commit/0691435bdb4de524756501fa6ec6d86293f9c71f) by @stonith404)
- enforce the allowed authenticator type when registering passkeys ([10f0c6e](https://github.com/pocket-id/pocket-id/commit/10f0c6eba76a4842df2b24eeb9382da4b31d3664) by @stonith404)
- remove the inaccurate synced passkey sign-in warning ([0e82fa3](https://github.com/pocket-id/pocket-id/commit/0e82fa3576b22bfb5191ae4bd81b771da77c5f4e) by @stonith404)
- match the sticky table column to the row fill and fade it over scrolled cells ([2c85092](https://github.com/pocket-id/pocket-id/commit/2c85092251d7b1fff89bccf63ea787d98c5b5f16) by @stonith404)
- enable safe area insets on iOS ([b7e5268](https://github.com/pocket-id/pocket-id/commit/b7e5268b7662c972b8ee5bd31f545bb74da7aaf0) by @stonith404)
- send Content-Length for S3 storage ([\#1900](https://github.com/pocket-id/pocket-id/pull/1900) by @kmendell)
- round table row hover and selection fills ([1782834](https://github.com/pocket-id/pocket-id/commit/1782834b9b7f36478aef77c889fd6d312f1f5599) by @stonith404)
- add spacing below table headers ([7591d28](https://github.com/pocket-id/pocket-id/commit/7591d287bc69757cfaabf6365dab4c4acb0eb84e) by @stonith404)
- remove registered by administrator note from login pages ([23d7968](https://github.com/pocket-id/pocket-id/commit/23d7968ccdcbe2343d2e025187f226ded9aa10ea) by @stonith404)
- prevent the MaxMind license key from leaking into logs and traces ([db103c1](https://github.com/pocket-id/pocket-id/commit/db103c1ceac735acc4de64528546dd9ae67a74f8) by @stonith404)
- reject access tokens of disabled or group-removed users at userinfo and introspection ([46bd878](https://github.com/pocket-id/pocket-id/commit/46bd878cadaec539978546bf43e4f792d1329b37) by @stonith404)
- support arbitrary visible ASCII client IDs ([3091855](https://github.com/pocket-id/pocket-id/commit/309185556b4b2ee1c1e31ddb1c90181415ff10c4) by @stonith404)
- allow either login code length without switching formats ([6b2b7b4](https://github.com/pocket-id/pocket-id/commit/6b2b7b4f6687b1536f0bfbfeabc31fcfd3c6e6c2) by @stonith404)
- disable the animated logo on auth pages ([221ff53](https://github.com/pocket-id/pocket-id/commit/221ff53e5f4d43452f95a5599cb89424a0563123) by @stonith404)
- let the authorize animation finish before redirecting ([ed48261](https://github.com/pocket-id/pocket-id/commit/ed482610470574d91aa64ed693980132c6a8a272) by @stonith404)
- return to the authorize screen when leaving other ways to sign in ([3d28ab5](https://github.com/pocket-id/pocket-id/commit/3d28ab504034f8c15feba68795ade6b357ddeb14) by @stonith404)
- keep the claims table readable next to the preview and on phones ([bb77c9d](https://github.com/pocket-id/pocket-id/commit/bb77c9dd4a5f7f392a5ecb8c70725dee55690419) by @stonith404)
- drop unsaved changes when signing in again as another account ([4353aeb](https://github.com/pocket-id/pocket-id/commit/4353aebed6942a0f51ea7379c7018972560a0a58) by @stonith404)
- return the groups and claims of an updated user ([495bbb4](https://github.com/pocket-id/pocket-id/commit/495bbb4b30335afe7b7e0fa6e396d62ea3a8d37f) by @stonith404)
- stop returning the SCIM token ([d22370a](https://github.com/pocket-id/pocket-id/commit/d22370aeee8afcc63d51958f668318dd65e42617) by @stonith404)
- redact credentials in SCIM endpoint URLs in logs ([049d400](https://github.com/pocket-id/pocket-id/commit/049d40099edfd3d28050602e37968a6bf0ec998b) by @stonith404)
- never return saved SMTP and LDAP passwords ([020f156](https://github.com/pocket-id/pocket-id/commit/020f1561718cf0ff56bc4ab769772f1c6b2fc346) by @stonith404)
- audit the signup token ID instead of the token ([0babaab](https://github.com/pocket-id/pocket-id/commit/0babaab7470758779b4f3671d5e7fcb9c82a3bb3) by @stonith404)
- require users:write to list signup tokens ([283bbf3](https://github.com/pocket-id/pocket-id/commit/283bbf34d6519448b30715796e5c7ea7b1a6cea1) by @stonith404)
- check a client's allowed groups before the consent step ([0ae94e8](https://github.com/pocket-id/pocket-id/commit/0ae94e802ce5c9f9d4bcc4f2d6fa23f2eeb72ef6) by @stonith404)
- introspect client credentials tokens as active ([0074739](https://github.com/pocket-id/pocket-id/commit/0074739fa57f3754d6e6e5e380275f3fdd9fec01) by @stonith404)
- revoke access tokens of grants without a refresh token ([94bc3f4](https://github.com/pocket-id/pocket-id/commit/94bc3f4aec6f479ea52103aa433ed894846c0070) by @stonith404)
- return not found when refreshing the metadata of a missing client ([cca7db5](https://github.com/pocket-id/pocket-id/commit/cca7db5517bc705112ab22546cdd760ce49d1652) by @stonith404)
- return the default custom claims of a created user ([5f723b8](https://github.com/pocket-id/pocket-id/commit/5f723b83b867f9174e0e52f03e1efd3e786c3cdc) by @stonith404)
- keep tokens out of request logs and traces ([71bb2dd](https://github.com/pocket-id/pocket-id/commit/71bb2ddff43b5a851c2dae616a70942382e1d5ab) by @stonith404)
- correct a placeholder in the Swedish translation ([8daa26e](https://github.com/pocket-id/pocket-id/commit/8daa26e2eefe6ac90901d0b584b38ab1eb24521a) by @stonith404)
- keep column chips the same width when toggling them ([83dc6bf](https://github.com/pocket-id/pocket-id/commit/83dc6bf29cd495b9512acc85e6a9801f7f73ddf2) by @stonith404)
- add blank dto imports for swag annotations ([\#1905](https://github.com/pocket-id/pocket-id/pull/1905) by @aclerici38)
- keep tab panels out of the focus order ([3d1a238](https://github.com/pocket-id/pocket-id/commit/3d1a2380f83978d87dd1d9f78bdfd1fa0e2fd954) by @stonith404)
- rename the client column to name in the OIDC client list ([111a159](https://github.com/pocket-id/pocket-id/commit/111a159ecb22388f8375d5ac50899fa093c7d929) by @stonith404)
- keep the backdrop sidebar blurred during page transitions in Firefox ([13ea999](https://github.com/pocket-id/pocket-id/commit/13ea9993a4554fad0aa5dbb8174efb3c8ef9321b) by @stonith404)
- improve design of switch component ([969bf3b](https://github.com/pocket-id/pocket-id/commit/969bf3bbe599a24a771f8db27af7e4bbd6dc3dc9) by @stonith404)
- show the unregistered client notice as a warning alert ([a1b70f0](https://github.com/pocket-id/pocket-id/commit/a1b70f0713081813f82b6939ef18fc86603f16fe) by @stonith404)
- raise the contrast of muted sidebar icons in the backdrop layout ([aaf73c0](https://github.com/pocket-id/pocket-id/commit/aaf73c008f1774873a76f435cbd024c2d12e5951) by @stonith404)
- stop phone menu sheets from picking an item when they open ([738fab0](https://github.com/pocket-id/pocket-id/commit/738fab030e74a4ce062cf0dab632392d64aeab18) by @stonith404)
- report a login code device mismatch like an unknown code ([7080744](https://github.com/pocket-id/pocket-id/commit/708074459b191c66b25d346cf6e3b33fa1fbb237) by @stonith404)
- ignore the request body when resuming an authorize interaction ([39bd163](https://github.com/pocket-id/pocket-id/commit/39bd163baae0005a710f8baf9e78d080c0b67138) by @stonith404)
- reject redirect URIs that net/url and urlpattern read differently ([a4bdd91](https://github.com/pocket-id/pocket-id/commit/a4bdd911dd82303400abae82faf1d19f791b156b) by @stonith404)
- rate limit IPv6 clients by their /64 ([ed9db95](https://github.com/pocket-id/pocket-id/commit/ed9db9578b2fcba547c6d4abf821a6792bbdc0f7) by @stonith404)
- only bind form bodies on the end-session endpoint ([d977893](https://github.com/pocket-id/pocket-id/commit/d977893341251daa5ae2cab16ddf90760e3c8eed) by @stonith404)
- continue the stored interaction on anonymous resumes instead of copying it ([8f7d914](https://github.com/pocket-id/pocket-id/commit/8f7d914480584074ef49e7824e9864f4d4607120) by @stonith404)
- show the consent step after signing in on the interaction page ([911d379](https://github.com/pocket-id/pocket-id/commit/911d379ee3d2f56023b2598005f4d1b62f692bf2) by @stonith404)
- read the passkey registration response before locking the database ([c81767e](https://github.com/pocket-id/pocket-id/commit/c81767ec3063233f8b52c5f710a1373e76395393) by @stonith404)
- reject passkeys with RSA keys larger than 8192 bits ([ccb1782](https://github.com/pocket-id/pocket-id/commit/ccb1782d2bb75491c766e81f8414a6a761d4c1a4) by @stonith404)
- fold only ASCII letters when matching LDAP DNs ([bc67d1c](https://github.com/pocket-id/pocket-id/commit/bc67d1c7136158ef15cb3823c0ef94264c89e497) by @stonith404)
- push SCIM changes whenever the provider's copy differs ([d39eb7f](https://github.com/pocket-id/pocket-id/commit/d39eb7f482a897d852ebe4aed3f70bfacee680fa) by @stonith404)
- check the email change send limit before locking the database ([ac4ca5d](https://github.com/pocket-id/pocket-id/commit/ac4ca5d16fe903710a946b9cc44d0bc2b82537ed) by @stonith404)
- limit request body and header sizes globally ([cf6a11c](https://github.com/pocket-id/pocket-id/commit/cf6a11cba3d9c73a5c469cd7023efd544c323d6c) by @stonith404)
- reject tokens whose client lost the API access they carry ([3e98e90](https://github.com/pocket-id/pocket-id/commit/3e98e90042efffee9dbcb8ea398d7dba4bb7dec9) by @stonith404)
- check the client's group restriction for OAuth tokens on the management API ([fde7840](https://github.com/pocket-id/pocket-id/commit/fde7840e1491d6a59325d43a279b2081cba00a36) by @stonith404)
- keep the trailing-slash redirect on the same origin ([f907150](https://github.com/pocket-id/pocket-id/commit/f907150dfb4f94559c448f5f2c9223d21d2f7e1e) by @stonith404)
- read the user code state without resolving the client during device approval ([c5a0530](https://github.com/pocket-id/pocket-id/commit/c5a0530ed199397b85fa5bd24aba148a88a4f01a) by @stonith404)
- keep updating groups with thousands of members on SQLite ([968d69e](https://github.com/pocket-id/pocket-id/commit/968d69e15b518cdad490245df54384533005a5c5) by @stonith404)
- sync an LDAP group that was re-created under the same name ([418e47f](https://github.com/pocket-id/pocket-id/commit/418e47fbefbe69ccc156c3ab0406004266c58f8c) by @stonith404)
- keep uploaded SVGs from running scripts when opened directly ([b4b846a](https://github.com/pocket-id/pocket-id/commit/b4b846a9ab1293d6bd57f558fa062c15ef7f224c) by @stonith404)
- reject custom claim names that match a reserved claim after case folding ([422c0c7](https://github.com/pocket-id/pocket-id/commit/422c0c7aa65dea145a9e247ae5941d5bd6d245ba) by @stonith404)
- stop restarts from reviving deleted signup tokens from before 2.12 ([5dbe2a9](https://github.com/pocket-id/pocket-id/commit/5dbe2a959c7153f8632296db2db669ef39848d6d) by @stonith404)
- revoke approved device codes when the user revokes an app ([42e3683](https://github.com/pocket-id/pocket-id/commit/42e3683494e20be38c4aeaa53caec0b1d50d9cdb) by @stonith404)
- discard pending interactions when the user revokes an app ([22cae92](https://github.com/pocket-id/pocket-id/commit/22cae92fbf11470e2c2b5755af152d7e0f9a6a04) by @stonith404)
- revoke a metadata document client's tokens together with its consent ([3646c5d](https://github.com/pocket-id/pocket-id/commit/3646c5d2aa8768a5d9f74ec4f04a2b9aa82f6c7a) by @stonith404)
- send back-channel logout to clients whose ID contains a slash ([7eb637c](https://github.com/pocket-id/pocket-id/commit/7eb637c90c99b1a65916840aff59901ee43d02e2) by @stonith404)
- ignore authorize parameters that were not pushed when a pushed request is used ([6dd9a7e](https://github.com/pocket-id/pocket-id/commit/6dd9a7ebadc3312abd7f65a359fcc97b422bb16e) by @stonith404)
- build the token claims of code and device code exchanges from the approved scopes and current user data ([3286d3e](https://github.com/pocket-id/pocket-id/commit/3286d3ea79da2098cd787b5c3273b7e20a5ce80d) by @stonith404)
- rate limit changes of the own username or email per user ([8edbafb](https://github.com/pocket-id/pocket-id/commit/8edbafbc75fdf8e48ed214652c38f5c774cb0226) by @stonith404)
- turn away cancelled requests in the rate limiter instead of letting them through ([71034f0](https://github.com/pocket-id/pocket-id/commit/71034f0f5800916bb78c993a17e6a4f540f36e43) by @stonith404)
- create requested login codes in the background so the response doesn't reveal registered emails ([2c39f07](https://github.com/pocket-id/pocket-id/commit/2c39f07f70b5738294aa6d277e5e259c982cb0d0) by @stonith404)
- refuse to send verification emails while email verification is disabled ([ac9b936](https://github.com/pocket-id/pocket-id/commit/ac9b936cb7172943ab4ca38d6b0b4b016c1482d4) by @stonith404)
- reject dates that can't be encoded as JSON again once stored ([3e9d941](https://github.com/pocket-id/pocket-id/commit/3e9d9417dc61230d0e7a0b2a0926da9d0f9db957) by @stonith404)
- keep the previous archive when an export fails ([7850c5b](https://github.com/pocket-id/pocket-id/commit/7850c5bca7498c82313631ee11fc54ae0976737b) by @stonith404)
- keep idle clients in the rate limiters until their burst has refilled ([f848a9d](https://github.com/pocket-id/pocket-id/commit/f848a9d1c52bd84cec0dad810998665ff57225d9) by @stonith404)
- keep the SMTP password out of errors for a malformed SMTP host or port ([91f07be](https://github.com/pocket-id/pocket-id/commit/91f07be573e47d3322709e5b4af459db8bf5279a) by @stonith404)
- stop login code links from signing in a browser that is already signed in ([2ff0dc4](https://github.com/pocket-id/pocket-id/commit/2ff0dc4db51f2509670cfb4599db55758f7a81a5) by @stonith404)
- ignore the issuer audience when checking a token's API access ([f057c14](https://github.com/pocket-id/pocket-id/commit/f057c14cb2efe8f6079e1b34d86a47e4c225659d) by @stonith404)
- close the database after an export so the SQLite file isn't left locked ([9d3b3b0](https://github.com/pocket-id/pocket-id/commit/9d3b3b029730401b3c7ba286e6f39f4bf115f527) by @stonith404)
- keep a gap between adjacent selected table rows ([5eea5e2](https://github.com/pocket-id/pocket-id/commit/5eea5e26d454435814fdd188d6c2c4f5c273c61b) by @stonith404)
- keep feature tiles under the pointer while their descriptions open on the welcome step ([7b07f65](https://github.com/pocket-id/pocket-id/commit/7b07f65c7cf76ac726afb7ee04d4d26248f1208b) by @stonith404)
- apply PATCH updates to the row locked in the service transaction ([a89d218](https://github.com/pocket-id/pocket-id/commit/a89d21804794577c51d6cfb47c393d07597c96e6) by @stonith404)
- keep long dialog content from overflowing the dialog width ([cbf37c2](https://github.com/pocket-id/pocket-id/commit/cbf37c24cb5f6453a3fec965214b6c05a1ca74b9) by @stonith404)
- use short action labels in confirm dialogs instead of repeating the item name ([475834f](https://github.com/pocket-id/pocket-id/commit/475834fc8bb6fefb65c79ca0708f4103266ca8a6) by @stonith404)
- log failed requests once in the request log instead of a separate error line ([192d094](https://github.com/pocket-id/pocket-id/commit/192d094f7e2ff81bba9c7f620c748ac446e153b9) by @stonith404)
- accept client ID metadata documents that list "none" as a supported auth method ([69d2310](https://github.com/pocket-id/pocket-id/commit/69d231063325e35feb86d0a35ecbfed7408b63a3) by @stonith404)
- treat only * and ** as wildcards in callback URL patterns ([09b391c](https://github.com/pocket-id/pocket-id/commit/09b391c6ffed2510bf8e77eb69349e2999681dcc) by @stonith404)
- require a JSON body to approve a device authorization ([64367d4](https://github.com/pocket-id/pocket-id/commit/64367d4a9a20cbdc3e91663ef63faf7eec6cb57b) by @stonith404)
- drop @ from changelog authors without a GitHub username ([722a310](https://github.com/pocket-id/pocket-id/commit/722a31093f55270bc4deb56462198e6b8d4790b8) by @stonith404)
- allow any valid credential to read the version, features and storage warning ([32594f1](https://github.com/pocket-id/pocket-id/commit/32594f1c51e9731da6e8a8dadb64de9a85cebc7d) by @stonith404)
- keep the wide consent card wide after approving ([a235913](https://github.com/pocket-id/pocket-id/commit/a2359133ea9271008bdd37e9749f442b3771322f) by @stonith404)
- remove broken machine translations that leaked model output and wrong placeholders ([27168bb](https://github.com/pocket-id/pocket-id/commit/27168bb9dac65a0f00b38442aa74b7b3f13b1900) by @stonith404)
- sync LDAP users with an invalid or taken attribute instead of skipping them ([b9fad60](https://github.com/pocket-id/pocket-id/commit/b9fad60fdcbd60e3e3fc91d9c370527b929ff93e) by @stonith404)
- use nb as the language code of Norwegian Bokmål ([1a8feb4](https://github.com/pocket-id/pocket-id/commit/1a8feb4448e271b1ca1038dd0ba6088c39342cd0) by @stonith404)
- only let users change their own profile picture when self-service account editing is on ([e717c94](https://github.com/pocket-id/pocket-id/commit/e717c94a8dfe23b693fd466de07ff70d6848efbd) by @stonith404)
- make UI and email strings translatable as whole sentences ([0708d0c](https://github.com/pocket-id/pocket-id/commit/0708d0ccb1fc1d43acef7779f7cc7dc88bbd007a) by @stonith404)
- keep the scrollbar gutter so switching tabs doesn't shift the layout ([30faa00](https://github.com/pocket-id/pocket-id/commit/30faa00999ce41f810e8c0697ba187e8b622aad9) by @stonith404)
- serve the MCP endpoint only at /api/admin/mcp ([ac3a462](https://github.com/pocket-id/pocket-id/commit/ac3a462de94c5962dac797477e2d3d2f1c6935d1) by @stonith404)
- only revoke refresh tokens that are still usable ([2286257](https://github.com/pocket-id/pocket-id/commit/22862577612b80fd31261d8062835a4a30c6f7da) by @stonith404)
- limit client assertion length and give one error for every issuer, key and signature failure ([066ec36](https://github.com/pocket-id/pocket-id/commit/066ec36112aca8a0be853910742a3f47c17aecf6) by @stonith404)
- truncate overlong user agents before parsing and storing them ([2b6f626](https://github.com/pocket-id/pocket-id/commit/2b6f626e0e18c4f4fb0366c2619641557f8c5a8f) by @stonith404)
- refuse metadata document redirect URIs without a host or on Pocket ID's own host ([37fb88b](https://github.com/pocket-id/pocket-id/commit/37fb88bcaf178129ba3f78b8ed4739ae1e02954d) by @stonith404)
- let a newly signed-in account go through the interaction steps itself ([049f6a5](https://github.com/pocket-id/pocket-id/commit/049f6a520cc6d362406f86197f65f1e29f6ac220) by @stonith404)
- encode IDs as single path segments in frontend API requests ([d31290e](https://github.com/pocket-id/pocket-id/commit/d31290ecb510a0a05d6aaffe5df278ad32dc52ef) by @stonith404)
- cap client values and escape the path in request logs ([1ee8a21](https://github.com/pocket-id/pocket-id/commit/1ee8a2134c6017384d2e86a339ccce05450f8ffc) by @stonith404)
- allow only the redirect URI's origin in the form_post form-action policy ([dfd94bf](https://github.com/pocket-id/pocket-id/commit/dfd94bf7f31fb6d8c1dabbe0d624ce9d8273bb20) by @stonith404)
- always ask for consent in the device flow ([dbed6a9](https://github.com/pocket-id/pocket-id/commit/dbed6a98cf31a3654421c691f8ccb1a1b2cb2ec4) by @stonith404)
- accept metadata document client IDs only in their canonical spelling ([bbd882e](https://github.com/pocket-id/pocket-id/commit/bbd882efd813cc17b8c7666b3adc25293c8eaf1e) by @stonith404)
- refuse overlong URLs before pattern matching ([0ff09bb](https://github.com/pocket-id/pocket-id/commit/0ff09bb02e0c67d7cb5069a5a2ed955e72c467e2) by @stonith404)
- keep the initial admin setup closed while LDAP is enabled ([dafb20f](https://github.com/pocket-id/pocket-id/commit/dafb20f0bd24530d1ce4a74b8c0cc999422165d6) by @stonith404)
- refuse emailed login codes after the email changed ([02110e1](https://github.com/pocket-id/pocket-id/commit/02110e18243d5e10b8127ba646e5fbe0ab0608f8) by @stonith404)
- compare the audience of API tokens exactly ([0e23d25](https://github.com/pocket-id/pocket-id/commit/0e23d2580c71e7157d5caa29b695d61d51f94835) by @stonith404)
- rewrite HEAD to GET only on the request passed to gin ([31dea12](https://github.com/pocket-id/pocket-id/commit/31dea12d786e3fa778320014f8134a1872eba1ca) by @stonith404)
- truncate the invalid callback URL pattern warning ([44f939d](https://github.com/pocket-id/pocket-id/commit/44f939d1cd6d5527a80c2d5267c8eba66ffc5f2e) by @stonith404)
- limit request bodies of the OIDC protocol endpoints to 64 KiB ([7a5eafb](https://github.com/pocket-id/pocket-id/commit/7a5eafb0cca65d035325ba589ccc2ad119f31221) by @stonith404)
- never let a pass-through custom claim replace a claim the policy maps ([d36622a](https://github.com/pocket-id/pocket-id/commit/d36622afebee51c889f99b533cb01a11a3a0c665) by @stonith404)
- ask for the passkey instead of accepting a leftover reauthentication proof at the authorize endpoint ([c18d061](https://github.com/pocket-id/pocket-id/commit/c18d061ea87b340da6b275bb8abaf5bf7713b263) by @stonith404)
- write audit entries even when the client disconnects ([28232ab](https://github.com/pocket-id/pocket-id/commit/28232ab09c0928c19738bb3993c35cd9215c96f3) by @stonith404)
- fail a login code sign-in whose audit entry can't be written ([5f8efc2](https://github.com/pocket-id/pocket-id/commit/5f8efc2df49e0b5cc20570a0e2ff18e55161fdea) by @stonith404)
- strip invalid UTF-8 from user agents before storing them ([b16edd4](https://github.com/pocket-id/pocket-id/commit/b16edd40a5865eb6c14eba32f9d03c7921886545) by @stonith404)
- name frontend page spans after the route instead of the path ([924e99e](https://github.com/pocket-id/pocket-id/commit/924e99efb02c572bd7ca43549ab1964cc66c24d4) by @stonith404)
- escape SCIM resource IDs only once ([dbf8204](https://github.com/pocket-id/pocket-id/commit/dbf8204eaddc1dca54ee3b3c08e2020cc53d13eb) by @stonith404)
- push emptied SCIM groups and leave out members the provider refused ([30599b4](https://github.com/pocket-id/pocket-id/commit/30599b4d32fb0a2f2a8f66c73c8db2c97e46b463) by @stonith404)
- refuse client assertions that expire after the year 9998 ([8322f52](https://github.com/pocket-id/pocket-id/commit/8322f52acc452db95d9c1d0f42d33abfa7bbc21d) by @stonith404)
- refuse a federated credential with an empty public key list ([2840b83](https://github.com/pocket-id/pocket-id/commit/2840b83a6dd8dc42b06c389303fc39c1a9ded35d) by @stonith404)
- bind an interaction to the session that answers its steps instead of to the user ([f5b23fd](https://github.com/pocket-id/pocket-id/commit/f5b23fdacd43cdd8ee5d7b9ceb9ecf3a634a02a7) by @stonith404)
- let a user without an email be updated while emails are required ([560449a](https://github.com/pocket-id/pocket-id/commit/560449a7fb822f88ee0b4855365cf17e9af7d97c) by @stonith404)
- compare email addresses without regard to letter case ([4cebfd5](https://github.com/pocket-id/pocket-id/commit/4cebfd54c312e871b33c6ca47b1d5fe20e5511f4) by @stonith404)
- verify a token's signature before decoding its claims ([a1e6bf0](https://github.com/pocket-id/pocket-id/commit/a1e6bf050ccbe36725b73ab4725520c08ef2b694) by @stonith404)
- revoke the tokens of a code that two requests redeem at the same time ([9725eef](https://github.com/pocket-id/pocket-id/commit/9725eef039a5a2c7c6ff33bcc1b52351c6651af6) by @stonith404)
- revoke refresh tokens added by a refresh that is still committing ([b92e439](https://github.com/pocket-id/pocket-id/commit/b92e439c64e3c9cf7af77ee34f22e2007f5f8f7c) by @stonith404)
- normalize request values before validating them ([2a67cd6](https://github.com/pocket-id/pocket-id/commit/2a67cd6a53d5384d991e97db6ab4752090672b56) by @stonith404)
- only refuse an update for the rule violations it introduces ([7fe918c](https://github.com/pocket-id/pocket-id/commit/7fe918cbe36b0eff1d15014b23f2a27d5215df41) by @stonith404)
- deactivate accounts that may not sign in at SCIM service providers ([dc15bad](https://github.com/pocket-id/pocket-id/commit/dc15badd4cfc7a62d3cf110ec9fc4b227dc1a1f8) by @stonith404)
- show that a signup token without groups gives the default groups ([6780c03](https://github.com/pocket-id/pocket-id/commit/6780c03cd0dddebc4e7dd47f691d7f559ae9d42d) by @stonith404)
- run the upgrade tool on one replica at a time ([84715ab](https://github.com/pocket-id/pocket-id/commit/84715ab200125481f7c4d28445deeaf5bf8ef95d) by @stonith404)
- cancel outdated list requests when a newer one starts ([03a7740](https://github.com/pocket-id/pocket-id/commit/03a77400f8e50aea6802bf11e1ebe443e7812d32) by @stonith404)
- bound the SCIM retry wait and time out outbound requests ([42caf1d](https://github.com/pocket-id/pocket-id/commit/42caf1d73ca5b563c0d416a04487ece6f6529340) by @stonith404)
- make the login code device token a host-only cookie ([5d29aab](https://github.com/pocket-id/pocket-id/commit/5d29aab1fdad0c215c342dba9639baee2f8591c7) by @stonith404)
- validate application configuration updates against the values in effect ([4ee18eb](https://github.com/pocket-id/pocket-id/commit/4ee18eb03a22dc6514fb32f0f53bd8c102513a63) by @stonith404)
- require the SMTP and LDAP password again when its server changes ([c53c622](https://github.com/pocket-id/pocket-id/commit/c53c62266a1b94f7dadfd81b7ee3f1d1cd815cd6) by @stonith404)
- record when the LDAP sync enables a user again ([ef00ed1](https://github.com/pocket-id/pocket-id/commit/ef00ed1a20b7f819aaecbf94ceda27f11f5cd9c8) by @stonith404)
- run one LDAP sync at a time ([05d2b5a](https://github.com/pocket-id/pocket-id/commit/05d2b5a57bc312e6a1706c3181af78bccad261f6) by @stonith404)
- keep line breaks out of email headers ([bc7d89a](https://github.com/pocket-id/pocket-id/commit/bc7d89a06097b17a93d5ee48c5b92938450147f1) by @stonith404)
- refuse a one-time-access-token argument that matches two users ([9dde9d8](https://github.com/pocket-id/pocket-id/commit/9dde9d8cfa6f532b8a9ebcb65373044b3deaea70) by @stonith404)
- only let a browser session change its own email ([df27b8b](https://github.com/pocket-id/pocket-id/commit/df27b8bbcf13d2692ed52ab2b8111fb0d5c6e470) by @stonith404)
- write only the references when saving memberships and allowed groups ([9027b8f](https://github.com/pocket-id/pocket-id/commit/9027b8feedb013c06e27ae6187eaebce498aab61) by @stonith404)
- lock API keys before renewing them and rename passkeys in one statement ([4f537a6](https://github.com/pocket-id/pocket-id/commit/4f537a6ac8ad5f7b88c8570169e8f1117ad9c2fe) by @stonith404)
- load the SCIM sync snapshot without one bind variable per user ([43a4dd7](https://github.com/pocket-id/pocket-id/commit/43a4dd733d79e439988e4ad885bb03ff9bdff127) by @stonith404)
- share one copy of a file among its readers in the database storage ([190d825](https://github.com/pocket-id/pocket-id/commit/190d82583c341118cbefd759994a1f7d504e3ec5) by @stonith404)
- continue the authorization after signing in another way ([d144e36](https://github.com/pocket-id/pocket-id/commit/d144e369eb7c2ecb4f93920750fd84027dbef19c) by @stonith404)
- refuse logout requests of a disabled client ([49dddd5](https://github.com/pocket-id/pocket-id/commit/49dddd514e89e5c5c265906383f4ee5590aa3651) by @stonith404)
- track application assets in the database so every replica serves the latest upload ([59f65bb](https://github.com/pocket-id/pocket-id/commit/59f65bbf9c2ed80db81c7e10d2817bb92b1f9aa8) by @stonith404)
- detect the cluster address of a replica instead of advertising the wildcard address ([\#1937](https://github.com/pocket-id/pocket-id/pull/1937) by @stonith404)
- let an older replica leave the built-in permissions and claim policy of a newer version alone ([7585cf5](https://github.com/pocket-id/pocket-id/commit/7585cf5edf986fe5bbf44d1fba63b05654948b6d) by @stonith404)
- keep the settings of other versions in the app config and apply defaults when reading it ([5096b52](https://github.com/pocket-id/pocket-id/commit/5096b52de256fb6abe45340a4500a8a001472985) by @stonith404)
- refuse to rotate keys while Pocket ID is running ([0ceb02f](https://github.com/pocket-id/pocket-id/commit/0ceb02f031eb911469b08867fb3717ce688101fa) by @stonith404)
- merge concurrent consents into the same record ([92185a7](https://github.com/pocket-id/pocket-id/commit/92185a721c13976e0439fc45b6d68b72d4338b63) by @stonith404)
- lock the owner of custom claims while replacing them ([5fa7ce5](https://github.com/pocket-id/pocket-id/commit/5fa7ce55152f87477339843480d8a683f870afb5) by @stonith404)
- lock the groups a user joins or leaves ([864d754](https://github.com/pocket-id/pocket-id/commit/864d75417e5059a045e79695889f62dc4fa72905) by @stonith404)
- run a manual SCIM sync in the turn of the sync actor ([0095302](https://github.com/pocket-id/pocket-id/commit/0095302ab5770dc799d8a934560b2f9ac926a9fa) by @stonith404)
- refuse to store uploads on the disk of each replica in high-availability mode ([b374e8f](https://github.com/pocket-id/pocket-id/commit/b374e8f319f7177fc0bef0bf76ac5644497d22f7) by @stonith404)
- show the username in the account menu when the display name is empty ([e689814](https://github.com/pocket-id/pocket-id/commit/e689814d58a06b89145834874cdab3f853a94895) by @stonith404)
- drain requests before a replica stops and report liveness while it starts ([0b881ad](https://github.com/pocket-id/pocket-id/commit/0b881ad0a8877e6c353640a8bcc89cbb92506bdb) by @stonith404)
- resume the LDAP and SCIM sync schedules instead of syncing on every replica start ([db55df6](https://github.com/pocket-id/pocket-id/commit/db55df6579465fa18327d1f591ff8c2f9a2492c9) by @stonith404)
- finish the background work of requests before a replica stops ([830cfe3](https://github.com/pocket-id/pocket-id/commit/830cfe3513b239ff239f3d722facb2045d7615cd) by @stonith404)
- share the latest version check between replicas ([f46ae67](https://github.com/pocket-id/pocket-id/commit/f46ae6768ce33f13c0031430c29033e3108c462d) by @stonith404)
- slide in the phone drawer and sheets in Safari ([42f9635](https://github.com/pocket-id/pocket-id/commit/42f963593bf3aea38a44daa1c015c4dc4ecdd8bf) by @stonith404)
- translate the access denied message on the interaction error page ([596321e](https://github.com/pocket-id/pocket-id/commit/596321e625c09c156bb9d894a3a0c5bac947dc90) by @stonith404)
- use forward slashes for upload entries in exports on Windows ([ce94b43](https://github.com/pocket-id/pocket-id/commit/ce94b433d45e022f7f2afaa543327ad25fb3f0e7) by @stonith404)
- show the audit log when it lists a deleted user ([1ba4840](https://github.com/pocket-id/pocket-id/commit/1ba48406712b2d0bdcd068e0219e861071fe9163) by @stonith404)
- show environment variable notices on the configuration page as banners ([5c7b6e0](https://github.com/pocket-id/pocket-id/commit/5c7b6e03211d7297d05d9ebea0e2e9f8b9c74d20) by @stonith404)
- list apps without a launch URL openly when no app can be opened ([f28ee87](https://github.com/pocket-id/pocket-id/commit/f28ee87719d0592ee5c8f94b1ea47c234dc80581) by @stonith404)
- mark the selected appearance option like the other choice cards ([1c6ebfe](https://github.com/pocket-id/pocket-id/commit/1c6ebfe069046a02dba8305d3c3c3abba590f790) by @stonith404)
- serve the stored latest version while it refreshes in the background ([2b3c891](https://github.com/pocket-id/pocket-id/commit/2b3c8916b20f2df30a2654d5807a955b3489dfa2) by @stonith404)
- keep the hash of a link when it asks to sign in first ([31b35f2](https://github.com/pocket-id/pocket-id/commit/31b35f2f1a0285c6a2fce108fed870bbf41916b3) by @stonith404)
- keep setting row icons at the top of rows with long text ([bfe649e](https://github.com/pocket-id/pocket-id/commit/bfe649e583c58be3000b512037d99fda4a5dd857) by @stonith404)
- make enabling LDAP the primary action while it is off ([bf82de5](https://github.com/pocket-id/pocket-id/commit/bf82de5d032183f6c361e11046b70a1a754ba948) by @stonith404)
- require sudo to enrol a passkey when an admin has removed all of theirs ([64b6dea](https://github.com/pocket-id/pocket-id/commit/64b6deaa17bedf1868c28ad1391c893f2d9e2e27) by @stonith404)
- bound SCIM listings so a provider can't page forever or exhaust memory ([309d324](https://github.com/pocket-id/pocket-id/commit/309d3247e0e3c23ffee4596853be784725cfd938) by @stonith404)
- reject signup links while user signups are disabled ([3332057](https://github.com/pocket-id/pocket-id/commit/333205750eb389534f538ca822215e6ff793665b) by @stonith404)
- limit the session duration to between 1 minute and one year ([5267f28](https://github.com/pocket-id/pocket-id/commit/5267f282d14e79324060edfc586c8441a33b5230) by @stonith404)
- delete account data from browser storage once nobody is signed in ([b0f33ca](https://github.com/pocket-id/pocket-id/commit/b0f33ca683240ab3dd6f49412df60e56a5ceb53d) by @stonith404)
- never match javascript: or data: callback URLs against wildcard patterns ([b1f6219](https://github.com/pocket-id/pocket-id/commit/b1f62198ae85089119ad51bc48255b724d70edba) by @stonith404)
- keep S3 listings and deletes inside the storage folder instead of matching keys that share its name ([598ad3c](https://github.com/pocket-id/pocket-id/commit/598ad3ce721e6352853f773e775b976c97b2fe16) by @stonith404)
- show the translated sign-ups closed message for the signup_disabled error ([6b0f302](https://github.com/pocket-id/pocket-id/commit/6b0f30200af333b1030728e9d9fcd1201c7e8fec) by @stonith404)
- build on 32-bit platforms, where the baseline migration version overflowed int ([ccc65b1](https://github.com/pocket-id/pocket-id/commit/ccc65b1f1653d2710144a2e3b652919fe0ca700c) by @stonith404)
- read minified second durations in motion tokens ([b73e012](https://github.com/pocket-id/pocket-id/commit/b73e01240a8353a66b3223679f4c9e18c102d4a6) by @stonith404)
- hide the granted scopes after signing in with the panel layout ([32a848c](https://github.com/pocket-id/pocket-id/commit/32a848c867031061203aa760a52c26ac009b0c89) by @stonith404)
- clarify login code, audit log and device sign-in texts and remove unused strings ([3492cd0](https://github.com/pocket-id/pocket-id/commit/3492cd0598ef83edb45ab23cd6f6fc078d897f12) by @stonith404)
- keep the account page working while the email is not verified yet ([7679ec1](https://github.com/pocket-id/pocket-id/commit/7679ec184d3e82c04bc2923ed96e4a2be20b3118) by @stonith404)
- hide the developers tab until the email is verified ([b76401c](https://github.com/pocket-id/pocket-id/commit/b76401c08235e2b1dcdcafc0c21111083ffc1763) by @stonith404)
- reject unknown members and sort groups stably in the MCP group tools ([d37bdb3](https://github.com/pocket-id/pocket-id/commit/d37bdb3773b8a076fc7092c78a2f108aa6abf620) by @stonith404)
- show an error instead of signing out when Pocket ID is opened over insecure HTTP ([df2b9ec](https://github.com/pocket-id/pocket-id/commit/df2b9eca42bace0fec08f6576ad416df13878e82) by @stonith404)
- make the login code tests pass in CI ([8928949](https://github.com/pocket-id/pocket-id/commit/892894932916aa1472f23ea4d9aae73df324fc48) by @stonith404)
- run the upgrade tool from the cache folder so it works when /tmp is noexec ([9ad7d00](https://github.com/pocket-id/pocket-id/commit/9ad7d000a18c1d3ff7b82b3c8bac74b18e5f7c53) by @stonith404)
- merge custom claims with the same key from several groups ([045f266](https://github.com/pocket-id/pocket-id/commit/045f266249931fa5bc31054b997d748c6b12eb1d) by @stonith404)
- load a user's details again after the group member counts change ([fcebcb4](https://github.com/pocket-id/pocket-id/commit/fcebcb4659b985042236b2e95431800759980d9b) by @stonith404)
- send the login code redirect to same-origin pages outside the app ([f092e6f](https://github.com/pocket-id/pocket-id/commit/f092e6f4d648736a368f4c7855540a308f272b17) by @stonith404)

### Documentation

- point the docs links at the pages of the rewritten docs ([35881c5](https://github.com/pocket-id/pocket-id/commit/35881c539b29259206c4bf82213c840cb8b5a79b) by @stonith404)
- open forms in sheets and pickers in dialogs ([c803e18](https://github.com/pocket-id/pocket-id/commit/c803e188e0bc33d84d6f1330bb7ecbd7b9e2d3f9) by @stonith404)

### Performance Improvements

- drop icons and share root certificates in the FIDO attestation metadata ([85aa0da](https://github.com/pocket-id/pocket-id/commit/85aa0da7cb194d43ebec53e89b23310fe50e7ba1) by @stonith404)

### Other

- build next image for `v*` branches ([3501c9f](https://github.com/pocket-id/pocket-id/commit/3501c9f36507453380f9da71bcaa0aa86b652660) by @stonith404)
- show branch-based version in next builds ([2425fea](https://github.com/pocket-id/pocket-id/commit/2425fea2fc1b5468b7737a3b328f9930664420c6) by @stonith404)
- split the JWT service into feature-owned keys ([3cf63cc](https://github.com/pocket-id/pocket-id/commit/3cf63ccda92ee3ae70f018156d0042fd26cee0ae) by @stonith404)
- move the UI components into a shared @pocket-id/ui package ([eeaaabb](https://github.com/pocket-id/pocket-id/commit/eeaaabbe85d3abb9d9460a10d29dc7383033c0b0) by @stonith404)
- point the e2e export fixture symlink at the backend images ([80533ca](https://github.com/pocket-id/pocket-id/commit/80533ca9389116d3392c845e546ab2fe530863a9) by @stonith404)
- update AAGUIDs ([980b21a](https://github.com/pocket-id/pocket-id/commit/980b21aa2e821d5e74cb602989955136d69c786d) by @pocket-id-bot\[bot\])
- update francis to 0.2.1 ([d675d33](https://github.com/pocket-id/pocket-id/commit/d675d33db8bee30dcaa39f9299d2eb6a45bbf20a) by @stonith404)
- Bump follow-redirects from 1.16.1 to 1.16.2 ([\#1891](https://github.com/pocket-id/pocket-id/pull/1891) by @dependabot\[bot\])
- replace the Lucide icons with Solar ([e9f82ab](https://github.com/pocket-id/pocket-id/commit/e9f82ab5a0cb1d508207833e3ae69edf0cb646b3) by @stonith404)
- shard end-to-end tests across isolated stacks ([865ec86](https://github.com/pocket-id/pocket-id/commit/865ec86e6257e87e4668158c59df2168d2df6eaf) by @stonith404)
- migrate the SQLite test database once per test binary ([5910387](https://github.com/pocket-id/pocket-id/commit/5910387650896c2d2383d4a15236f68fe9113f43) by @stonith404)
- show optional field labels as a subtle Optional caption ([c1fa845](https://github.com/pocket-id/pocket-id/commit/c1fa8459cfb71d9fa6307fa7f8ae648fad32bfd7) by @stonith404)
- accent the selected checkmarks, tab indicator and active nav icons ([02ab042](https://github.com/pocket-id/pocket-id/commit/02ab042ba713fe861677e9f89d893ae6620657c2) by @stonith404)
- remove overwhelming text across the UI ([b61793b](https://github.com/pocket-id/pocket-id/commit/b61793b2101ee14c8846d86e93209c73a37f8891) by @stonith404)
- expect slash-separated paths from filesystem storage listings ([32f2902](https://github.com/pocket-id/pocket-id/commit/32f29022ba8a57b1c3811caba0fc690ccc03064c) by @stonith404)
- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([\#1902](https://github.com/pocket-id/pocket-id/pull/1902) by @dependabot\[bot\])
- add 15-minute login code expiration ([19e2fe8](https://github.com/pocket-id/pocket-id/commit/19e2fe8dda90415aaeb91521a440f8e9bd2ca8be) by @stonith404)
- migrate users, user groups and OIDC clients into modules ([bb8fbcb](https://github.com/pocket-id/pocket-id/commit/bb8fbcbce3d1d9493a26783d2ef3ee5b95a22982) by @stonith404)
- merge the searchable multi-select into the multi-select ([5e96f5e](https://github.com/pocket-id/pocket-id/commit/5e96f5ea9b8e4634d55da403a58e2dc5dd9cc619) by @stonith404)
- wait for the logout delivery when signing a user out everywhere ([6f63071](https://github.com/pocket-id/pocket-id/commit/6f63071c17ea581632cc5a2cb778435d36cdf802) by @stonith404)
- drop the redundant avatar from the user detail header ([1f7484d](https://github.com/pocket-id/pocket-id/commit/1f7484d294485453e7da59e99cba16dc0c28bc10) by @stonith404)
- tighten the detail header spacing below the title and lift the breadcrumb ([5e666f2](https://github.com/pocket-id/pocket-id/commit/5e666f206de9583e72c91146e815e0a6a9821ecd) by @stonith404)
- send only changed fields in frontend updates ([dc48170](https://github.com/pocket-id/pocket-id/commit/dc48170fcf3f95ac7bf34aaf1cea911d16f6d433) by @stonith404)
- generate the OpenAPI spec with fuego from typed handlers instead of swag annotations ([0f19f04](https://github.com/pocket-id/pocket-id/commit/0f19f0463006c9ac6b336a7fc1763e307d3b7066) by @stonith404)
- strip JPEG and PNG metadata without exifremove ([628bec3](https://github.com/pocket-id/pocket-id/commit/628bec3456e19bbd60253ec45e3094bd3d6bec4b) by @stonith404)
- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([\#1911](https://github.com/pocket-id/pocket-id/pull/1911) by @dependabot\[bot\])
- Bump glob from 13.0.6 to 13.0.7 ([\#1907](https://github.com/pocket-id/pocket-id/pull/1907) by @dependabot\[bot\])
- move passkey models and DTOs into the webauthn module ([fe9c0f5](https://github.com/pocket-id/pocket-id/commit/fe9c0f5ef489fd17f8cf657adb953a2b6b66db06) by @stonith404)
- migrate custom claims into a module ([ad2b6ca](https://github.com/pocket-id/pocket-id/commit/ad2b6ca2aeac38b9f75c3271dd3621dd63f38108) by @stonith404)
- migrate application assets into a module ([7eb0504](https://github.com/pocket-id/pocket-id/commit/7eb0504eddfae613f7642e7b42930f717e8fa37b) by @stonith404)
- move the application configuration endpoints and DTOs into the appconfig package ([ad2de65](https://github.com/pocket-id/pocket-id/commit/ad2de651ab78f70e30e391417d87cdd5b52a5c60) by @stonith404)
- migrate the e2e test endpoints into a module ([240dd04](https://github.com/pocket-id/pocket-id/commit/240dd04348c9cdae06c639c428d4cb477aa209b5) by @stonith404)
- move export and import into a backup package ([42d8556](https://github.com/pocket-id/pocket-id/commit/42d85562b04c7952731d501f4c9549e8cc55e260) by @stonith404)
- move the remaining cron jobs into the packages they belong to ([979a83c](https://github.com/pocket-id/pocket-id/commit/979a83cbd2fd6201deb3ab0eac25088ac856a824) by @stonith404)
- register the healthcheck route in the router and remove the controller package ([835c4bc](https://github.com/pocket-id/pocket-id/commit/835c4bc88808e4599c5f9277cb14b204f526f6e6) by @stonith404)
- move the database storage model into the storage package ([10389b3](https://github.com/pocket-id/pocket-id/commit/10389b38f0928305dc0a6ea44b60d63e243bb149) by @stonith404)
- remove unused utils ([a43ba39](https://github.com/pocket-id/pocket-id/commit/a43ba39772bba4cebebb24eaf9a0f546f0198cb1) by @stonith404)
- move the authenticator metadata helpers into the webauthn module ([ed65ea2](https://github.com/pocket-id/pocket-id/commit/ed65ea2e78945fd62f6bcd7d3a28e1accfb99ad4) by @stonith404)
- move the IP range helpers into the iplocation package ([e19220f](https://github.com/pocket-id/pocket-id/commit/e19220f4cfdd952e6fa7d3e1145e47ebd0390728) by @stonith404)
- inline the JWT claims helper into the claim mappings preview ([46d6e45](https://github.com/pocket-id/pocket-id/commit/46d6e45fe31d941b5fa33d65d88d4ef404fa287f) by @stonith404)
- move the duration formatting into the one-time access module ([3ef6da7](https://github.com/pocket-id/pocket-id/commit/3ef6da70c358f1d592e5e984bc9c899c168ddb52) by @stonith404)
- move the confirmation prompt into the cmds package ([7641970](https://github.com/pocket-id/pocket-id/commit/7641970683d8eb1c50b610679839a91dc6b8f6d2) by @stonith404)
- create the e2e test module with the other modules ([82d5838](https://github.com/pocket-id/pocket-id/commit/82d5838199d30dee4ca3b286d7b193d65d7a3538) by @stonith404)
- lint the e2e test module ([8cb0fae](https://github.com/pocket-id/pocket-id/commit/8cb0fae5060373f9d7019ccf8eb723adfbf94e77) by @stonith404)
- update e2e tests for OIDC client notes ([05ac954](https://github.com/pocket-id/pocket-id/commit/05ac95461934f1b7a395731fde96d3a8ef599797) by @stonith404)
- remove the app config upgrade code ([f99928c](https://github.com/pocket-id/pocket-id/commit/f99928ce7ff0f2ef0b8452ae746a076fd274b584) by @stonith404)
- remove the signup token upgrade code ([9092d21](https://github.com/pocket-id/pocket-id/commit/9092d21b31f6e89d3e8aceada522f37cac134781) by @stonith404)
- remove the stored file upgrade code ([77a92e8](https://github.com/pocket-id/pocket-id/commit/77a92e84875c69da1fcee227174b573dad7cd3c3) by @stonith404)
- replace golang-migrate with a goose baseline ([f3c4bd5](https://github.com/pocket-id/pocket-id/commit/f3c4bd5631996d911065fd6b9e827b50dfcc4673) by @stonith404)
- default invalid sort directions to ascending for custom sorted columns ([8d8fedb](https://github.com/pocket-id/pocket-id/commit/8d8fedbe4d13547a9cebb39e7cf409b616c42e62) by @stonith404)
- declare public and authenticated routes through the access argument ([89f41e6](https://github.com/pocket-id/pocket-id/commit/89f41e68061539477903c9a07c52ea6a0d0ba1b9) by @stonith404)
- overlap the e2e image build with job setup and start shards in parallel ([05c23e4](https://github.com/pocket-id/pocket-id/commit/05c23e4475e27dcd644f80d805f6dc20d7db5ccb) by @stonith404)
- only accept the status of the current save in the unsaved-changes helper ([db8d798](https://github.com/pocket-id/pocket-id/commit/db8d7980b3904b37677e50c07a89d5b74c51007e) by @stonith404)
- run the e2e suite over HTTPS with device-bound sessions ([db4795c](https://github.com/pocket-id/pocket-id/commit/db4795c1a12da96b2c530857e479926cf276987d) by @stonith404)
- match the typographic apostrophes in the sign-in texts ([691d63b](https://github.com/pocket-id/pocket-id/commit/691d63b5476b3dde9cc09aff23fcf57ff2c27ed5) by @stonith404)
- store UI messages as ICU MessageFormat for real plural forms ([4c12293](https://github.com/pocket-id/pocket-id/commit/4c12293f03bdfeb12499d02850a96359d2ab2636) by @stonith404)
- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([\#1920](https://github.com/pocket-id/pocket-id/pull/1920) by @dependabot\[bot\])
- fix wrong test path of dependabot ([e23295c](https://github.com/pocket-id/pocket-id/commit/e23295c3a1c4dc4dd34553cdbc5c4d687fa765ef) by @stonith404)
- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([\#1925](https://github.com/pocket-id/pocket-id/pull/1925) by @dependabot\[bot\])
- update codeowners file with correct maintainer team name ([51fbc2e](https://github.com/pocket-id/pocket-id/commit/51fbc2ed354c0b5c5d93ba1d9184b10adc33b50a) by @kmendell)
- pin upgrade tool v3.2.1 ([a4bed7d](https://github.com/pocket-id/pocket-id/commit/a4bed7d06f0797f967de4e11ddfea0547c47d5cd) by @stonith404)
- update export fixture for session-bound interactions ([73bbe33](https://github.com/pocket-id/pocket-id/commit/73bbe338dd51dc2bb6ccefa02fb66a842b0fef42) by @stonith404)
- wait for device login decisions with a Francis signal instead of polling ([7017935](https://github.com/pocket-id/pocket-id/commit/70179353b1a2ed283b8cce196e6be219242e6d38) by @stonith404)
- bump golangci-lint to v2.15.0 ([9802cec](https://github.com/pocket-id/pocket-id/commit/9802ceccb8bdeb8f190423dbd0240d8eaa884e35) by @stonith404)
- stop bumping group timestamps on membership changes ([ced2027](https://github.com/pocket-id/pocket-id/commit/ced202709334392225dc29a2af8f46874d8eab4a) by @stonith404)
- pin upgrade tool v3.4.0 ([3831433](https://github.com/pocket-id/pocket-id/commit/3831433b9e45f1f344119a3610868f57839e1846) by @stonith404)
- add the application asset rows to the example export ([e7c76c6](https://github.com/pocket-id/pocket-id/commit/e7c76c607cb1013fa83288121806378522cc9b95) by @stonith404)
- include the symlinked application assets in the example import archive ([debe7eb](https://github.com/pocket-id/pocket-id/commit/debe7eba1378e0442507905679583732a7d58d4d) by @stonith404)
- update francis to 0.3.0 ([\#1939](https://github.com/pocket-id/pocket-id/pull/1939) by @ItalyPaleAle)
- take the version only from the backend ([ecb2045](https://github.com/pocket-id/pocket-id/commit/ecb204591b28363b55e4bbae593c435ee5c274d6) by @stonith404)
- remove the spaces and dashes hint from the login code page ([56889ce](https://github.com/pocket-id/pocket-id/commit/56889ce50df931ff425e980222cfa543737a7960) by @stonith404)
- format the Helm chart ([df7a3ac](https://github.com/pocket-id/pocket-id/commit/df7a3ac931396a65b59de1fa752dfbda975aee59) by @stonith404)
- cover the device code switch and scope icons in e2e ([f099885](https://github.com/pocket-id/pocket-id/commit/f099885ed4ba4f85229bfd0294b597b3f207d8ec) by @stonith404)
- upgrade the Pocket ID upgrade tool to v3.5.0 ([aff5cdd](https://github.com/pocket-id/pocket-id/commit/aff5cdd9e3acc68e6a9260de0ac570d894b37a2a) by @stonith404)
- bump engine.io from 6.6.10 to 6.6.13 ([\#1942](https://github.com/pocket-id/pocket-id/pull/1942) by @dependabot\[bot\])
- expect the translated email verification message on the interaction error page ([6f721dc](https://github.com/pocket-id/pocket-id/commit/6f721dc7eb108888f2574e0dbdd74c3125311acd) by @stonith404)
- upgrade the Pocket ID upgrade tool to v3.6.0 ([1674455](https://github.com/pocket-id/pocket-id/commit/16744559f7b840b9fa1c291603b1064182c19673) by @stonith404)
- upgrade the Pocket ID upgrade tool to v3.8.0 ([3e61e17](https://github.com/pocket-id/pocket-id/commit/3e61e17c01d1af6741e2829adbeb99b7380d7bc7) by @stonith404)
- add the user preferences to the example export ([22da0d6](https://github.com/pocket-id/pocket-id/commit/22da0d64cead4029ae6b72a1e654ee50d017af55) by @stonith404)
- start each SMTP sink on a free port so parallel shards don't collide ([7db197f](https://github.com/pocket-id/pocket-id/commit/7db197f1cd9d5897045ae2d8bbfa5356a9dbdf7a) by @stonith404)
- upgrade the Pocket ID upgrade tool to v3.9.0 ([56e84ae](https://github.com/pocket-id/pocket-id/commit/56e84ae4bfbad8723eb2f5ff3a8cf3e0df18b21a) by @stonith404)
- check the sign-up heading instead of the removed passkey hint ([26d408c](https://github.com/pocket-id/pocket-id/commit/26d408c1a91f10b7ceb172a548ad6307951487a4) by @stonith404)
- switch whatwg-url to its new module path ([eceb765](https://github.com/pocket-id/pocket-id/commit/eceb76503aa540de09259cfd596e6ce8293972a6) by @stonith404)
- update dependencies ([7ac5a89](https://github.com/pocket-id/pocket-id/commit/7ac5a89ffc7067e1894051150194211cfb000344) by @stonith404)
- remove the vite peer dependency override ([c75466f](https://github.com/pocket-id/pocket-id/commit/c75466f14f0d80146f77a908d77603ba32146386) by @stonith404)
- reduce the frontend bundle size ([984bead](https://github.com/pocket-id/pocket-id/commit/984bead61f8b596a88bbd07d2d1293e7b4c61858) by @stonith404)
- update major dependencies ([ffc4fda](https://github.com/pocket-id/pocket-id/commit/ffc4fda4882d5dc4c473ff0de2211819b62238fb) by @stonith404)
- cover verifying the email from the account page ([5b21782](https://github.com/pocket-id/pocket-id/commit/5b21782146e013e79cdb4bab4a13f91cc67177cd) by @stonith404)
- upgrade the Pocket ID upgrade tool to v3.10.0 ([28e20f0](https://github.com/pocket-id/pocket-id/commit/28e20f09d0810781db1438c30a31cc22f75f5ecb) by @stonith404)
- ignore the audit log stream cursor when comparing exports ([757f9df](https://github.com/pocket-id/pocket-id/commit/757f9df9515d81e1596017d8f2426f7208b2ae99) by @stonith404)
- mock API errors as problem details ([6b46c18](https://github.com/pocket-id/pocket-id/commit/6b46c18b80878c896e3b8c536e2a8e6410010bab) by @stonith404)
- wait for Postgres to accept TCP connections ([5534279](https://github.com/pocket-id/pocket-id/commit/5534279bc75b020d55428c9c091954d17dd8aab0) by @stonith404)
- upgrade the Pocket ID upgrade tool to v3.11.0 ([f24b296](https://github.com/pocket-id/pocket-id/commit/f24b2961627d3e5a43d9877c2f1e17394656ae17) by @stonith404)
- publish a next Helm chart with every next image ([7c74cb2](https://github.com/pocket-id/pocket-id/commit/7c74cb2cac335016fbfc7e528bb22f6bccc1ff71) by @stonith404)
- derive a separate HS256 key for each kind of internal token ([\#1958](https://github.com/pocket-id/pocket-id/pull/1958) by @ItalyPaleAle)
- upgrade the Pocket ID upgrade tool to v3.12.0 ([6edf0d1](https://github.com/pocket-id/pocket-id/commit/6edf0d1ce9a6b29fd0c926fbf01d5c6e9ad5f984) by @stonith404)
- stop tracking the sign-in again preview page ([97753bf](https://github.com/pocket-id/pocket-id/commit/97753bf1421e7aee7f71d87a1b4f96c8e4cc8116) by @stonith404)
- list groups before admin privileges when adding a user ([d1b61ac](https://github.com/pocket-id/pocket-id/commit/d1b61acdef95d64e48d3daa89950534d9a0d425c) by @stonith404)
- drop the default groups helper text ([c56f539](https://github.com/pocket-id/pocket-id/commit/c56f53979fc5abe20e4c0061f1ebbfbc35cb8f96) by @stonith404)
- wait for audit log entries to settle on the shared Postgres server ([af6d15c](https://github.com/pocket-id/pocket-id/commit/af6d15c3e732330d21c0f43f7e4959202943b397) by @stonith404)
- find the group removal toast by its text in the SCIM spec ([f9db38d](https://github.com/pocket-id/pocket-id/commit/f9db38dcff84777d5928e9a205a4c2a2a1532672) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.19.3...v3.0.0
## v2.19.2

### Other

- remove question issue template ([b023bc3](https://github.com/pocket-id/pocket-id/commit/b023bc3d57adbe1f0bf087c3171d7ced58db9991) by @stonith404)
- bump react-email ([5953b14](https://github.com/pocket-id/pocket-id/commit/5953b14b24a24064317ded4c9c799075b2c0e776) by @stonith404)
- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([\#1872](https://github.com/pocket-id/pocket-id/pull/1872) by @dependabot\[bot\])
- update vulnerable dependencies ([32c4d7f](https://github.com/pocket-id/pocket-id/commit/32c4d7f7a4853b503752d00163074aa4440ae297) by @stonith404)
- add OSS Scanner Dockerfile and threat model ([166d84f](https://github.com/pocket-id/pocket-id/commit/166d84f8182957e04b2823debdb0190c61e37938) by @stonith404)
- update francis to 0.2.0 ([\#1879](https://github.com/pocket-id/pocket-id/pull/1879) by @ItalyPaleAle)
- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([\#1887](https://github.com/pocket-id/pocket-id/pull/1887) by @dependabot\[bot\])
- release v2 patches from the v2 branch ([38f5bfb](https://github.com/pocket-id/pocket-id/commit/38f5bfb9c03712b2b8e38e5be4ee518f733c0b8a) by @Elias Schneider)
- update francis to 0.2.1 ([755e9e8](https://github.com/pocket-id/pocket-id/commit/755e9e84a4355517179fb0282e00ebf8117633ce) by @Elias Schneider)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.19.1...v2.19.2
## v2.19.1

### Bug Fixes

- bump go to v1.27.3, alpine to 3.24.3 and distroless to debian13 ([ec14aa2](https://github.com/pocket-id/pocket-id/commit/ec14aa22af23324f1820adec1e70fb67c5554156) by @kmendell)

### Other

- Bump vite-plus from 1.1.0 to 1.3.0 ([274977c](https://github.com/pocket-id/pocket-id/commit/274977cf733039f280459de46d2de2e596696d2b) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.19.0...v2.19.1
## v2.19.0

### Features

- add configurable login notification modes ([\#1813](https://github.com/pocket-id/pocket-id/pull/1813) by @stonith404)
- make my apps searchable and sortable ([9c0c304](https://github.com/pocket-id/pocket-id/commit/9c0c304d59369db8370db96cd629a3394f33e5a7) by @stonith404)
- add ability to override SSRF protection with `OUTBOUND_ALLOWED_HOSTS_*` ([3ffe013](https://github.com/pocket-id/pocket-id/commit/3ffe013886a9af9e60090a1ddbf8cb399a55b948) by @stonith404)
- use WebAuthn recommended passkey algorithms ([\#1841](https://github.com/pocket-id/pocket-id/pull/1841) by @michaelbeaumont)
- add ability to force email verification ([\#1837](https://github.com/pocket-id/pocket-id/pull/1837) by @stonith404)
- add ability to deselect scopes on authorization ([f81d62c](https://github.com/pocket-id/pocket-id/commit/f81d62c16ceba0e0130ff210d663775068f1a0a8) by @stonith404)

### Bug Fixes

- prevent DN collisions from assigning another user's privileges ([be45b1c](https://github.com/pocket-id/pocket-id/commit/be45b1c9a3df571b8b8caa33c888e31d0f83096e) by @stonith404)
- remove distracting tab switch animation ([69065e7](https://github.com/pocket-id/pocket-id/commit/69065e7cf009b4ac99b5fbc6a11dd6d919560f0a) by @stonith404)
- export from SQLite fails to import into Postgres because of mismatched schemas ([8ab3dd4](https://github.com/pocket-id/pocket-id/commit/8ab3dd437b3c43371d542ef90f4ec32602f34c42) by @stonith404)
- limit upload size for profile pictures and application images ([\#1819](https://github.com/pocket-id/pocket-id/pull/1819) by @IonBazan)
- prevent email enumeration via one-time access email request ([ade5520](https://github.com/pocket-id/pocket-id/commit/ade55206b865042d038e7c5e314eccccdded7197) by @stonith404)
- rate limit updating the own account to slow down user enumeration ([226648c](https://github.com/pocket-id/pocket-id/commit/226648c7b2ced55d3084366a6297472942b414db) by @stonith404)
- reject cross-origin state-changing requests ([d31e3e1](https://github.com/pocket-id/pocket-id/commit/d31e3e12866d9c404d6c8323171fe01d80eb83dd) by @stonith404)
- limit LDAP profile picture downloads to 2 MB ([d8ca4b6](https://github.com/pocket-id/pocket-id/commit/d8ca4b67525f3d656bd5a917af52d5849bd23d94) by @stonith404)
- remove unused oidc client `/meta` endpoint ([a58ccea](https://github.com/pocket-id/pocket-id/commit/a58ccea6cec3aaa17a643921c5df461fc0886320) by @stonith404)
- only return minimal client metadata for public interaction endpoint ([03fc844](https://github.com/pocket-id/pocket-id/commit/03fc844d055437e1391b29cdda0b28c8c94e6bdb) by @stonith404)
- prefix audit log event translation keys to separate them from UI strings ([c7a7bce](https://github.com/pocket-id/pocket-id/commit/c7a7bce426b7abae55613c526ca6dd43fe6b1bdc) by @stonith404)
- push group removals made on the user page to SCIM ([\#1830](https://github.com/pocket-id/pocket-id/pull/1830) by @jayhemnani9910)
- push group removals if user gets deleted to SCIM ([d7f58e5](https://github.com/pocket-id/pocket-id/commit/d7f58e5a33f0df528a0df59c63d86e41ffd2578f) by @stonith404)
- fallback to username if chars in name are not supported for avatars ([e2cacac](https://github.com/pocket-id/pocket-id/commit/e2cacac193968e4fd49b19f5cc62b0cfd9bbfef8) by @stonith404)
- keep integer custom claim values exact in ID tokens and userinfo ([\#1829](https://github.com/pocket-id/pocket-id/pull/1829) by @jayhemnani9910)
- push users disabled by the LDAP sync to SCIM ([\#1834](https://github.com/pocket-id/pocket-id/pull/1834) by @jayhemnani9910)
- skip LDAP users without an email instead of failing the whole sync ([\#1835](https://github.com/pocket-id/pocket-id/pull/1835) by @jayhemnani9910)
- send the API key expiration email again after a renewal ([\#1847](https://github.com/pocket-id/pocket-id/pull/1847) by @jayhemnani9910)
- find user groups by their friendly name in the admin search ([\#1854](https://github.com/pocket-id/pocket-id/pull/1854) by @choksi2212)
- keep login notification and email verification settings on upgrade ([6b9aba1](https://github.com/pocket-id/pocket-id/commit/6b9aba173572aa1ea79a6157e77da3169a3754d8) by @stonith404)

### Documentation

- update README screenshots ([ed45102](https://github.com/pocket-id/pocket-id/commit/ed45102da12110c03ceebb3c9730a68d422f8cfb) by @stonith404)

### Other

- update AAGUIDs ([\#1811](https://github.com/pocket-id/pocket-id/pull/1811) by @pocket-id-bot\[bot\])
- Bump sharp from 0.35.4 to 0.35.5 ([\#1818](https://github.com/pocket-id/pocket-id/pull/1818) by @dependabot\[bot\])
- Bump source-map-js from 1.2.1 to 1.2.2 ([\#1817](https://github.com/pocket-id/pocket-id/pull/1817) by @dependabot\[bot\])
- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([\#1826](https://github.com/pocket-id/pocket-id/pull/1826) by @dependabot\[bot\])
- resolve golangci-lint failures ([1bd6f00](https://github.com/pocket-id/pocket-id/commit/1bd6f006c8b92092641a6f1960e966c3cb6b999a) by @stonith404)
- authorize API routes with per-endpoint scopes ([\#1823](https://github.com/pocket-id/pocket-id/pull/1823) by @stonith404)
- use crowdin github actions to sync translations ([4416b0c](https://github.com/pocket-id/pocket-id/commit/4416b0c2489119f1eb37fda938951e9bf8ad61f0) by @stonith404)
- combine CI checks into a single workflow file ([74e08f0](https://github.com/pocket-id/pocket-id/commit/74e08f0253cb619061d74dbeab2895e67d45d54e) by @stonith404)
- add missing `cache-dependency-path` to go setup ([b0b09ce](https://github.com/pocket-id/pocket-id/commit/b0b09ce6cdbd3f4667389194272a6f7ee876d00b) by @stonith404)
- add gofmt to stage hook ([54f28f8](https://github.com/pocket-id/pocket-id/commit/54f28f86d09dfbd8dc10702c893ac38a91f79a4f) by @stonith404)
- update Fosite ([fd7951f](https://github.com/pocket-id/pocket-id/commit/fd7951f70efe0cb4dcaa182956b73e4ab26c543a) by @stonith404)
- move shared files into `.github` repo ([3355b65](https://github.com/pocket-id/pocket-id/commit/3355b656b5e0eadbfa50089d741d0bd34a16ffb0) by @stonith404)
- update golangci-lint ([\#1833](https://github.com/pocket-id/pocket-id/pull/1833) by @ItalyPaleAle)
- upgrade francis to 0.1.1 ([\#1838](https://github.com/pocket-id/pocket-id/pull/1838) by @ItalyPaleAle)
- upgrade Fosite ([a7f5d80](https://github.com/pocket-id/pocket-id/commit/a7f5d80aea7e6bf76c9e8e207857a315f4441a2f) by @stonith404)
- fix flaky unit test ([5bf7e1d](https://github.com/pocket-id/pocket-id/commit/5bf7e1d2629788dd520a69a5d87d906293d2d58e) by @stonith404)
- run CI checks on `v*` branches as well ([80a504b](https://github.com/pocket-id/pocket-id/commit/80a504b454f273efea6b692857f1ceb6a34b2e7f) by @stonith404)
- remove unused issuer check from refresh token API validation ([03cab69](https://github.com/pocket-id/pocket-id/commit/03cab69d6bf50bbaf0d0255373b3c8362547bce0) by @stonith404)
- upgrade Fosite ([6b6ef9a](https://github.com/pocket-id/pocket-id/commit/6b6ef9ad004faa8453470293215f9a0424743d84) by @stonith404)
- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([\#1851](https://github.com/pocket-id/pocket-id/pull/1851) by @dependabot\[bot\])
- update AAGUIDs ([\#1856](https://github.com/pocket-id/pocket-id/pull/1856) by @pocket-id-bot\[bot\])
- restore the PR template in the repo so the PR quality check can read it ([09d4da8](https://github.com/pocket-id/pocket-id/commit/09d4da81a9553561dfeb7cec8a9f5808460fb127) by @stonith404)
- Bump follow-redirects from 1.16.0 to 1.16.1 ([\#1862](https://github.com/pocket-id/pocket-id/pull/1862) by @dependabot\[bot\])
- bump Fosite ([b352c81](https://github.com/pocket-id/pocket-id/commit/b352c81c387b0df049ca7b448f4f5b70f2f79b3f) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.18.0...v2.19.0
## v2.18.0

### Features

- display passkey setup page for users coming from the login page ([4d2a5e4](https://github.com/pocket-id/pocket-id/commit/4d2a5e423e0038728344c4fef860b88591e1777b) by @stonith404)
- add ability to search and select icons from selfh.st ([\#1807](https://github.com/pocket-id/pocket-id/pull/1807) by @stonith404)
- pin table row actions and add them to details pages ([3e201b5](https://github.com/pocket-id/pocket-id/commit/3e201b5bb254b8acaa7ae8bfafe6584723d685f5) by @stonith404)

### Other

- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([\#1805](https://github.com/pocket-id/pocket-id/pull/1805) by @dependabot\[bot\])
- add project_id to crowdin.yml ([5560060](https://github.com/pocket-id/pocket-id/commit/556006074cc8e05a753c593669a31aa353a24793) by @stonith404)
- upgrade to SvelteKit 3 ([10efd16](https://github.com/pocket-id/pocket-id/commit/10efd1647c9cc3e83b247d4879587d9d74d80b16) by @stonith404)
- fix vulnerable dependency versions ([c968123](https://github.com/pocket-id/pocket-id/commit/c9681234dd95c1f3e91c83b9ed01f09b44910df1) by @stonith404)
- add vite-plus as node toolchain ([\#1806](https://github.com/pocket-id/pocket-id/pull/1806) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.17.0...v2.18.0
## v2.17.0

### Features

- add FRANCIS_HOST to connect to a standalone Francis runtime ([\#1768](https://github.com/pocket-id/pocket-id/pull/1768) by @ItalyPaleAle)
- add OIDC back-channel logout ([\#1734](https://github.com/pocket-id/pocket-id/pull/1734) by @alecrubin)
- restore old behavior of automatically creating client secret ([d259a15](https://github.com/pocket-id/pocket-id/commit/d259a151318bc4a126d3433386afab591f65f778) by @stonith404)
- redesign OIDC client details page ([e588e3f](https://github.com/pocket-id/pocket-id/commit/e588e3fc5dcbdd666b15e4017bae40602148cd65) by @stonith404)
- add support Cloudflare location headers ([1a91eaa](https://github.com/pocket-id/pocket-id/commit/1a91eaa98c9f6839770c54a93f5f5d0eafb1f290) by @stonith404)
- update authorization animation slightly ([1f67bb7](https://github.com/pocket-id/pocket-id/commit/1f67bb749313d482ff902eabf8b997e1167c97c8) by @stonith404)
- make page transitions smoother and faster ([9c926bd](https://github.com/pocket-id/pocket-id/commit/9c926bd66f96b7667f9c3f78fe8d036504bfa99a) by @stonith404)

### Bug Fixes

- typo in fallback error message in interaction error page ([\#1776](https://github.com/pocket-id/pocket-id/pull/1776) by @samuelQUANSAH)
- handle localStorage not enabled gracefully ([\#1786](https://github.com/pocket-id/pocket-id/pull/1786) by @ItalyPaleAle)
- add 1min grace period to refresh token invalidation ([b2d4fae](https://github.com/pocket-id/pocket-id/commit/b2d4faebf703756f0afdc26cf910b58f9c2557fe) by @stonith404)
- use URI validation message for API resources ([0235984](https://github.com/pocket-id/pocket-id/commit/02359840f21b7c4ee0293fd2125b5bff1a117560) by @stonith404)

### Documentation

- add missing swaggertype ([77a597d](https://github.com/pocket-id/pocket-id/commit/77a597dc4c45da23f783785642f1ad5b56865841) by @stonith404)

### Other

- use Pocket ID as identity for automated commits ([5086ece](https://github.com/pocket-id/pocket-id/commit/5086ece8db13c89f8dba838aa16e7e83c00af8e1) by @stonith404)
- update AAGUIDs ([\#1771](https://github.com/pocket-id/pocket-id/pull/1771) by @pocket-id-bot\[bot\])
- pin all GH Actions to a specific SHA ([\#1772](https://github.com/pocket-id/pocket-id/pull/1772) by @ItalyPaleAle)
- Bump the "all-dependencies" group with 1 update across multiple ecosystems ([\#1780](https://github.com/pocket-id/pocket-id/pull/1780) by @dependabot\[bot\])
- update AAGUIDs ([\#1788](https://github.com/pocket-id/pocket-id/pull/1788) by @pocket-id-bot\[bot\])
- upgrade Francis to 0.1.0 ([\#1787](https://github.com/pocket-id/pocket-id/pull/1787) by @ItalyPaleAle)
- add Vercel OSS Program badge ([fd478ff](https://github.com/pocket-id/pocket-id/commit/fd478ffa81d41e79ead46dfb8a23a4780f52f5c7) by @kmendell)
- bring `database.json` up-to-date ([642ccc8](https://github.com/pocket-id/pocket-id/commit/642ccc80d399af1100bbcf334f29f893a3270f87) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.16.0...v2.17.0
## v2.16.0

### Features

- update the design of the email templates ([3249b0d](https://github.com/pocket-id/pocket-id/commit/3249b0dc8c00220b74e1008f94812cc02f6313c1) by @stonith404)

### Bug Fixes

- loading indicator not visible ([4ba2899](https://github.com/pocket-id/pocket-id/commit/4ba28992ff496caa20b6abe6f614eeb1fa777469) by @stonith404)
- login with Yubikey not working in some Safari browsers ([4858db3](https://github.com/pocket-id/pocket-id/commit/4858db3bb4cf6619cad8682da61f0e793f24874c) by @stonith404)

### Other

- upgrade git cliff version ([98f9e39](https://github.com/pocket-id/pocket-id/commit/98f9e39785ae913d65ab3ad3523feaf907d3686e) by @stonith404)
- update francis to rc7 ([\#1769](https://github.com/pocket-id/pocket-id/pull/1769) by @ItalyPaleAle)
- include frontend dependencies in SBOM ([5a1c6f0](https://github.com/pocket-id/pocket-id/commit/5a1c6f0547f779175107d31ea13d4f24000a1a65) by @stonith404)
- include SBOMs for binaries ([8fe53ed](https://github.com/pocket-id/pocket-id/commit/8fe53ed42c522717c8c69612cc700e195b8ab2ea) by @stonith404)
- replace local release script with action ([ba246e6](https://github.com/pocket-id/pocket-id/commit/ba246e61465378bc11571fcc77ca01c936fda174) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.15.0...v2.16.0
## v2.15.0

### Bug Fixes

- Update de.json Translation ([#1705](https://github.com/pocket-id/pocket-id/pull/1705) by @tw-)
- show long login code button regardless where the user is coming from ([059d45d](https://github.com/pocket-id/pocket-id/commit/059d45d50ed9e6b1229295ab9ccb9d566d3910fe) by @stonith404)
- make sorting of strings case insensitive ([3657012](https://github.com/pocket-id/pocket-id/commit/3657012f93e442327bdf11a36bd31acc26410803) by @stonith404)
- trim values loaded from _FILE env vars in AppConfig ([#1741](https://github.com/pocket-id/pocket-id/pull/1741) by @ItalyPaleAle)
- serve bundled logo if no custom logo is set ([#1748](https://github.com/pocket-id/pocket-id/pull/1748) by @ItalyPaleAle)
- add missing `await` to catch redirect invalid URL errors ([fd99a6b](https://github.com/pocket-id/pocket-id/commit/fd99a6b74207d1291bfd975c33d632d2f5ed9fd0) by @stonith404)
- limit JPG and PNG pixels to prevent decompression bomb ([5cbacd8](https://github.com/pocket-id/pocket-id/commit/5cbacd81e67f8bb7340f01d0416524f4d48adb78) by @stonith404)
- show more user friendly error page for authorize interaction failures ([81cb290](https://github.com/pocket-id/pocket-id/commit/81cb290bed57b7fc84b9102262ff3192ce9fae3e) by @stonith404)
- don't auto submit OAuth device codes ([43c0b79](https://github.com/pocket-id/pocket-id/commit/43c0b797fd7f3914b759a173a4518bed399e8de7) by @stonith404)
- prevent PAR requirement bypass via conflicting request parameters ([2084dff](https://github.com/pocket-id/pocket-id/commit/2084dffd8d4a569d86f058376a1caa72a8755571) by @stonith404)
- German translations for client secrets ([#1759](https://github.com/pocket-id/pocket-id/pull/1759) by @darioackermann)
- preserve AAGUID icon hashes on Windows ([b816360](https://github.com/pocket-id/pocket-id/commit/b8163605acbdcf08772dc77582fcb48be1158906) by @stonith404)
- default profile picture empty if username contains only one char ([4edfaf6](https://github.com/pocket-id/pocket-id/commit/4edfaf622a8f7c05b19f3fb4cc07cbe6984c7df9) by @stonith404)

### Documentation

- update AI Usage Policy ([d9e9df9](https://github.com/pocket-id/pocket-id/commit/d9e9df9960714f588ec65201afdde1cef26b0b9a) by @stonith404)
- update PR template ([cad8b68](https://github.com/pocket-id/pocket-id/commit/cad8b68abc3eecd56a22a84aa897fe54c8deae66) by @stonith404)

### Features

- show admin UI warning for SQLite on networked filesystem ([#1713](https://github.com/pocket-id/pocket-id/pull/1713) by @ItalyPaleAle)
- list allowed groups when hovering over allowed group count ([#1671](https://github.com/pocket-id/pocket-id/pull/1671) by @kmendell)
- add explicit public keys for federated client credentials ([#1702](https://github.com/pocket-id/pocket-id/pull/1702) by @ItalyPaleAle)
- use HS256 for Pocket ID's own session tokens + fixes ([#1733](https://github.com/pocket-id/pocket-id/pull/1733) by @ItalyPaleAle)
- replace individual save buttons with single "unsaved changes bar" ([#1757](https://github.com/pocket-id/pocket-id/pull/1757) by @stonith404)
- include passkey icons based on AAGUID ([#1756](https://github.com/pocket-id/pocket-id/pull/1756) by @michaelbeaumont)

### Other

- Bump the "all-dependencies" group with 2 updates across multiple ecosystems ([#1711](https://github.com/pocket-id/pocket-id/pull/1711) by @dependabot[bot])
- add Hungarian language files ([dd2fc67](https://github.com/pocket-id/pocket-id/commit/dd2fc67c87c098632e7b915b6079b202df5d6f55) by @stonith404)
- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([#1725](https://github.com/pocket-id/pocket-id/pull/1725) by @dependabot[bot])
- update Go to `v1.27.0` ([f235104](https://github.com/pocket-id/pocket-id/commit/f235104aed02ea5aa2ff3e05c03fc151b34e0191) by @stonith404)
- update golangci-lint version ([6ff9a5b](https://github.com/pocket-id/pocket-id/commit/6ff9a5ba7eb995a8db166ebfb119799325085a8e) by @stonith404)
- update Francis to rc.2 ([#1728](https://github.com/pocket-id/pocket-id/pull/1728) by @ItalyPaleAle)
- upgrade jwx to v4 ([#1730](https://github.com/pocket-id/pocket-id/pull/1730) by @ItalyPaleAle)
- Bump google.golang.org/grpc from 1.83.0 to 1.83.1 in /backend ([#1736](https://github.com/pocket-id/pocket-id/pull/1736) by @dependabot[bot])
- update Francis to rc.5 ([#1738](https://github.com/pocket-id/pocket-id/pull/1738) by @ItalyPaleAle)
- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([#1739](https://github.com/pocket-id/pocket-id/pull/1739) by @dependabot[bot])
- update Francis to rc.6 ([#1745](https://github.com/pocket-id/pocket-id/pull/1745) by @ItalyPaleAle)
- Bump adm-zip from 0.6.0 to 0.6.1 ([#1747](https://github.com/pocket-id/pocket-id/pull/1747) by @dependabot[bot])
- update AAGUIDs ([#1751](https://github.com/pocket-id/pocket-id/pull/1751) by @github-actions[bot])
- Bump the "all-dependencies" group with 2 updates across multiple ecosystems ([#1742](https://github.com/pocket-id/pocket-id/pull/1742) by @dependabot[bot])
- update vulnerable packages ([1ee34fd](https://github.com/pocket-id/pocket-id/commit/1ee34fddea9bfe1f08709387ec3186a792707c29) by @stonith404)
- upgrade alpine packages on image build ([d2c2cda](https://github.com/pocket-id/pocket-id/commit/d2c2cdaa5d7f87541dcee69d7f6c57ad22a8bf09) by @stonith404)
- Bump the "all-dependencies" group with 2 updates across multiple ecosystems ([#1760](https://github.com/pocket-id/pocket-id/pull/1760) by @dependabot[bot])
- fix type checks ([c22003f](https://github.com/pocket-id/pocket-id/commit/c22003f6deff96482192d055a5e1c96e5991fcad) by @stonith404)
- Bump go.opentelemetry.io/otel/exporters/zipkin from 1.44.0 to 1.45.0 in /backend ([#1765](https://github.com/pocket-id/pocket-id/pull/1765) by @dependabot[bot])
- update backend dependencies ([6060c6e](https://github.com/pocket-id/pocket-id/commit/6060c6e12e62bfe2474f78caace77a205f73d498) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.14.0...v2.15.0

## v2.14.0

### Bug Fixes

- improve validation of app config variables ([9e637d5](https://github.com/pocket-id/pocket-id/commit/9e637d5aec178adb757cfdc961236f92731c16f3) by @stonith404)
- wrong loading indicator shown on device page ([2f43ce4](https://github.com/pocket-id/pocket-id/commit/2f43ce41fe2d19365585453aa1d6d1528c73bee6) by @stonith404)
- ignore unsupported grant types in client ID metadata documents ([#1682](https://github.com/pocket-id/pocket-id/pull/1682) by @ItalyPaleAle)
- don't show "show hidden apps" if none available ([03498e2](https://github.com/pocket-id/pocket-id/commit/03498e2f511eb91e1fea442be781b252828520c7) by @stonith404)
- ignore trailing slash in resources ([9421d43](https://github.com/pocket-id/pocket-id/commit/9421d43f8ecab0f3d245d79196cb2f33818c8054) by @stonith404)
- update de.json Translation ([#1699](https://github.com/pocket-id/pocket-id/pull/1699) by @tw-)
- remove unnecessary information from oidc client details ([900346a](https://github.com/pocket-id/pocket-id/commit/900346a1c38b1d7b6d9897b7aa3cb9182f7dafed) by @stonith404)

### Documentation

- change logo image in README.md ([76f6b24](https://github.com/pocket-id/pocket-id/commit/76f6b249f26fb8d8b3215f519c6d39a311415606) by @stonith404)
- add error responses to openapi spec ([#1684](https://github.com/pocket-id/pocket-id/pull/1684) by @aclerici38)

### Features

- add animated logo as default logo ([0c9a03e](https://github.com/pocket-id/pocket-id/commit/0c9a03e5193b52ff752134f7df39a24fae19dae2) by @stonith404)
- hide apps without launch url on My Apps page ([3ca9a55](https://github.com/pocket-id/pocket-id/commit/3ca9a55c7135d785bc6089fa33dc6d8287fd3f59) by @stonith404)
- support multiple client secrets per OIDC client ([#1679](https://github.com/pocket-id/pocket-id/pull/1679) by @ItalyPaleAle)
- serve RFC 8414 authorization server metadata ([#1685](https://github.com/pocket-id/pocket-id/pull/1685) by @jfroy)
- allow admins to auto grant APIs to CIMD clients ([#1692](https://github.com/pocket-id/pocket-id/pull/1692) by @stonith404)
- improve tooltip design ([6a441b1](https://github.com/pocket-id/pocket-id/commit/6a441b1f9b139b41f33e70e06f4eb2ae7303cb28) by @stonith404)
- reduce one time access code length for better UX ([a487c78](https://github.com/pocket-id/pocket-id/commit/a487c7855056b126b7b109f30ba7452c4539b04e) by @stonith404)

### Other

- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([#1668](https://github.com/pocket-id/pocket-id/pull/1668) by @dependabot[bot])
- update francis to beta 21 ([#1669](https://github.com/pocket-id/pocket-id/pull/1669) by @ItalyPaleAle)
- migrate LDAP sync to an actor ([#1651](https://github.com/pocket-id/pocket-id/pull/1651) by @ItalyPaleAle)
- bump pnpm to v11.20.0 ([#1670](https://github.com/pocket-id/pocket-id/pull/1670) by @kmendell)
- remove unnecessary curl dependency from Dockerfile ([987d1a8](https://github.com/pocket-id/pocket-id/commit/987d1a8b599eadaad32a4c68c9bcf25f12eeab2f) by @stonith404)
- update Francis to beta 22 ([#1676](https://github.com/pocket-id/pocket-id/pull/1676) by @ItalyPaleAle)
- update AAGUIDs ([#1678](https://github.com/pocket-id/pocket-id/pull/1678) by @github-actions[bot])
- move `iss` param handling to Fosite ([1bb21c5](https://github.com/pocket-id/pocket-id/commit/1bb21c5d73d6942a9c6959f8be4e7fbe93e2eb29) by @stonith404)
- fix flaky update application image e2e test ([#1690](https://github.com/pocket-id/pocket-id/pull/1690) by @ItalyPaleAle)
- move API key cleanup job to actor ([#1687](https://github.com/pocket-id/pocket-id/pull/1687) by @ItalyPaleAle)
- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([#1693](https://github.com/pocket-id/pocket-id/pull/1693) by @dependabot[bot])
- use fix version for `github.com/italypaleale/go-kit` ([07580d9](https://github.com/pocket-id/pocket-id/commit/07580d9f9fc2ac457da7a7ba3d325068afffc6f2) by @stonith404)
- update AAGUIDs ([#1696](https://github.com/pocket-id/pocket-id/pull/1696) by @github-actions[bot])
- move remaining database cleanup jobs to actors ([#1698](https://github.com/pocket-id/pocket-id/pull/1698) by @ItalyPaleAle)
- migrate SCIM sync to actor + add tests ([#1680](https://github.com/pocket-id/pocket-id/pull/1680) by @ItalyPaleAle)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.13.0...v2.14.0

## v2.13.0

### Bug Fixes

- retry qr code login polling for known transient gateway responses ([7039692](https://github.com/pocket-id/pocket-id/commit/703969278be2a6b2cae30ca89dba4b73b0c969fa) by @stonith404)
- decrease QR code login session duration to 5 minutes ([e35be30](https://github.com/pocket-id/pocket-id/commit/e35be309a3d40064617ef0ad557476c93ba983a9) by @stonith404)
- show more user-friendly error message if QR code has expired ([27199f6](https://github.com/pocket-id/pocket-id/commit/27199f61d4adaeca463db68980dae6c2a885c5b4) by @stonith404)
- one-time-access-token CLI fails with "RuntimePSKs is required" ([#1637](https://github.com/pocket-id/pocket-id/pull/1637) by @salcatroppa)
- session revoke fails if orphaned session tokens exist ([598895e](https://github.com/pocket-id/pocket-id/commit/598895e7c53df28598d578896f6396241e9e9ef7) by @stonith404)
- disable api key auth for webauthn register endpoints ([db64b15](https://github.com/pocket-id/pocket-id/commit/db64b150be9046ee971f520b4c30f3b3d434facf) by @stonith404)
- explicitly set SameSite to Lax for cookies ([69d55ad](https://github.com/pocket-id/pocket-id/commit/69d55ada6c695c47f764285ca9e94736e50a8103) by @stonith404)
- explicitly require JSON for request bodies ([1238bf0](https://github.com/pocket-id/pocket-id/commit/1238bf0f378340d101c90295990b514131b10fe7) by @stonith404)
- don't rely on content length header for optional json binding ([2c7d1b6](https://github.com/pocket-id/pocket-id/commit/2c7d1b63e1a366718d0c1951475e791922bb2445) by @stonith404)
- respect log level in HTTP request logs ([488c50e](https://github.com/pocket-id/pocket-id/commit/488c50ef95e3e88f3a0085a67b399819a4647c7f) by @stonith404)
- don't skip rate limits for loopback addresses ([140b5d3](https://github.com/pocket-id/pocket-id/commit/140b5d3cb440ccc7a30a3a1c9aae2f7a9d5efb4a) by @stonith404)
- make OIDC client token lifetimes optional ([#1650](https://github.com/pocket-id/pocket-id/pull/1650) by @ItalyPaleAle)
- in non-HA mode, increase AlarmLeaseDuration ([#1660](https://github.com/pocket-id/pocket-id/pull/1660) by @ItalyPaleAle)
- separate TLS inputs and preserve certificate reloads ([#1653](https://github.com/pocket-id/pocket-id/pull/1653) by @stonith404)
- brotli compression ignored ([#1661](https://github.com/pocket-id/pocket-id/pull/1661) by @stonith404)
- align last signed in text left ([c87012a](https://github.com/pocket-id/pocket-id/commit/c87012ae01cb9e85ab305fffc40347297eff6ffb) by @stonith404)

### Features

- make oauth access tokens RFC 9068 compliant ([7c55bdf](https://github.com/pocket-id/pocket-id/commit/7c55bdf115fc5b7fea89ef5cd3c79dc926ddf5ac) by @stonith404)
- implement OAuth Client ID Metadata Document ([#1526](https://github.com/pocket-id/pocket-id/pull/1526) by @jfroy)
- add ability to customize session duration of clients ([#1641](https://github.com/pocket-id/pocket-id/pull/1641) by @stonith404)
- add observability to actors ([#1646](https://github.com/pocket-id/pocket-id/pull/1646) by @ItalyPaleAle)
- include Francis data in Pocket ID backups ([#1645](https://github.com/pocket-id/pocket-id/pull/1645) by @ItalyPaleAle)
- add settings for limiting what passkeys can be used ([#1662](https://github.com/pocket-id/pocket-id/pull/1662) by @stonith404)

### Other

- preserve tab indentation for package.json in release script ([a1ebf4e](https://github.com/pocket-id/pocket-id/commit/a1ebf4e98b65fa465f99bfa2fb9694a903076a32) by @stonith404)
- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([#1639](https://github.com/pocket-id/pocket-id/pull/1639) by @dependabot[bot])
- use paraglide markup instead of custom implementation ([b08ac7b](https://github.com/pocket-id/pocket-id/commit/b08ac7bf7de04872a83913db19fc6392ecf7bd96) by @stonith404)
- fix wrong database version in `database.json` ([281bea5](https://github.com/pocket-id/pocket-id/commit/281bea54d351128e29bb2e54455a7cb2e619554a) by @stonith404)
- standardize API error handling ([#1635](https://github.com/pocket-id/pocket-id/pull/1635) by @stonith404)
- add deepsec to gitignore ([e3e0ddc](https://github.com/pocket-id/pocket-id/commit/e3e0ddc192d01de35b8f907144ac66b6b2963ac0) by @stonith404)
- upgrade vulnerable dependencies ([9320144](https://github.com/pocket-id/pocket-id/commit/9320144991fa0f9f6c1419af0c78c7e2395dc61e) by @stonith404)
- remove unused curl dependency from Dockerfile ([98160b2](https://github.com/pocket-id/pocket-id/commit/98160b20a15056535bf12d357b7d97c63a165cd0) by @stonith404)
- remove invalid unit test ([95809dd](https://github.com/pocket-id/pocket-id/commit/95809dd29cea92e30f54c34876305f7a27a595bd) by @stonith404)
- use smaller francis.bin ([4fe6f06](https://github.com/pocket-id/pocket-id/commit/4fe6f0688c2760abfe35558ffc9126f3a1e9edc0) by @stonith404)
- move GeoLite to its own package ([#1647](https://github.com/pocket-id/pocket-id/pull/1647) by @ItalyPaleAle)
- fix formatting ([#1666](https://github.com/pocket-id/pocket-id/pull/1666) by @Copilot)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.12.0...v2.13.0

## v2.12.0

### Bug Fixes

- sync group membership for users added at creation time ([#1600](https://github.com/pocket-id/pocket-id/pull/1600) by @ItalyPaleAle)
- relax Francis DB usage while HA is still WIP ([#1602](https://github.com/pocket-id/pocket-id/pull/1602) by @ItalyPaleAle)
- honor webauthn user verification setting ([0983e91](https://github.com/pocket-id/pocket-id/commit/0983e911693396d8c807331ed867be5369f501f2) by @stonith404)
- horizontal shadow of cards in light mode cut off ([599f7d1](https://github.com/pocket-id/pocket-id/commit/599f7d118df0225abf96429c42c26d7c627942a3) by @stonith404)
- datatype mismatch between postgres and sqlite causes import to fail ([ad06ea6](https://github.com/pocket-id/pocket-id/commit/ad06ea6e008ea61edd5a84df0fbab3125ff047c7) by @stonith404)
- show only accessible clients on "My Apps" page ([e10f66c](https://github.com/pocket-id/pocket-id/commit/e10f66c07a8f4a8d42a03bb7edda14d4bf9ba31d) by @stonith404)
- autofocus one time input fields ([#1605](https://github.com/pocket-id/pocket-id/pull/1605) by @James18232)
- enforce user verification for login assertions ([4743d59](https://github.com/pocket-id/pocket-id/commit/4743d5967a6b7e53d6d8c670c62f0bdea3abd4af) by @stonith404)
- make oidc device code redemption atomic ([6bd058a](https://github.com/pocket-id/pocket-id/commit/6bd058ac46c771ff7dc133b72f42c6c341dba6f4) by @stonith404)
- race condition in initial admin setup ([ca28ddc](https://github.com/pocket-id/pocket-id/commit/ca28ddcb04ce2905aaad0c5255caceae723cda56) by @stonith404)
- fail early if webauthn session invalid ([968f97f](https://github.com/pocket-id/pocket-id/commit/968f97fa6174a1319bd33309bf647be3d11bd816) by @stonith404)

### Features

- add support for proxy protocol ([807bd9e](https://github.com/pocket-id/pocket-id/commit/807bd9e037f201ba1d87c65387091a61c5e65e54) by @stonith404)
- add declaritive user id configuration ([#1622](https://github.com/pocket-id/pocket-id/pull/1622) by @schnz)
- migrate one-time and signup tokens to an actor ([#1611](https://github.com/pocket-id/pocket-id/pull/1611) by @ItalyPaleAle)
- add support for declaritive client secret configuration ([#1619](https://github.com/pocket-id/pocket-id/pull/1619) by @schnz)
- add qr code alternative sign in method ([#1594](https://github.com/pocket-id/pocket-id/pull/1594) by @stonith404)
- migrate app locks to Francis ([#1624](https://github.com/pocket-id/pocket-id/pull/1624) by @ItalyPaleAle)
- drop user initiated one time access token login method ([0c27f73](https://github.com/pocket-id/pocket-id/commit/0c27f733b95de63855264327443cc65cf2ccefba) by @stonith404)
- display country and city on qr code login approval screen ([9e72bc1](https://github.com/pocket-id/pocket-id/commit/9e72bc1c70506146919a21058f5e20b0f042082a) by @stonith404)

### Other

- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([#1599](https://github.com/pocket-id/pocket-id/pull/1599) by @dependabot[bot])
- update AAGUIDs ([#1608](https://github.com/pocket-id/pocket-id/pull/1608) by @github-actions[bot])
- use actors for db configuration ([#1604](https://github.com/pocket-id/pocket-id/pull/1604) by @ItalyPaleAle)
- remove not used permissions ([942bb3b](https://github.com/pocket-id/pocket-id/commit/942bb3be2e92bd7b6bf1d89c40cab49544194d43) by @stonith404)
- upgrade vulnerable dependencies ([f6b02ef](https://github.com/pocket-id/pocket-id/commit/f6b02efe4542cd3a57ba222c42fafe1e968a32d8) by @stonith404)
- fix missing data in `database.json` ([6e859de](https://github.com/pocket-id/pocket-id/commit/6e859de2dd55dfc59d9cde3fab5d7a9789c6aca9) by @stonith404)
- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([#1621](https://github.com/pocket-id/pocket-id/pull/1621) by @dependabot[bot])
- use `NewTextHandler` instead  of `NewHandler` for tint ([8563934](https://github.com/pocket-id/pocket-id/commit/8563934fd5d410c13e9ff58e56a07bef0ea22726) by @stonith404)
- run unit tests on windows and linux ([31d62c6](https://github.com/pocket-id/pocket-id/commit/31d62c65e59f184d13aeef74860839665c183c78) by @stonith404)
- correctly close filesystems ([6bd4679](https://github.com/pocket-id/pocket-id/commit/6bd4679bab03e16b85a0591d2c95ebdd530cf785) by @stonith404)
- modularize email module and use actor for email verification ([#1625](https://github.com/pocket-id/pocket-id/pull/1625) by @stonith404)
- pin version of fosite fork ([91d3712](https://github.com/pocket-id/pocket-id/commit/91d37126fa916932a1097a4a60c161965aa24e50) by @stonith404)
- translations remove unused translation strings ([d5eb3fe](https://github.com/pocket-id/pocket-id/commit/d5eb3fe62c5ddbfd7f2bc5c116f755dccd40d6b4) by @stonith404)
- enforce eslint rules ([9060291](https://github.com/pocket-id/pocket-id/commit/9060291475aaadb5be2149213cfb647bb8381247) by @stonith404)
- upgrade vulnerable dependencies ([0c5e014](https://github.com/pocket-id/pocket-id/commit/0c5e0149cd070b39e5da7722471885432d5b5452) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.11.0...v2.12.0

## v2.11.0

### Bug Fixes

- postgres migration 20250822 remove public schema references ([#1582](https://github.com/pocket-id/pocket-id/pull/1582) by @MarcoScabbiolo)
- allow insecure callback URLs by default until next major release ([d9ead47](https://github.com/pocket-id/pocket-id/commit/d9ead47d19451b256336b7d0eb46606a236928f3) by @stonith404)
- sort signup tokens by creation date explicitly ([77398a5](https://github.com/pocket-id/pocket-id/commit/77398a558df45e1e332316afbb0f0c5e416350ea) by @stonith404)
- login code mobile ux ([#1584](https://github.com/pocket-id/pocket-id/pull/1584) by @James18232)
- `INTERNAL_APP_URL` not reflected in UI URLs ([316cf47](https://github.com/pocket-id/pocket-id/commit/316cf47cebdb7337cef13a533a8105ef4364b6f5) by @stonith404)
- ignore tab URL hashes in navigation history ([a3f27ec](https://github.com/pocket-id/pocket-id/commit/a3f27ec2ec1ce784ca11e5fb41f92a0367715393) by @stonith404)
- block link-local addresses in SSRF protection ([9714296](https://github.com/pocket-id/pocket-id/commit/9714296efb3768e4f29479f48628318565a3bed7) by @stonith404)

### Documentation

- update README ([ff5e565](https://github.com/pocket-id/pocket-id/commit/ff5e565eebbba0dba991cf06ad76249b7af26432) by @stonith404)

### Features

- add support for CIDR and IP address lists in `TRUST_PROXY` ([187cd8d](https://github.com/pocket-id/pocket-id/commit/187cd8ddcd4d6babec73bdf7e81eab2dee1ade04) by @stonith404)

### Other

- manage instance ID in the KV table ([#1579](https://github.com/pocket-id/pocket-id/pull/1579) by @ItalyPaleAle)
- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([#1578](https://github.com/pocket-id/pocket-id/pull/1578) by @dependabot[bot])
- remove low demand issue closer ([bb03660](https://github.com/pocket-id/pocket-id/commit/bb03660bd7d48dfd0b022936dabd2b2880c9b382) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.10.0...v2.11.0

## v2.10.0

### Bug Fixes

- login code null submission and login code length check ([#1512](https://github.com/pocket-id/pocket-id/pull/1512) by @James18232)
- don't reject `offline_access`scope ([2ed7035](https://github.com/pocket-id/pocket-id/commit/2ed703540d901eaf58427d0cf54fb0a5e68bc6a0) by @stonith404)
- CSP error with `response_mode=form_post` ([16b5c16](https://github.com/pocket-id/pocket-id/commit/16b5c16a664a2f1b20ad824d907294de9cb60c9e) by @stonith404)
- various bugs in observability / OTel ([#1564](https://github.com/pocket-id/pocket-id/pull/1564) by @ItalyPaleAle)
- restore behavior that unknown scopes get ignored ([34e9a6d](https://github.com/pocket-id/pocket-id/commit/34e9a6d1982a3d50bb3874aff3316c3154113725) by @stonith404)
- re-check api permissions on access token refresh ([e8cb0c8](https://github.com/pocket-id/pocket-id/commit/e8cb0c831ca914522babce101cf8533acbf94136) by @stonith404)
- merge requested scopes instead of replacing them ([5e2cc6f](https://github.com/pocket-id/pocket-id/commit/5e2cc6f40e5c7139b122d8a59ca121af1fdbdceb) by @stonith404)
- device authorization resolve resource creating device_code ([2f55b7c](https://github.com/pocket-id/pocket-id/commit/2f55b7cbc3d601128061dbc70014e77f5b1ec211) by @stonith404)
- add missing burst to rate limit ([f3b6ceb](https://github.com/pocket-id/pocket-id/commit/f3b6ceb8768616fb155455cceb7a539c13c3da9f) by @stonith404)
- disable one time access token exchange for disabled users ([c85a4e6](https://github.com/pocket-id/pocket-id/commit/c85a4e63dabcb2c71bbf35e03482969cb07a6df8) by @stonith404)
- /authorize endpoint crashes when list of scopes is empty ([#1575](https://github.com/pocket-id/pocket-id/pull/1575) by @ItalyPaleAle)
- mobile layout improvements ([2910c51](https://github.com/pocket-id/pocket-id/commit/2910c517bb7545f932c34321907299064b08bb10) by @stonith404)

### Documentation

- add link to API docs ([968d072](https://github.com/pocket-id/pocket-id/commit/968d07229eeefa763fe981e5c7e4970d5640c783) by @stonith404)
- fix wrong OpenAPI documentation ([da3677f](https://github.com/pocket-id/pocket-id/commit/da3677f33d50c96f06ee1d8f65d9f802f67af270) by @stonith404)

### Features

- upgrade shadcn components ([80509c8](https://github.com/pocket-id/pocket-id/commit/80509c83ee0ce92b416286217c11f116d5b9fe2a) by @stonith404)
- improve error handling on authorize page ([8689ddd](https://github.com/pocket-id/pocket-id/commit/8689ddd72b143ceac29adb63d624cc18585f580e) by @stonith404)
- add ability to skip consent for client ([d467855](https://github.com/pocket-id/pocket-id/commit/d4678558708542719c5d3cc48c48d3053f37800c) by @stonith404)
- prompt admin with PKCE client support hint ([#1499](https://github.com/pocket-id/pocket-id/pull/1499) by @James18232)
- login code input boxes ([#1545](https://github.com/pocket-id/pocket-id/pull/1545) by @James18232)
- drop TOFU support for callback URL ([931a6c2](https://github.com/pocket-id/pocket-id/commit/931a6c2adb39fb8cdfe18487f4206f8848b3d026) by @stonith404)
- add OAuth APIs with scoped permissions ([#1542](https://github.com/pocket-id/pocket-id/pull/1542) by @stonith404)
- add support for unencrypted OIDC request parameter ([25dcad7](https://github.com/pocket-id/pocket-id/commit/25dcad757a7d7670bfd8d4d4ac209e26dc919596) by @stonith404)
- add description field to oidc clients ([#1547](https://github.com/pocket-id/pocket-id/pull/1547) by @seanmckenzie428)
- add tab bar navigation for crowded pages ([28a553f](https://github.com/pocket-id/pocket-id/commit/28a553f63b85ecccaa764279af5f65ea1bf2d013) by @stonith404)

### Other

- close low-demand feature requests ([35987b9](https://github.com/pocket-id/pocket-id/commit/35987b9c8d44efb08928d031ab9f1e84eda9882f) by @stonith404)
- Bump the "all-dependencies" group with 2 updates across multiple ecosystems ([#1528](https://github.com/pocket-id/pocket-id/pull/1528) by @dependabot[bot])
- fix locators after shadcn upgrade ([dbbe2a4](https://github.com/pocket-id/pocket-id/commit/dbbe2a403aa6afc39e14cf559bd074c6640e3b0c) by @stonith404)
- use fosite for OAuth 2.0 logic ([#1520](https://github.com/pocket-id/pocket-id/pull/1520) by @stonith404)
- wrap last two migrations into transaction ([cf9a319](https://github.com/pocket-id/pocket-id/commit/cf9a31986f521451bc9e1c2754a09ee2d141cd57) by @stonith404)
- remove dead code ([519cda0](https://github.com/pocket-id/pocket-id/commit/519cda0eef1083274deed9bf6c501b815986241a) by @stonith404)
- update vulnerable dependencies ([e538ea0](https://github.com/pocket-id/pocket-id/commit/e538ea0bf1ba4d5f70f977c7021bfa4f4543070e) by @stonith404)
- fix flaky test ([7eaaea7](https://github.com/pocket-id/pocket-id/commit/7eaaea717b418c167b733723eeb000073c6915fe) by @stonith404)
- add AGENTS.md ([d0243fe](https://github.com/pocket-id/pocket-id/commit/d0243fe396fb4ae2ec8d66ab95c80c8a283a631b) by @stonith404)
- use goreleaser for binaries and static image builds ([#1478](https://github.com/pocket-id/pocket-id/pull/1478) by @kmendell)
- add support for Docker Hub ([99ab38d](https://github.com/pocket-id/pocket-id/commit/99ab38dc799d07d4d91863199b1350fb7d06e03e) by @stonith404)
- remove static next image tag ([49305ed](https://github.com/pocket-id/pocket-id/commit/49305ed1f98d838167703d3dc2f6e3e5786fb9fc) by @stonith404)
- don't build unnecessary binaries for `next` image ([4b957a0](https://github.com/pocket-id/pocket-id/commit/4b957a0106899666b55420b61d2bb12d08d82022) by @stonith404)
- change Depot project ([cdc2374](https://github.com/pocket-id/pocket-id/commit/cdc23744ae1cb731184828afe326fc2a1712c02f) by @stonith404)
- don't tag `next` image with current version ([cf54786](https://github.com/pocket-id/pocket-id/commit/cf54786cc3bfe59bd01e8d5cbb4a3ccabb7d6466) by @stonith404)
- add exempt user to PR quality checks ([254ae88](https://github.com/pocket-id/pocket-id/commit/254ae88cda67ecc1095b0b738630388c93d90c44) by @stonith404)
- migrate API key functionality to single `apikey` module ([9fce987](https://github.com/pocket-id/pocket-id/commit/9fce98710679e522233c3b7af8d3b6cd2ce5594c) by @stonith404)
- migrate Webauthn functionality to single `webauthn` module ([58fcf7c](https://github.com/pocket-id/pocket-id/commit/58fcf7cbe665be8d7670170097735fe8efe31c6f) by @stonith404)
- migrate signup functionality to single `usersignup` module ([ecad31c](https://github.com/pocket-id/pocket-id/commit/ecad31cae2dbbc51d15a7007601829c57accff75) by @stonith404)
- make API key renewal date picker navigation date-independent ([#1560](https://github.com/pocket-id/pocket-id/pull/1560) by @ItalyPaleAle)
- integrate Francis actor framework for background jobs, cron scheduling, and rate limiting ([#1556](https://github.com/pocket-id/pocket-id/pull/1556) by @ItalyPaleAle)
- Bump the "all-dependencies" group with 3 updates across multiple ecosystems ([#1563](https://github.com/pocket-id/pocket-id/pull/1563) by @dependabot[bot])
- use go-kit for sending emails ([#1565](https://github.com/pocket-id/pocket-id/pull/1565) by @ItalyPaleAle)
- update AAGUIDs ([#1567](https://github.com/pocket-id/pocket-id/pull/1567) by @github-actions[bot])
- move Pocket ID specific logic from Fosite into Pocket ID repo ([9a94aa0](https://github.com/pocket-id/pocket-id/commit/9a94aa0694abda5bdd7c9380cbadc1f080a8027e) by @stonith404)
- update Fosite version ([337fc6f](https://github.com/pocket-id/pocket-id/commit/337fc6fd1ec53aa65275f5ad964869462664a194) by @stonith404)
- pass transaction to `resolveResource` ([7667377](https://github.com/pocket-id/pocket-id/commit/7667377c98c01f45dc5e959c999c60143efca1ef) by @stonith404)
- remove redundant dtos ([fa2d08c](https://github.com/pocket-id/pocket-id/commit/fa2d08cb6d60bc3c9d8865c36c07ef8868e8ed9e) by @stonith404)
- rename migrations ([c72da58](https://github.com/pocket-id/pocket-id/commit/c72da58eaf45eafff3232bcc050fd87e84ae050f) by @stonith404)
- remove duplicate fosite config properties ([190914f](https://github.com/pocket-id/pocket-id/commit/190914fd72481c2da7372215f369a5b96feed3f0) by @stonith404)
- fix migration version in `database.json` ([a5f2192](https://github.com/pocket-id/pocket-id/commit/a5f2192d67045cca63a4e0038e118986754d4184) by @stonith404)
- fix wrong migration name ([ce7d3a7](https://github.com/pocket-id/pocket-id/commit/ce7d3a7e1d6ab08696a149fa8805fcb99337afa9) by @stonith404)
- run formatter ([59a6868](https://github.com/pocket-id/pocket-id/commit/59a6868ecdb017354d4dfd8d70c4ba0710f02f08) by @stonith404)
- upgrade go version ([f62d476](https://github.com/pocket-id/pocket-id/commit/f62d476c56d39f7f20c443eb430462e9141d31fa) by @stonith404)

### Performance Improvements

- include permissions in api list response ([8035a4c](https://github.com/pocket-id/pocket-id/commit/8035a4c8d589109e767a031dae3c473ea3e77d75) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.9.0...v2.10.0

## v2.9.0

### Bug Fixes

- issues with loading new font ([#1496](https://github.com/pocket-id/pocket-id/pull/1496) by @MelvinSnijders)
- PAR parameters not respected by authorize page ([3d9d4de](https://github.com/pocket-id/pocket-id/commit/3d9d4de61940747c64f4a5a4ba24010be2a2fbb6) by @stonith404)
- add responsive css for api/user/group/client page add buttons ([#1508](https://github.com/pocket-id/pocket-id/pull/1508) by @James18232)
- load Gloock font from static path instead of inline ([89b4abb](https://github.com/pocket-id/pocket-id/commit/89b4abb8b5cc71b62f458f966f2778259b167838) by @stonith404)
- update terminology from public key code exchange to proof key co… ([#1515](https://github.com/pocket-id/pocket-id/pull/1515) by @maxwassiljew)
- callback URL validation not validated if prompt=none ([8a75774](https://github.com/pocket-id/pocket-id/commit/8a7577497131229badb35cb4b3a4227b1300afff) by @stonith404)
- passkey card not rounded ([84678c3](https://github.com/pocket-id/pocket-id/commit/84678c3a7bfa1f601261943f03aa935626fe54a2) by @stonith404)

### Documentation

- add AI Usage Policy to CONTRIBUTING.md ([fea933b](https://github.com/pocket-id/pocket-id/commit/fea933b62d6a2899bf1e46fc75dab8b6bca81a0f) by @stonith404)
- add PR template ([bf9f76b](https://github.com/pocket-id/pocket-id/commit/bf9f76bbd5b8d49dabda74f1c3de5120ea5db698) by @stonith404)
- add "needs more upvotes" label as default ([fc42f62](https://github.com/pocket-id/pocket-id/commit/fc42f6211d410ea8db75018292df8f311078a7fe) by @stonith404)
- fix link to watchtower repo ([#1500](https://github.com/pocket-id/pocket-id/pull/1500) by @wollew)

### Features

- add support for Pushed Authorization Requests (RFC9126) ([#1404](https://github.com/pocket-id/pocket-id/pull/1404) by @Zenithar)

### Other

- fix linter issues ([4f97cd4](https://github.com/pocket-id/pocket-id/commit/4f97cd4188b6028e955c8dc62e122ec409b32db3) by @stonith404)
- update AAGUIDs ([#1511](https://github.com/pocket-id/pocket-id/pull/1511) by @github-actions[bot])
- run svelte check and unit tests in breaking branches ([83b45f6](https://github.com/pocket-id/pocket-id/commit/83b45f682dc89b2019b1812157157f431dfd3ad7) by @stonith404)
- run formatter ([2726ddd](https://github.com/pocket-id/pocket-id/commit/2726ddd0c23ab6ae22f307bf8d377fdfd73e1c14) by @stonith404)
- bump vite from 8.0.13 to 8.0.16 ([#1521](https://github.com/pocket-id/pocket-id/pull/1521) by @dependabot[bot])
- npm dependabot not run from root ([c0d96a0](https://github.com/pocket-id/pocket-id/commit/c0d96a0b1349d7dd0dec65c78dcdc2e043713ff8) by @stonith404)
- fix wrong assertion ([effd2a1](https://github.com/pocket-id/pocket-id/commit/effd2a146f9b85d8bf1df203b4970aafc7ae24f8) by @stonith404)
- Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([#1523](https://github.com/pocket-id/pocket-id/pull/1523) by @dependabot[bot])

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.8.0...v2.9.0

## v2.8.0

### Bug Fixes

- delete refresh tokens on end-session to prevent reuse after logout ([#1458](https://github.com/pocket-id/pocket-id/pull/1458) by @wucm667)
- return 404 status code for `.well-known` routes if not found ([714b5b3](https://github.com/pocket-id/pocket-id/commit/714b5b3307bb012b94e66e8dcb1de93a2d62eceb) by @stonith404)
- add `email_verified` to reserved claims list ([8b22fca](https://github.com/pocket-id/pocket-id/commit/8b22fcaaa475984bb4c42306487035073d7c47e3) by @stonith404)
- reject unknown PKCE code challenge methods ([ce6bdb9](https://github.com/pocket-id/pocket-id/commit/ce6bdb9d7e6c0f1eaaa21ddb6d808e41088a38b8) by @stonith404)
- make stream of downloaded logos seekable for S3 checksum calculation ([cc9163f](https://github.com/pocket-id/pocket-id/commit/cc9163f577280d7c278dc744e20d0505dbe83ede) by @stonith404)
- scope confirmation wasn't shown if account selection was prompted ([272d147](https://github.com/pocket-id/pocket-id/commit/272d1479bd64b4a068bfe4dfa5ba4cd3c5e90505) by @stonith404)
- add support for unix socket mode in healthcheck ([a712196](https://github.com/pocket-id/pocket-id/commit/a71219637af1746e9faba5274b6095da676ec555) by @stonith404)
- restore cross-platform binary builds ([7027296](https://github.com/pocket-id/pocket-id/commit/7027296632ab82cd9930f2fbe60054c2421688c4) by @stonith404)

### Documentation

- update SECURITY.md ([bb5a111](https://github.com/pocket-id/pocket-id/commit/bb5a111e3d51ad56fc074df7083022e3d4e25369) by @stonith404)

### Features

- delete OAuth refresh token on RP initiated logout ([#1480](https://github.com/pocket-id/pocket-id/pull/1480) by @stonith404)
- remove EXIF/XMP metadata from uploaded images ([#1477](https://github.com/pocket-id/pocket-id/pull/1477) by @stonith404)
- add support for `response_mode=fragment` ([0c95b7c](https://github.com/pocket-id/pocket-id/commit/0c95b7c3cc171ed77b51f236009b5ff659da0bec) by @stonith404)
- add support for systemd socket activation ([#1479](https://github.com/pocket-id/pocket-id/pull/1479) by @deviant)
- improve design trough the whole application ([b3d40a4](https://github.com/pocket-id/pocket-id/commit/b3d40a476b35cfa2451749e9a3d307b7babaeb6b) by @stonith404)

### Other

- update AAGUIDs ([#1476](https://github.com/pocket-id/pocket-id/pull/1476) by @github-actions[bot])
- upgrade dependencies ([91c2ea2](https://github.com/pocket-id/pocket-id/commit/91c2ea2a6616a500922365d1789f1fa1ba66c112) by @stonith404)
- remove deprecated http2 package ([e56dc12](https://github.com/pocket-id/pocket-id/commit/e56dc124cee4d3c176c89e7d574ddfde089bcbd1) by @stonith404)
- apply go 1.26.0 syntax updated ([8ad95b8](https://github.com/pocket-id/pocket-id/commit/8ad95b8af17ba8cbb62168ed0bb54c87e3df379c) by @stonith404)
- delete refresh tokens on end-session to prevent reuse after logout ([b27a52a](https://github.com/pocket-id/pocket-id/commit/b27a52a5915228383dbdbf0a2c353452cd351d0f) by @stonith404)
- use dependabot for automatic dependency upgrades ([b9fdd53](https://github.com/pocket-id/pocket-id/commit/b9fdd530c0f370f2fccb6251d700aa6f9bdf4124) by @stonith404)
- fix invalid schema ([e8c398f](https://github.com/pocket-id/pocket-id/commit/e8c398ffbd6545f76c983f01556bb3b73d40a728) by @stonith404)
- update AAGUIDs ([#1487](https://github.com/pocket-id/pocket-id/pull/1487) by @github-actions[bot])
- use custom Playwright route for callback URL checks ([f134247](https://github.com/pocket-id/pocket-id/commit/f13424720b7f5da3978988f0f9169cf303971a13) by @stonith404)
- fix linter issues ([bc4f75c](https://github.com/pocket-id/pocket-id/commit/bc4f75c44f12a71380042ad4c140d41f4dddc7dd) by @stonith404)
- don't compare hashes of profile pictures ([9ad2bfc](https://github.com/pocket-id/pocket-id/commit/9ad2bfc7b30e0eb2d7ae1406874b8caba5a1f121) by @stonith404)
- run formatter ([0616aba](https://github.com/pocket-id/pocket-id/commit/0616abaf7f079d0a35543258e13aa5b4acb4adc0) by @stonith404)
- use fixed minor version of Go ([e046a03](https://github.com/pocket-id/pocket-id/commit/e046a03364f00001f8699aaa7e902b33c2661118) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.7.0...v2.8.0

## v2.7.0

### Bug Fixes

- add `_FILE` support for `S3_SECRET_ACCESS_KEY_FILE` env var ([#1452](https://github.com/pocket-id/pocket-id/pull/1452) by @ItalyPaleAle)
- invalidate cache when changing image ([#1462](https://github.com/pocket-id/pocket-id/pull/1462) by @GameTec-live)
- fall back to Basic auth when PKCE puts client_id in body ([#1466](https://github.com/pocket-id/pocket-id/pull/1466) by @mgabor3141)

### Documentation

- add missing /api prefix to app config swagger routes ([#1454](https://github.com/pocket-id/pocket-id/pull/1454) by @aclerici38)

### Features

- add support for response_mode=form_post ([#1360](https://github.com/pocket-id/pocket-id/pull/1360) by @Johnwulp)
- add support for "select_account" prompt ([#1453](https://github.com/pocket-id/pocket-id/pull/1453) by @ItalyPaleAle)

### Other

- add script to update deps ([f9f93f0](https://github.com/pocket-id/pocket-id/commit/f9f93f0ef164426d4d4cfb58fcf59ce30b686130) by @stonith404)
- upgrade dependencies ([20df033](https://github.com/pocket-id/pocket-id/commit/20df033c1fc3d737927447206b4f5e65d3ab4a40) by @stonith404)
- post dependency upgrade fixes ([e33a9b8](https://github.com/pocket-id/pocket-id/commit/e33a9b8c888988f7b2e6c500e72d53b57db01f34) by @stonith404)
- migrate github actions runners to depot  runners ([#1329](https://github.com/pocket-id/pocket-id/pull/1329) by @kmendell)
- fix caching of ldap-cli e2e tests docker build ([#1457](https://github.com/pocket-id/pocket-id/pull/1457) by @kmendell)
- fix incorrect container name variable ([5c7e5f6](https://github.com/pocket-id/pocket-id/commit/5c7e5f680bb70d3056b11f1a33669cc4bd9a1e17) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.6.2...v2.7.0

## v2.6.2

### Bug Fixes

- return correct byte count in HEAD request writer ([#1443](https://github.com/pocket-id/pocket-id/pull/1443) by @ahampal)
- improve keyboard navigation and screen-reader labels ([#1445](https://github.com/pocket-id/pocket-id/pull/1445) by @bjoernch)

### Other

- upgrade to vite 8.0 and pnpm 10.33.0 ([#1446](https://github.com/pocket-id/pocket-id/pull/1446) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.6.1...v2.6.2

## v2.6.1

### Bug Fixes

- restore login screen background from not showing up ([975d3c7](https://github.com/pocket-id/pocket-id/commit/975d3c79c6a882291c69b31d25bfcd8b7896528c) by @kmendell)

### Other

- ignore webauthn type for swagger generation ([ce4b89d](https://github.com/pocket-id/pocket-id/commit/ce4b89da650f025747fd0dd45eab5cebe29f5a93) by @kmendell)
- update golangci-lint ([#1440](https://github.com/pocket-id/pocket-id/pull/1440) by @ItalyPaleAle)
- Add catalan language ([#1436](https://github.com/pocket-id/pocket-id/pull/1436) by @mcasellas)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.6.0...v2.6.1

## v2.6.0

### Bug Fixes

- disable callback URLs with protocols "javascript" and "data" ([#1397](https://github.com/pocket-id/pocket-id/pull/1397) by @ItalyPaleAle)
- strip Root prefix from S3 List() returned paths ([#1413](https://github.com/pocket-id/pocket-id/pull/1413) by @vtmocanu)
- use valid Tailwind v4 transition class for auth animation squares ([#1415](https://github.com/pocket-id/pocket-id/pull/1415) by @CoolShades)
- resolve posixGroup memberUid as bare usernames ([#1422](https://github.com/pocket-id/pocket-id/pull/1422) by @gucong3000)
- prevent flickering if no background image is set on login page ([027e6f0](https://github.com/pocket-id/pocket-id/commit/027e6f078da0eec712ae22a04b37c86110cb262b) by @stonith404)
- improve form input layout if description next to it is multi col ([9ec4683](https://github.com/pocket-id/pocket-id/commit/9ec4683d18036ba1945bffd4bce14ec4c2dff7f9) by @stonith404)
- access token renewal bypasses important checks ([978ac87](https://github.com/pocket-id/pocket-id/commit/978ac87deffec58beaccd15aead975e91b94c8a5) by @stonith404)

### Features

- add ability to revoke passkeys of users as admin ([#1386](https://github.com/pocket-id/pocket-id/pull/1386) by @jose-d)
- add auth method claim (`amr`) to tokens ([#1433](https://github.com/pocket-id/pocket-id/pull/1433) by @stonith404)
- add TLS support for HTTP/2 server ([#1429](https://github.com/pocket-id/pocket-id/pull/1429) by @IngmarStein)
- add OpenID Connect `prompt` Parameter Handling ([#1299](https://github.com/pocket-id/pocket-id/pull/1299) by @rjaakke)
- return not found. on `/setup` if already completed ([444f7ff](https://github.com/pocket-id/pocket-id/commit/444f7ff2b0269c12f1dba334a37d7db2007e172f) by @stonith404)

### Other

- update AAGUIDs ([#1403](https://github.com/pocket-id/pocket-id/pull/1403) by @github-actions[bot])
- upgrade dependencies ([f8f7222](https://github.com/pocket-id/pocket-id/commit/f8f7222468dad90f630ae18f7c3fd78e37ba3f77) by @stonith404)
- combobox not closed in e2e test ([fbdb93f](https://github.com/pocket-id/pocket-id/commit/fbdb93f1a768a05e6e3f2c6fd32b5de50a745bc6) by @stonith404)
- Security upgrade alpine from latest to 3.23.4 ([#1431](https://github.com/pocket-id/pocket-id/pull/1431) by @stonith404)
- security upgrade alpine from latest to 3.23.4 ([#1432](https://github.com/pocket-id/pocket-id/pull/1432) by @stonith404)
- add Catalan language files ([4f09de2](https://github.com/pocket-id/pocket-id/commit/4f09de2cfc7d1e92632116821493a670fc7ee80d) by @stonith404)
- reduce complexity of `ValidateEnvConfig` and `initRouter` ([a0cb574](https://github.com/pocket-id/pocket-id/commit/a0cb57431372c2bcc59904342597845e92a42a93) by @stonith404)
- pass context to `shutdownServer` ([ff26c42](https://github.com/pocket-id/pocket-id/commit/ff26c4273a061b7d2c84e7b74f1e0f9e0acc6eb0) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.5.0...v2.6.0

## v2.5.0

### Bug Fixes

- better error messages when there's another instance of Pocket ID running ([#1370](https://github.com/pocket-id/pocket-id/pull/1370) by @ItalyPaleAle)
- move tooltip inside of form input to prevent shifting ([#1369](https://github.com/pocket-id/pocket-id/pull/1369) by @GameTec-live)
- derive LDAP admin access from group membership ([#1374](https://github.com/pocket-id/pocket-id/pull/1374) by @kmendell)
- avoid fmt.Sprintf on custom GeoLiteDBUrl without %s placeholder ([#1384](https://github.com/pocket-id/pocket-id/pull/1384) by @choyri)
- show a warning when SQLite DB is stored on NFS/SMB/FUSE ([#1381](https://github.com/pocket-id/pocket-id/pull/1381) by @ItalyPaleAle)
- empty background restore after reboot ([#1379](https://github.com/pocket-id/pocket-id/pull/1379) by @taoso)
- allow one-char username on signup ([#1378](https://github.com/pocket-id/pocket-id/pull/1378) by @taoso)

### Features

- allow use of svg, png, and ico images types for favicon ([#1289](https://github.com/pocket-id/pocket-id/pull/1289) by @taoso)
- allow clearing background image ([#1290](https://github.com/pocket-id/pocket-id/pull/1290) by @taoso)
- add `token_endpoint_auth_methods_supported` to `.well-known` ([#1388](https://github.com/pocket-id/pocket-id/pull/1388) by @owenvoke)
- add TRUSTED_PLATFORM environment variable for gin ([#1372](https://github.com/pocket-id/pocket-id/pull/1372) by @choyri)

### Other

- add pr quality action ([e3905cf](https://github.com/pocket-id/pocket-id/commit/e3905cf3159fe0370778b0d7d3be64b4246d19be) by @stonith404)
- separate querying LDAP and updating DB during sync ([#1371](https://github.com/pocket-id/pocket-id/pull/1371) by @ItalyPaleAle)
- bump google.golang.org/grpc from 1.79.1 to 1.79.3 in /backend in the go_modules group across 1 directory ([#1391](https://github.com/pocket-id/pocket-id/pull/1391) by @dependabot[bot])
- Improve Latvian translations in lv.json ([#1382](https://github.com/pocket-id/pocket-id/pull/1382) by @Raito00)
- ignore linter on app image bootstrap ([5251cd9](https://github.com/pocket-id/pocket-id/commit/5251cd97994177c96cb6f9ab3f88ca31367b5b55) by @kmendell)
- upgrade dependencies ([e7e0176](https://github.com/pocket-id/pocket-id/commit/e7e0176316857186b9683e2f0cb0686189f86cfb) by @kmendell)
- upgrade dependencies ([3c42a71](https://github.com/pocket-id/pocket-id/commit/3c42a713ce91b4061ffcf86d92cbb19294359ff8) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.4.0...v2.5.0

## v2.4.0

### Bug Fixes

- improve wildcard matching by using `go-urlpattern` ([#1332](https://github.com/pocket-id/pocket-id/pull/1332) by @stonith404)
- federated client credentials not working if sub ≠ client_id ([#1342](https://github.com/pocket-id/pocket-id/pull/1342) by @ItalyPaleAle)
- handle IPv6 addresses in callback URLs ([#1355](https://github.com/pocket-id/pocket-id/pull/1355) by @ItalyPaleAle)
- wildcard callback URLs blocked by browser-native URL validation ([#1359](https://github.com/pocket-id/pocket-id/pull/1359) by @Copilot)
- one-time-access-token route should get user ID from URL only ([#1358](https://github.com/pocket-id/pocket-id/pull/1358) by @ItalyPaleAle)
- various fixes in background jobs ([#1362](https://github.com/pocket-id/pocket-id/pull/1362) by @ItalyPaleAle)
- use URL keyboard type for callback URL inputs ([a675d07](https://github.com/pocket-id/pocket-id/commit/a675d075d1ab9b7ff8160f1cfc35bc0ea1f1980a) by @stonith404)

### Features

- allow first name and display name to be optional ([#1288](https://github.com/pocket-id/pocket-id/pull/1288) by @taoso)

### Other

- bump svelte from 5.53.2 to 5.53.5 in the npm_and_yarn group across 1 directory ([#1348](https://github.com/pocket-id/pocket-id/pull/1348) by @dependabot[bot])
- bump @sveltejs/kit from 2.53.0 to 2.53.3 in the npm_and_yarn group across 1 directory ([#1349](https://github.com/pocket-id/pocket-id/pull/1349) by @dependabot[bot])
- update AAGUIDs ([#1354](https://github.com/pocket-id/pocket-id/pull/1354) by @github-actions[bot])
- add Português files ([01141b8](https://github.com/pocket-id/pocket-id/commit/01141b8c0f2e96a40fd876d3206e49a694fd12c4) by @kmendell)
- add Latvian files ([e0fc4cc](https://github.com/pocket-id/pocket-id/commit/e0fc4cc01bd51e5a97e46aad78a493a668049220) by @kmendell)
- fix wrong seed data ([e7bd66d](https://github.com/pocket-id/pocket-id/commit/e7bd66d1a77c89dde542b4385ba01dc0d432e434) by @stonith404)
- fix wrong seed data in `database.json` ([f4eb8db](https://github.com/pocket-id/pocket-id/commit/f4eb8db50993edacd90e919b39a5c6d9dd4924c7) by @stonith404)

### Performance Improvements

- frontend performance optimizations ([#1344](https://github.com/pocket-id/pocket-id/pull/1344) by @ItalyPaleAle)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.3.0...v2.4.0

## v2.3.0

### Bug Fixes

- ENCRYPTION_KEY needed for version and help commands ([#1256](https://github.com/pocket-id/pocket-id/pull/1256) by @kmendell)
- prevent deletion of OIDC provider logo for non admin/anonymous users ([#1267](https://github.com/pocket-id/pocket-id/pull/1267) by @HiMoritz)
- add `type="url"` to url inputs ([bb7b0d5](https://github.com/pocket-id/pocket-id/commit/bb7b0d56084df49b6a003cc3eaf076884e2cbf60) by @stonith404)
- increase rate limit for frontend and api requests ([aab7e36](https://github.com/pocket-id/pocket-id/commit/aab7e364e85f1ce13950da93cc50324328cdd96d) by @stonith404)
- decode URL-encoded client ID and secret in Basic auth ([#1263](https://github.com/pocket-id/pocket-id/pull/1263) by @ypomortsev)
- token endpoint must not accept params as query string args ([#1321](https://github.com/pocket-id/pocket-id/pull/1321) by @ItalyPaleAle)
- left align input error messages ([b3fe143](https://github.com/pocket-id/pocket-id/commit/b3fe14313684f9d8c389ed93ea8e479e3681b5c6) by @stonith404)
- disallow API key renewal and creation with API key authentication ([#1334](https://github.com/pocket-id/pocket-id/pull/1334) by @stonith404)

### Features

- add VERSION_CHECK_DISABLED environment variable ([#1254](https://github.com/pocket-id/pocket-id/pull/1254) by @dihmandrake)
- add support for HTTP/2 ([56afebc](https://github.com/pocket-id/pocket-id/commit/56afebc242be7ed14b58185425d6445bf18f640a) by @stonith404)
- manageability of uncompressed geolite db file ([#1234](https://github.com/pocket-id/pocket-id/pull/1234) by @gucheen)
- add JWT ID for generated tokens ([#1322](https://github.com/pocket-id/pocket-id/pull/1322) by @imnotjames)
- current version api endpoint ([#1310](https://github.com/pocket-id/pocket-id/pull/1310) by @kmendell)

### Other

- bump @sveltejs/kit from 2.49.2 to 2.49.5 in the npm_and_yarn group across 1 directory ([#1240](https://github.com/pocket-id/pocket-id/pull/1240) by @dependabot[bot])
- bump svelte from 5.46.1 to 5.46.4 in the npm_and_yarn group across 1 directory ([#1242](https://github.com/pocket-id/pocket-id/pull/1242) by @dependabot[bot])
- bump devalue to 5.6.2 ([9dbc02e](https://github.com/pocket-id/pocket-id/commit/9dbc02e56871b2de6a39c443e1455efc26a949f7) by @kmendell)
- upgrade deps ([4811625](https://github.com/pocket-id/pocket-id/commit/4811625cdd64b47ea67b7a9b03396e455896ccd6) by @kmendell)
- add Estonian files ([53ef61a](https://github.com/pocket-id/pocket-id/commit/53ef61a3e5c4b77edec49d41ab94302bfec84269) by @kmendell)
- update AAGUIDs ([#1257](https://github.com/pocket-id/pocket-id/pull/1257) by @github-actions[bot])
- add Norwegian language files ([80558c5](https://github.com/pocket-id/pocket-id/commit/80558c562533e7b4d658d5baa4221d8cd209b47d) by @stonith404)
- run formatter ([60825c5](https://github.com/pocket-id/pocket-id/commit/60825c5743b0e233ab622fd4d0ea04eb7ab59529) by @kmendell)
- bump axios from 1.13.2 to 1.13.5 in the npm_and_yarn group across 1 directory ([#1309](https://github.com/pocket-id/pocket-id/pull/1309) by @dependabot[bot])
- update dependenicies ([94a4897](https://github.com/pocket-id/pocket-id/commit/94a48977ba24e099b6221838d620c365eb1d4bf4) by @kmendell)
- update AAGUIDs ([#1316](https://github.com/pocket-id/pocket-id/pull/1316) by @github-actions[bot])
- bump svelte from 5.46.4 to 5.51.5 in the npm_and_yarn group across 1 directory ([#1324](https://github.com/pocket-id/pocket-id/pull/1324) by @dependabot[bot])
- bump @sveltejs/kit from 2.49.5 to 2.52.2 in the npm_and_yarn group across 1 directory ([#1327](https://github.com/pocket-id/pocket-id/pull/1327) by @dependabot[bot])
- upgrade dependencies ([0678699](https://github.com/pocket-id/pocket-id/commit/0678699d0cce5448c425b2c16bedab5fc242cbf0) by @stonith404)
- upgrade to node 24 and go 1.26.0 ([#1328](https://github.com/pocket-id/pocket-id/pull/1328) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.2.0...v2.3.0

## v2.2.0

### Bug Fixes

- allow changing "require email address" if no SMTP credentials present ([8c68b08](https://github.com/pocket-id/pocket-id/commit/8c68b08c12ba371deda61662e3d048d63d07c56f) by @stonith404)
- data import from sqlite to postgres fails because of wrong datatype ([1a032a8](https://github.com/pocket-id/pocket-id/commit/1a032a812ef78b250a898d14bec73a8ef7a7859a) by @stonith404)
- user can't update account if email is empty ([5828fa5](https://github.com/pocket-id/pocket-id/commit/5828fa57791314594625d52475733dce23cc2fcc) by @stonith404)
- login codes sent by an admin incorrectly requires a device token ([03f9be0](https://github.com/pocket-id/pocket-id/commit/03f9be0d125732e02a8e2c5390d9e6d0c74ce957) by @stonith404)
- allow exchanging logic code if already authenticated ([0e2cdc3](https://github.com/pocket-id/pocket-id/commit/0e2cdc393e34276bb3b8ea318cdc7261de3f2dec) by @stonith404)
- db version downgrades don't downgrade db schema ([4df4bcb](https://github.com/pocket-id/pocket-id/commit/4df4bcb6451b4bf88093e04f3222c8737f2c7be3) by @stonith404)
- use user specific email verified claim instead of global one ([2a11c3e](https://github.com/pocket-id/pocket-id/commit/2a11c3e60942d45c2e5b422d99945bce65a622a2) by @stonith404)

### Features

- add CLI command for encryption key rotation ([#1209](https://github.com/pocket-id/pocket-id/pull/1209) by @stonith404)
- improve passkey error messages ([2f25861](https://github.com/pocket-id/pocket-id/commit/2f25861d15aefa868042e70d3e21b7b38a6ae679) by @stonith404)
- make home page URL configurable ([#1215](https://github.com/pocket-id/pocket-id/pull/1215) by @stonith404)
- add option to renew API key ([#1214](https://github.com/pocket-id/pocket-id/pull/1214) by @stonith404)
- add support for email verification ([#1223](https://github.com/pocket-id/pocket-id/pull/1223) by @stonith404)
- add environment variable to disable built-in rate limiting ([9ca3d33](https://github.com/pocket-id/pocket-id/commit/9ca3d33c8897cf49a871783058205bb180529cd2) by @stonith404)
- add static api key env variable ([#1229](https://github.com/pocket-id/pocket-id/pull/1229) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.1.0...v2.2.0

## v2.1.0

### Bug Fixes

- invalid cookie name for email login code device token ([d6a7b50](https://github.com/pocket-id/pocket-id/commit/d6a7b503ff4571b1291a55a569add3374f5e2d5b) by @stonith404)

### Features

- add issuer url to oidc client details list ([#1197](https://github.com/pocket-id/pocket-id/pull/1197) by @kmendell)
- process nonce within device authorization flow ([#1185](https://github.com/pocket-id/pocket-id/pull/1185) by @justincmoy)

### Other

- run SCIM jobs in context of gocron instead of custom implementation ([4881130](https://github.com/pocket-id/pocket-id/commit/4881130eadcef0642f8a87650b7c36fda453b51b) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.0.2...v2.1.0

## v2.0.2

### Bug Fixes

- migration fails if users exist with no email address ([2f651ad](https://github.com/pocket-id/pocket-id/commit/2f651adf3b4e8d689461da2083c3afcb1eb1d477) by @stonith404)
- allow version downgrade database is dirty ([ba00f40](https://github.com/pocket-id/pocket-id/commit/ba00f40bd4b06f31d251599fcb1db63e902a6987) by @stonith404)
- localhost callback URLs with port don't match correctly ([7c34501](https://github.com/pocket-id/pocket-id/commit/7c345010556f11a593948b2a1ae558b7a8003696) by @stonith404)

### Other

- add no-op migration to postgres ([a24b2af](https://github.com/pocket-id/pocket-id/commit/a24b2afb7b8165bed05976058a8ae797adc245df) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.0.1...v2.0.2

## v2.0.1

### Bug Fixes

- admins imported from LDAP lose admin privileges ([2cce200](https://github.com/pocket-id/pocket-id/commit/2cce2008928081b5e0f0e6bcbc3f43816f082de9) by @stonith404)
- restore old input input field size ([2341da9](https://github.com/pocket-id/pocket-id/commit/2341da99e9716686cf28dd0680d751ae9da0fadc) by @stonith404)

### Other

- bump image tag to `v2` ([cd2e9f3](https://github.com/pocket-id/pocket-id/commit/cd2e9f3a2ad753815ef8da998f9b54853d953a2a) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v2.0.0...v2.0.1

## v2.0.0

### Bug Fixes

- update image format message to include WEBP ([#1133](https://github.com/pocket-id/pocket-id/pull/1133) by @sebdanielsson)
- add Japanese locale to inlang settings ([#1142](https://github.com/pocket-id/pocket-id/pull/1142) by @tai-ga)
- restrict email one time sign in token to same browser ([#1144](https://github.com/pocket-id/pocket-id/pull/1144) by @stonith404)
- rename `LDAP_ATTRIBUTE_ADMIN_GROUP` env variable to `LDAP_ADMIN_GROUP_NAME` ([e1c5021](https://github.com/pocket-id/pocket-id/commit/e1c5021eeedcbc54bad0eccd72d7ae760be61934) by @stonith404)
- make wildcard matching in callback URLs more stricter ([078152d](https://github.com/pocket-id/pocket-id/commit/078152d4dbb05dd027ff323f39d090ecb67927c7) by @stonith404)
- remove ambiguous characters from login code ([d9e7bf9](https://github.com/pocket-id/pocket-id/commit/d9e7bf9eef522d8c081fac2000bace6f95518039) by @stonith404)
- add missing translations to date picker ([894eaf3](https://github.com/pocket-id/pocket-id/commit/894eaf3cffdd9182b9c29e28b4dcb7e8bcbda26b) by @stonith404)

### Features

- add HTTP `HEAD` method support ([#1135](https://github.com/pocket-id/pocket-id/pull/1135) by @stonith404)
- add email logo customization ([#1150](https://github.com/pocket-id/pocket-id/pull/1150) by @MelvinSnijders)
- add ability define user groups for sign up tokens ([#1155](https://github.com/pocket-id/pocket-id/pull/1155) by @stonith404)
- minor redesign of auth pages ([08e4ffe](https://github.com/pocket-id/pocket-id/commit/08e4ffeb600a4a6644d91b1600b0205997ed1685) by @stonith404)
- allow audit log retention to be controlled by env variable ([#1158](https://github.com/pocket-id/pocket-id/pull/1158) by @jenic)
- restrict oidc clients by user groups per default ([#1164](https://github.com/pocket-id/pocket-id/pull/1164) by @stonith404)
- add "restricted" column to oidc client table ([1bc9f5f](https://github.com/pocket-id/pocket-id/commit/1bc9f5f7e780310d81608381544ba530df7f433b) by @stonith404)
- drop support for storing JWK on the filesystem ([f014458](https://github.com/pocket-id/pocket-id/commit/f0144584af90b918a3157a298f1bb95928a117b8) by @stonith404)
- add CLI command for importing and exporting Pocket ID data ([3420a00](https://github.com/pocket-id/pocket-id/commit/3420a000737d89a5c3c6c250d171d96126553beb) by @stonith404)
- remove DbProvider env variable and calculate it dynamically ([ba2f0f1](https://github.com/pocket-id/pocket-id/commit/ba2f0f18f4bacc5a86217dec0b0dcb6030c40cb9) by @kmendell)
- add support for SCIM provisioning ([#1182](https://github.com/pocket-id/pocket-id/pull/1182) by @stonith404)

### Other

- update AAGUIDs ([#1128](https://github.com/pocket-id/pocket-id/pull/1128) by @github-actions[bot])
- fix api key e2e test ([25f67bd](https://github.com/pocket-id/pocket-id/commit/25f67bd25a0ee0cab48d72107722e8c8428fa547) by @stonith404)
- update AAGUIDs ([#1140](https://github.com/pocket-id/pocket-id/pull/1140) by @github-actions[bot])
- upgrade dependencies ([90f555f](https://github.com/pocket-id/pocket-id/commit/90f555f7c12ff07545f7cd1a1754a8c19f5a4978) by @stonith404)
- fix type error after version bump ([edb32d8](https://github.com/pocket-id/pocket-id/commit/edb32d82b2c138433d8eb17d5a6a19f4728ae2d4) by @stonith404)
- remove `breaking/**` push trigger from actions ([461293b](https://github.com/pocket-id/pocket-id/commit/461293ba1da4ddbff2c77f23a42487b63964e474) by @stonith404)
- update AAGUIDs ([#1177](https://github.com/pocket-id/pocket-id/pull/1177) by @github-actions[bot])
- preparation for merge into main branch ([#1113](https://github.com/pocket-id/pocket-id/pull/1113) by @stonith404)
- bump pnpm to version 10.27.0 ([#1183](https://github.com/pocket-id/pocket-id/pull/1183) by @kmendell)
- update forms and other areas to use new shadcn components ([#1115](https://github.com/pocket-id/pocket-id/pull/1115) by @kmendell)
- run formatter ([e4a8ca4](https://github.com/pocket-id/pocket-id/commit/e4a8ca476cc3c7e8d8cdc8de21b5d7d99d07f7a0) by @stonith404)
- upgrade dependencies ([4776b70](https://github.com/pocket-id/pocket-id/commit/4776b70d96f3dc291394dc79c941738bbe48199a) by @stonith404)
- change translation string in e2e tests ([ffb2ef9](https://github.com/pocket-id/pocket-id/commit/ffb2ef91bd7bbe78eb29e86cd3675b695e821498) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.16.0...v2.0.0

## v1.16.0

### Bug Fixes

- use `quoted-printable` encoding for mails to prevent line limitation ([5cf73e9](https://github.com/pocket-id/pocket-id/commit/5cf73e9309640d097ba94d97851cf502b7b2e063) by @stonith404)
- automatically create parent directory of Sqlite db ([cfc9e46](https://github.com/pocket-id/pocket-id/commit/cfc9e464d983b051e7ed4da1620fae61dc73cff2) by @stonith404)
- global audit log user filter not working ([d98c0a3](https://github.com/pocket-id/pocket-id/commit/d98c0a391a747f9eea70ea01c3f984264a4a7a19) by @stonith404)
- theme mode not correctly applied if selected manually ([a1cd325](https://github.com/pocket-id/pocket-id/commit/a1cd3251cd2b7d7aca610696ef338c5d01fdce2e) by @stonith404)
- hide theme switcher on auth pages because of dynamic background ([5d6a7fd](https://github.com/pocket-id/pocket-id/commit/5d6a7fdb58b6b82894dcb9be3b9fe6ca3e53f5fa) by @stonith404)

### Documentation

- add `ENCRYPTION_KEY` to `.env.example` for breaking change preparation ([4eeb06f](https://github.com/pocket-id/pocket-id/commit/4eeb06f29d984164939bf66299075efead87ee19) by @stonith404)

### Features

- light/dark/system mode switcher ([#1081](https://github.com/pocket-id/pocket-id/pull/1081) by @kmendell)
- add support for S3 storage backend ([#1080](https://github.com/pocket-id/pocket-id/pull/1080) by @stonith404)
- add support for WEBP profile pictures ([#1090](https://github.com/pocket-id/pocket-id/pull/1090) by @stonith404)
- add database storage backend ([#1091](https://github.com/pocket-id/pocket-id/pull/1091) by @ItalyPaleAle)
- adding/removing passkeys creates an entry in audit logs ([#1099](https://github.com/pocket-id/pocket-id/pull/1099) by @ItalyPaleAle)
- add option to disable S3 integrity check ([a3c9687](https://github.com/pocket-id/pocket-id/commit/a3c968758a17e95b2e55ae179d6601d8ec2cf052) by @stonith404)
- add `Cache-Control: private, no-store` to all API routes per default ([#1126](https://github.com/pocket-id/pocket-id/pull/1126) by @stonith404)

### Other

- update pnpm to 10.20 ([#1082](https://github.com/pocket-id/pocket-id/pull/1082) by @kmendell)
- run checks on PR to `breaking/**` branches ([ab9c0f9](https://github.com/pocket-id/pocket-id/commit/ab9c0f9ac092725c70ec3a963f57bc739f425d4f) by @stonith404)
- use constants for AppEnv values ([#1098](https://github.com/pocket-id/pocket-id/pull/1098) by @ItalyPaleAle)
- bump golang.org/x/crypto from 0.43.0 to 0.45.0 in /backend in the go_modules group across 1 directory ([#1107](https://github.com/pocket-id/pocket-id/pull/1107) by @dependabot[bot])
- add Finish files ([ca888b3](https://github.com/pocket-id/pocket-id/commit/ca888b3dd221a209df5e7beb749156f7ea21e1c0) by @stonith404)
- upgrade dependencies ([4bde271](https://github.com/pocket-id/pocket-id/commit/4bde271b4715f59bd2ed1f7c18a867daf0f26b8b) by @stonith404)
- fix Dutch validation message ([f523f39](https://github.com/pocket-id/pocket-id/commit/f523f39483a06256892d17dc02528ea009c87a9f) by @stonith404)
- fix package vulnerabilities ([3d46bad](https://github.com/pocket-id/pocket-id/commit/3d46badb3cecc1ee8eb8bfc9b377108be32d4ffc) by @stonith404)
- update vscode launch.json ([#1117](https://github.com/pocket-id/pocket-id/pull/1117) by @mnestor)
- rename file backend value `fs` to `filesystem` ([8d30346](https://github.com/pocket-id/pocket-id/commit/8d30346f642b483653f7a3dec006cb0273927afb) by @stonith404)
- fix wrong storage value ([b2c718d](https://github.com/pocket-id/pocket-id/commit/b2c718d13d12b6c152e19974d3490c2ed7f5d51d) by @stonith404)
- run formatter ([14c7471](https://github.com/pocket-id/pocket-id/commit/14c7471b5272cdaf42751701d842348d0d60cd0e) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.15.0...v1.16.0

## v1.15.0

### Bug Fixes

- sorting by PKCE and re-auth of OIDC clients ([e03270e](https://github.com/pocket-id/pocket-id/commit/e03270eb9d474735ff4a1b4d8c90f1857b8cd52b) by @stonith404)
- replace %lang% placeholder in html lang ([#1071](https://github.com/pocket-id/pocket-id/pull/1071) by @daimond113)
- disabled property gets ignored when creating an user ([76e0192](https://github.com/pocket-id/pocket-id/commit/76e0192ceec339b6ddb4ad3424057d2bb48fae8f) by @stonith404)
- remove redundant indexes in Postgres ([6a038fc](https://github.com/pocket-id/pocket-id/commit/6a038fcf9afabbf00c45e42071e9bbe62ecab403) by @stonith404)

### Features

- open edit page on table row click ([f184120](https://github.com/pocket-id/pocket-id/commit/f184120890c32f1e75a918c171084878a10e8b42) by @stonith404)
- add ability to set default profile picture ([#1061](https://github.com/pocket-id/pocket-id/pull/1061) by @stonith404)

### Other

- add support for OpenBSD binaries ([d683d18](https://github.com/pocket-id/pocket-id/commit/d683d18d9109ca2850e278b78f7bf3e5aca1d34d) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.14.2...v1.15.0

## v1.14.2

### Bug Fixes

- dark oidc client icons not saved on client creation ([#1057](https://github.com/pocket-id/pocket-id/pull/1057) by @mufeedali)

### Other

- add Turkish language files ([a190529](https://github.com/pocket-id/pocket-id/commit/a190529117fe20b5b836d452b382da69abba9458) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.14.1...v1.14.2

## v1.14.1

### Bug Fixes

- Prevent blinding FOUC in dark mode ([#1054](https://github.com/pocket-id/pocket-id/pull/1054) by @mufeedali)
- use credProps to save passkey on firefox android ([#1055](https://github.com/pocket-id/pocket-id/pull/1055) by @lhoursquentin)
- ignore trailing slashes in `APP_URL` ([65616f6](https://github.com/pocket-id/pocket-id/commit/65616f65e53f3e62d18a8209929e68ddc8d2b9b8) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.14.0...v1.14.1

## v1.14.0

### Bug Fixes

- ignore trailing slash in URL ([9f0aa55](https://github.com/pocket-id/pocket-id/commit/9f0aa55be67b7a09810569250563bb388b40590a) by @stonith404)
- use constant time comparisons when validating PKCE challenges ([#1047](https://github.com/pocket-id/pocket-id/pull/1047) by @ItalyPaleAle)
- only animate login background on initial page load ([b356cef](https://github.com/pocket-id/pocket-id/commit/b356cef766697c621157235ae1d2743f3fe6720d) by @stonith404)
- make pkce requirement visible in the oidc form if client is public ([47927d1](https://github.com/pocket-id/pocket-id/commit/47927d157470daa5b5a5b30e61a2ba69110eeff9) by @stonith404)
- prevent page flickering on redirection based on auth state ([10d6403](https://github.com/pocket-id/pocket-id/commit/10d640385ff2078299a07f05e5ca3f0d392eecf7) by @stonith404)

### Features

- add various improvements to the table component ([#961](https://github.com/pocket-id/pocket-id/pull/961) by @stonith404)
- add support for dark mode oidc client icons ([#1039](https://github.com/pocket-id/pocket-id/pull/1039) by @kmendell)

### Other

- add Japanese files ([068fcc6](https://github.com/pocket-id/pocket-id/commit/068fcc65a62c76f55c9636f830fc769bd59220c4) by @kmendell)
- bump sveltekit-superforms from 2.27.1 to 2.27.4 in the npm_and_yarn group across 1 directory ([#1031](https://github.com/pocket-id/pocket-id/pull/1031) by @dependabot[bot])
- update AAGUIDs ([#1041](https://github.com/pocket-id/pocket-id/pull/1041) by @github-actions[bot])
- bump vite from 7.0.7 to 7.0.8 in the npm_and_yarn group across 1 directory ([#1042](https://github.com/pocket-id/pocket-id/pull/1042) by @dependabot[bot])
- upgrade dependencies ([6362ff9](https://github.com/pocket-id/pocket-id/commit/6362ff986124d056cc07d214855f198eab9cb97d) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.13.1...v1.14.0

## v1.13.1

### Bug Fixes

- uploading a client logo with an URL fails ([#1008](https://github.com/pocket-id/pocket-id/pull/1008) by @CzBiX)
- mark any callback url as valid if they contain a wildcard ([#1006](https://github.com/pocket-id/pocket-id/pull/1006) by @stonith404)

### Other

- cleanup root of repo, update workflow actions ([#1003](https://github.com/pocket-id/pocket-id/pull/1003) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.13.0...v1.13.1

## v1.13.0

### Bug Fixes

- uploading a client logo with an URL fails if folder doesn't exist ([ad8a90c](https://github.com/pocket-id/pocket-id/commit/ad8a90c839cc79b542b60ae66c7eb9254fa5f3e4) by @stonith404)

### Features

- add link to API docs on API key page ([2c74865](https://github.com/pocket-id/pocket-id/commit/2c74865173344766bd43ffd6ae6d93d564de47c7) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.12.0...v1.13.0

## v1.12.0

### Bug Fixes

- do not use cache=shared for in-memory SQLite ([#971](https://github.com/pocket-id/pocket-id/pull/971) by @ItalyPaleAle)
- show only country in audit log location if no city instead of Unknown ([#977](https://github.com/pocket-id/pocket-id/pull/977) by @vilisseranen)
- display login location correctly if country or city is not present ([79989fb](https://github.com/pocket-id/pocket-id/commit/79989fb176273cef070dc52c338004b443364db8) by @stonith404)
- remove previous socket file to prevent bind error ([#979](https://github.com/pocket-id/pocket-id/pull/979) by @Caian)
- tokens issued with refresh token flow don't contain groups ([#989](https://github.com/pocket-id/pocket-id/pull/989) by @ItalyPaleAle)
- make logo and oidc client images sizes consistent ([01db8c0](https://github.com/pocket-id/pocket-id/commit/01db8c0a46b69a15a40951ba863e6bc08fa8e1f8) by @stonith404)
- include port in OIDC client details ([2c1c67b](https://github.com/pocket-id/pocket-id/commit/2c1c67b5e403b365204854c5eb222a68236f3ce0) by @stonith404)
- prevent endless effect loop in login wrapper ([fc9939d](https://github.com/pocket-id/pocket-id/commit/fc9939d1f1817c0b014cc54e6525b98762835295) by @stonith404)
- improve back button handling on auth pages ([d47b203](https://github.com/pocket-id/pocket-id/commit/d47b20326f96b6fff405fcc211719bf3068085ee) by @stonith404)
- allow any image source but disallow base64 ([22f4254](https://github.com/pocket-id/pocket-id/commit/22f42549323fde8b9eaeff682bfa4c7f27e05526) by @stonith404)
- date locale can't be loaded if locale is `en` ([b81de45](https://github.com/pocket-id/pocket-id/commit/b81de451668c425bfc5ca7cd6071fe2756b31594) by @stonith404)

### Features

- support for url based icons ([#840](https://github.com/pocket-id/pocket-id/pull/840) by @kmendell)
- hide alternative sign in methods page if email login disabled ([d010be4](https://github.com/pocket-id/pocket-id/commit/d010be4c8804153b4a7f55bd4ea1cedb0df471df) by @stonith404)
- add required indicator for required inputs ([#993](https://github.com/pocket-id/pocket-id/pull/993) by @stonith404)
- add the ability to make email optional ([#994](https://github.com/pocket-id/pocket-id/pull/994) by @stonith404)

### Other

- fix whitespace after commit message ([e8b172f](https://github.com/pocket-id/pocket-id/commit/e8b172f1c3df8eca8f463d7fa25a483b90a7e66c) by @stonith404)
- update AAGUIDs ([#972](https://github.com/pocket-id/pocket-id/pull/972) by @github-actions[bot])
- remove unnecessary logo fallback ([b746ac0](https://github.com/pocket-id/pocket-id/commit/b746ac0835da059e747a829df3a74e1eae79e107) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.11.2...v1.12.0

## v1.11.2

### Bug Fixes

- embedded paths not found on windows ([c55143d](https://github.com/pocket-id/pocket-id/commit/c55143d8c995fcd604edcdd448c50669e8682e33) by @stonith404)
- do not treat certain failures in app images bootstrap as fatal ([#966](https://github.com/pocket-id/pocket-id/pull/966) by @ItalyPaleAle)
- decouple images from app config service ([#965](https://github.com/pocket-id/pocket-id/pull/965) by @stonith404)

### Other

- use git cliff for release notes ([fde4e9b](https://github.com/pocket-id/pocket-id/commit/fde4e9b38a34331137a64ce328dad6faf9885808) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.11.1...v1.11.2

## v1.11.1

### Bug Fixes

- add missing translations([8c9cac2](https://github.com/pocket-id/pocket-id/commit/8c9cac2655ddbe4872234a1b55fdd51d2f3ac31c) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.11.0...v1.11.1

## v1.11.0

### Bug Fixes

- update localized name and description of ldap group name attribute ([#892](https://github.com/pocket-id/pocket-id/pull/892) by @kmendell)
- disable sign up options in UI if `UI_CONFIG_DISABLED` ([1d7cbc2](https://github.com/pocket-id/pocket-id/commit/1d7cbc2a4ecf352d46087f30b477f6bbaa23adf5) by @stonith404)
- ensure users imported from LDAP have fields validated ([#923](https://github.com/pocket-id/pocket-id/pull/923) by @ItalyPaleAle)
- list items on previous page get unselected if other items selected on next page ([6c696b4](https://github.com/pocket-id/pocket-id/commit/6c696b46c8b60b3dc4af35c9c6cf1b8e1322f4cd) by @stonith404)
- add validation for callback URLs ([#929](https://github.com/pocket-id/pocket-id/pull/929) by @stonith404)
- key-rotate doesn't work with database storage ([#940](https://github.com/pocket-id/pocket-id/pull/940) by @ItalyPaleAle)
- make environment variables case insensitive where necessary ([#954](https://github.com/pocket-id/pocket-id/pull/954) by @stonith404)
- my apps card shouldn't take full width if only one item exists ([e7e53a8](https://github.com/pocket-id/pocket-id/commit/e7e53a8b8c87bee922167d24556aef3ea219b1a2) by @stonith404)

### Features

- add custom base url ([#858](https://github.com/pocket-id/pocket-id/pull/858) by @DerSteph)
- client_credentials flow support ([#901](https://github.com/pocket-id/pocket-id/pull/901) by @savely-krasovsky)
- add info box to app settings if UI config is disabled ([a1d8538](https://github.com/pocket-id/pocket-id/commit/a1d8538c64beb4d7e8559934985772fba27623ca) by @stonith404)
- add CSP header ([#908](https://github.com/pocket-id/pocket-id/pull/908) by @stonith404)
- return new id_token when using refresh token ([#925](https://github.com/pocket-id/pocket-id/pull/925) by @ItalyPaleAle)
- add PWA support ([#938](https://github.com/pocket-id/pocket-id/pull/938) by @stonith404)
- add support for `LOG_LEVEL` env variable ([#942](https://github.com/pocket-id/pocket-id/pull/942) by @stonith404)
- add user display name field ([#898](https://github.com/pocket-id/pocket-id/pull/898) by @kmendell)
- allow uppercase usernames ([#958](https://github.com/pocket-id/pocket-id/pull/958) by @stonith404)

### Other

- use react email for email templates ([#734](https://github.com/pocket-id/pocket-id/pull/734) by @kmendell)
- update AAGUIDs ([#903](https://github.com/pocket-id/pocket-id/pull/903) by @github-actions[bot])
- add Swedish files ([954fb4f](https://github.com/pocket-id/pocket-id/commit/954fb4f0c8c3126738baa30431e32bad6afaa9f5) by @kmendell)
- update AAGUIDs ([#926](https://github.com/pocket-id/pocket-id/pull/926) by @github-actions[bot])
- bump vite from 7.0.6 to 7.0.7 in the npm_and_yarn group across 1 directory ([#932](https://github.com/pocket-id/pocket-id/pull/932) by @dependabot[bot])
- bump axios from 1.11.0 to 1.12.0 in the npm_and_yarn group across 1 directory ([#943](https://github.com/pocket-id/pocket-id/pull/943) by @dependabot[bot])
- minify background image ([#933](https://github.com/pocket-id/pocket-id/pull/933) by @ItalyPaleAle)
- include version in changelog ([cf08929](https://github.com/pocket-id/pocket-id/commit/cf0892922beb56552504025cbfb710878caf7de4) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.10.0...v1.11.0

## v1.10.0

### Bug Fixes

- apps showed multiple times if user is in multiple groups ([641bbc9](https://github.com/pocket-id/pocket-id/commit/641bbc935191bad8afbfec90943fc3e9de7a0cb6) by @stonith404)

### Features

- redesigned sidebar with administrative dropdown ([#881](https://github.com/pocket-id/pocket-id/pull/881) by @kmendell)

### Other

- update AAGUIDs ([#885](https://github.com/pocket-id/pocket-id/pull/885) by @github-actions[bot])
- bump sveltekit to 2.36.3 and devalue to 5.3.2 ([#889](https://github.com/pocket-id/pocket-id/pull/889) by @kmendell)
- add missing translations ([#884](https://github.com/pocket-id/pocket-id/pull/884) by @savely-krasovsky)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.9.1...v1.10.0

## v1.9.1

### Bug Fixes

- sqlite migration drops allowed user groups ([d6d1a4c](https://github.com/pocket-id/pocket-id/commit/d6d1a4ced23886f255a9c2048d19ad3599a17f26) by @stonith404)

### Other

- add no tx wrap to unit tests ([51222f5](https://github.com/pocket-id/pocket-id/commit/51222f5607a172c67028d821ec2648be53e5776c) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.9.0...v1.9.1

## v1.9.0

### Bug Fixes

- don't force uuid for client id in postgres ([2ffc6ba](https://github.com/pocket-id/pocket-id/commit/2ffc6ba42af4742a13b77543142b66b3e826ab88) by @stonith404)
- sort order incorrect for apps when using postgres ([d0392d2](https://github.com/pocket-id/pocket-id/commit/d0392d25edcaa5f3c7da2aad70febf63b47763fa) by @stonith404)
- ensure SQLite has a writable temporary directory ([#876](https://github.com/pocket-id/pocket-id/pull/876) by @ItalyPaleAle)

### Features

- support automatic db migration rollbacks ([#874](https://github.com/pocket-id/pocket-id/pull/874) by @stonith404)

### Other

- add postgres down migration to 20250822000000 ([63db4d5](https://github.com/pocket-id/pocket-id/commit/63db4d51208af62bf960a5b4ce88674281ecb01d) by @stonith404)
- fix postgres e2e tests ([#877](https://github.com/pocket-id/pocket-id/pull/877) by @stonith404)
- fix playwright browsers not installed ([8999173](https://github.com/pocket-id/pocket-id/commit/8999173aa00e43ea6edac38c5637f4cbaf032c32) by @stonith404)
- use TEXT instead of VARCHAR for client ID ([654593b](https://github.com/pocket-id/pocket-id/commit/654593b4b602c9b3d9d45e500fb5c088ad58b2ee) by @stonith404)
- use matrix for e2e tests ([c1e515a](https://github.com/pocket-id/pocket-id/commit/c1e515a05fe584b17f7f1485a598a32e168d83a8) by @stonith404)
- bump golang.org/x/oauth2 from 0.26.0 to 0.27.0 in /backend in the go_modules group across 1 directory ([#879](https://github.com/pocket-id/pocket-id/pull/879) by @dependabot[bot])

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.8.1...v1.9.0

## v1.8.1

### Bug Fixes

- wrong column type for reauthentication tokens in Postgres ([#869](https://github.com/pocket-id/pocket-id/pull/869) by @ItalyPaleAle)
- migration clears allowed users groups ([5971bfb](https://github.com/pocket-id/pocket-id/commit/5971bfbfa66ecfebf2b1c08d34fcbd8c18cdc046) by @stonith404)

### Other

- update issue template ([#870](https://github.com/pocket-id/pocket-id/pull/870) by @ItalyPaleAle)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.8.0...v1.8.1

## v1.8.0

### Bug Fixes

- non admin users can't revoke oidc client but see edit link ([0e44f24](https://github.com/pocket-id/pocket-id/commit/0e44f245afcdf8179bf619613ca9ef4bffa176ca) by @stonith404)
- ignore client secret if client is public ([#836](https://github.com/pocket-id/pocket-id/pull/836) by @James18232)
- bump rollup from 4.45.3 to 4.46.3 ([#845](https://github.com/pocket-id/pocket-id/pull/845) by @gepbird)
- delete webauthn session after login to prevent replay attacks ([fe003b9](https://github.com/pocket-id/pocket-id/commit/fe003b927ce7772692439992860c804de89ce424) by @stonith404)
- move audit log call before TX is committed ([#854](https://github.com/pocket-id/pocket-id/pull/854) by @ItalyPaleAle)
- for one-time access tokens and signup tokens, pass TTLs instead of absolute expiration date ([#855](https://github.com/pocket-id/pocket-id/pull/855) by @ItalyPaleAle)
- authorization can't be revoked ([0aab3f3](https://github.com/pocket-id/pocket-id/commit/0aab3f3c7ad8c1b14939de3ded60c9f201eab8fc) by @stonith404)
- ferated identities can't be cleared ([24e2742](https://github.com/pocket-id/pocket-id/commit/24e274200fe4002d01c58cc3fa74094b598d7599) by @stonith404)
- oidc client advanced options color ([fc0c99a](https://github.com/pocket-id/pocket-id/commit/fc0c99a232b0efb1a5b5d2c551102418b1080293) by @stonith404)
- enable foreign key check for sqlite ([#863](https://github.com/pocket-id/pocket-id/pull/863) by @stonith404)

### Features

- display all accessible oidc clients in the dashboard ([#832](https://github.com/pocket-id/pocket-id/pull/832) by @stonith404)
- login code font change ([#851](https://github.com/pocket-id/pocket-id/pull/851) by @James18232)
- add option to OIDC client to require re-authentication ([#747](https://github.com/pocket-id/pocket-id/pull/747) by @MorrisMorrison)
- add default user groups and claims for new users ([#812](https://github.com/pocket-id/pocket-id/pull/812) by @zeedif)
- allow custom client IDs ([#864](https://github.com/pocket-id/pocket-id/pull/864) by @stonith404)

### Other

- update AAGUIDs ([#826](https://github.com/pocket-id/pocket-id/pull/826) by @github-actions[bot])
- update deps and Go 1.25 ([#833](https://github.com/pocket-id/pocket-id/pull/833) by @ItalyPaleAle)
- update AAGUIDs ([#844](https://github.com/pocket-id/pocket-id/pull/844) by @github-actions[bot])
- add Korean files ([d77d8eb](https://github.com/pocket-id/pocket-id/commit/d77d8eb0680061ef141e16f36b30ab679553a3ea) by @kmendell)
- use proper async calls for cleanupBackend function ([#846](https://github.com/pocket-id/pocket-id/pull/846) by @kmendell)
- strip debug symbol from backend binary ([#856](https://github.com/pocket-id/pocket-id/pull/856) by @maximerobine)
- change alternative sign in methods text ([c51265d](https://github.com/pocket-id/pocket-id/commit/c51265dafb4c0344456dc55fa5a395dfb0e1f5ca) by @stonith404)
- run formatter ([2c122d4](https://github.com/pocket-id/pocket-id/commit/2c122d413d07e4dd8c8551676ad9d8dc433328ee) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.7.0...v1.8.0

## v1.7.0

### Bug Fixes

- set input type 'email' for email-based login ([#776](https://github.com/pocket-id/pocket-id/pull/776) by @ItalyPaleAle)
- delete WebAuthn registration session after use ([#783](https://github.com/pocket-id/pocket-id/pull/783) by @ItalyPaleAle)
- admins can not delete or disable their own account ([f0c144c](https://github.com/pocket-id/pocket-id/commit/f0c144c51c635bc348222a00d3bc88bc4e0711ef) by @kmendell)
- authorization animation not working ([9ac5d51](https://github.com/pocket-id/pocket-id/commit/9ac5d5118710cad59c8c4ce7cef7ab09be3de664) by @stonith404)
- custom claims input suggestions instantly close after opening ([4d59e72](https://github.com/pocket-id/pocket-id/commit/4d59e7286666480e20c728787a95e82513509240) by @stonith404)

### Features

- Support OTel and JSON for logs (via log/slog) ([#760](https://github.com/pocket-id/pocket-id/pull/760) by @ItalyPaleAle)
- add support for `code_challenge_methods_supported` ([#794](https://github.com/pocket-id/pocket-id/pull/794) by @kmendell)
- support reading secret env vars from \_FILE ([#799](https://github.com/pocket-id/pocket-id/pull/799) by @ItalyPaleAle)
- add robots.txt to block indexing ([#806](https://github.com/pocket-id/pocket-id/pull/806) by @Etienne-bdt)
- user application dashboard ([#727](https://github.com/pocket-id/pocket-id/pull/727) by @kmendell)

### Other

- add Ukrainian files ([51b73c9](https://github.com/pocket-id/pocket-id/commit/51b73c9c3162f956ac8bf5de54fad03ec6c18bb2) by @kmendell)
- bump form-data from 4.0.1 to 4.0.4 in /frontend in the npm_and_yarn group across 1 directory ([#771](https://github.com/pocket-id/pocket-id/pull/771) by @dependabot[bot])
- bump axios from 1.10.0 to 1.11.0 in /frontend in the npm_and_yarn group across 1 directory ([#777](https://github.com/pocket-id/pocket-id/pull/777) by @dependabot[bot])
- add Vietnamese files ([60f0b28](https://github.com/pocket-id/pocket-id/commit/60f0b280767ace788409de87a7e9d7928f200bf0) by @kmendell)
- rename glass-row-item to passkey-row ([c359b5b](https://github.com/pocket-id/pocket-id/commit/c359b5be065887b7526463adf9f349b9d586b75c) by @kmendell)
- update dependencies and fix zod/4 import path ([ffed465](https://github.com/pocket-id/pocket-id/commit/ffed465f09e174c969fce23674c68ecbd482a1ce) by @kmendell)
- update dependencies and fix zod/4 import path ([f3c6521](https://github.com/pocket-id/pocket-id/commit/f3c6521f2be633b107eaf0d1839db37b17d60638) by @kmendell)
- fix federated credentials type error ([56ee7d9](https://github.com/pocket-id/pocket-id/commit/56ee7d946fc3cad1ed8a94f3665d393de4d8b81e) by @kmendell)
- update Vietnamese display name ([12a7a6a](https://github.com/pocket-id/pocket-id/commit/12a7a6a5c5bec4f209260b90fc06e2e2201aecdf) by @kmendell)
- complete conversion of log calls to slog ([#787](https://github.com/pocket-id/pocket-id/pull/787) by @ItalyPaleAle)
- additional logs for database connections ([#813](https://github.com/pocket-id/pocket-id/pull/813) by @ItalyPaleAle)
- use reflection to mark file based env variables ([#815](https://github.com/pocket-id/pocket-id/pull/815) by @stonith404)
- switch from npm to pnpm ([#786](https://github.com/pocket-id/pocket-id/pull/786) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.6.4...v1.7.0

## v1.6.4

### Bug Fixes

- migration fails on postgres ([#762](https://github.com/pocket-id/pocket-id/pull/762) by @ItalyPaleAle)

### Other

- remove labels from issue templates ([4c76de4](https://github.com/pocket-id/pocket-id/commit/4c76de45ed24ae899dfa35d96a87fec2d22a2a2a) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.6.3...v1.6.4

## v1.6.3

### Bug Fixes

- allow passkey names up to 50 characters ([b03e91b](https://github.com/pocket-id/pocket-id/commit/b03e91b6530c2393ad20ac49aa2cb2b4962651b2) by @kmendell)
- use object-contain for images on oidc-client list ([d3bc179](https://github.com/pocket-id/pocket-id/commit/d3bc1797b65ec8bc9201c55d06f3612093f3a873) by @kmendell)
- ensure user inputs are normalized ([#724](https://github.com/pocket-id/pocket-id/pull/724) by @ItalyPaleAle)
- use user-agent for identifying known device signins ([ef1d599](https://github.com/pocket-id/pocket-id/commit/ef1d5996624fc534190f80a26f2c48bbad206f49) by @kmendell)
- show rename and delete buttons for passkeys without hovering over the row ([2952b15](https://github.com/pocket-id/pocket-id/commit/2952b1575542ecd0062fe740e2d6a3caad05190d) by @kmendell)

### Other

- use issue types for new issues ([db94f81](https://github.com/pocket-id/pocket-id/commit/db94f8193784d2f02b588aa7d2295716f00eea80) by @kmendell)
- use correct svelte 5 syntax for signup token modal ([f145903](https://github.com/pocket-id/pocket-id/commit/f145903eb09a5b22647694bf8483559197e1663c) by @kmendell)
- upgrade dependencies ([#752](https://github.com/pocket-id/pocket-id/pull/752) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.6.2...v1.6.3

## v1.6.2

### Bug Fixes

- login failures on Postgres when IP is null ([#737](https://github.com/pocket-id/pocket-id/pull/737) by @ItalyPaleAle)
- ensure confirmation dialog shows on top of other components ([f103a54](https://github.com/pocket-id/pocket-id/commit/f103a547904070c5b192e519c8b5a8fed9d80e96) by @kmendell)

### Other

- update AAGUIDs ([#729](https://github.com/pocket-id/pocket-id/pull/729) by @github-actions[bot])
- Fix inconsistent punctuation marks for the language name of zh-TW ([#731](https://github.com/pocket-id/pocket-id/pull/731) by @xlionjuan)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.6.1...v1.6.2

## v1.6.1

### Other

- use `latest-distroless` tag for latest distroless images ([f565c70](https://github.com/pocket-id/pocket-id/commit/f565c702e57c390e079de258fcd46239af26d96e) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.6.0...v1.6.1

## v1.6.0

### Bug Fixes

- add missing error check in initial user setup ([fceb6fa](https://github.com/pocket-id/pocket-id/commit/fceb6fa7b4701a3645c4c2353bcd108b15d69ded) by @stonith404)
- app config forms not updating with latest values ([#696](https://github.com/pocket-id/pocket-id/pull/696) by @kmendell)
- auth fails when client IP is empty on Postgres ([#695](https://github.com/pocket-id/pocket-id/pull/695) by @ItalyPaleAle)
- token introspection authentication not handled correctly ([#704](https://github.com/pocket-id/pocket-id/pull/704) by @stonith404)
- allow profile picture update even if "allow own account edit" enabled ([9872608](https://github.com/pocket-id/pocket-id/commit/9872608d61a486f7b775f314d9392e0620bcd891) by @stonith404)
- support non UTF-8 LDAP IDs ([#714](https://github.com/pocket-id/pocket-id/pull/714) by @stonith404)
- linter issues ([#719](https://github.com/pocket-id/pocket-id/pull/719) by @ItalyPaleAle)
- actually fix linter issues ([#720](https://github.com/pocket-id/pocket-id/pull/720) by @ItalyPaleAle)
- show friendly name in user group selection ([5c9e504](https://github.com/pocket-id/pocket-id/commit/5c9e504291b3bffe947bcbe907701806e301d1fe) by @stonith404)
- keep sidebar in settings sticky ([e46f60a](https://github.com/pocket-id/pocket-id/commit/e46f60ac8d6944bcea54d0708af1950d98f66c3c) by @stonith404)
- custom claims input suggestions flickering ([49f1ab2](https://github.com/pocket-id/pocket-id/commit/49f1ab2f75df97d551fff5acbadcd55df74af617) by @stonith404)

### Features

- enhance language selection message and add translation contribution link ([be52660](https://github.com/pocket-id/pocket-id/commit/be526602273c1689cb4057ca96d4214e7f817d1d) by @stonith404)
- encrypt private keys saved on disk and in database ([#682](https://github.com/pocket-id/pocket-id/pull/682) by @ItalyPaleAle)
- add "key-rotate" command ([#709](https://github.com/pocket-id/pocket-id/pull/709) by @ItalyPaleAle)
- distroless container additional variant + healthcheck command ([#716](https://github.com/pocket-id/pocket-id/pull/716) by @ItalyPaleAle)
- add support for OAuth 2.0 Authorization Server Issuer Identification ([bf04256](https://github.com/pocket-id/pocket-id/commit/bf042563e997d57bb087705a5789fd72ffbed467) by @stonith404)

### Other

- use github.com/jinzhu/copier for MapStruct ([#698](https://github.com/pocket-id/pocket-id/pull/698) by @ItalyPaleAle)
- add CODEOWNERS file ([2ecc1ab](https://github.com/pocket-id/pocket-id/commit/2ecc1abbad5899823fdcda60d0df0c773cd1bb2e) by @kmendell)
- update CODEOWNERS to be global ([459a4fd](https://github.com/pocket-id/pocket-id/commit/459a4fd727e9b64f2c4eb9da2d1c096aac8c4fec) by @kmendell)
- use correct team name for codeowners ([3a29027](https://github.com/pocket-id/pocket-id/commit/3a2902789efa0c22f60e3b04c49c1a2ca131a5f9) by @kmendell)
- run formatter ([857b9cc](https://github.com/pocket-id/pocket-id/commit/857b9cc864fd77ed93346c46cf1f97b896e112f2) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.5.0...v1.6.0

## v1.5.0

### Bug Fixes

- remove duplicate request logging ([#678](https://github.com/pocket-id/pocket-id/pull/678) by @ryankask)
- error page flickering after sign out ([1a77bd9](https://github.com/pocket-id/pocket-id/commit/1a77bd9914ea01e445ff3d6e116c9ed3bcfbf153) by @stonith404)
- users can't be updated by admin if self account editing is disabled ([29cb551](https://github.com/pocket-id/pocket-id/commit/29cb5513a03d1a9571969c8a42deec9b2bdee037) by @stonith404)
- less noisy logging for certain GET requests ([#681](https://github.com/pocket-id/pocket-id/pull/681) by @11notes)
- margin of user sign up description ([052ac00](https://github.com/pocket-id/pocket-id/commit/052ac008c3a8c910d1ce79ee99b2b2f75e4090f4) by @stonith404)
- improve accent color picker disabled state ([d976bf5](https://github.com/pocket-id/pocket-id/commit/d976bf5965eda10e3ecb71821c23e93e5d712a02) by @stonith404)
- double double full stops for certain error messages ([d070b9a](https://github.com/pocket-id/pocket-id/commit/d070b9a778d7d1a51f2fa62d003f2331a96d6c91) by @stonith404)

### Documentation

- clarify confusing user update logic ([1fdb058](https://github.com/pocket-id/pocket-id/commit/1fdb058386a175107c5d28eb2e59eab1954756ad) by @stonith404)

### Features

- self-service user signup ([#672](https://github.com/pocket-id/pocket-id/pull/672) by @kmendell)
- redact sensitive app config variables if set with env variable ([ba61cdb](https://github.com/pocket-id/pocket-id/commit/ba61cdba4eb3d5659f3ae6b6c21249985c0aa630) by @stonith404)
- improve initial admin creation workflow ([287314f](https://github.com/pocket-id/pocket-id/commit/287314f01644e42ddb2ce1b1115bd14f2f0c1768) by @stonith404)

### Other

- add formatter to Playwright tests ([73e7e0b](https://github.com/pocket-id/pocket-id/commit/73e7e0b1c548f322e6a646cc43ec069cc04132c2) by @stonith404)
- fix e2e tests ([4b82975](https://github.com/pocket-id/pocket-id/commit/4b829757b24149f56a57d3e6574018c162367843) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.4.1...v1.5.0

## v1.4.1

### Bug Fixes

- app not starting if UI config is disabled and Postgres is used ([7d36bda](https://github.com/pocket-id/pocket-id/commit/7d36bda769e25497dec6b76206a4f7e151b0bd72) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.4.0...v1.4.1

## v1.4.0

### Bug Fixes

- allow images with uppercase file extension ([1bcb50e](https://github.com/pocket-id/pocket-id/commit/1bcb50edc335886dd722a4c69960c48cc3cd1687) by @stonith404)
- reduce duration of animations on login and signin page ([#648](https://github.com/pocket-id/pocket-id/pull/648) by @ItalyPaleAle)
- center oidc client images if they are smaller than the box ([946c534](https://github.com/pocket-id/pocket-id/commit/946c534b0877a074a6b658060f9af27e4061397c) by @stonith404)
- explicitly cache images to prevent unexpected behavior ([2e5d268](https://github.com/pocket-id/pocket-id/commit/2e5d2687982186c12e530492292d49895cb6043a) by @stonith404)
- use inline style for dynamic background image URL instead of Tailwind class ([bef77ac](https://github.com/pocket-id/pocket-id/commit/bef77ac8dca2b98b6732677aaafbc28f79d00487) by @stonith404)

### Features

- auto-focus on the login buttons ([#647](https://github.com/pocket-id/pocket-id/pull/647) by @ItalyPaleAle)
- use icon instead of text on application image update hover state ([215531d](https://github.com/pocket-id/pocket-id/commit/215531d65c6683609b0b4a5505fdb72696fdb93e) by @stonith404)
- ui accent colors ([#643](https://github.com/pocket-id/pocket-id/pull/643) by @kmendell)
- allow setting unix socket mode ([#661](https://github.com/pocket-id/pocket-id/pull/661) by @CnTeng)
- location filter for global audit log ([#662](https://github.com/pocket-id/pocket-id/pull/662) by @kmendell)
- configurable local ipv6 ranges for audit log ([#657](https://github.com/pocket-id/pocket-id/pull/657) by @kmendell)

### Other

- Update spelling and grammar in en.json ([#650](https://github.com/pocket-id/pocket-id/pull/650) by @amazingca)
- run formatter ([fd3c76f](https://github.com/pocket-id/pocket-id/commit/fd3c76ffa37969b13fea43a625dc2ea5a7027692) by @stonith404)
- run formatter ([5814549](https://github.com/pocket-id/pocket-id/commit/5814549cbe80e926c9f1b9abf6ee9f3315e84154) by @stonith404)
- only build required binaries for `next` image ([3717a66](https://github.com/pocket-id/pocket-id/commit/3717a663d96331b6b266d91c57abc2ba94513ce9) by @stonith404)
- cancel `build-next` action if new one starts ([c77167d](https://github.com/pocket-id/pocket-id/commit/c77167df462bed512c7d3275aade6e2c5e7d180d) by @stonith404)
- use `v1` tag in example `docker-compose.yml` ([c8eb034](https://github.com/pocket-id/pocket-id/commit/c8eb034c492001deb3a47dd3f3c2a366f784bb3c) by @stonith404)
- remove unused crypto util ([d5928f6](https://github.com/pocket-id/pocket-id/commit/d5928f6fea0268b8c64e7b5dba5218208f269c37) by @stonith404)
- add configuration for backend hot reloading ([481df3b](https://github.com/pocket-id/pocket-id/commit/481df3bcb9816df27feba71853f02214e9b9809c) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.3.1...v1.4.0

## v1.3.1

### Bug Fixes

- change timestamp of `client_credentials.sql` migration ([2935236](https://github.com/pocket-id/pocket-id/commit/2935236acee9c78c2fe6787ec8b5f53ae0eca047) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.3.0...v1.3.1

## v1.3.0

### Bug Fixes

- don't load app config and user on every route change ([bdcef60](https://github.com/pocket-id/pocket-id/commit/bdcef60cab6a61e1717661e918c42e3650d23fee) by @stonith404)
- UI config overridden by env variables don't apply on first start ([5e9096e](https://github.com/pocket-id/pocket-id/commit/5e9096e328741ba2a0e03835927fe62e6aea2a89) by @stonith404)
- OIDC client image can't be deleted ([61b62d4](https://github.com/pocket-id/pocket-id/commit/61b62d461200c1359a16c92c9c62530362a4785c) by @stonith404)
- use full width for audit log filters ([575b2f7](https://github.com/pocket-id/pocket-id/commit/575b2f71e9f1ff9c4f6fd411b136676c213b7201) by @stonith404)
- misleading text for disable animations option ([657a51f](https://github.com/pocket-id/pocket-id/commit/657a51f7ed8a77e8a937971032091058aacfded6) by @stonith404)

### Documentation

- fix pagination API docs ([ea4e486](https://github.com/pocket-id/pocket-id/commit/ea4e48680c12f433900246240f56b440d9bbea4a) by @stonith404)
- remove difficult to maintain OpenAPI properties ([3cc82d8](https://github.com/pocket-id/pocket-id/commit/3cc82d8522b2e1107a312d9ff89683af99af76fd) by @stonith404)

### Features

- add API endpoint for user authorized clients ([d217083](https://github.com/pocket-id/pocket-id/commit/d217083059120171d5c555b09eefe6ba3c8a8d42) by @stonith404)
- add unix socket support ([#615](https://github.com/pocket-id/pocket-id/pull/615) by @CnTeng)
- JWT bearer assertions for client authentication ([#566](https://github.com/pocket-id/pocket-id/pull/566) by @ItalyPaleAle)
- oidc client data preview ([#624](https://github.com/pocket-id/pocket-id/pull/624) by @kmendell)
- new color theme for the UI ([97f7326](https://github.com/pocket-id/pocket-id/commit/97f7326da40265a954340d519661969530f097a0) by @stonith404)
- allow introspection and device code endpoints to use Federated Client Credentials ([#640](https://github.com/pocket-id/pocket-id/pull/640) by @ItalyPaleAle)

### Other

- run fomratter ([dc5d7bb](https://github.com/pocket-id/pocket-id/commit/dc5d7bb2f3eae4759760c8243562fae0a56be374) by @stonith404)
- add Danish language files ([b650d6d](https://github.com/pocket-id/pocket-id/commit/b650d6d423ce5ee4676bb0c214b1f23cc0913cde) by @stonith404)
- add Traditional Chinese files ([31a803b](https://github.com/pocket-id/pocket-id/commit/31a803b2430ee1926a857f586a698ac54c29f9f6) by @stonith404)
- add workflow for building 'next' docker image ([#633](https://github.com/pocket-id/pocket-id/pull/633) by @kmendell)
- upgrade to Zod v4 ([#623](https://github.com/pocket-id/pocket-id/pull/623) by @stonith404)
- add missing permission ([f403eed](https://github.com/pocket-id/pocket-id/commit/f403eed12cec0ea6f548d9fa79d20727bf06cf64) by @stonith404)
- add missing attestions permission ([b25e95f](https://github.com/pocket-id/pocket-id/commit/b25e95fc4aed239f0d85771c28fe2cbacdc94112) by @stonith404)
- update AAGUIDs ([#639](https://github.com/pocket-id/pocket-id/pull/639) by @github-actions[bot])
- upgrade to Shadcn v1.0.0 ([242d87a](https://github.com/pocket-id/pocket-id/commit/242d87a54bb9e85434e58349b029bbe5d10d9deb) by @stonith404)
- add docs link and rename to Federated Client Credentials ([#636](https://github.com/pocket-id/pocket-id/pull/636) by @ItalyPaleAle)
- add branch check to release script ([a09d529](https://github.com/pocket-id/pocket-id/commit/a09d529027472ce4f77211dbe0c090795a558dab) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.2.0...v1.3.0

## v1.2.0

### Bug Fixes

- show LAN for auditlog location for internal networks ([b874681](https://github.com/pocket-id/pocket-id/commit/b8746818240fde052e6f3b5db5c3355d7bbfcbda) by @kmendell)
- small fixes in analytics_job ([#582](https://github.com/pocket-id/pocket-id/pull/582) by @ItalyPaleAle)
- run jobs at interval instead of specific time ([#585](https://github.com/pocket-id/pocket-id/pull/585) by @ItalyPaleAle)
- don't use TOFU for logout callback URLs ([#588](https://github.com/pocket-id/pocket-id/pull/588) by @ItalyPaleAle)
- clear default app config variables from database ([decf8ec](https://github.com/pocket-id/pocket-id/commit/decf8ec70b5f6a69fe201d6e4ad60ee62e374ad0) by @stonith404)
- allow users to update their locale even when own account update disabled ([6c00aaa](https://github.com/pocket-id/pocket-id/commit/6c00aaa3efa75c76d340718698a0f4556e8de268) by @stonith404)
- fallback to primary language if no translation available for specific country ([2440379](https://github.com/pocket-id/pocket-id/commit/2440379cd11b4a6da7c52b122ba8f49d7c72ce1d) by @stonith404)
- whitelist authorization header for CORS ([b9489b5](https://github.com/pocket-id/pocket-id/commit/b9489b5e9a32a2a3f54d48705e731a7bcf188d20) by @stonith404)
- improve spacing on auth screens ([04fcf11](https://github.com/pocket-id/pocket-id/commit/04fcf1110e97b42dc5f0c20e169c569075d1e797) by @stonith404)
- page scrolls up on form submisssion ([31ad904](https://github.com/pocket-id/pocket-id/commit/31ad904367e53dd47a15abcce5402dfe84828a14) by @stonith404)

### Documentation

- use https in `.env.example` ([c24a554](https://github.com/pocket-id/pocket-id/commit/c24a5546a5254d56f58658a2d3d74b5431508b67) by @stonith404)

### Features

- auto detect callback url ([#583](https://github.com/pocket-id/pocket-id/pull/583) by @kmendell)

### Other

- adapt unit test for new app config default value behavior ([00259f8](https://github.com/pocket-id/pocket-id/commit/00259f88195e56dcb3e0c2bb3c53a2f2c489d382) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.1.0...v1.2.0

## v1.1.0

### Bug Fixes

- use ldapAttributeUserUsername for finding group members ([#565](https://github.com/pocket-id/pocket-id/pull/565) by @kmendell)
- run user group count inside a transaction ([f03b80f](https://github.com/pocket-id/pocket-id/commit/f03b80f9d7f2529d8cef23ca6a742a914a4ec883) by @stonith404)

### Features

- require user verification for passkey sign in ([68e4b67](https://github.com/pocket-id/pocket-id/commit/68e4b67bd212e31ecc20277bfd293c94bf7f3642) by @stonith404)
- show allowed group count on oidc client list ([#567](https://github.com/pocket-id/pocket-id/pull/567) by @kmendell)
- add daily heartbeat request for counting Pocket ID instances ([#578](https://github.com/pocket-id/pocket-id/pull/578) by @stonith404)

### Other

- update AAGUIDs ([#576](https://github.com/pocket-id/pocket-id/pull/576) by @github-actions[bot])
- tag container images with v{major} ([#577](https://github.com/pocket-id/pocket-id/pull/577) by @maximbaz)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v1.0.0...v1.1.0

## v1.0.0

### Bug Fixes

- custom logo not correctly loaded if UI configuration is disabled ([bf710ae](https://github.com/pocket-id/pocket-id/commit/bf710aec5625c9dcb43c83d920318a036a135bae) by @stonith404)
- animation speed set to max of 300ms ([c726c16](https://github.com/pocket-id/pocket-id/commit/c726c1621b8bd88b20cb05263f6d10888f0af8e2) by @kmendell)
- authorize page doesn't load ([c3a03db](https://github.com/pocket-id/pocket-id/commit/c3a03db8b0f87cddc927481cfad2ccc391f98869) by @stonith404)
- ldap tests ([4dc0b2f](https://github.com/pocket-id/pocket-id/commit/4dc0b2f37f9a57ba1c7ea084dc2a713f283d1b14) by @kmendell)
- remove curly bracket from user group URL ([5fa15f6](https://github.com/pocket-id/pocket-id/commit/5fa15f60984a8f2a02f15900860c3a3097032e1b) by @stonith404)
- remove nested button in user group list ([f57c8d3](https://github.com/pocket-id/pocket-id/commit/f57c8d347e127027378aad8831a8e4dfebfef060) by @stonith404)
- add back month and year selection for date picker ([6c35570](https://github.com/pocket-id/pocket-id/commit/6c35570e78813ca6af1bae6a0374d7483bff9824) by @stonith404)
- show correct app name on sign out page ([131f470](https://github.com/pocket-id/pocket-id/commit/131f470757044fddd0989a76e9dc9e310f19819c) by @stonith404)
- use pointer cursor for menu items ([f820fc8](https://github.com/pocket-id/pocket-id/commit/f820fc830161499edb0da2df334e4e473d5825ae) by @stonith404)
- use same color as title for description in alert ([e19b33f](https://github.com/pocket-id/pocket-id/commit/e19b33fc2e2b9dd149da1f9351aca2e839ffae04) by @stonith404)
- trim whitespaces from string inputs ([#537](https://github.com/pocket-id/pocket-id/pull/537) by @stonith404)

### Documentation

- adapt contribution guide ([cbe7aa6](https://github.com/pocket-id/pocket-id/commit/cbe7aa6eecf0ba73cfe7f05db90ce63d893826ec) by @stonith404)

### Features

- improve buttons styling ([c37386f](https://github.com/pocket-id/pocket-id/commit/c37386f8b2f2c64bd9e7c437879a2217846852b5) by @stonith404)

### Other

- update AAGUIDs ([#523](https://github.com/pocket-id/pocket-id/pull/523) by @github-actions[bot])
- remove old DB env variables, and jwk migrations logic ([#529](https://github.com/pocket-id/pocket-id/pull/529) by @kmendell)
- switch SQLite driver to pure-Go implementation ([#530](https://github.com/pocket-id/pocket-id/pull/530) by @ItalyPaleAle)
- flaky unit test in db_bootstrap_test ([#532](https://github.com/pocket-id/pocket-id/pull/532) by @ItalyPaleAle)
- update options API for simplewebauthn ([#543](https://github.com/pocket-id/pocket-id/pull/543) by @RealOrangeOne)
- update AAGUIDs ([#547](https://github.com/pocket-id/pocket-id/pull/547) by @github-actions[bot])
- add Polish translations ([#554](https://github.com/pocket-id/pocket-id/pull/554) by @mikolaj92)
- serve the static frontend trough the backend ([f8a7467](https://github.com/pocket-id/pocket-id/commit/f8a7467ec0e939f90d19211a0a0efc5e17a58127) by @stonith404)
- update release pipelines ([35b227c](https://github.com/pocket-id/pocket-id/commit/35b227cd17efa1ff37d76aee09d2f0081a69df68) by @ItalyPaleAle)
- replace create-one-time-access-token script with in-app functionality ([cb2a9f9](https://github.com/pocket-id/pocket-id/commit/cb2a9f9f7d2cd7cd19ecabbcb883ac6c8118c4aa) by @ItalyPaleAle)
- address linter's complaint in 1.0 branch ([3896b7b](https://github.com/pocket-id/pocket-id/commit/3896b7bb3b30ff8887a30d95778829533d62ed40) by @ItalyPaleAle)
- some clean-up in OIDC service and controller ([b71c84c](https://github.com/pocket-id/pocket-id/commit/b71c84c355c8feaadd7799cc54ca444ef8abce43) by @ItalyPaleAle)
- remove pocket-id binary ([b2e8993](https://github.com/pocket-id/pocket-id/commit/b2e89934de61d5ec4df85a9d5186bb0be6f48321) by @kmendell)
- add pocket-id to .gitignore ([8326bfd](https://github.com/pocket-id/pocket-id/commit/8326bfd13694cf712f918510d200c7aba84d65b8) by @kmendell)
- add `.well-known` to development reverse proxy ([05b443d](https://github.com/pocket-id/pocket-id/commit/05b443d984ec7758fa85720c89c2671652ac3328) by @stonith404)
- migrate shadcn-components to Svelte 5 and TW4 ([28c8599](https://github.com/pocket-id/pocket-id/commit/28c85990baa473f6083660f21cc20ddffa58104c) by @kmendell)
- adapt e2e tests ([ac6df53](https://github.com/pocket-id/pocket-id/commit/ac6df536ef266d58eecbbfd7c077c56f959b12ec) by @stonith404)
- use bits-10 as selector ([21cb331](https://github.com/pocket-id/pocket-id/commit/21cb3310d66dcc6e3ad372d8873ba6e5629f3159) by @kmendell)
- wait for network ([53f212f](https://github.com/pocket-id/pocket-id/commit/53f212fd3a22b10e8221ed8647eb26453ab8f5f9) by @kmendell)
- move e2e tests to root of repository ([966a566](https://github.com/pocket-id/pocket-id/commit/966a566adeb5e128c0988239d06dbfb820cdce30) by @stonith404)
- start test containers with Docker Compose ([ebcf861](https://github.com/pocket-id/pocket-id/commit/ebcf861aa682c46294d88584e60cc004e229b4e3) by @stonith404)
- fix `.auth` path of e2e tests ([ca5e754](https://github.com/pocket-id/pocket-id/commit/ca5e754aea0a851eeb3cc044d6618c340653c189) by @stonith404)
- move `auth.setup.ts` into `specs` folder ([9fff6ec](https://github.com/pocket-id/pocket-id/commit/9fff6ec3b61ef6bb90e8b1aef51b8e95b7d617d5) by @stonith404)
- fix change locale test ([5b3ff7b](https://github.com/pocket-id/pocket-id/commit/5b3ff7b8798d7b2e241d3f996a1e4e37b85c0e09) by @stonith404)
- fix lldap setup if data already seeded ([3042de2](https://github.com/pocket-id/pocket-id/commit/3042de2ce1e9e3102eea464aab4ca2e93c5aea05) by @stonith404)
- add missing types to Playwright tests ([a65c0b3](https://github.com/pocket-id/pocket-id/commit/a65c0b3da346c5882fb4f5fee59edad32d6b5dba) by @stonith404)
- fix e2e tests after shadcn upgrade ([869c4c5](https://github.com/pocket-id/pocket-id/commit/869c4c5871b9b33044713fa98d79786b28b2939f) by @stonith404)
- exclude binary from project root ([0d4d538](https://github.com/pocket-id/pocket-id/commit/0d4d5386c77eb146064dcdc4feaa69709e27fbf5) by @stonith404)
- remove unused `data.json` ([2a457ac](https://github.com/pocket-id/pocket-id/commit/2a457ac8e9bb7917a703a948501fc1edff4ad27c) by @stonith404)
- add major flag to release script ([2793eb4](https://github.com/pocket-id/pocket-id/commit/2793eb4ebd50feb209e9e9f5f8516a3f0a15323c) by @stonith404)
- upgrade `build-push-action` ([ed0e566](https://github.com/pocket-id/pocket-id/commit/ed0e566e99c9a66623fc7a09eaa8d9472764ecb5) by @stonith404)
- remove default value from `TARGETARCH` in Dockerfile ([7691622](https://github.com/pocket-id/pocket-id/commit/769162227419bf379ebe39b285de76b7223c527a) by @stonith404)
- fix subject digest in container image attestation ([31ae8ca](https://github.com/pocket-id/pocket-id/commit/31ae8cac964668eeb361bc20eceba8e2eca3623e) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.53.0...v1.0.0

## v0.53.0

### Bug Fixes

- handle CORS correctly for endpoints that SPAs need ([#513](https://github.com/pocket-id/pocket-id/pull/513) by @stonith404)

### Features

- add support for `TZ` environment variable ([5e2e947](https://github.com/pocket-id/pocket-id/commit/5e2e947fe09fa881a7bbc70133a243a4baf30e90) by @stonith404)

### Other

- organize imports ([ba256c7](https://github.com/pocket-id/pocket-id/commit/ba256c76bc84d4acb904fcdf41728d8c9732cc48) by @stonith404)
- add e2e LDAP tests ([#466](https://github.com/pocket-id/pocket-id/pull/466) by @kmendell)
- remove wait for LDAP sync ([de648dd](https://github.com/pocket-id/pocket-id/commit/de648dd6daac8af51bed4fba695cc3c0e4a79039) by @stonith404)
- run formatter ([e0db469](https://github.com/pocket-id/pocket-id/commit/e0db4695acd82246bc638745d56e935b199f98b6) by @stonith404)
- add explicit permissions to actions ([90bdd29](https://github.com/pocket-id/pocket-id/commit/90bdd29fb67e9ffc13384b9b8ce19b76b789efc2) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.52.0...v0.53.0

## v0.52.0

### Bug Fixes

- correctly set script permissions inside Docker container ([c55fef0](https://github.com/pocket-id/pocket-id/commit/c55fef057cdcec867af91b29968541983cd80ec0) by @stonith404)

### Features

- OpenTelemetry tracing and metrics ([#495](https://github.com/pocket-id/pocket-id/pull/495) by @daenney)
- add healthz endpoint ([#494](https://github.com/pocket-id/pocket-id/pull/494) by @ItalyPaleAle)

### Other

- add svelte-check workflow for the frontend ([8ec2388](https://github.com/pocket-id/pocket-id/commit/8ec238826903f1daf557e8118b42c5b794c833a0) by @kmendell)
- build frontend to include paraglide before running svelte-check ([5d78445](https://github.com/pocket-id/pocket-id/commit/5d784455014adf29f51a5b7a48b7f9f673427308) by @kmendell)
- create a PR instead of commiting for update aaguids workflow ([364f5b3](https://github.com/pocket-id/pocket-id/commit/364f5b38b944b7c528fadb6ee0932cd0ac8d98b4) by @stonith404)
- update AAGUIDs ([#507](https://github.com/pocket-id/pocket-id/pull/507) by @github-actions[bot])

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.51.1...v0.52.0

## v0.51.1

### Bug Fixes

- last name still showing as required on account form ([#492](https://github.com/pocket-id/pocket-id/pull/492) by @kmendell)
- non admin users weren't able to call the end session endpoint ([6bd6cef](https://github.com/pocket-id/pocket-id/commit/6bd6cefaa6dc571a319a6a1c2b2facc2404eadd3) by @stonith404)
- allow LDAP users to update their locale ([0b9cbf4](https://github.com/pocket-id/pocket-id/commit/0b9cbf47e36a332cfd854aa92e761264fb3e4795) by @stonith404)

### Other

- bump vite from 6.2.6 to 6.3.4 in /frontend in the npm_and_yarn group across 1 directory ([#496](https://github.com/pocket-id/pocket-id/pull/496) by @dependabot[bot])
- complete graceful shutdown implementation and add service runner ([#493](https://github.com/pocket-id/pocket-id/pull/493) by @ItalyPaleAle)
- fix type errors ([f4c6cff](https://github.com/pocket-id/pocket-id/commit/f4c6cff4613ff986b3954403f5dd894c5fbf2dac) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.51.0...v0.51.1

## v0.51.0

### Bug Fixes

- updating scopes of an authorized client fails with Postgres ([0a24ab8](https://github.com/pocket-id/pocket-id/commit/0a24ab80010eb5a15d99915802c6698274a5c57c) by @stonith404)
- hide global audit log switch for non admin users ([1efd1d1](https://github.com/pocket-id/pocket-id/commit/1efd1d182dbb6190d3c7e27034426c9e48781b4a) by @stonith404)
- return correct error message if user isn't authorized ([86d2b5f](https://github.com/pocket-id/pocket-id/commit/86d2b5f59f26cb944017826cbd8df915cdc986f1) by @stonith404)
- do not require PKCE for public clients ([ce24372](https://github.com/pocket-id/pocket-id/commit/ce24372c571cc3b277095dc6a4107663d64f45b3) by @stonith404)

### Features

- new login code card position for mobile devices ([#452](https://github.com/pocket-id/pocket-id/pull/452) by @James18232)

### Other

- reorganize imports ([4614769](https://github.com/pocket-id/pocket-id/commit/4614769b84e6dfd9414eeeb2b347d056069beca2) by @stonith404)
- graceful shutdown for server ([#482](https://github.com/pocket-id/pocket-id/pull/482) by @ItalyPaleAle)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.50.0...v0.51.0

## v0.50.0

### Bug Fixes

- rootless Caddy data and configuration ([#470](https://github.com/pocket-id/pocket-id/pull/470) by @eiqnepm)
- do not override XDG_DATA_HOME/XDG_CONFIG_HOME if they are already set ([#472](https://github.com/pocket-id/pocket-id/pull/472) by @ItalyPaleAle)
- prevent deadlock when trying to delete LDAP users ([#471](https://github.com/pocket-id/pocket-id/pull/471) by @ItalyPaleAle)
- pass context to methods that were missing it ([#487](https://github.com/pocket-id/pocket-id/pull/487) by @ItalyPaleAle)

### Features

- make family name optional ([#476](https://github.com/pocket-id/pocket-id/pull/476) by @kmendell)
- device authorization endpoint ([#270](https://github.com/pocket-id/pocket-id/pull/270) by @kmendell)

### Other

- Add Simplified Chinese translation. ([#473](https://github.com/pocket-id/pocket-id/pull/473) by @Star-caorui)
- do not force redirects to happen on the server ([#481](https://github.com/pocket-id/pocket-id/pull/481) by @ItalyPaleAle)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.49.0...v0.50.0

## v0.49.0

### Bug Fixes

- locale change in dropdown doesn't work on first try ([60bad9e](https://github.com/pocket-id/pocket-id/commit/60bad9e9859d81c9967e6939e1ed10a65145a936) by @stonith404)
- remove limit of 20 callback URLs ([c37a3e0](https://github.com/pocket-id/pocket-id/commit/c37a3e0ed177c3bd2b9a618d1f4b0709004478b0) by @stonith404)
- disable animations not respected on authorize and logout page ([e571996](https://github.com/pocket-id/pocket-id/commit/e571996cb57d04232c1f47ab337ad656f48bb3cb) by @stonith404)
- hide alternative sign in button if user is already authenticated ([4e05b82](https://github.com/pocket-id/pocket-id/commit/4e05b82f02740a4bae07cec6c6a64acd34ca0fc3) by @stonith404)

### Features

- add description to callback URL inputs ([eb689eb](https://github.com/pocket-id/pocket-id/commit/eb689eb56ec9eaf8b0fb1485040e26f841b9225d) by @stonith404)
- send email to user when api key expires within 7 days ([#451](https://github.com/pocket-id/pocket-id/pull/451) by @kmendell)
- add ability to send login code via email ([#457](https://github.com/pocket-id/pocket-id/pull/457) by @stonith404)
- add ability to disable API key expiration email ([9122e75](https://github.com/pocket-id/pocket-id/commit/9122e75101ad39a40135ccf931eb2bfd351b5db6) by @stonith404)

### Other

- add kmendell to `FUNDING.yml` ([e21ee8a](https://github.com/pocket-id/pocket-id/commit/e21ee8a871134863e0834c32a58df3578dbd8289) by @stonith404)
- setup caching and improve ci job performance ([#465](https://github.com/pocket-id/pocket-id/pull/465) by @kmendell)
- fix type errors ([2597907](https://github.com/pocket-id/pocket-id/commit/2597907578ab4adffd32bf708580b1309c69d917) by @stonith404)
- fix typo in key ([55273d6](https://github.com/pocket-id/pocket-id/commit/55273d68c93a2470bba95b0b06ce430e17c0ddeb) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.48.0...v0.49.0

## v0.48.0

### Bug Fixes

- profile picture empty for users without first or last name ([#449](https://github.com/pocket-id/pocket-id/pull/449) by @kmendell)
- add "type" as reserved claim ([0111a58](https://github.com/pocket-id/pocket-id/commit/0111a58dac0342c5ac2fa25a050e8773810d2b0a) by @stonith404)
- callback URL doesn't get rejected if it starts with a different string ([f0dce41](https://github.com/pocket-id/pocket-id/commit/f0dce41fbc5649b3a8fe65de36ca20efa521b880) by @stonith404)
- user querying fails on global audit log page with Postgres ([84f1d5c](https://github.com/pocket-id/pocket-id/commit/84f1d5c906ec3f9a74ad3d2f36526eea847af5dd) by @stonith404)

### Features

- add gif support for logo and background image ([56a8b5d](https://github.com/pocket-id/pocket-id/commit/56a8b5d0c02643f869b77cf8475ddf2f9473880b) by @stonith404)
- disable/enable users ([#437](https://github.com/pocket-id/pocket-id/pull/437) by @kmendell)

### Other

- bump golang.org/x/net from 0.36.0 to 0.38.0 in /backend in the go_modules group across 1 directory ([#450](https://github.com/pocket-id/pocket-id/pull/450) by @dependabot[bot])
- add Italian ([75fbfee](https://github.com/pocket-id/pocket-id/commit/75fbfee4d8963fd3ab97d29063f527297e093069) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.47.0...v0.48.0

## v0.47.0

### Bug Fixes

- define token type as claim for better client compatibility ([adf7458](https://github.com/pocket-id/pocket-id/commit/adf74586afb6ef9a00fb122c150b0248c5bc23f0) by @stonith404)

### Features

- add qrcode representation of one time link ([#436](https://github.com/pocket-id/pocket-id/pull/436) by @paulgreg)
- disable animations setting toggle ([#442](https://github.com/pocket-id/pocket-id/pull/442) by @kmendell)

### Other

- bump @sveltejs/kit from 2.16.1 to 2.20.6 in /frontend in the npm_and_yarn group across 1 directory ([#443](https://github.com/pocket-id/pocket-id/pull/443) by @dependabot[bot])
- adapt JWTs in e2e tests ([9b2d622](https://github.com/pocket-id/pocket-id/commit/9b2d622990b3f81ff5bce64043c6fe1a1e4b6f69) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.46.0...v0.47.0

## v0.46.0

### Bug Fixes

- create reusable default profile pictures ([#406](https://github.com/pocket-id/pocket-id/pull/406) by @kmendell)
- ensure file descriptors are closed + other bugs ([#413](https://github.com/pocket-id/pocket-id/pull/413) by @ItalyPaleAle)
- ensure indexes on audit_logs table ([#415](https://github.com/pocket-id/pocket-id/pull/415) by @ItalyPaleAle)
- use transactions when operations involve multiple database queries ([#392](https://github.com/pocket-id/pocket-id/pull/392) by @ItalyPaleAle)
- use UUID for temporary file names ([ccc18d7](https://github.com/pocket-id/pocket-id/commit/ccc18d716f16a7ef1775d30982e2ba7b5ff159a6) by @stonith404)
- add missing rollback for LDAP sync ([658a9ca](https://github.com/pocket-id/pocket-id/commit/658a9ca6dd8d2304ff3639a000bab02e91ff68a6) by @stonith404)
- ignore profile picture cache after profile picture gets updated ([4ba6893](https://github.com/pocket-id/pocket-id/commit/4ba68938dd2a631c633fcb65d8c35cb039d3f59c) by @stonith404)
- improve LDAP error handling ([#425](https://github.com/pocket-id/pocket-id/pull/425) by @ItalyPaleAle)

### Documentation

- update swagger description to use markdown ([#418](https://github.com/pocket-id/pocket-id/pull/418) by @kmendell)

### Features

- modernize ui ([#381](https://github.com/pocket-id/pocket-id/pull/381) by @kmendell)
- global audit log ([#320](https://github.com/pocket-id/pocket-id/pull/320) by @kmendell)
- implement token introspection ([#405](https://github.com/pocket-id/pocket-id/pull/405) by @aksdb)
- Added button when you don't have a passkey added. ([#426](https://github.com/pocket-id/pocket-id/pull/426) by @arne)

### Other

- remove cors exception from middleware as this is handled by the handler ([cf3084c](https://github.com/pocket-id/pocket-id/commit/cf3084cfa8e151c78f55a24af05dddb9d3a0fc71) by @stonith404)
- improve czech translation strings ([#408](https://github.com/pocket-id/pocket-id/pull/408) by @jose-d)
- bump vite from 6.2.3 to 6.2.4 in /frontend in the npm_and_yarn group across 1 directory ([#410](https://github.com/pocket-id/pocket-id/pull/410) by @dependabot[bot])
- fix mistakes in source strings ([4627f36](https://github.com/pocket-id/pocket-id/commit/4627f365a2d7b227350087bf7f0e9c6dfde095f6) by @stonith404)
- bump vite from 6.2.4 to 6.2.5 in /frontend in the npm_and_yarn group across 1 directory ([#417](https://github.com/pocket-id/pocket-id/pull/417) by @dependabot[bot])
- rollback db changes with `defer` everywhere ([ce6e27d](https://github.com/pocket-id/pocket-id/commit/ce6e27d0ff3682c62f740e3c9103f515b3f16e9b) by @stonith404)
- simplify app_config service and fix race conditions ([#423](https://github.com/pocket-id/pocket-id/pull/423) by @ItalyPaleAle)
- bump vite from 6.2.5 to 6.2.6 in /frontend in the npm_and_yarn group across 1 directory ([#433](https://github.com/pocket-id/pocket-id/pull/433) by @dependabot[bot])

### Performance Improvements

- run async operations in parallel in server load functions ([1762629](https://github.com/pocket-id/pocket-id/commit/17626295964244c5582806bd0f413da2c799d5ad) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.45.0...v0.46.0

## v0.45.0

### Bug Fixes

- use value receiver for `AuditLogData` ([cbd1bbd](https://github.com/pocket-id/pocket-id/commit/cbd1bbdf741eedd03e93598d67623c75c74b6212) by @stonith404)
- ldap users aren't deleted if removed from ldap server ([7e65827](https://github.com/pocket-id/pocket-id/commit/7e658276f04d08a1f5117796e55d45e310204dab) by @stonith404)
- use WAL for SQLite by default and set busy_timeout ([#388](https://github.com/pocket-id/pocket-id/pull/388) by @ItalyPaleAle)

### Documentation

- update .env.example to reflect the new documentation location ([#385](https://github.com/pocket-id/pocket-id/pull/385) by @PsychotherapistSam)

### Features

- add support for ECDSA and EdDSA keys ([#359](https://github.com/pocket-id/pocket-id/pull/359) by @ItalyPaleAle)

### Other

- add basic static analysis for backend ([#389](https://github.com/pocket-id/pocket-id/pull/389) by @Rich7690)
- run linter only on backend changes ([6fa26c9](https://github.com/pocket-id/pocket-id/commit/6fa26c97be76140b58c78742ba97e1ac336c3ecb) by @stonith404)
- fix code smells ([c9e0073](https://github.com/pocket-id/pocket-id/commit/c9e0073b6362dffc93b79f340289853ba28aa9d6) by @stonith404)
- fix code smells ([5c198c2](https://github.com/pocket-id/pocket-id/commit/5c198c280cea4c5bf8572f34df5c84f4069d6b27) by @stonith404)
- migrate backend linter to v2. fixed unit test workflow ([#400](https://github.com/pocket-id/pocket-id/pull/400) by @Rich7690)
- install inlang plugins from npm ([#401](https://github.com/pocket-id/pocket-id/pull/401) by @gepbird)
- add swagger title and version info ([#399](https://github.com/pocket-id/pocket-id/pull/399) by @kmendell)
- add Brazilian Portuguese ([fc68cf7](https://github.com/pocket-id/pocket-id/commit/fc68cf7eb218689ce392226fca42b125fbe714e5) by @stonith404)
- do not include test controller in production builds ([#402](https://github.com/pocket-id/pocket-id/pull/402) by @ItalyPaleAle)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.44.0...v0.45.0

## v0.44.0

### Bug Fixes

- skip ldap objects without a valid unique id ([#376](https://github.com/pocket-id/pocket-id/pull/376) by @kmendell)
- hash the refresh token in the DB (security) ([#379](https://github.com/pocket-id/pocket-id/pull/379) by @ItalyPaleAle)
- stop container if Caddy, the frontend or the backend fails ([e6f5019](https://github.com/pocket-id/pocket-id/commit/e6f50191cf05a5d0ac0e0000cf66423646f1920e) by @stonith404)

### Documentation

- fix api routers for swag documentation ([#378](https://github.com/pocket-id/pocket-id/pull/378) by @kmendell)

### Features

- add OIDC refresh_token support ([#325](https://github.com/pocket-id/pocket-id/pull/325) by @kmendell)

### Other

- fix invalid action configuration ([edf1097](https://github.com/pocket-id/pocket-id/commit/edf1097dd3183adb25863ee0636913cf92c67877) by @stonith404)
- skip e2e tests if the PR comes from `i18n_crowdin` ([af5b2f7](https://github.com/pocket-id/pocket-id/commit/af5b2f7913480520c4d6702356a730568f44e606) by @stonith404)
- add Russian localization ([#371](https://github.com/pocket-id/pocket-id/pull/371) by @savely-krasovsky)
- bump github.com/golang-jwt/jwt/v5 from 5.2.1 to 5.2.2 in /backend in the go_modules group across 1 directory ([#374](https://github.com/pocket-id/pocket-id/pull/374) by @dependabot[bot])
- add French, Czech and German to language picker ([35766af](https://github.com/pocket-id/pocket-id/commit/35766af0556ba4bb5360c1680a892faa8b0bd3bc) by @stonith404)
- use atomic renames for uploaded files ([#372](https://github.com/pocket-id/pocket-id/pull/372) by @ItalyPaleAle)
- bump vite from 6.2.1 to 6.2.3 in /frontend in the npm_and_yarn group across 1 directory ([#384](https://github.com/pocket-id/pocket-id/pull/384) by @dependabot[bot])

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.43.1...v0.44.0

## v0.43.1

### Bug Fixes

- wrong base locale causes crash ([3120ebf](https://github.com/pocket-id/pocket-id/commit/3120ebf239b90f0bc0a0af33f30622e034782398) by @stonith404)

### Other

- ignore e2e tests on Crowdin branch ([2fb4193](https://github.com/pocket-id/pocket-id/commit/2fb41937cacd9173b95c251b7bf00850fd097ca7) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.43.0...v0.43.1

## v0.43.0

### Features

- name new passkeys based on agguids ([#332](https://github.com/pocket-id/pocket-id/pull/332) by @kmendell)
- add support for translations ([#349](https://github.com/pocket-id/pocket-id/pull/349) by @jonasclaes)

### Other

- update Crowdin configuration ([3ee26a2](https://github.com/pocket-id/pocket-id/commit/3ee26a2cfb4f2fc6b35b10ab75bb26bd94b789d7) by @stonith404)
- use language code with country for messages ([31ac560](https://github.com/pocket-id/pocket-id/commit/31ac56004ad7c7b52dbf7126da5d8d7f67b78b36) by @stonith404)
- remove unused messages ([bb23194](https://github.com/pocket-id/pocket-id/commit/bb23194e8858dda2c9e5570879a33547954606e9) by @stonith404)
- add language request issue template ([c578bab](https://github.com/pocket-id/pocket-id/commit/c578baba9507c4ca5919430442f9525adc64ca0a) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.42.1...v0.43.0

## v0.42.1

### Bug Fixes

- kid not added to JWTs ([f7e36a4](https://github.com/pocket-id/pocket-id/commit/f7e36a422ea6b5327360c9a13308ae408ff7fffe) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.42.0...v0.42.1

## v0.42.0

### Features

- store keys as JWK on disk ([#339](https://github.com/pocket-id/pocket-id/pull/339) by @ItalyPaleAle)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.41.0...v0.42.0

## v0.41.0

### Bug Fixes

- own avatar not loading ([#351](https://github.com/pocket-id/pocket-id/pull/351) by @savely-krasovsky)

### Features

- allow reset of profile picture ([#355](https://github.com/pocket-id/pocket-id/pull/355) by @kmendell)

### Other

- correct misspellings ([#352](https://github.com/pocket-id/pocket-id/pull/352) by @szepeviktor)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.40.1...v0.41.0

## v0.40.1

### Bug Fixes

- email logo icon displaying too big ([#336](https://github.com/pocket-id/pocket-id/pull/336) by @kmendell)
- Fixes and performance improvements in utils package ([#331](https://github.com/pocket-id/pocket-id/pull/331) by @ItalyPaleAle)
- remove custom claim key restrictions ([9f28503](https://github.com/pocket-id/pocket-id/commit/9f28503d6c73d3521d1309bee055704a0507e9b5) by @stonith404)
- API keys not working if sqlite is used ([8ead0be](https://github.com/pocket-id/pocket-id/commit/8ead0be8cd0cfb542fe488b7251cfd5274975ae1) by @stonith404)
- caching for own profile picture ([e45d9e9](https://github.com/pocket-id/pocket-id/commit/e45d9e970d327a5120ff9fb0c8d42df8af69bb38) by @stonith404)
- emails are considered as medium spam by rspamd ([#337](https://github.com/pocket-id/pocket-id/pull/337) by @alexlehm)

### Other

- add separate worfklow for unit tests ([26e0594](https://github.com/pocket-id/pocket-id/commit/26e05947fe336a08c8b2ef460f768dfe53754e00) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.40.0...v0.40.1

## v0.40.0

### Bug Fixes

- missing write permissions on scripts ([ec4b41a](https://github.com/pocket-id/pocket-id/commit/ec4b41a1d26ea00bb4a95f654ac4cc745b2ce2e8) by @stonith404)

### Features

- allow setting path where keys are stored ([#327](https://github.com/pocket-id/pocket-id/pull/327) by @ItalyPaleAle)

### Other

- add Dev Container ([#313](https://github.com/pocket-id/pocket-id/pull/313) by @nebula-it)
- bump golang.org/x/net from 0.34.0 to 0.36.0 in /backend in the go_modules group across 1 directory ([#326](https://github.com/pocket-id/pocket-id/pull/326) by @dependabot[bot])
- bump @babel/runtime from 7.26.7 to 7.26.10 in /frontend in the npm_and_yarn group across 1 directory ([#328](https://github.com/pocket-id/pocket-id/pull/328) by @dependabot[bot])
- automatically detect release type in release script ([a4bfd08](https://github.com/pocket-id/pocket-id/commit/a4bfd08a0f5a800572cdd9f21d4f938d9dd5ec79) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.39.0...v0.40.0

## v0.39.0

### Bug Fixes

- alternative login method link on mobile ([9ef2ddf](https://github.com/pocket-id/pocket-id/commit/9ef2ddf7963c6959992f3a5d6816840534e926e9) by @stonith404)

### Features

- api key authentication ([#291](https://github.com/pocket-id/pocket-id/pull/291) by @kmendell)

### Other

- adapt api key list to new sort behavior ([d1b9f3a](https://github.com/pocket-id/pocket-id/commit/d1b9f3a44e84430101ac544015b8fa6e21b51ed2) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.38.0...v0.39.0

## v0.38.0

### Bug Fixes

- typo in account settings ([#307](https://github.com/pocket-id/pocket-id/pull/307) by @kotx)
- redirection not correctly if signing in with email code ([e5ec264](https://github.com/pocket-id/pocket-id/commit/e5ec264bfd535752565bcc107099a9df5cb8aba7) by @stonith404)

### Features

- add env variable to disable update check ([31198fe](https://github.com/pocket-id/pocket-id/commit/31198feec2ae77dd6673c42b42002871ddd02d37) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.37.0...v0.38.0

## v0.37.0

### Bug Fixes

- add timeout to update check ([04efc36](https://github.com/pocket-id/pocket-id/commit/04efc3611568a0b0127b542b8cc252d9e783af46) by @stonith404)
- make sorting consistent around tables ([8e344f1](https://github.com/pocket-id/pocket-id/commit/8e344f1151628581b637692a1de0e48e7235a22d) by @stonith404)
- add back setup page ([6a8dd84](https://github.com/pocket-id/pocket-id/commit/6a8dd84ca9396ff3369385af22f7e1f081bec2b2) by @stonith404)

### Documentation

- add Discord contact link to issue template ([2ee0bad](https://github.com/pocket-id/pocket-id/commit/2ee0bad2c0c27322c4ef8560235d71ff4a80f535) by @stonith404)

### Features

- increase default item count per page ([a9713cf](https://github.com/pocket-id/pocket-id/commit/a9713cf6a1e3c879dc773889b7983e51bbe3c45b) by @stonith404)
- add ability to sign in with login code ([#271](https://github.com/pocket-id/pocket-id/pull/271) by @Pyxels)

### Other

- fix type errors ([d0da532](https://github.com/pocket-id/pocket-id/commit/d0da532240ab76ce97b32ed1ebffcc1accf54382) by @stonith404)
- fix user group assignment test ([7885ae0](https://github.com/pocket-id/pocket-id/commit/7885ae011c7390ee9f71ddad2d6742b517c1af67) by @stonith404)
- bump the npm_and_yarn group across 1 directory with 3 updates ([#306](https://github.com/pocket-id/pocket-id/pull/306) by @dependabot[bot])

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.36.0...v0.37.0

## v0.36.0

### Bug Fixes

- default sorting on tables ([#299](https://github.com/pocket-id/pocket-id/pull/299) by @kmendell)

### Features

- enable sd_notify support ([#277](https://github.com/pocket-id/pocket-id/pull/277) by @savely-krasovsky)
- display groups on the account page ([#296](https://github.com/pocket-id/pocket-id/pull/296) by @kmendell)

### Other

- add pr docker build ([#293](https://github.com/pocket-id/pocket-id/pull/293) by @kmendell)
- use `github.repository` variable intead of hardcoding the repository name ([66090f3](https://github.com/pocket-id/pocket-id/commit/66090f36a86be9a59e4909839cbe67ef28ee69ba) by @stonith404)
- remove PR docker build action ([37b24be](https://github.com/pocket-id/pocket-id/commit/37b24bed91a5eb2fe6e6db85198db6794c0611a5) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.35.6...v0.36.0

## v0.35.6

### Bug Fixes

- support `LOGIN` authentication method for SMTP ([#292](https://github.com/pocket-id/pocket-id/pull/292) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.35.5...v0.35.6

## v0.35.5

### Bug Fixes

- profile picture orientation if image is rotated with EXIF ([1026ee4](https://github.com/pocket-id/pocket-id/commit/1026ee4f5b5c7fda78b65c94a5d0f899525defd1) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.35.4...v0.35.5

## v0.35.4

### Bug Fixes

- add `groups` scope and claim to well known endpoint ([4bafee4](https://github.com/pocket-id/pocket-id/commit/4bafee4f58f5a76898cf66d6192916d405eea389) by @stonith404)
- support POST for OIDC userinfo endpoint ([1652cc6](https://github.com/pocket-id/pocket-id/commit/1652cc65f3f966d018d81a1ae22abb5ff1b4c47b) by @stonith404)
- profile picture of other user can't be updated ([#273](https://github.com/pocket-id/pocket-id/pull/273) by @Pyxels)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.35.3...v0.35.4

## v0.35.3

### Bug Fixes

- add option to manually select SMTP TLS method ([#268](https://github.com/pocket-id/pocket-id/pull/268) by @kmendell)
- sync error if LDAP user collides with an existing user ([fde951b](https://github.com/pocket-id/pocket-id/commit/fde951b543281fedf9f602abae26b50881e3d157) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.35.2...v0.35.3

## v0.35.2

### Bug Fixes

- updating profile picture of other user updates own profile picture ([887c5e4](https://github.com/pocket-id/pocket-id/commit/887c5e462a50c8fb579ca6804f1a643d8af78fe8) by @stonith404)
- delete profile picture if user gets deleted ([9a167d4](https://github.com/pocket-id/pocket-id/commit/9a167d4076872e5e3e5d78d2a66ef7203ca5261b) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.35.1...v0.35.2

## v0.35.1

### Bug Fixes

- binary profile picture can't be imported from LDAP ([840a672](https://github.com/pocket-id/pocket-id/commit/840a672fc35ca8476caf86d7efaba9d54bce86aa) by @stonith404)
- add validation that `PUBLIC_APP_URL` can't contain a path ([a6ae7ae](https://github.com/pocket-id/pocket-id/commit/a6ae7ae28713f7fc8018ae2aa7572986df3e1a5b) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.35.0...v0.35.1

## v0.35.0

### Bug Fixes

- app config strings starting with a number are parsed incorrectly ([816c198](https://github.com/pocket-id/pocket-id/commit/816c198a42c189cb1f2d94885d2e3623e47e2848) by @stonith404)
- emails do not get rendered correctly in Gmail ([dca9e7a](https://github.com/pocket-id/pocket-id/commit/dca9e7a11a3ba5d3b43a937f11cb9d16abad2db5) by @stonith404)

### Features

- add ability to upload a profile picture ([#244](https://github.com/pocket-id/pocket-id/pull/244) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.34.0...v0.35.0

## v0.34.0

### Features

- add LDAP group membership attribute ([#236](https://github.com/pocket-id/pocket-id/pull/236) by @kmendell)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.33.0...v0.34.0

## v0.33.0

### Bug Fixes

- show "Sync Now" and "Test Email" button even if UI config is disabled ([4d0fff8](https://github.com/pocket-id/pocket-id/commit/4d0fff821e2245050ce631b4465969510466dfae) by @stonith404)
- alignment of OIDC client details ([c3980d3](https://github.com/pocket-id/pocket-id/commit/c3980d3d28a7158a4dc9369af41f185b891e485e) by @stonith404)
- layout of OIDC client details page on mobile ([3de1301](https://github.com/pocket-id/pocket-id/commit/3de1301fa84b3ab4fff4242d827c7794d44910f2) by @stonith404)

### Features

- add end session endpoint ([#232](https://github.com/pocket-id/pocket-id/pull/232) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.32.0...v0.33.0

## v0.32.0

### Features

- add ability to set custom Geolite DB URL ([#226](https://github.com/pocket-id/pocket-id/pull/226) by @wargio)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.31.0...v0.32.0

## v0.31.0

### Bug Fixes

- user linking in ldap group sync ([#222](https://github.com/pocket-id/pocket-id/pull/222) by @kmendell)

### Features

- display source in user and group table ([#225](https://github.com/pocket-id/pocket-id/pull/225) by @kmendell)
- add ability to override the UI configuration with environment variables ([4e85842](https://github.com/pocket-id/pocket-id/commit/4e858420e9d9713e19f3b35c45c882403717f72f) by @stonith404)
- add warning for only having one passkey configured ([#220](https://github.com/pocket-id/pocket-id/pull/220) by @kmendell)

### Other

- remove Docker Hub registry ([7fbc356](https://github.com/pocket-id/pocket-id/commit/7fbc356d8d1175b087d881764704206540d1ba1d) by @stonith404)
- downgrade ubuntu version of Docker build action runner ([43790dc](https://github.com/pocket-id/pocket-id/commit/43790dc1be76eb1e21e39a2de77da2232ed458b5) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.30.0...v0.31.0

## v0.30.0

### Documentation

- fix freshrss callback url ([#212](https://github.com/pocket-id/pocket-id/pull/212) by @RobinMicek)
- add landing page ([#203](https://github.com/pocket-id/pocket-id/pull/203) by @kmendell)
- improve landing page ([3dda2e1](https://github.com/pocket-id/pocket-id/commit/3dda2e16e98e4f49e48e5ed56d9f471701abd842) by @stonith404)
- add docs root path redirection ([98add37](https://github.com/pocket-id/pocket-id/commit/98add37390000c32d2d74e8b7ee3b2bf9ae15f06) by @stonith404)
- improve mobile layout of landing page ([7c04bda](https://github.com/pocket-id/pocket-id/commit/7c04bda5b77ae753b4bb5bc6a3b336ab8983435d) by @stonith404)

### Features

- add custom ldap search filters ([#216](https://github.com/pocket-id/pocket-id/pull/216) by @kmendell)
- update host configuration to allow external access ([#218](https://github.com/pocket-id/pocket-id/pull/218) by @jonasclaes)

### Other

- fix old docker image references ([0bae7e4](https://github.com/pocket-id/pocket-id/commit/0bae7e4f53d85f8f3f30f80675b8346cc0125a18) by @stonith404)
- add missing permissions to "Build and Push Docker Image" ([d66cf70](https://github.com/pocket-id/pocket-id/commit/d66cf70d50f68811afbb86742b0c108b5d8567fa) by @stonith404)
- remove docs from repository ([0751540](https://github.com/pocket-id/pocket-id/commit/0751540d7d47851698be5d0fde1c330ea24a6d54) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.29.0...v0.30.0

## v0.29.0

### Documentation

- enhance documentation ([#205](https://github.com/pocket-id/pocket-id/pull/205) by @kmendell)

### Features

- add option to disable Caddy in the Docker container ([e864d5d](https://github.com/pocket-id/pocket-id/commit/e864d5dcbff1ef28dc6bf120e4503093a308c5c8) by @stonith404)
- add JSON support in custom claims ([15cde6a](https://github.com/pocket-id/pocket-id/commit/15cde6ac66bc857ac28df545a37c1f4341977595) by @stonith404)

### Other

- replace `stonith404` with `pocket-id` after org migration ([c6ab2b2](https://github.com/pocket-id/pocket-id/commit/c6ab2b252cfca1939f891008b4b93a826c6fc14b) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.28.1...v0.29.0

## v0.28.1

### Bug Fixes

- don't return error page if version info fetching failed ([d06257e](https://github.com/pocket-id/pocket-id/commit/d06257ec9b5e46e25e40c174b4bef02dca0a1ea3) by @stonith404)

### Documentation

- fix reauthentication in caddy-security example ([19ef483](https://github.com/pocket-id/pocket-id/commit/19ef4833e927b9bf4984b43913a39ed58a45a98f) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.28.0...v0.28.1

## v0.28.0

### Bug Fixes

- use cursor pointer on clickable elements ([7798580](https://github.com/pocket-id/pocket-id/commit/77985800ae9628104e03e7f2e803b7ed9eaaf4e0) by @stonith404)
- trusted_proxies for IPv6 enabled hosts ([#189](https://github.com/pocket-id/pocket-id/pull/189) by @apearson)
- non LDAP user group can't be updated after update ([ecd74b7](https://github.com/pocket-id/pocket-id/commit/ecd74b794f1ffb7da05bce0046fb8d096b039409) by @stonith404)
- missing user service dependency ([61e71ad](https://github.com/pocket-id/pocket-id/commit/61e71ad43b8f0f498133d3eb2381382e7bc642b9) by @stonith404)

### Documentation

- add version label to navbar ([#186](https://github.com/pocket-id/pocket-id/pull/186) by @kmendell)
- Add Immich and Headscale client examples ([#191](https://github.com/pocket-id/pocket-id/pull/191) by @jeffreygarc)
- Added Gitea and Memos example ([#194](https://github.com/pocket-id/pocket-id/pull/194) by @PrtmPhlp)
- add custom `pocket-id.org` domain ([e607fe4](https://github.com/pocket-id/pocket-id/commit/e607fe424ae775f93b9bdcee82fbcc421578de67) by @stonith404)
- add new `demo.pocket-id.org` domain to the README ([2d3cba6](https://github.com/pocket-id/pocket-id/commit/2d3cba63089ed31276a29342a39c2a986f158a5a) by @stonith404)
- add helper scripts install for proxmox ([#197](https://github.com/pocket-id/pocket-id/pull/197) by @kmendell)
- add example for adding Pocket ID to FreshRSS ([#200](https://github.com/pocket-id/pocket-id/pull/200) by @UncleArya)

### Features

- allow LDAP users and groups to be deleted if LDAP gets disabled ([9ab1787](https://github.com/pocket-id/pocket-id/commit/9ab178712aa3cc71546a89226e67b7ba91245251) by @stonith404)
- map allowed groups to OIDC clients ([#202](https://github.com/pocket-id/pocket-id/pull/202) by @stonith404)

### Other

- add auto deployment for docs website ([7497f4a](https://github.com/pocket-id/pocket-id/commit/7497f4ad409aeacb5c8f0764a9a91c7e26b4f6d0) by @stonith404)
- ignore irrelevant paths for e2e tests ([a1b20f0](https://github.com/pocket-id/pocket-id/commit/a1b20f0e743314627c38e20ad1d9751d72f3525b) by @stonith404)
- run formatter ([28346da](https://github.com/pocket-id/pocket-id/commit/28346da7319b8b27c8dbe727e8368dc4024e2908) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.27.2...v0.28.0

## v0.27.2

### Bug Fixes

- smtp hello for tls connections ([#180](https://github.com/pocket-id/pocket-id/pull/180) by @kmendell)

### Documentation

- fix typos and improve clarity in proxmox.md ([#183](https://github.com/pocket-id/pocket-id/pull/183) by @BrutalCoding)
- add missing env file flag to frontend start command ([a65ce56](https://github.com/pocket-id/pocket-id/commit/a65ce56b42a0395538884c2dfe0c9454c9b70b9f) by @stonith404)

### Other

- upgrade to Nodejs 22 ([8cd834a](https://github.com/pocket-id/pocket-id/commit/8cd834a503e4df01e3783cc4955e32263d6d87ed) by @stonith404)
- upgrade to Tailwind 4 ([5c452ce](https://github.com/pocket-id/pocket-id/commit/5c452ceef06e76c7d442c29d110ec613b0bb7972) by @stonith404)
- upgrade frontend and backend dependencies ([04c7f18](https://github.com/pocket-id/pocket-id/commit/04c7f180de2f9963d614058975c8ff79e2f0bbab) by @stonith404)
- downgrade formsnap ([dab37c5](https://github.com/pocket-id/pocket-id/commit/dab37c5967999d2e6275eebb7351193d2cc65048) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.27.1...v0.27.2

## v0.27.1

### Bug Fixes

- send hostname derived from `PUBLIC_APP_URL` with SMTP EHLO command ([397544c](https://github.com/pocket-id/pocket-id/commit/397544c0f3f2b49f1f34ae53e6b9daf194d1ae28) by @stonith404)
- use OS hostname for SMTP EHLO message ([47c39f6](https://github.com/pocket-id/pocket-id/commit/47c39f6d382c496cb964262adcf76cc8dbb96da3) by @stonith404)
- add `__HOST` prefix to cookies ([#175](https://github.com/pocket-id/pocket-id/pull/175) by @stonith404)

### Documentation

- add more client-examples ([#166](https://github.com/pocket-id/pocket-id/pull/166) by @kmendell)
- remove duplicate `contribute.md` ([d071641](https://github.com/pocket-id/pocket-id/commit/d0716418908470e7408669153d508cd05a5d4c51) by @stonith404)
- make CONTRIBUTING instructions work & fix example envs ([#152](https://github.com/pocket-id/pocket-id/pull/152) by @cdanis)

### Other

- add GitHub release creation to `create-release.sh` script ([7b40355](https://github.com/pocket-id/pocket-id/commit/7b403552ba91f28b38c8e30ed46e13643ed1b876) by @stonith404)
- bug template update ([#133](https://github.com/pocket-id/pocket-id/pull/133) by @kmendell)
- remove duplicate text from issue template ([2884021](https://github.com/pocket-id/pocket-id/commit/2884021055325df15f2b87a37872dd868b0219ca) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.27.0...v0.27.1

## v0.27.0

### Bug Fixes

- ensure the downloaded GeoLite2 DB is not corrupted & prevent RW race condition ([#138](https://github.com/pocket-id/pocket-id/pull/138) by @wargio)
- add save changes dialog before sending test email ([#165](https://github.com/pocket-id/pocket-id/pull/165) by @kmendell)

### Documentation

- create sample-configurations.md ([#142](https://github.com/pocket-id/pocket-id/pull/142) by @kamilkosek)
- add `delay_start` to caddy security ([c211d3f](https://github.com/pocket-id/pocket-id/commit/c211d3fc67a17fc1ed6e207fecb5c29e1d3542c5) by @stonith404)
- add docusaurus docs ([#118](https://github.com/pocket-id/pocket-id/pull/118) by @kmendell)
- fix open-webui docs page ([#162](https://github.com/pocket-id/pocket-id/pull/162) by @kmendell)

### Features

- display private IP ranges correctly in audit log ([#139](https://github.com/pocket-id/pocket-id/pull/139) by @cdanis)

### Other

- optimize images ([#161](https://github.com/pocket-id/pocket-id/pull/161) by @imgbot[bot])

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.26.0...v0.27.0

## v0.26.0

### Bug Fixes

- non LDAP users get created with a empty LDAP ID string ([3f02d08](https://github.com/pocket-id/pocket-id/commit/3f02d081098ad2caaa60a56eea4705639f80d01f) by @stonith404)

### Features

- support wildcard callback URLs ([8a1db0c](https://github.com/pocket-id/pocket-id/commit/8a1db0cb4a5d4b32b4fdc19d41fff688a7c71a56) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.25.1...v0.26.0

## v0.25.1

### Bug Fixes

- disable account details inputs if user is imported from LDAP ([a8b9d60](https://github.com/pocket-id/pocket-id/commit/a8b9d60a86e80c10d6fba07072b1d32cec400ecb) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.25.0...v0.25.1

## v0.25.0

### Bug Fixes

- search input not displayed if response hasn't any items ([05a98eb](https://github.com/pocket-id/pocket-id/commit/05a98ebe87d7a88e8b96b144c53250a40d724ec3) by @stonith404)
- always set secure on cookie ([#130](https://github.com/pocket-id/pocket-id/pull/130) by @cdanis)
- session duration ignored in cookie expiration ([bc8f454](https://github.com/pocket-id/pocket-id/commit/bc8f454ea173ecc60e06450a1d22e24207f76714) by @stonith404)
- don't panic if LDAP sync fails on startup ([e284e35](https://github.com/pocket-id/pocket-id/commit/e284e352e2b95fac1d098de3d404e8531de4b869) by @stonith404)
- improve spacing of checkboxes on application configuration page ([090eca2](https://github.com/pocket-id/pocket-id/commit/090eca202d198852e6fbf4e6bebaf3b5ada13944) by @stonith404)

### Documentation

- add guide to setup Pocket ID with Caddy ([6e3728d](https://github.com/pocket-id/pocket-id/commit/6e3728ddc86cce95b2041513564b087463f5b2d3) by @stonith404)

### Features

- add LDAP sync ([#106](https://github.com/pocket-id/pocket-id/pull/106) by @kmendell)
- allow sign in with email ([#100](https://github.com/pocket-id/pocket-id/pull/100) by @stonith404)
- automatically authorize client if signed in ([d5dd118](https://github.com/pocket-id/pocket-id/commit/d5dd118a3f4ad6eed9ca496c458201bb10f148a0) by @stonith404)

### Other

- run formatter ([692ff70](https://github.com/pocket-id/pocket-id/commit/692ff70c918de47463d0a98ba365883f24630968) by @stonith404)
- adapt OIDC tests ([d4055af](https://github.com/pocket-id/pocket-id/commit/d4055af3f4dbd3c3cfa0475f2afa1fbb24dd565a) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.24.1...v0.25.0

## v0.24.1

### Bug Fixes

- audit log table overflow if row data is long ([4d337a2](https://github.com/pocket-id/pocket-id/commit/4d337a20c5cb92ef80bb7402f9b99b08e3ad0b6b) by @stonith404)
- optional arguments not working with `create-one-time-access-token.sh` ([8885571](https://github.com/pocket-id/pocket-id/commit/888557171d61589211b10f70dce405126216ad61) by @stonith404)
- remove restrictive validation for group names ([be6e25a](https://github.com/pocket-id/pocket-id/commit/be6e25a167de8bf07075b46f09d9fc1fa6c74426) by @stonith404)

### Documentation

- add account recovery to README ([2a984ee](https://github.com/pocket-id/pocket-id/commit/2a984eeaf1ee169f9f4987acde0e79660d2b6781) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.24.0...v0.24.1

## v0.24.0

### Bug Fixes

- send test email to the user that has requested it ([a649c4b](https://github.com/pocket-id/pocket-id/commit/a649c4b4a543286123f4d1f3c411fe1a7e2c6d71) by @stonith404)
- pkce state not correctly reflected in oidc client info ([61d18a9](https://github.com/pocket-id/pocket-id/commit/61d18a9d1b167ff59a59523ff00d00ca8f23258d) by @stonith404)

### Features

- add sorting for tables ([fd69830](https://github.com/pocket-id/pocket-id/commit/fd69830c2681985e4fd3c5336a2b75c9fb7bc5d4) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.23.0...v0.24.0

## v0.23.0

### Features

- add PKCE for non public clients ([adcf3dd](https://github.com/pocket-id/pocket-id/commit/adcf3ddc6682794e136a454ef9e69ddd130626a8) by @stonith404)
- use same table component for OIDC client list as all other lists ([2d31fc2](https://github.com/pocket-id/pocket-id/commit/2d31fc2cc9201bb93d296faae622f52c6dcdfebc) by @stonith404)

### Other

- include static assets in binary ([785200d](https://github.com/pocket-id/pocket-id/commit/785200de61deb1544aac5ff6f914a35e27632bbc) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.22.0...v0.23.0

## v0.22.0

### Bug Fixes

- passkey can't be added if `PUBLIC_APP_URL` includes a port ([0729ce9](https://github.com/pocket-id/pocket-id/commit/0729ce9e1a8dab9912900a01dcd0fbd892718a1a) by @stonith404)
- hash in callback url is incorrectly appended ([f6f2736](https://github.com/pocket-id/pocket-id/commit/f6f2736bba65eee017f2d8cdaa70621574092869) by @stonith404)
- allow first and last name of user to be between 1 and 50 characters ([1ff20ca](https://github.com/pocket-id/pocket-id/commit/1ff20caa3ccd651f9fb30f958ffb807dfbbcbd8a) by @stonith404)
- make user validation consistent between pages ([333a1a1](https://github.com/pocket-id/pocket-id/commit/333a1a18d59f675111f4ed106fa5614ef563c6f4) by @stonith404)

### Documentation

- improve text in README ([ff75322](https://github.com/pocket-id/pocket-id/commit/ff75322e7de08970d8573cd3f081194305b0daee) by @stonith404)
- add "groups" scope to the oauth2-proxy sample configuration ([#85](https://github.com/pocket-id/pocket-id/pull/85) by @janpfischer)

### Features

- add warning if passkeys missing ([2d0bd8d](https://github.com/pocket-id/pocket-id/commit/2d0bd8dcbfb73650b7829cb66f40decb284bd73b) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.21.0...v0.22.0

## v0.21.0

### Bug Fixes

- OIDC client logo gets removed if other properties get updated ([789d939](https://github.com/pocket-id/pocket-id/commit/789d9394a533831e7e2fb8dc3f6b338787336ad8) by @stonith404)

### Features

- improve error state design for login page ([0716c38](https://github.com/pocket-id/pocket-id/commit/0716c38fb8ce7fa719c7fe0df750bdb213786c21) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.20.1...v0.21.0

## v0.20.1

### Bug Fixes

- `create-one-time-access-token.sh` script not compatible with postgres ([34e3519](https://github.com/pocket-id/pocket-id/commit/34e35193f9f3813f6248e60f15080d753e8da7ae) by @stonith404)
- wrong date time datatype used for read operations with Postgres ([bad901e](https://github.com/pocket-id/pocket-id/commit/bad901ea2b661aadd286e5e4bed317e73bd8a70d) by @stonith404)

### Other

- add e2e test for one time access tokens ([5480ab0](https://github.com/pocket-id/pocket-id/commit/5480ab0f188ed76a991b05ebc81242a688a39a5f) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.20.0...v0.20.1

## v0.20.0

### Documentation

- add callback url to `proxy-services.md` ([3006bc9](https://github.com/pocket-id/pocket-id/commit/3006bc9ef798189c1f1311ae1e832055d8653e51) by @stonith404)
- add ghcr.io Docker image to `docker-compose.yml` ([e9d83dd](https://github.com/pocket-id/pocket-id/commit/e9d83dd6c3d2c9d053271cf24b23cc9228892bd4) by @stonith404)

### Features

- add support for Postgres database provider ([#79](https://github.com/pocket-id/pocket-id/pull/79) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.19.0...v0.20.0

## v0.19.0

### Documentation

- add demo link ([9a8ec15](https://github.com/pocket-id/pocket-id/commit/9a8ec1567851159bed938a2aad9b79c299816b4b) by @stonith404)

### Features

- add Tailscale IP detection with CGNAT range check ([#77](https://github.com/pocket-id/pocket-id/pull/77) by @s0up4200)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.18.0...v0.19.0

## v0.18.0

### Bug Fixes

- email save toast shows two times ([f2bfc73](https://github.com/pocket-id/pocket-id/commit/f2bfc731585ad7424eb8c4c41c18368fc0f75ffc) by @stonith404)

### Documentation

- improve `MAXMIND_LICENSE_KEY` documentation in readme ([31a6b57](https://github.com/pocket-id/pocket-id/commit/31a6b57ec1b795304d72aab0c5693d340620c533) by @stonith404)
- add `PUID` and `PGID` to `.env.example` ([7d6b1d1](https://github.com/pocket-id/pocket-id/commit/7d6b1d19e99ed9626fe4067337f20d65acda2527) by @stonith404)

### Features

- add option to disable TLS for email sending ([f9fa2c6](https://github.com/pocket-id/pocket-id/commit/f9fa2c6706a8bf949fe5efd6664dec8c80e18659) by @stonith404)
- allow empty user and password in SMTP configuration ([a9f4dad](https://github.com/pocket-id/pocket-id/commit/a9f4dada321841d3611b15775307228b34e7793f) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.17.0...v0.18.0

## v0.17.0

### Bug Fixes

- don't try to create a new user if the Docker user is not root ([#71](https://github.com/pocket-id/pocket-id/pull/71) by @cdanis)

### Documentation

- fix OAuth2 proxy link in readme ([0b4101c](https://github.com/pocket-id/pocket-id/commit/0b4101ccce973847d863e441816f77912def388a) by @stonith404)

### Features

- add option to specify the Max Mind license key for the Geolite2 db ([fcf08a4](https://github.com/pocket-id/pocket-id/commit/fcf08a4d898160426442bd80830f4431988f4313) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.16.0...v0.17.0

## v0.16.0

### Features

- add health check ([058084e](https://github.com/pocket-id/pocket-id/commit/058084ed64816b12108e25bf04af988fc97772ed) by @stonith404)
- improve error message for invalid callback url ([#69](https://github.com/pocket-id/pocket-id/pull/69) by @alexlehm)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.15.0...v0.16.0

## v0.15.0

### Bug Fixes

- mobile layout overflow on application configuration page ([e784093](https://github.com/pocket-id/pocket-id/commit/e784093342f9977ea08cac65ff0c3de4d2644872) by @stonith404)

### Documentation

- add info that PKCE isn't implemented yet ([760c8e8](https://github.com/pocket-id/pocket-id/commit/760c8e83bb5a2362e1bdc21f2f0b92c154783c50) by @stonith404)

### Features

- add PKCE support ([3613ac2](https://github.com/pocket-id/pocket-id/commit/3613ac261cf65a2db0620ff16dc6df239f6e5ecd) by @stonith404)
- add option to skip TLS certificate check and ability to send test email ([653d948](https://github.com/pocket-id/pocket-id/commit/653d948f73b61e6d1fd3484398fef1a2a37e6d92) by @stonith404)

### Other

- add Docker image to ghcr.io and add Docker metadata action ([5f44fef](https://github.com/pocket-id/pocket-id/commit/5f44fef85f9227f73ffde8e645d2a1631b00174d) by @stonith404)
- move checkboxes with label in seperate component ([a1302ef](https://github.com/pocket-id/pocket-id/commit/a1302ef7bf5b06b68c08e5bb8de0f4472c660774) by @stonith404)
- make Docker image run without root user ([#67](https://github.com/pocket-id/pocket-id/pull/67) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.14.0...v0.15.0

## v0.14.0

### Bug Fixes

- time displayed incorrectly in audit log ([3d3fb4d](https://github.com/pocket-id/pocket-id/commit/3d3fb4d855ef510f2292e98fcaaaf83debb5d3e0) by @stonith404)
- overflow of pagination control on mobile ([de45398](https://github.com/pocket-id/pocket-id/commit/de4539890349153c467013c24c4d6b30feb8fed8) by @stonith404)

### Features

- add audit log event for one time access token sign in ([aca2240](https://github.com/pocket-id/pocket-id/commit/aca2240a50a12e849cfb6e1aa56390b000aebae0) by @stonith404)

### Other

- fix build warnings ([725388f](https://github.com/pocket-id/pocket-id/commit/725388fcc7b98b4461354d2676a39ff34e50d6e1) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.13.1...v0.14.0

## v0.13.1

### Bug Fixes

- typo in Self-Account Editing description ([5b9f4d7](https://github.com/pocket-id/pocket-id/commit/5b9f4d732615f428c13d3317da96a86c5daebd89) by @stonith404)
- errors in middleware do not abort the request ([376d747](https://github.com/pocket-id/pocket-id/commit/376d747616b1e835f252d20832c5ae42b8b0b737) by @stonith404)

### Features

- add list empty indicator ([becfc00](https://github.com/pocket-id/pocket-id/commit/becfc0004a87c01e18eb92ac85bf4e33f105b6a3) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.13.0...v0.13.1

## v0.13.0

### Bug Fixes

- bad gateway error if nginx reverse proxy is in front ([590cb02](https://github.com/pocket-id/pocket-id/commit/590cb02f6c15f3e8aae81d67edc8770a2cffdb42) by @stonith404)

### Documentation

- add Jellyfin Integration Guide ([#51](https://github.com/pocket-id/pocket-id/pull/51) by @donkevlar)
- add nginx configuration to README ([78c88f5](https://github.com/pocket-id/pocket-id/commit/78c88f53396d056b6a8cb388c0de9649db072066) by @stonith404)

### Features

- add ability to define expiration of one time link ([2ccabf8](https://github.com/pocket-id/pocket-id/commit/2ccabf835c2c923d6986d9cafb4e878f5110b91a) by @stonith404)

### Other

- change default port in dockerfile ([3484daf](https://github.com/pocket-id/pocket-id/commit/3484daf8706a6122de6a04af2595932b224afa99) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.12.0...v0.13.0

## v0.12.0

### Features

- custom claims ([#53](https://github.com/pocket-id/pocket-id/pull/53) by @stonith404)
- add validation to custom claim input ([7bfc3f4](https://github.com/pocket-id/pocket-id/commit/7bfc3f43a591287c038187ed5e782de6b9dd738b) by @stonith404)
- add option to disable self-account editing ([8304065](https://github.com/pocket-id/pocket-id/commit/83040656525cf7b6c8f2acf416c5f8f3288f3d48) by @stonith404)

### Other

- fix flaky playwright tests ([735dc70](https://github.com/pocket-id/pocket-id/commit/735dc70d5fd16abe6e9a109dbc8e190ebbb819b1) by @stonith404)
- fix html reporting of playwright ([0b0a678](https://github.com/pocket-id/pocket-id/commit/0b0a6781ff4bfa226ef77bfda19fc9cb878720ae) by @stonith404)
- correctly reset app config in tests ([3350398](https://github.com/pocket-id/pocket-id/commit/3350398abcf948243a8445225791127a99e4095e) by @stonith404)
- fix custom claims test data ([b9daa5d](https://github.com/pocket-id/pocket-id/commit/b9daa5d7576881c5b5fbc1f290661835bfd8a892) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.11.0...v0.12.0

## v0.11.0

### Bug Fixes

- powered by link text color in light mode ([18c5103](https://github.com/pocket-id/pocket-id/commit/18c5103c20ce79abdc0f724cdedd642c09269e78) by @stonith404)

### Features

- add `email_verified` claim ([5565f60](https://github.com/pocket-id/pocket-id/commit/5565f60d6d62ca24bedea337e21effc13e5853a5) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.10.0...v0.11.0

## v0.10.0

### Bug Fixes

- increase callback url count ([f3f0e1d](https://github.com/pocket-id/pocket-id/commit/f3f0e1d56d7656bdabbd745a4eaf967f63193b6c) by @stonith404)
- improve text for initial admin account setup ([0a07344](https://github.com/pocket-id/pocket-id/commit/0a0734413943b1fff27d8f4ccf07587e207e2189) by @stonith404)
- no DTO was returned from exchange one time access token endpoint ([824c5cb](https://github.com/pocket-id/pocket-id/commit/824c5cb4f3d6be7f940c1758112fbe9322df5768) by @stonith404)
- cache version information for 3 hours ([29d632c](https://github.com/pocket-id/pocket-id/commit/29d632c1514d6edacdfebe6deae4c95fc5a0f621) by @stonith404)

### Features

- add version information to footer and update link if new update is available ([70ad0b4](https://github.com/pocket-id/pocket-id/commit/70ad0b4f39699fd81ffdfd5c8d6839f49348be78) by @stonith404)
- add script for creating one time access token ([a1985ce](https://github.com/pocket-id/pocket-id/commit/a1985ce1b200550e91c5cb42a8d19899dcec831e) by @stonith404)

### Other

- save dates as unix timestamps in database ([b39bc4f](https://github.com/pocket-id/pocket-id/commit/b39bc4f79a87c7d2a47e57705a99bb8fadcdde5d) by @stonith404)
- move development scripts into seperate folder ([3a300a2](https://github.com/pocket-id/pocket-id/commit/3a300a2b51be9516d8ff415e0a79f9254a2485e1) by @stonith404)
- improve check of required tools in one time access token script ([0aff618](https://github.com/pocket-id/pocket-id/commit/0aff6181c9ae7b5dcfa8b5f66afe61390362b533) by @stonith404)
- dump frontend dependencies ([2092007](https://github.com/pocket-id/pocket-id/commit/2092007752d3442d1af4dc79190cb50a1ad97cb5) by @stonith404)
- fix wrong file name of package.json in release script ([6560fd9](https://github.com/pocket-id/pocket-id/commit/6560fd92795e3f1006707a4c77ae70d10e1ff258) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.9.0...v0.10.0

## v0.9.0

### Bug Fixes

- allow copy to clipboard for client secret ([29748cc](https://github.com/pocket-id/pocket-id/commit/29748cc6c7b7e5a6b54bfe837e0b1a98fa1ad594) by @stonith404)

### Features

- use improve table for users and audit logs ([11ed661](https://github.com/pocket-id/pocket-id/commit/11ed661f86a512f78f66d604a10c1d47d39f2c39) by @stonith404)
- add environment variable to change the caddy port in Docker ([ff06bf0](https://github.com/pocket-id/pocket-id/commit/ff06bf0b34496ce472ba6d3ebd4ea249f21c0ec3) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.8.1...v0.9.0

## v0.8.1

### Bug Fixes

- add key id to JWK ([282ff82](https://github.com/pocket-id/pocket-id/commit/282ff82b0c7e2414b3528c8ca325758245b8ae61) by @stonith404)

### Other

- create dummy GeoLite2 City database for e2e tests ([896da81](https://github.com/pocket-id/pocket-id/commit/896da812a3fe0cad89305f793c405eec0d6b5cfa) by @stonith404)
- dump dependencies ([9d5f83d](https://github.com/pocket-id/pocket-id/commit/9d5f83da78d42540260775a4e626c006b5f331c8) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.8.0...v0.8.1

## v0.8.0

### Features

- add location based on ip to the audit log ([025378d](https://github.com/pocket-id/pocket-id/commit/025378d14edd2d72da76e90799a0ccdd42cf672c) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.7.1...v0.8.0

## v0.7.1

### Bug Fixes

- initials don't get displayed if Gravatar avatar doesn't exist ([e095628](https://github.com/pocket-id/pocket-id/commit/e09562824a794bc7d240e9d229709d4b389db7d5) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.7.0...v0.7.1

## v0.7.0

### Features

- add ability to set light and dark mode logo ([be45eed](https://github.com/pocket-id/pocket-id/commit/be45eed125e33e9930572660a034d5f12dc310ce) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.6.0...v0.7.0

## v0.6.0

### Bug Fixes

- only return user groups if it is explicitly requested ([a4a90a1](https://github.com/pocket-id/pocket-id/commit/a4a90a16a9726569a22e42560184319b25fd7ca6) by @stonith404)

### Features

- add user groups ([24c948e](https://github.com/pocket-id/pocket-id/commit/24c948e6a66f283866f6c8369c16fa6cbcfa626c) by @stonith404)
- add gravatar profile picture integration ([365734e](https://github.com/pocket-id/pocket-id/commit/365734ec5d8966c2ab877c60cfb176b9cdc36880) by @stonith404)
- add copy to clipboard option for OIDC client information ([f82020c](https://github.com/pocket-id/pocket-id/commit/f82020ccfb0d4fbaa1dd98182188149d8085252a) by @stonith404)

### Other

- format caddyfiles ([7a54d3a](https://github.com/pocket-id/pocket-id/commit/7a54d3ae2085beae0c5b565e2873e78457307901) by @stonith404)
- add user group tests ([d02d893](https://github.com/pocket-id/pocket-id/commit/d02d8931a0c2510c3e8ec354ae634aac970cba2b) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.5.3...v0.6.0

## v0.5.3

### Bug Fixes

- port environment variables get ignored in caddyfile ([3c67765](https://github.com/pocket-id/pocket-id/commit/3c67765992d7369a79812bc8cd216c9ba12fd96e) by @stonith404)
- add space to "Firstname" and "Lastname" label ([#31](https://github.com/pocket-id/pocket-id/pull/31) by @edbourque0)

### Other

- set the go version to `1.23.1` ([6bb613e](https://github.com/pocket-id/pocket-id/commit/6bb613e0e7979e253dd0bfade8c24d7409add617) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.5.2...v0.5.3

## v0.5.2

### Bug Fixes

- updated application name doesn't apply to webauthn credential ([924bb14](https://github.com/pocket-id/pocket-id/commit/924bb1468bbd8e42fa6a530ef740be73ce3b3914) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.5.1...v0.5.2

## v0.5.1

### Bug Fixes

- debounce oidc client and user search ([9c2848d](https://github.com/pocket-id/pocket-id/commit/9c2848db1d93c230afc6c5f64e498e9f6df8c8a7) by @stonith404)

### Features

- improve email templating ([#27](https://github.com/pocket-id/pocket-id/pull/27) by @oidq)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.5.0...v0.5.1

## v0.5.0

### Features

- add audit log with email notification ([#26](https://github.com/pocket-id/pocket-id/pull/26) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.4.1...v0.5.0

## v0.4.1

### Bug Fixes

- limit width of content on large screens ([c6f83a5](https://github.com/pocket-id/pocket-id/commit/c6f83a581ad385391d77fec7eeb385060742f097) by @stonith404)
- show error message if error occurs while authorizing new client ([8038a11](https://github.com/pocket-id/pocket-id/commit/8038a111dd7fa8f5d421b29c3bc0c11d865dc71b) by @stonith404)

### Features

- add name claim to userinfo endpoint and id token ([4e7574a](https://github.com/pocket-id/pocket-id/commit/4e7574a297307395603267c7a3285d538d4111d8) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.4.0...v0.4.1

## v0.4.0

### Bug Fixes

- oidc client logo not displayed on authorize page ([28ed064](https://github.com/pocket-id/pocket-id/commit/28ed064668afeec8f80adda59ba94f1fc2fbce17) by @stonith404)
- typo in hasLogo property of oidc dto ([2b9413c](https://github.com/pocket-id/pocket-id/commit/2b9413c7575e1322f8547490a9b02a1836bad549) by @stonith404)
- non pointer passed to create user ([e7861df](https://github.com/pocket-id/pocket-id/commit/e7861df95a6beecab359d1c56f4383373f74bb73) by @stonith404)

### Features

- add setup details to oidc client details ([fd21ce5](https://github.com/pocket-id/pocket-id/commit/fd21ce5aac1daeba04e4e7399a0720338ea710c2) by @stonith404)
- add support for more username formats ([903b0b3](https://github.com/pocket-id/pocket-id/commit/903b0b39181c208e9411ee61849d2671e7c56dc5) by @stonith404)

### Other

- rename user service ([8e27320](https://github.com/pocket-id/pocket-id/commit/8e27320649334e632b6dc1bbd89125b9d2f01531) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.3.1...v0.4.0

## v0.3.1

### Bug Fixes

- empty lists don't get returned correctly from the api ([97f7fc4](https://github.com/pocket-id/pocket-id/commit/97f7fc4e288c2bb49210072a7a151b58ef44f5b5) by @stonith404)

### Other

- upgrade dependencies ([fc47c2a](https://github.com/pocket-id/pocket-id/commit/fc47c2a2a4b01a9e97c6c81de06ffbba99f6e639) by @stonith404)
- fix missing host in cleanup request ([6769cc8](https://github.com/pocket-id/pocket-id/commit/6769cc8c10bba3c7a06cc00b3b10a21424aa98c7) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.3.0...v0.3.1

## v0.3.0

### Bug Fixes

- db migration for multiple callback urls ([552d7cc](https://github.com/pocket-id/pocket-id/commit/552d7ccfa58d7922ecb94bdfe6a86651b4cf2745) by @stonith404)

### Documentation

- add proxy guide ([9f49e55](https://github.com/pocket-id/pocket-id/commit/9f49e5577effb2417e2ab06d663e70c91d4dce35) by @stonith404)
- compress screenshot in README ([16f273f](https://github.com/pocket-id/pocket-id/commit/16f273ffceeed5426f64146282ce76fbec150ad7) by @stonith404)

### Features

- add support for multiple callback urls ([8166e2e](https://github.com/pocket-id/pocket-id/commit/8166e2ead7fc71a0b7a45950b05c5c65a60833b6) by @stonith404)

### Other

- use dtos in controllers ([ae7aeb0](https://github.com/pocket-id/pocket-id/commit/ae7aeb0945c00aa9082d68790080faa077b63749) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.2.1...v0.3.0

## v0.2.1

### Bug Fixes

- session duration can't be updated ([4780548](https://github.com/pocket-id/pocket-id/commit/478054884389ed8a08d707fd82da7b31177a67e5) by @stonith404)

### Other

- fix update general configuration test ([aaed71e](https://github.com/pocket-id/pocket-id/commit/aaed71e1c8d6884e0f13beaf4c6c29f3460efa13) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.2.0...v0.2.1

## v0.2.0

### Documentation

- add Unraid to README ([b49063d](https://github.com/pocket-id/pocket-id/commit/b49063d692a36fc99d8565db1287385be6ebd2b5) by @stonith404)
- add note that https is required ([74f4c22](https://github.com/pocket-id/pocket-id/commit/74f4c22800a4ef83df9b75de557cf2e624538901) by @stonith404)

### Features

- add `INTERNAL_BACKEND_URL` env variable ([0595d73](https://github.com/pocket-id/pocket-id/commit/0595d73ea5afbd7937b8f292ffe624139f818f41) by @stonith404)
- add user info endpoint to support more oidc clients ([fdc1921](https://github.com/pocket-id/pocket-id/commit/fdc1921f5dcb5ac6beef8d1c9b1b7c53f514cce5) by @stonith404)
- change default logo ([9eec7a3](https://github.com/pocket-id/pocket-id/commit/9eec7a3e9eb7f690099f38a5d4cf7c2516ea9ef9) by @stonith404)

### Other

- use dependency injection in backend ([601f6c4](https://github.com/pocket-id/pocket-id/commit/601f6c488a7b3c266a1d2174282ab3203841a6e5) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.1.3...v0.2.0

## v0.1.3

### Bug Fixes

- logo not white in dark mode ([5749d05](https://github.com/pocket-id/pocket-id/commit/5749d0532fc38bf2fc66571878b7c71643895c9e) by @stonith404)
- add missing passkey flags to make icloud passkeys work ([cc407e1](https://github.com/pocket-id/pocket-id/commit/cc407e17d409041ed88b959ce13bd581663d55c3) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.1.2...v0.1.3

## v0.1.2

### Bug Fixes

- background image not loading ([7b44189](https://github.com/pocket-id/pocket-id/commit/7b4418958ebfffffd216ef5ba7313cfaad9bc9fa) by @stonith404)
- a non admin user was able to make himself an admin ([df0cd38](https://github.com/pocket-id/pocket-id/commit/df0cd38deeea516c47b26a080eed522f19f7290f) by @stonith404)
- disable search engine indexing ([8395492](https://github.com/pocket-id/pocket-id/commit/83954926f5ee328ebf75a75bb47b380ec0680378) by @stonith404)
- background image on mobile ([4a808c8](https://github.com/pocket-id/pocket-id/commit/4a808c86ac204f9b58cfa02f5ceb064162a87076) by @stonith404)

### Features

- add option to change session duration ([475b932](https://github.com/pocket-id/pocket-id/commit/475b932f9d0ec029ada844072e9d89bebd4e902c) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.1.1...v0.1.2

## v0.1.1

### Bug Fixes

- one time link not displayed correctly ([486771f](https://github.com/pocket-id/pocket-id/commit/486771f433872d08164156d5d6fb0aeb5ae0d125) by @stonith404)

### Features

- add rounded corners to logo ([bec908f](https://github.com/pocket-id/pocket-id/commit/bec908f9078aaa4eec03b730fc36b9fffb1ece74) by @stonith404)

### Other

- change docker image tag in `docker-compose.yml` ([bc86020](https://github.com/pocket-id/pocket-id/commit/bc860204e3e1041a77f0d6db70e38fad7dc6eac6) by @stonith404)
- fix typo in docker image ([4534400](https://github.com/pocket-id/pocket-id/commit/4534400d41e55e4d94b17e27fc36ea47710eb7ad) by @stonith404)

**Full Changelog**: https://github.com/pocket-id/pocket-id/compare/v0.1.0...v0.1.1

## v0.1.0
